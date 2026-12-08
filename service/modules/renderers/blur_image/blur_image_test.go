package blur_image

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/PuerkitoBio/goquery"
	"github.com/movsb/taoblog/service/models"
	"github.com/movsb/taoblog/service/modules/renderers/gold_utils"
)

type hashFileSystem struct {
	gold_utils.WebFileSystem
}

func (hashFileSystem) OpenURL(string) (fs.File, error) {
	f, err := (fstest.MapFS{"video.mp4": &fstest.MapFile{}}).Open("video.mp4")
	return hashFile{f}, err
}

type hashFile struct{ fs.File }

func (f hashFile) Stat() (fs.FileInfo, error) {
	i, err := f.File.Stat()
	return hashFileInfo{i}, err
}

type hashFileInfo struct{ fs.FileInfo }

func (hashFileInfo) Sys() any {
	return &models.File{Meta: models.FileMeta{ThumbHash: "test-hash"}}
}

func TestVideoHashRendering(t *testing.T) {
	for _, tc := range []struct {
		name, html string
		want       bool
	}{
		{"src", `<video src="video.mp4"></video>`, true},
		{"source", `<video><source src="video.mp4"></video>`, true},
		{"empty poster", `<video src="video.mp4" poster=""></video>`, true},
		{"poster", `<video src="video.mp4" poster="cover.jpg"></video>`, false},
		{"static", `<video class="static" src="video.mp4"></video>`, false},
		{"remote", `<video src="https://example.com/video.mp4"></video>`, false},
		{"image", `<img src="image.png">`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(tc.html))
			if err != nil {
				t.Fatal(err)
			}
			m := &BlurImage{web: hashFileSystem{}}
			if err := m.TransformHtml(doc); err != nil {
				t.Fatal(err)
			}
			if got := doc.Find(`[data-thumb-hash]`).Length() > 0; got != tc.want {
				t.Fatalf("has hash = %v, want %v", got, tc.want)
			}
		})
	}
}
