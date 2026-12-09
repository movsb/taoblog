package abc

import (
	"strings"
	"testing"

	"github.com/movsb/taoblog/service/modules/renderers"
)

func TestMarkdown(t *testing.T) {
	md := renderers.NewMarkdown(renderers.WithFencedCodeBlockRenderer("abc", New()))
	out, err := md.Render("```abc\nX:1\nT:测试乐谱\nM:4/4\nK:C\nCDEF|GABc|\n```\n\n后续正文")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `class="music-score"`) || !strings.Contains(out, "后续正文") {
		t.Fatal(out)
	}
	for _, markup := range []string{`class="music-time"`, `class="music-play"`, `class="music-current"`, `class="music-duration"`} {
		if !strings.Contains(out, markup) {
			t.Fatalf("missing controls or hidden source: %s", markup)
		}
	}
	if strings.Contains(out, `type="range"`) || strings.Contains(out, `class="music-stop"`) || strings.Contains(out, `class="music-selection"`) {
		t.Fatal("extra playback controls or status output")
	}
	if strings.Contains(out, "<summary>") || strings.Contains(out, "<textarea") || strings.Contains(out, "CDEF|GABc|") || strings.Contains(out, "ABC 源码") {
		t.Fatal("source disclosure still visible")
	}
	out, err = md.Render("```abc\n</textarea><script>alert(1)</script>\n```\n\n后续正文")
	if err != nil || strings.Contains(out, "<script>") || !strings.Contains(out, "后续正文") {
		t.Fatalf("%s: %v", out, err)
	}
}
