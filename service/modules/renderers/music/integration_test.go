package music_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/movsb/taoblog/service/modules/dynamic"
	"github.com/movsb/taoblog/service/modules/renderers/music/abc"
	"github.com/movsb/taoblog/service/modules/renderers/music/verovio"
)

func TestSharedMusicUI(t *testing.T) {
	var output strings.Builder
	if err := abc.New().RenderFencedCodeBlock(&output, "abc", nil, []byte("X:1\nT:ABC\nM:4/4\nL:1/4\nQ:1/4=120\nK:C\nCDEF|GABc|\n")); err != nil {
		t.Fatal(err)
	}
	xml, err := os.ReadFile("verovio/testdata/piano.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	if err := verovio.New().RenderFencedCodeBlock(&output, "musicxml", nil, xml); err != nil {
		t.Fatal(err)
	}
	markup := output.String()
	if strings.Count(markup, `class="music-score"`) != 2 || strings.Count(markup, `class="music-play"`) != 2 || strings.Contains(markup, `abc-`) {
		t.Fatal("backends do not share the music UI")
	}
	if strings.Count(markup, `data-piano="/v3/dynamic/music/piano/piano.json"`) != 2 {
		t.Fatal("piano not shared")
	}
	loader, err := os.ReadFile("loader.js")
	if err != nil {
		t.Fatal(err)
	}
	handler := dynamic.New(func() {})
	if strings.Count(string(dynamic.GetScripts()), string(loader)) != 1 {
		t.Fatal("duplicate global music loader")
	}
	if strings.Contains(string(dynamic.GetStyles()), ".music-score") {
		t.Fatal("music styles loaded globally")
	}
	get := func(url string) []byte {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", strings.TrimPrefix(url, dynamic.Prefix), nil))
		if response.Code != 200 {
			t.Fatalf("music resource %s: %d", url, response.Code)
		}
		return response.Body.Bytes()
	}
	paths := []string{"/v3/dynamic/music/script.js", "/v3/dynamic/music/style.css", "/v3/dynamic/music/piano/piano.json"}
	fonts := map[string]bool{}
	for _, match := range regexp.MustCompile(`/v3/dynamic/music/(abc|verovio)/fonts/music-[a-f0-9]+\.(ttf|woff2)`).FindAllString(markup, -1) {
		if !fonts[match] {
			paths = append(paths, match)
			fonts[match] = true
		}
	}
	if len(paths) != 5 {
		t.Fatalf("missing backend fonts: %v", paths)
	}
	for _, url := range paths {
		get(url)
	}
	for _, url := range []string{"/music/abc/render.js", "/music/abc/abc2svg-1.js", "/music/abc/sndgen.js", "/music/verovio/render.go"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", url, nil))
		if response.Code != 404 {
			t.Fatalf("backend exposed: %s", url)
		}
	}
	// Optional standalone fixture exercises both formats with one lazy player.
	if file := os.Getenv("MUSIC_BROWSER_FIXTURE"); file != "" {
		var metadata struct {
			Zones []struct {
				File string `json:"file"`
			} `json:"zones"`
		}
		if err := json.Unmarshal(get(paths[2]), &metadata); err != nil {
			t.Fatal(err)
		}
		for _, zone := range metadata.Zones {
			paths = append(paths, "/v3/dynamic/music/piano/"+zone.File)
		}
		for _, url := range paths {
			target := filepath.Join(filepath.Dir(file), url)
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, get(url), 0644); err != nil {
				t.Fatal(err)
			}
		}
		page := `<!doctype html><meta charset="utf-8"><style>body{max-width:850px;margin:24px auto;--border-radius:6px}</style>` + markup + `<script>` + string(loader) + `</script>`
		if err := os.WriteFile(file, []byte(page), 0644); err != nil {
			t.Fatal(err)
		}
	}
}
