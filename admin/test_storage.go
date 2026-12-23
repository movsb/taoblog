package admin

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/movsb/taoblog/cmd/config"
	"github.com/movsb/taoblog/modules/backups/oss"
	"github.com/movsb/taoblog/service/micros/auth/user"
)

type storageTestStep struct {
	Name  string `json:"name"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func (a *Admin) postTestStorage(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	w.Header().Set("Content-Type", "application/json")
	fail := func(code int, message string) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": message})
	}
	if u := user.Context(r.Context()).User; !u.IsAdmin() && !u.IsSystem() {
		fail(http.StatusForbidden, "此操作无权限。")
		return
	}
	switch provider {
	case "r2", "cos", "aliyun":
	default:
		fail(http.StatusBadRequest, "不支持的存储服务。")
		return
	}
	var in struct {
		Config struct {
			Endpoint        string `json:"endpoint"`
			Region          string `json:"region"`
			AccessKeyID     string `json:"access_key_id"`
			AccessKeySecret string `json:"access_key_secret"`
			BucketName      string `json:"bucket_name"`
		} `json:"config"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		fail(http.StatusBadRequest, "测试请求格式不正确。")
		return
	}
	c := config.OSSConfig{
		Endpoint:        strings.TrimSpace(in.Config.Endpoint),
		Region:          strings.TrimSpace(in.Config.Region),
		AccessKeyID:     strings.TrimSpace(in.Config.AccessKeyID),
		AccessKeySecret: in.Config.AccessKeySecret,
		BucketName:      strings.TrimSpace(in.Config.BucketName),
	}
	if provider == "aliyun" {
		if c.Endpoint != "" || c.Region == "" {
			fail(http.StatusBadRequest, "阿里云 OSS 需要填写 Region，并留空 Endpoint。")
			return
		}
	} else {
		u, err := url.Parse(c.Endpoint)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			fail(http.StatusBadRequest, "请输入有效的 HTTP/HTTPS Endpoint。")
			return
		}
	}
	if c.AccessKeyID == "" || c.AccessKeySecret == "" || c.BucketName == "" {
		fail(http.StatusBadRequest, "请填写 Access Key ID、Access Key Secret 和 Bucket Name。")
		return
	}
	client, err := oss.New(provider, &c)
	if err != nil {
		fail(http.StatusBadGateway, "无法创建对象存储客户端。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	key := fmt.Sprintf("taoblog-tests/%x.txt", rand.Text())
	data := []byte("Taoblog object storage upload and download test: " + key + "\n")
	digest := md5.Sum(data)
	steps := []storageTestStep{}
	ok := true
	record := func(name string, err error) {
		step := storageTestStep{Name: name, OK: err == nil}
		if err != nil {
			ok = false
			// 签名 URL 和凭据不得回传到页面。
			step.Error = "接口请求或内容校验失败，请检查配置、权限及网络连接。"
		}
		steps = append(steps, step)
	}
	err = client.Upload(ctx, key, int64(len(data)), bytes.NewReader(data), "text/plain; charset=utf-8", digest[:])
	record("上传", err)
	if err == nil {
		files, listErr := client.ListFiles(ctx, key)
		if listErr == nil {
			listErr = fmt.Errorf("测试对象未出现在列表中")
			for _, file := range files {
				if file.Path == key && bytes.Equal(file.Digest, digest[:]) {
					listErr = nil
					break
				}
			}
		}
		record("列表", listErr)
		getURL, _, downloadErr := client.GetFileURL(ctx, key, digest[:], time.Minute)
		if downloadErr == nil {
			var req *http.Request
			req, downloadErr = http.NewRequestWithContext(ctx, http.MethodGet, getURL, nil)
			if downloadErr == nil {
				var response *http.Response
				response, downloadErr = http.DefaultClient.Do(req)
				if downloadErr == nil {
					var body []byte
					body, downloadErr = io.ReadAll(io.LimitReader(response.Body, int64(len(data)+1)))
					response.Body.Close()
					if downloadErr == nil && (response.StatusCode != http.StatusOK || !bytes.Equal(body, data)) {
						downloadErr = fmt.Errorf("下载内容不一致")
					}
				}
			}
		}
		record("下载及内容校验", downloadErr)
	}
	// 即使上传超时或浏览器断开，也尝试清理可能已经创建的测试对象。
	cleanupCtx, cleanupCancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
	defer cleanupCancel()
	record("清理测试对象", client.DeleteFile(cleanupCtx, key))
	json.NewEncoder(w).Encode(struct {
		OK    bool              `json:"ok"`
		Key   string            `json:"key"`
		Steps []storageTestStep `json:"steps"`
	}{ok, key, steps})
}
