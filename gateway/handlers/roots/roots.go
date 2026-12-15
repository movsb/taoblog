package roots

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taorm"
)

// TODO 改成 utils.StringFile
type File struct {
	Path string `json:"path" yaml:"path"`
	Time int64  `json:"time" yaml:"time"`
	Type string `json:"type" yaml:"type"`
	Data []byte `json:"data" yaml:"data"`

	io.ReadSeeker `json:"-" yaml:"-"`
}

var _ interface {
	fs.File
} = (*File)(nil)

func (f *File) Stat() (fs.FileInfo, error) {
	return &Info{f: f}, nil
}
func (f *File) Close() error { return nil }

type Info struct {
	f *File
}

var _ interface {
	fs.FileInfo
} = (*Info)(nil)

func (f *Info) Name() string {
	return filepath.Base(f.f.Path)
}
func (f *Info) Size() int64 {
	return int64(len(f.f.Data))
}
func (f *Info) Mode() fs.FileMode {
	return 0 | 0600
}
func (f *Info) ModTime() time.Time {
	return time.Unix(f.f.Time, 0)
}
func (f *Info) IsDir() bool {
	return f.Mode().IsDir()
}
func (f *Info) Sys() any {
	return nil
}

type Root struct {
	store          utils.PluginStorage
	mux            utils.HTTPMux
	registeredDirs map[string]struct{}
	lock           sync.Mutex
}

func New(p utils.PluginStorage, mux utils.HTTPMux) *Root {
	r := &Root{
		store:          p,
		mux:            mux,
		registeredDirs: map[string]struct{}{},
	}
	r.load()
	return r
}

func (r *Root) load() {
	r.store.Range(func(key string) {
		if strings.HasPrefix(key, `/`) {
			utils.Must(r.registerDir(key))
		}
	})
}

func (r *Root) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	path := req.URL.Path
	if strings.HasSuffix(path, `/`) {
		utils.HTTPError(w, http.StatusForbidden)
		return
	}
	http.ServeFileFS(w, req, r, req.URL.Path)
}

// TODO lazy read
func (r *Root) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: `open`, Path: name, Err: errors.New(`invalid path`)}
	}
	value, err := r.store.GetString(`/` + name)
	if err != nil {
		if taorm.IsNotFoundError(err) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	var file File
	if err := json.Unmarshal([]byte(value), &file); err != nil {
		return nil, err
	}
	file.ReadSeeker = bytes.NewReader(file.Data)
	return &file, nil
}

// Write creates or replaces a root file using a relative filesystem path.
func (r *Root) Write(name string, data []byte) error {
	if len(data) > 1<<20 {
		return fmt.Errorf(`文件太大。`)
	}
	if !fs.ValidPath(name) || name == `.` {
		return fmt.Errorf(`文件名错误：%s`, name)
	}

	file := File{
		Path: `/` + name,
		Time: time.Now().Unix(),
		Data: data,
	}
	b, err := json.Marshal(file)
	if err != nil {
		return err
	}
	if err := r.registerDir(file.Path); err != nil {
		return err
	}
	return r.store.SetString(file.Path, string(b))
}

// NOTE: 只注册了第一层目录，可能不精确。
func (r *Root) registerDir(path string) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("文件路径与已有路由冲突：%v", v)
		}
	}()
	// /.well-known/security.txt → /.well-known/
	comps := strings.Split(path, `/`)
	var group string
	if len(comps) <= 2 {
		group = path
	} else {
		group = fmt.Sprintf(`/%s/`, comps[1])
	}

	r.lock.Lock()
	defer r.lock.Unlock()

	if _, ok := r.registeredDirs[group]; !ok {
		escaped := (&url.URL{Path: group}).EscapedPath()
		r.mux.Handle(escaped, r)
		r.registeredDirs[group] = struct{}{}
		log.Println(`注册动态文件：`, group)
	}
	return nil
}

type FileEntry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Time int64  `json:"time"`
}

// ListFiles returns the root files managed by the administration UI.
func (r *Root) ListFiles() ([]FileEntry, error) {
	files := make([]FileEntry, 0)
	var outErr error
	r.store.Range(func(key string) {
		if !strings.HasPrefix(key, `/`) || outErr != nil {
			return
		}
		f, err := r.Open(strings.TrimPrefix(key, `/`))
		if err != nil {
			outErr = err
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			outErr = err
			return
		}
		files = append(files, FileEntry{Path: strings.TrimPrefix(key, `/`), Size: info.Size(), Time: info.ModTime().Unix()})
	})
	return files, outErr
}
