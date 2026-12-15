package service

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/movsb/taoblog/gateway/handlers/roots"
	"github.com/movsb/taoblog/service/micros/auth/user"
	"github.com/movsb/taoblog/service/models"
	"github.com/movsb/taoblog/setup/migration"
	"github.com/movsb/taorm"
	"github.com/phuslu/lru"
)

func TestRootFileManagement(t *testing.T) {
	p := migration.InitPosts(``, false)
	defer p.Close()
	mux := http.NewServeMux()
	mux.HandleFunc(`/reserved`, func(http.ResponseWriter, *http.Request) {})
	s := &Service{tdb: taorm.NewDB(p), cache: lru.NewTTLCache[string, any](32)}
	legacy, err := json.Marshal(&roots.File{Path: `/legacy.txt`, Time: 123, Data: []byte(`legacy`)})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.GetPluginStorage(`roots`).SetString(`/legacy.txt`, string(legacy)); err != nil {
		t.Fatal(err)
	}
	s.userRoots = roots.New(s.GetPluginStorage(`roots`), mux)
	call := func(method, path, body string, id int, header bool) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, `/admin/files/data?path=`+path, strings.NewReader(body))
		r = r.WithContext(user.NewContext(r.Context(), &user.User{User: &models.User{ID: int64(id)}}, user.Localhost, `test`))
		if header {
			r.Header.Set(`X-Requested-With`, `TaoBlog`)
		}
		w := httptest.NewRecorder()
		s.HandleRootFiles(w, r)
		return w
	}
	admin := int(user.AdminID)
	if w := call(`GET`, ``, ``, admin, true); w.Code != 200 || !strings.Contains(w.Body.String(), `legacy.txt`) {
		t.Fatalf("existing root file missing from list: %d %s", w.Code, w.Body)
	}
	if w := call(`GET`, `/legacy.txt`, ``, admin, true); w.Code != 200 || w.Body.String() != `legacy` {
		t.Fatalf("existing root file unreadable: %d %s", w.Code, w.Body)
	}
	for _, id := range []int{0, 3} {
		if w := call(`GET`, ``, ``, id, true); w.Code != 403 {
			t.Fatalf("unauthorized user %d: %d", id, w.Code)
		}
	}
	if w := call(`PUT`, `/test.txt`, `hello`, admin, false); w.Code != 403 {
		t.Fatalf("missing mutation header accepted: %d", w.Code)
	}
	for _, path := range []string{`/../secret`, `/`, `/dir/`, `/reserved`, `/wild%7Bcard%7D`} {
		if w := call(`PUT`, path, `hello`, admin, true); w.Code != 400 {
			t.Fatalf("invalid/conflicting path %s: %d %s", path, w.Code, w.Body)
		}
	}
	if w := call(`PUT`, `/big.txt`, strings.Repeat(`x`, (1<<20)+1), admin, true); w.Code != 413 {
		t.Fatalf("oversized upload: %d", w.Code)
	}
	for _, path := range []string{`/test.txt`, `/.well-known/security.txt`, `/binary.bin`} {
		body := "hello\x00\xff"
		if w := call(`PUT`, path, body, admin, true); w.Code != 204 {
			t.Fatalf("upload %s: %d %s", path, w.Code, w.Body)
		}
		stored, err := s._getOption(`roots:` + path)
		if err != nil {
			t.Fatal(err)
		}
		var file roots.File
		if err := json.Unmarshal([]byte(stored), &file); err != nil || string(file.Data) != body {
			t.Fatalf("root file not persisted in options: %q, %v", stored, err)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(`GET`, path, nil))
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), []byte(body)) {
			t.Fatalf("public serving %s: %d %q", path, w.Code, w.Body)
		}
		if w := call(`GET`, path, ``, admin, true); w.Code != 200 || w.Body.String() != body {
			t.Fatalf("download: %d %q", w.Code, w.Body)
		}
		if w := call(`DELETE`, path, ``, admin, true); w.Code != 204 {
			t.Fatalf("delete: %d %s", w.Code, w.Body)
		}
		if w := call(`GET`, path, ``, admin, true); w.Code != 404 {
			t.Fatalf("deleted file still accessible: %d", w.Code)
		}
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(`GET`, `/.well-known/`, nil))
	if w.Code != 403 {
		t.Fatalf("directory listing allowed: %d", w.Code)
	}
}
