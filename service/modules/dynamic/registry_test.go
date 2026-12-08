package dynamic

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

func TestRegisterInitModule(t *testing.T) {
	h := New(func() {})
	for _, name := range []string{`register-first`, `register-second`} {
		RegisterInit(name, func(mod *Module) {
			public := fstest.MapFS{`asset.txt`: {Data: []byte(name)}}
			private := fstest.MapFS{
				`style.css`: {Data: []byte("/* style " + name + " */")},
				`script.js`: {Data: []byte("// script " + name)},
			}
			mod.WithRoots(public, public, private, private)
			mod.WithStyles(`style.css`)
			mod.WithScripts(`script.js`)
			mod.WithHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, name+":"+r.URL.Path)
			}))
		})
	}
	InitAll()
	_, styles, scripts := Snapshot()
	for _, name := range []string{`register-first`, `register-second`} {
		if !strings.Contains(string(styles), "/* style "+name+" */") || !strings.Contains(string(scripts), "// script "+name) {
			t.Fatalf("模块 %s 的样式或脚本未加载", name)
		}
		for _, tc := range []struct{ path, want string }{
			{`asset.txt`, name},
			{`handler`, name + `:/handler`},
		} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/"+name+"/"+tc.path, nil))
			if w.Code != http.StatusOK || w.Body.String() != tc.want {
				t.Fatalf("模块路径 %s/%s：%d %q", name, tc.path, w.Code, w.Body.String())
			}
		}
	}
}

func TestConcurrentRegisterInit(t *testing.T) {
	New(func() {})
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			RegisterInit(fmt.Sprintf("concurrent-%d", i), func(mod *Module) {
				mod.WithHandler(http.NotFoundHandler())
			})
			InitAll()
		})
	}
	wg.Wait()
}
