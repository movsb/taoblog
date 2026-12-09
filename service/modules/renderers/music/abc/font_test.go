package abc

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/movsb/taoblog/service/modules/dynamic"
)

func TestSharedMusicFont(t *testing.T) {
	font, err := loadMusicFont()
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{example, "X:1\nK:G\nGABc|d2d2|\n"} {
		result, err := render(source)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(result.SVG, "data:application/octet-stream;base64,") || !strings.Contains(result.SVG, font.url()) || !strings.Contains(result.SVG, font.family) {
			t.Fatal("SVG does not reuse external music font")
		}
	}
	handler := dynamic.New(func() {})
	path := "/music/abc" + font.path
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), font.data) || response.Header().Get("Content-Type") != "font/ttf" || response.Header().Get("ETag") != font.etag || !strings.Contains(response.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("font response: %d %v", response.Code, response.Header())
	}
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("If-None-Match", font.etag)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotModified || response.Body.Len() != 0 {
		t.Fatal("font cache revalidation failed")
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodHead, path, nil))
	if response.Code != http.StatusOK || response.Body.Len() != 0 {
		t.Fatal("font HEAD failed")
	}
	t.Logf("Shared music font: %d bytes", len(font.data))
	// Include the resource when generating a standalone browser fixture.
	if fixture := os.Getenv("ABC_BROWSER_FIXTURE"); fixture != "" {
		target := filepath.Join(filepath.Dir(fixture), "v3/dynamic/music/abc", font.path)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, font.data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
