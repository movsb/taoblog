package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
	"sync/atomic"
	"time"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/protocols/go/proto"
	"github.com/movsb/taoblog/service/micros/auth/user"
	"github.com/movsb/taoblog/service/models"
	"github.com/movsb/taoblog/service/modules/storage"
	theme_fs "github.com/movsb/taoblog/theme/modules/fs"
	"github.com/movsb/taoblog/theme/modules/handle304"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Service) CreatePostFileStream(srv proto.TaoBlog_CreatePostFileStreamServer) (outErr error) {
	defer utils.CatchAsError(&outErr)
	ac := user.MustNotBeGuest(srv.Context())
	first, err := srv.Recv()
	if err != nil {
		return err
	}
	spec := first.GetPostFileSpec()
	if spec == nil {
		return status.Error(codes.InvalidArgument, `missing file spec`)
	}
	po := utils.Must1(s.getPostCached(srv.Context(), int(spec.PostId)))
	if !(ac.User.IsSystem() || ac.User.ID == int64(po.UserID)) {
		panic(noPerm)
	}

	utils.Must(utils.Write(s.postDataFS.ForPost(int(spec.PostId)), spec.Spec, &_FileReader{s: srv}))

	return nil
}

type _FileReader struct {
	s   proto.TaoBlog_CreatePostFileStreamServer
	d   []byte
	eof bool
}

func (r *_FileReader) Read(p []byte) (outN int, outErr error) {
	defer utils.CatchAsError(&outErr)

	if len(r.d) == 0 {
		if r.eof {
			return 0, io.EOF
		}
		rsp := utils.Must1(r.s.Recv())
		// 可以保留指针吗？
		r.d = rsp.GetData()
		r.eof = len(r.d) == 0
	}

	if r.eof {
		r.s.SendAndClose(&proto.CreatePostFileStreamResponse{})
		return 0, io.EOF
	}

	n := copy(p, r.d)
	r.d = r.d[n:]
	return n, nil
}

