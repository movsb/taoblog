package theme

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/movsb/taoblog/cmd/config"
)

func TestThemeConfigSwitch(t *testing.T) {
	cfg := config.DefaultConfig()
	handler := &configuredHandler{cfg: cfg, handlers: make(map[string]http.Handler)}
	for name := range definitions {
		handler.handlers[name] = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(name))
		})
	}
	for _, name := range []string{"blog", "paper", "blog", ""} {
		cfg.Theme.Name = config.ThemeName(name)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		expected := name
		if expected == "" {
			expected = "blog"
		}
		if w.Body.String() != expected {
			t.Fatalf("主题 %q 应选择 %s，实际 %s", name, expected, w.Body.String())
		}
	}
}
