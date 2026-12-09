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

func TestR2Validation(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		actor      *user.User
		status     int
	}{
		{"guest", `{}`, user.Guest, http.StatusForbidden},
		{"invalid JSON", `{`, user.System, http.StatusBadRequest},
		{"unknown field", `{"unknown":true}`, user.System, http.StatusBadRequest},
		{"missing endpoint", `{}`, user.System, http.StatusBadRequest},
		{"invalid endpoint", `{"config":{"endpoint":"file:///tmp/test"}}`, user.System, http.StatusBadRequest},
		{"missing credentials", `{"config":{"endpoint":"https://example.com"}}`, user.System, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/config/test-r2", strings.NewReader(tc.body))
			r = r.WithContext(user.TestingUserContextForServer(tc.actor))
			w := httptest.NewRecorder()
			(&Admin{}).postTestR2(w, r)
			if w.Code != tc.status || !strings.Contains(w.Body.String(), `"error"`) {
				t.Fatalf("status = %d, want %d: %s", w.Code, tc.status, w.Body.String())
			}
		})
	}
}

func TestR2RoundTrip(t *testing.T) {
	for _, corrupt := range []bool{false, true} {
		t.Run(fmt.Sprint("corrupt=", corrupt), func(t *testing.T) {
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
			r := httptest.NewRequest(http.MethodPost, "/config/test-r2", strings.NewReader(body))
			r = r.WithContext(user.TestingUserContextForServer(user.System))
			w := httptest.NewRecorder()
			(&Admin{}).postTestR2(w, r)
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
