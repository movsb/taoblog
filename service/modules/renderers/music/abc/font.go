package abc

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
)

type musicFont struct {
	data   []byte
	path   string
	family string
	etag   string
}

func (f *musicFont) url() string { return dynamic.URL("music/abc" + f.path) }

// The pinned abc2svg core embeds one fixed TrueType font. Decode it once;
// leave the upstream source unchanged so generation checksums stay valid.
var loadMusicFont = sync.OnceValues(func() (*musicFont, error) {
	library, err := assets.ReadFile("abc2svg-1.js")
	if err != nil {
		return nil, err
	}
	pattern := regexp.MustCompile(`data:application/octet-stream;base64,([A-Za-z0-9+/=\\\r\n]+)`)
	match := pattern.FindSubmatch(library)
	if len(match) != 2 {
		return nil, fmt.Errorf("abc2svg music font not found")
	}
	encoded := strings.NewReplacer("\\", "", "\r", "", "\n", "").Replace(string(match[1]))
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	if len(data) < 4 || !bytes.Equal(data[:4], []byte{0, 1, 0, 0}) {
		return nil, fmt.Errorf("invalid abc2svg TrueType font")
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	return &musicFont{
		data: data, path: "/fonts/music-" + hash + ".ttf",
		family: "taoblog-music-" + hash, etag: `"` + hash + `"`,
	}, nil
})

func serveMusicFont(w http.ResponseWriter, r *http.Request) {
	font, err := loadMusicFont()
	if err != nil {
		http.Error(w, "music font unavailable", http.StatusInternalServerError)
		return
	}
	if r.URL.Path != font.path {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "font/ttf")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", font.etag)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "music.ttf", time.Time{}, bytes.NewReader(font.data))
}
