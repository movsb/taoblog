package abc

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/movsb/taoblog/service/modules/dynamic"
)

func TestLazyBrowserAssets(t *testing.T) {
	handler := dynamic.New(func() {})
	scripts, styles := string(dynamic.GetScripts()), string(dynamic.GetStyles())
	loader, err := assets.ReadFile("loader.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(scripts, string(loader)) || strings.Contains(scripts, "const loadSamples =") {
		t.Fatal("global bundle must contain only the ABC loader")
	}
	if strings.Contains(styles, ".abc-score") {
		t.Fatal("ABC styles still included globally")
	}
	for _, file := range []string{"script.js", "style.css"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "/abc/"+file, nil))
		want, err := assets.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if response.Code != 200 || response.Body.String() != string(want) {
			t.Fatalf("lazy resource %s: %d", file, response.Code)
		}
	}
	for _, file := range []string{"render.js", "abc2svg-1.js", "sndgen.js"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "/abc/"+file, nil))
		if response.Code != 404 {
			t.Fatalf("private asset %s exposed", file)
		}
	}
}
