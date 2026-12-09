package verovio

import (
	"archive/zip"
	"bytes"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/movsb/taoblog/service/modules/renderers"
	"github.com/movsb/taoblog/service/modules/renderers/gold_utils"
	"github.com/movsb/taoblog/service/modules/renderers/image"
)

func zipFiles(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, data := range files {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestMXLImage(t *testing.T) {
	source, err := os.ReadFile("testdata/piano.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	archive := zipFiles(t, map[string][]byte{
		"META-INF/container.xml": []byte(`<?xml version="1.0"?><container><rootfiles><rootfile full-path="scores/piano.xml" media-type="application/vnd.recordare.musicxml+xml"/></rootfiles></container>`),
		"scores/piano.xml":       source,
	})
	decoded, err := readMXL(bytes.NewReader(archive))
	if err != nil || !bytes.Equal(decoded, source) {
		t.Fatalf("MXL round trip: %v", err)
	}
	web := gold_utils.NewWebFileSystem(fstest.MapFS{"123/score.mxl": &fstest.MapFile{Data: archive}}, &url.URL{Scheme: "https", Host: "blog.example", Path: "/123/"})
	md := renderers.NewMarkdown(image.New(web, image.WithRenderer(New(web), ".mxl")))
	for _, reference := range []string{"score.mxl", "score.mxl?v=1", "/123/score.mxl", "https://blog.example/123/score.mxl"} {
		markup, err := md.Render("前文\n\n![钢琴谱](" + reference + ")\n\n后文")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(markup, `class="music-score"`) != 1 || !strings.Contains(markup, `class="music-play"`) || !strings.Contains(markup, "前文") || !strings.Contains(markup, "后文") {
			t.Fatalf("attachment not rendered: %.200s", markup)
		}
		if strings.Contains(markup, "<img") || strings.Contains(markup, "score-partwise") {
			t.Fatal("MXL rendered as a bitmap or exposed XML")
		}
	}
	for _, reference := range []string{"missing.mxl", "https://other.example/score.mxl"} {
		markup, err := md.Render("![](" + reference + ")\n\n后文")
		if err != nil || !strings.Contains(markup, "MXL 乐谱渲染失败") || !strings.Contains(markup, "后文") {
			t.Fatalf("attachment error: %v %s", err, markup)
		}
		if strings.Contains(markup, `class="music-score"`) {
			t.Fatal("rendered unavailable attachment")
		}
	}
	markup, err := md.Render("![](score.musicxml)\n\n```musicxml\n<score-partwise/>\n```")
	if err != nil || strings.Contains(markup, `class="music-score"`) {
		t.Fatal("raw MusicXML still registered")
	}
	if !strings.Contains(markup, `<img src="score.musicxml"`) {
		t.Fatal("unregistered image format intercepted")
	}
}

func TestInvalidMXL(t *testing.T) {
	container := func(path string) []byte {
		return []byte(`<container><rootfiles><rootfile full-path="` + path + `" media-type="application/vnd.recordare.musicxml+xml"/></rootfiles></container>`)
	}
	cases := [][]byte{
		[]byte("not a ZIP"),
		bytes.Repeat([]byte("x"), maxMXLBytes+1),
		zipFiles(t, map[string][]byte{"score.xml": []byte("<score-partwise/>")}),
		zipFiles(t, map[string][]byte{"META-INF/container.xml": []byte("<container>")}),
		zipFiles(t, map[string][]byte{"META-INF/container.xml": container("missing.xml")}),
		zipFiles(t, map[string][]byte{"META-INF/container.xml": container("../score.xml"), "../score.xml": []byte("<score-partwise/>")}),
		zipFiles(t, map[string][]byte{"META-INF/container.xml": container("score.xml"), "score.xml": bytes.Repeat([]byte("x"), maxXMLBytes+1)}),
	}
	for i, data := range cases {
		if _, err := readMXL(bytes.NewReader(data)); err == nil {
			t.Fatalf("accepted invalid MXL case %d", i)
		}
	}
}
