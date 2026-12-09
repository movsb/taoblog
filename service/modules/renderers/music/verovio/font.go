package verovio

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/movsb/taoblog/service/modules/dynamic"
	"github.com/movsb/taoblog/service/modules/renderers/music/verovio/internal/vrv"
)

type musicFont struct {
	data               []byte
	path, family, etag string
}

var fonts, fontFaces sync.Map
var fontFacePattern = regexp.MustCompile(`@font-face\s*\{[^}]+\}`)
var fontFamilyPattern = regexp.MustCompile(`font-family:\s*['"]([^'"]+)['"]`)
var fontDataPattern = regexp.MustCompile(`data:application/font-woff2;charset=utf-8;base64,([A-Za-z0-9+/=]+)`)

func init() {
	dynamic.RegisterInit("music/verovio", func(mod *dynamic.Module) { mod.WithHandler(http.HandlerFunc(serveFont)) })
}
func registerFont(face string) (*musicFont, error) {
	if value, ok := fontFaces.Load(face); ok {
		return value.(*musicFont), nil
	}
	family, encoded := fontFamilyPattern.FindStringSubmatch(face), fontDataPattern.FindStringSubmatch(face)
	if len(family) != 2 || len(encoded) != 2 {
		return nil, fmt.Errorf("unrecognized Verovio font")
	}
	data, err := base64.StdEncoding.DecodeString(encoded[1])
	if err != nil {
		return nil, err
	}
	if len(data) < 4 || string(data[:4]) != "wOF2" {
		return nil, fmt.Errorf("invalid Verovio WOFF2 font")
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	font := &musicFont{data: data, path: "/fonts/music-" + hash + ".woff2", family: "taoblog-verovio-" + family[1] + "-" + hash[:16], etag: `"` + hash + `"`}
	fonts.Store(font.path, font)
	fontFaces.Store(face, font)
	return font, nil
}
func externalizeFonts(svg string) (string, error) {
	var failure error
	families := map[string]string{}
	svg = fontFacePattern.ReplaceAllStringFunc(svg, func(face string) string {
		font, err := registerFont(face)
		if err != nil {
			failure = err
			return ""
		}
		original := fontFamilyPattern.FindStringSubmatch(face)[1]
		families[original] = font.family
		return `@font-face{font-family:"` + font.family + `";src:url("` + dynamic.URL("music/verovio"+font.path) + `") format("woff2");font-weight:normal;font-style:normal}`
	})
	for original, family := range families {
		svg = strings.ReplaceAll(svg, `font-family="`+original+`"`, `font-family="`+family+`"`)
	}
	return svg, failure
}
func serveFont(w http.ResponseWriter, r *http.Request) {
	// WithHandler owns the whole module; never route unrelated paths to a font.
	if !strings.HasPrefix(r.URL.Path, "/fonts/music-") || !strings.HasSuffix(r.URL.Path, ".woff2") {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	value, ok := fonts.Load(r.URL.Path)
	if !ok {
		// Cached article HTML may request its font before this process renders
		// any music. Bootstrap the font catalog from the embedded resources.
		if err := initializeFonts(); err != nil {
			http.Error(w, "music font unavailable", http.StatusInternalServerError)
			return
		}
		value, ok = fonts.Load(r.URL.Path)
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	font := value.(*musicFont)
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", font.etag)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "music.woff2", time.Time{}, bytes.NewReader(font.data))
}
func initializeFonts() (err error) {
	renderer.Lock()
	defer renderer.Unlock()
	defer func() {
		if value := recover(); value != nil {
			if renderer.host != nil && renderer.host.module != nil {
				vrv.ReleaseMemory(renderer.host.module)
			}
			renderer.host = nil
			err = fmt.Errorf("Verovio font initialization: %v", value)
		}
	}()
	h := getHost()
	for name, data := range h.files {
		if !strings.HasSuffix(name, ".css") {
			continue
		}
		for _, face := range fontFacePattern.FindAllString(string(data), -1) {
			if _, err := registerFont(face); err != nil {
				return err
			}
		}
	}
	return nil
}