func (s *Service) GetPostFileStream(in *proto.GetPostFileStreamRequest, stream proto.TaoBlog_GetPostFileStreamServer) (outErr error) {
	defer utils.CatchAsError(&outErr)

	ac := user.MustNotBeGuest(stream.Context())
	po := utils.Must1(s.getPostCached(stream.Context(), int(in.PostId)))
	if !(ac.User.IsSystem() || ac.User.ID == int64(po.UserID)) {
		panic(noPerm)
	}

	pfs := s.postDataFS.ForPost(int(in.PostId))
	f := utils.Must1(pfs.Open(in.Path))
	defer f.Close()

	buf := make([]byte, 32<<10)
	for {
		n, err := f.Read(buf)
		// EOF 写空表示结束。
		if n > 0 || errors.Is(err, io.EOF) {
			if err := stream.Send(&proto.GetPostFileStreamResponse{
				Data: buf[:n],
			}); err != nil {
				return err
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func (s *Service) DeletePostFile(ctx context.Context, in *proto.DeletePostFileRequest) (_ *proto.DeletePostFileResponse, outErr error) {
	defer utils.CatchAsError(&outErr)

	ac := user.MustNotBeGuest(ctx)
	po := utils.Must1(s.getPostCached(ctx, int(in.PostId)))
	if !(ac.User.IsSystem() || ac.User.ID == int64(po.UserID)) {
		panic(noPerm)
	}

	pfs := s.postDataFS.ForPost(int(in.PostId))
	if err := utils.Delete(pfs, in.Path); err != nil {
		if os.IsNotExist(err) {
			panic(status.Error(codes.NotFound, `file not found`))
		}
		panic(err)
	}

	return &proto.DeletePostFileResponse{}, nil
}

func (s *Service) UpdateFileCaption(ctx context.Context, in *proto.UpdateFileCaptionRequest) (_ *proto.UpdateFileCaptionResponse, outErr error) {
	defer utils.CatchAsError(&outErr)

	ac := user.MustNotBeGuest(ctx)
	po := utils.Must1(s.getPostCached(ctx, int(in.PostId)))
	if !(ac.User.IsSystem() || ac.User.ID == int64(po.UserID)) {
		panic(noPerm)
	}

	pfs, ok := s.postDataFS.ForPost(int(in.PostId)).(*storage.SQLiteForPost)
	if !ok {
		return nil, status.Error(codes.Unimplemented, `此文件系统不支持更新文件元数据。`)
	}

	utils.Must(pfs.UpdateCaption(in.Path, &proto.FileSpec_Meta_Source{
		Format:  proto.FileSpec_Meta_Source_Markdown,
		Caption: in.Caption,
	}))

	s.deletePostContentCacheFor(int64(in.PostId))
	s.updatePostMetadataTime(int64(in.PostId), time.Now())

	return &proto.UpdateFileCaptionResponse{}, nil
}

const noPerm = `此操作无权限。`

func (s *Service) ListPostFiles(ctx context.Context, in *proto.ListPostFilesRequest) (_ *proto.ListPostFilesResponse, outErr error) {
	defer utils.CatchAsError(&outErr)

	ac := user.MustNotBeGuest(ctx)
	po := utils.Must1(s.getPostCached(ctx, int(in.PostId)))
	if !(ac.User.IsSystem() || ac.User.ID == int64(po.UserID)) {
		return nil, status.Error(codes.PermissionDenied, noPerm)
	}

	pfs := s.postDataFS.ForPost(int(in.PostId))
	files, err := utils.ListFiles(pfs)
	if errors.Is(err, errors.ErrUnsupported) {
		return nil, status.Error(codes.Unimplemented, `此文件系统不支持列举附件。`)
	}
	if err != nil {
		return nil, err
	}

	filtered := make([]*proto.FileSpec, 0, len(files))
	for _, file := range files {
		// 过滤自动生成的文件。
		if !in.WithGenerated && file.ParentPath != `` {
			continue
		}

		// 过滤实况照片视频？
		// 低效的写法，但是鉴于文件少，可行。
		if !in.WithLivePhotoVideo {
			ext := path.Ext(file.Path)
			if strings.HasPrefix(mime.TypeByExtension(ext), `video/`) {
				base1 := strings.TrimSuffix(file.Path, ext)
				// 依次判断有没有同名（不含后缀）的图片文件。
				found := false
				for _, file := range files {
					ext := path.Ext(file.Path)
					if strings.HasPrefix(mime.TypeByExtension(ext), `image/`) {
						base2 := strings.TrimSuffix(file.Path, ext)
						if base2 == base1 {
							found = true
							break
						}
					}
				}
				if found {
					continue
				}
			}
		}

		filtered = append(filtered, file)
	}

	return &proto.ListPostFilesResponse{
		Files: filtered,
	}, nil
}

type fileURLGetter struct {
	theme_fs.FileURLGetter
	retryAt atomic.Int64
}

func (s *Service) RegisterFileURLGetter(name string, g theme_fs.FileURLGetter) {
	s.fileURLGetters.Store(name, &fileURLGetter{FileURLGetter: g})
}

func (s *Service) ServeFile(w http.ResponseWriter, r *http.Request, postID int64, file string, localOnly bool) {
	// 此处不鉴权。
	p := utils.Must1(s.getPostCached(r.Context(), int(postID)))

	// 此处鉴权。
	// 不调用 GetPost，并发多图片下性能不好。
	ac := user.Context(r.Context())
	switch {
	// 系统有所有权限
	case ac.User.IsSystem():
		break
	// 是公开文章
	case p.Status == models.PostStatusPublic:
		break
	// 是本人
	case ac.User.ID == int64(p.UserID):
		break
	// 分享文章。
	case p.Status == models.PostStatusPartial && s.canNonAuthorUserReadPost(r.Context(), ac.User.ID, int(postID)):
		break
	default:
		http.NotFound(w, r)
		return
	}

	// 仅系统和本人可以访问特殊文件：以 . 或者 _ 开头的文件或目录。
	// 注意：分享用户也无法访问。
	if !(ac.User.IsSystem() || ac.User.ID == int64(p.UserID)) {
		// file：不为空，且可以认为是 Clean 过的，不包含 // 等无效的东西。
		for part := range strings.SplitSeq(file, `/`) {
			if part[0] == '.' || part[0] == '_' {
				http.Error(w, `尝试访问不允许访问的文件。`, http.StatusForbidden)
				return
			}
		}
	}

	pfs := s.postDataFS.ForPost(int(postID))

	if !localOnly && !s.localFilesOnly {
		if cache := s.getFasterFileURL(r, pfs, p, file); cache != nil && cache.Get != `` {
			w.Header().Add(`Cache-Control`, `no-store`)
			if !cache.Encrypted {
				http.Redirect(w, r, cache.Get, http.StatusFound)
				return
			} else {
				// 对于加密情况，直接写相关加密参数，onerror 会处理。
				// 这样可以尽量减少请求导致的流量，加快速度。
				w.Header().Set(`Content-Type`, `application/json`)
				json.NewEncoder(w).Encode(map[string]any{
					`src`:   cache.Get,
					`key`:   base64.StdEncoding.EncodeToString(cache.Key),
					`nonce`: base64.StdEncoding.EncodeToString(cache.Nonce),

					`content_type`: mime.TypeByExtension(path.Ext(file)),
				})
				return
			}
		}
	}

	handle304.MustRevalidate(w)
	http.ServeFileFS(w, r, pfs, file)
}

type _FileURLCacheKey struct {
	Pid    int
	Status string
	Path   string
	China  bool
}

type _FileURLCacheValue struct {
	Time   time.Time
	Source *fileURLGetter

	Get  string
	Head string

	Encrypted bool
	Nonce     []byte
	Key       []byte
}

const (
	fileURLLookupTimeout = 3 * time.Second
	fileURLFailureTTL    = time.Minute
)

// 将适配器异常限制在单个镜像内，不能让并发查询的 panic 结束整个服务。
func (g *fileURLGetter) lookup(ctx context.Context, cached *_FileURLCacheValue, publicPost bool, file *models.File, ttl time.Duration) (out *_FileURLCacheValue, outErr error) {
	defer utils.CatchAsError(&outErr)
	if cached != nil && cached.Source == g && time.Since(cached.Time) < ttl-time.Minute {
		request, err := http.NewRequestWithContext(ctx, http.MethodHead, cached.Head, nil)
		if err != nil {
			return nil, err
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("镜像校验失败：HTTP %d", response.StatusCode)
		}
		return cached, nil
	}
	get, head, encrypted, err := g.GetFileURL(ctx, publicPost, file, ttl)
	if err != nil {
		return nil, err
	}
	val := &_FileURLCacheValue{
		Time: time.Now(), Source: g,
		Get: get, Head: head, Encrypted: encrypted,
	}
	if encrypted {
		val.Nonce = file.Meta.Encryption.Nonce
		val.Key = file.Meta.Encryption.Key
	}
	return val, nil
}

func (s *Service) getFasterFileURL(r *http.Request, pfs fs.FS, p *models.Post, file string) *_FileURLCacheValue {
	var getters []*fileURLGetter
	s.fileURLGetters.Range(func(_, value any) bool {
		getter := value.(*fileURLGetter)
		if time.Now().UnixNano() >= getter.retryAt.Load() {
			getters = append(getters, getter)
		}
		return true
	})
	if len(getters) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(r.Context(), fileURLLookupTimeout)
	defer cancel()
	const ttl = 24 * time.Hour
	key := _FileURLCacheKey{
		Pid:    int(p.ID),
		Status: p.Status,
		Path:   file,
		China:  user.Context(r.Context()).InChina,
	}

	// 缓存只保存链接；每次使用前仍校验远端对象，保留权限变更后的失效检查。
	cached, _ := s.fileURLs.Peek(key)
	s.fileURLs.Delete(key)
	val, err, _ := s.fileURLs.GetOrLoad(ctx, key, func(ctx context.Context, _ _FileURLCacheKey) (*_FileURLCacheValue, error) {
		fp, err := pfs.Open(file)
		if err != nil {
			return nil, err
		}
		defer fp.Close()
		info, err := fp.Stat()
		if err != nil {
			return nil, err
		}
		file, ok := info.Sys().(*models.File)
		if !ok || info.Size() < 100<<10 {
			return nil, io.EOF
		}

		type result struct {
			getter *fileURLGetter
			value  *_FileURLCacheValue
		}
		results := make(chan result, len(getters))
		pending := make(map[*fileURLGetter]struct{}, len(getters))
		for _, getter := range getters {
			pending[getter] = struct{}{}
			go func() {
				val, err := getter.lookup(ctx, cached, p.Status == models.PostStatusPublic, file, ttl)
				// 提前选中其它镜像或访客断开时的取消，不代表此存储服务故障。
				if err != nil && r.Context().Err() == nil && !errors.Is(ctx.Err(), context.Canceled) {
					getter.retryAt.Store(time.Now().Add(fileURLFailureTTL).UnixNano())
				}
				results <- result{getter: getter, value: val}
			}()
		}

		var fallback *_FileURLCacheValue
		for range getters {
			select {
			case result := <-results:
				delete(pending, result.getter)
				if val := result.value; val != nil {
					if (val.Source.GetCountry() == "china") == key.China {
						return val, nil
					}
					fallback = val
				}
			case <-ctx.Done():
				if r.Context().Err() != nil {
					return nil, r.Context().Err()
				}
				// 在返回前暂停尚未完成的服务，下一次请求立即改用其它镜像。
				for getter := range pending {
					getter.retryAt.Store(time.Now().Add(fileURLFailureTTL).UnixNano())
				}
				if fallback != nil {
					return fallback, nil
				}
				return nil, ctx.Err()
			}
		}
		if fallback != nil {
			return fallback, nil
		}
		return nil, io.EOF
	})
	if err != nil {
		return nil
	}
	return val
}

// HandleRootFiles is used by the authenticated administration UI.
func (s *Service) HandleRootFiles(w http.ResponseWriter, r *http.Request) {
	ac := user.Context(r.Context())
	if !ac.User.IsAdmin() && !ac.User.IsSystem() {
		http.Error(w, noPerm, http.StatusForbidden)
		return
	}
	w.Header().Set(`Cache-Control`, `no-store`)
	if s.userRoots == nil {
		http.Error(w, `未配置文件存储`, http.StatusServiceUnavailable)
		return
	}
	name := strings.TrimPrefix(r.URL.Query().Get(`path`), `/`)
	if r.Method == http.MethodGet && name == `` {
		files, err := s.userRoots.ListFiles()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set(`Content-Type`, `application/json`)
		json.NewEncoder(w).Encode(files)
		return
	}
	if !fs.ValidPath(name) || name == `.` || strings.ContainsAny(name, `{}\\`) {
		http.Error(w, `无效文件路径`, 400)
		return
	}
	var err error
	switch r.Method {
	case http.MethodGet:
		http.ServeFileFS(w, r, s.userRoots, name)
		return
	case http.MethodPut:
		// A same-origin header is required for mutations, including binary uploads.
		if r.Header.Get(`X-Requested-With`) != `TaoBlog` {
			http.Error(w, noPerm, 403)
			return
		}
		data, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if readErr != nil {
			http.Error(w, `文件太大或读取失败（最大 1 MiB）`, 413)
			return
		}
		err = s.userRoots.Write(name, data)
	case http.MethodDelete:
		if r.Header.Get(`X-Requested-With`) != `TaoBlog` {
			http.Error(w, noPerm, 403)
			return
		}
		key := `roots:/` + name
		err = s.tdb.From(models.Option{}).Where(`name=?`, key).Delete()
		if err == nil {
			s.cache.Delete(optionCacheKey(key))
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
