package verovio

import (
	"net/http/httptest"
	"os"
	"regexp"
	"testing"

	"github.com/movsb/taoblog/service/modules/dynamic"
	"github.com/movsb/taoblog/service/modules/renderers/music/verovio/internal/vrv"
)

func TestCachedArticleFont(t *testing.T) {
	source, err := os.ReadFile("testdata/piano.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	score, err := render(source)
	if err != nil {
		t.Fatal(err)
	}
	fontURL := regexp.MustCompile(`/v3/dynamic/music/verovio/fonts/music-[a-f0-9]+\.woff2`).FindString(score.SVG)
	if fontURL == "" {
		t.Fatal("missing externalized music text font")
	}
	// Simulate a service restart with cached rendered HTML.
	renderer.Lock()
	vrv.ReleaseMemory(renderer.host.module)
	renderer.host = nil
	fonts.Clear()
	fontFaces.Clear()
	renderer.Unlock()
	handler := dynamic.New(func() {})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", fontURL[len(dynamic.Prefix):], nil))
	if response.Code != 200 || response.Body.Len() < 1000 || response.Header().Get("Content-Type") != "font/woff2" {
		t.Fatalf("cached font: %d %s", response.Code, response.Body.String())
	}
	if response.Body.String()[:4] != "wOF2" {
		t.Fatal("invalid font")
	}
	etag := response.Header().Get("ETag")
	request := httptest.NewRequest("GET", fontURL[len(dynamic.Prefix):], nil)
	request.Header.Set("If-None-Match", etag)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 304 {
		t.Fatalf("font cache: %d", response.Code)
	}
	for _, path := range []string{"/music/verovio/script.js", "/music/verovio/", "/music/verovio/fonts/music-missing.woff2"} {
		response = httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 404 {
			t.Fatalf("unexpected public asset: %s %d", path, response.Code)
		}
	}
}
