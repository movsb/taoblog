package admin

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/movsb/taoblog/service/micros/auth/user"
)

func TestStorageRoundTrip(t *testing.T) {
	for _, provider := range []string{"r2", "cos"} {
		for _, corrupt := range []bool{false, true} {
			t.Run(fmt.Sprint(provider, "/corrupt=", corrupt), func(t *testing.T) {
				var data []byte
				var key, etag string
				deleted := false
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch r.Method {
					case http.MethodPut:
						data, _ = io.ReadAll(r.Body)
						key = strings.TrimPrefix(r.URL.Path, "/bucket/")
						etag = fmt.Sprintf(`"%x"`, md5.Sum(data))
						w.Header().Set("ETag", etag)
					case http.MethodHead:
						if data == nil {
							w.WriteHeader(http.StatusNotFound)
						} else {
							w.Header().Set("ETag", etag)
						}
					case http.MethodGet:
						if r.URL.Query().Get("list-type") == "2" {
							w.Header().Set("Content-Type", "application/xml")
							fmt.Fprintf(w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>%s</Key><ETag>%s</ETag></Contents></ListBucketResult>`, key, etag)
						} else if corrupt {
							w.Write([]byte("corrupt"))
						} else {
							w.Write(data)
						}
					case http.MethodDelete:
						deleted = true
						w.WriteHeader(http.StatusNoContent)
					default:
						t.Errorf("unexpected method: %s", r.Method)
					}
				}))
				defer server.Close()
				body := fmt.Sprintf(`{"config":{"endpoint":%q,"region":"auto","access_key_id":"test","access_key_secret":"test","bucket_name":"bucket"}}`, server.URL)
				r := httptest.NewRequest(http.MethodPost, "/config/test-storage/"+provider, strings.NewReader(body))
				r.SetPathValue("provider", provider)
				r = r.WithContext(user.TestingUserContextForServer(user.System))
				w := httptest.NewRecorder()
				(&Admin{}).postTestStorage(w, r)
				var result struct {
					OK    bool              `json:"ok"`
					Steps []storageTestStep `json:"steps"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if w.Code != http.StatusOK || result.OK == corrupt || !deleted || len(result.Steps) != 4 {
					t.Fatalf("unexpected result (deleted=%v): %s", deleted, w.Body.String())
				}
				if !result.Steps[0].OK || !result.Steps[1].OK || result.Steps[2].OK == corrupt || !result.Steps[3].OK {
					t.Fatalf("unexpected steps: %s", w.Body.String())
				}
			})
		}
	}
}

func TestStorageValidation(t *testing.T) {
	for _, tc := range []struct {
		name, provider, body, message string
		actor                         *user.User
		status                        int
	}{
		{"guest", "r2", `{}`, "此操作无权限", user.Guest, http.StatusForbidden},
		{"invalid JSON", "r2", `{`, "格式不正确", user.System, http.StatusBadRequest},
		{"unknown field", "r2", `{"unknown":true}`, "格式不正确", user.System, http.StatusBadRequest},
		{"missing endpoint", "r2", `{}`, "Endpoint", user.System, http.StatusBadRequest},
		{"invalid endpoint", "r2", `{"config":{"endpoint":"file:///tmp/test"}}`, "Endpoint", user.System, http.StatusBadRequest},
		{"missing credentials", "r2", `{"config":{"endpoint":"https://example.com"}}`, "Access Key", user.System, http.StatusBadRequest},
		{"unsupported", "unknown", `{}`, "不支持的存储服务", user.System, http.StatusBadRequest},
		{"removed provider", "minio", `{}`, "不支持的存储服务", user.System, http.StatusBadRequest},
		{"COS endpoint", "cos", `{}`, "Endpoint", user.System, http.StatusBadRequest},
		{"Aliyun region", "aliyun", `{}`, "Region", user.System, http.StatusBadRequest},
		{"Aliyun endpoint", "aliyun", `{"config":{"region":"cn-hangzhou","endpoint":"https://example.com"}}`, "留空 Endpoint", user.System, http.StatusBadRequest},
		{"Aliyun credentials", "aliyun", `{"config":{"region":"cn-hangzhou"}}`, "Access Key", user.System, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/config/test-storage/"+tc.provider, strings.NewReader(tc.body))
			r.SetPathValue("provider", tc.provider)
			r = r.WithContext(user.TestingUserContextForServer(tc.actor))
			w := httptest.NewRecorder()
			(&Admin{}).postTestStorage(w, r)
			if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.message) {
				t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
			}
		})
	}
}
