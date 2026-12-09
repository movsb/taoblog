package verovio

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/movsb/taoblog/service/modules/renderers"
	"github.com/movsb/taoblog/service/modules/renderers/music"
)

func TestMusicXML(t *testing.T) {
	source, err := os.ReadFile("testdata/piano.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	score, err := render(source)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(score.SVG, "<svg") || !strings.Contains(score.SVG, "music-note") {
		t.Fatal("missing rendered notation")
	}
	if !strings.Contains(score.SVG, "MusicXML 钢琴示例") {
		t.Fatal("missing score title")
	}
	// Two staves, simultaneous notes, a tied C, a tempo change and a repeat.
	if len(score.Events) != 12 || math.Abs(score.Events[0].Duration-3.333) > .002 {
		t.Fatalf("repeat/tie timeline: %+v", score.Events)
	}
	start := func(id string) int {
		match := regexp.MustCompile(`<g[^>]*data-id="` + id + `"[^>]*data-start="([0-9]+)"`).FindStringSubmatch(score.SVG)
		if match == nil {
			t.Fatalf("missing clickable note %s", id)
		}
		value, _ := strconv.Atoi(match[1])
		return value
	}
	for id, pitch := range map[string]float64{"c4": 60, "e4": 64, "c3": 48, "tied": 60, "d4": 62, "fs4": 66, "g2": 43} {
		preview := score.Previews[start(id)]
		if len(preview) != 1 || preview[0].Pitch != pitch {
			t.Fatalf("preview %s: %+v", id, preview)
		}
	}
	if score.Seeks[start("tied")] != 2 || math.Abs(score.Seeks[start("d4")]-3.333) > .002 || score.Seeks[start("fs4")] != 4 {
		t.Fatalf("tempo/continuation seeks: %+v", score.Seeks)
	}
	if score.Events[6].Start != start("c4") || math.Abs(score.Events[6].Time-4.667) > .002 {
		t.Fatal("repeat must map to original visual notes")
	}
	var output bytes.Buffer
	if err := music.WriteScore(&output, score); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "score-partwise") {
		t.Fatal("MusicXML source exposed")
	}
	if path := os.Getenv("VEROVIO_BROWSER_FIXTURE"); path != "" {
		writeBrowserFixture(t, path, score)
	}
	md := renderers.NewMarkdown(renderers.WithFencedCodeBlockRenderer("musicxml", New()))
	markup, err := md.Render("```musicxml\n" + string(source) + "\n```\n\n后续正文")
	if err != nil || !strings.Contains(markup, `class="music-score"`) || !strings.Contains(markup, "后续正文") {
		t.Fatalf("markdown: %v %s", err, markup)
	}
}

func TestConcurrentScores(t *testing.T) {
	source, err := os.ReadFile("testdata/piano.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	ids := make(chan string, 4)
	for range 4 {
		workers.Go(func() {
			score, err := render(source)
			if err != nil {
				t.Error(err)
				return
			}
			match := regexp.MustCompile(`<svg[^>]* id="([^"]+)"`).FindStringSubmatch(score.SVG)
			if len(match) != 2 {
				t.Error("missing SVG id")
				return
			}
			ids <- match[1]
		})
	}
	workers.Wait()
	close(ids)
	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Fatal("duplicate SVG definitions across scores")
		}
		seen[id] = true
	}
}

func TestInvalidMusicXML(t *testing.T) {
	for _, source := range []string{"", `<html><script>alert(1)</script></html>`, `<score-partwise>`, `<!DOCTYPE score-partwise [<!ENTITY x "bad">]><score-partwise/>`, strings.Repeat("x", 1024*1024+1)} {
		if _, err := render([]byte(source)); err == nil {
			t.Fatalf("accepted invalid input: %.100s", source)
		}
	}
}

func TestLongMusicXML(t *testing.T) {
	data, err := os.ReadFile("testdata/piano.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	source := string(data)
	begin, end := strings.Index(source, `<measure number="1">`), strings.LastIndex(source, "</part>")
	var long strings.Builder
	long.WriteString(source[:begin])
	for i := range 40 {
		measures := strings.ReplaceAll(source[begin:end], `id="`, `id="copy`+strconv.Itoa(i)+`-`)
		measures = strings.ReplaceAll(measures, `<measure number="1">`, `<measure number="`+strconv.Itoa(i*2+1)+`">`)
		measures = strings.ReplaceAll(measures, `<measure number="2">`, `<measure number="`+strconv.Itoa(i*2+2)+`">`)
		long.WriteString(measures)
	}
	long.WriteString(source[end:])
	score, err := render([]byte(long.String()))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(score.SVG, `<svg viewBox=`) < 2 {
		t.Fatal("long score must render all pages")
	}
	if strings.Contains(score.SVG, "base64,") {
		t.Fatal("font repeated inside SVG")
	}
	if len(score.Events) != 480 {
		t.Fatalf("long timeline: %d events", len(score.Events))
	}
	seen := map[string]bool{}
	for _, match := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(score.SVG, -1) {
		if seen[match[1]] {
			t.Fatalf("duplicate SVG id across pages: %s", match[1])
		}
		seen[match[1]] = true
	}
	if path := os.Getenv("VEROVIO_BROWSER_FIXTURE_LONG"); path != "" {
		writeBrowserFixture(t, path, score)
	}
}

func writeBrowserFixture(t *testing.T, path string, score music.Score) {
	t.Helper()
	var output bytes.Buffer
	if err := music.WriteScore(&output, score); err != nil {
		t.Fatal(err)
	}
	loader, err := os.ReadFile("../loader.js")
	if err != nil {
		t.Fatal(err)
	}
	page := `<!doctype html><meta charset="utf-8"><style>body{max-width:850px;margin:24px auto;--border-radius:6px}</style>` + output.String() + `<script>` + string(loader) + `</script>`
	if err := os.WriteFile(path, []byte(page), 0644); err != nil {
		t.Fatal(err)
	}
	fonts.Range(func(_, value any) bool {
		font := value.(*musicFont)
		file := filepath.Join(filepath.Dir(path), "v3/dynamic/music/verovio", font.path)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, font.data, 0644); err != nil {
			t.Fatal(err)
		}
		return true
	})
}
