package abc

import (
	"io"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/PuerkitoBio/goquery"
	"github.com/movsb/taoblog/service/modules/renderers/scoped_css"
	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

const example = "X:1\nT:测试乐谱\nM:4/4\nL:1/4\nQ:1/4=120\nK:C\nCDEF|GABc|\n"

func TestScopedStaffLineReferences(t *testing.T) {
	// Repeated full-width systems trigger abc2svg's staff-path reuse.
	result, err := render("X:1\nM:4/4\nL:1/8\nK:C\n" + strings.Repeat("CDEF GABc|CDEF GABc|\n", 4))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<div id="preview-container">` + result.SVG + `</div>`))
	if err != nil {
		t.Fatal(err)
	}
	if err := scoped_css.New("#preview-container").TransformHtml(doc); err != nil {
		t.Fatal(err)
	}
	count := 0
	doc.Find("use").Each(func(_ int, use *goquery.Selection) {
		href := use.AttrOr("href", use.AttrOr("xlink:href", ""))
		if !strings.HasPrefix(href, "#stdef") {
			return
		}
		count++
		if !use.HasClass("slW") || !use.Is("#preview-container .slW") {
			t.Error("staff-line use must receive scoped stroke styling outside its shadow tree")
		}
		if !strings.Contains(doc.Find("style").Text(), "#preview-container .slW{stroke:currentColor;fill:none;stroke-width:.7;}") {
			t.Error("missing scoped staff-line stroke rule")
		}
	})
	if count == 0 {
		t.Fatal("no referenced staff lines checked")
	}
}

func TestStylesDoNotAffectOtherSVGText(t *testing.T) {
	result, err := render(example)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(result.SVG + `<svg><text id="outside-text"><tspan id="outside-tspan">60</tspan></text></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	rules := 0
	doc.Find("style").Each(func(_ int, style *goquery.Selection) {
		parser := css.NewParser(parse.NewInputString(style.Text()), false)
		for {
			grammar, _, _ := parser.Next()
			if grammar == css.ErrorGrammar {
				if err := parser.Err(); err != io.EOF {
					t.Error(err)
				}
				break
			}
			if grammar != css.QualifiedRuleGrammar && grammar != css.BeginRulesetGrammar {
				continue
			}
			var selector strings.Builder
			for _, value := range parser.Values() {
				selector.Write(value.Data)
			}
			rules++
			if doc.Find(selector.String()).Filter("#outside-text, #outside-tspan").Length() != 0 {
				t.Errorf("ABC style leaks into another SVG: %s", selector.String())
			}
		}
	})
	if rules == 0 {
		t.Fatal("no ABC style rules checked")
	}
}

func TestPlaybackTimeline(t *testing.T) {
	result, err := render(example)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Events) != 8 {
		t.Fatalf("events: %+v", result.Events)
	}
	for i, event := range result.Events {
		if math.Abs(event.Time-float64(i)*.5) > .001 || math.Abs(event.Duration-.5) > .001 {
			t.Fatalf("timing: %+v", event)
		}
		if !strings.Contains("CDEFGABc", string(rune(utf16.Encode([]rune(example))[event.Start]))) {
			t.Fatalf("source mapping: %+v", event)
		}
	}
	if result.Events[0].Pitch != 60 || result.Events[7].Pitch != 72 {
		t.Fatal(result.Events)
	}
	for _, part := range []string{"<svg", `class="music-hit"`, "测试乐谱"} {
		if !strings.Contains(result.SVG, part) {
			t.Fatalf("missing %s", part)
		}
	}
	// Generate a standalone browser fixture only when explicitly requested.
	if path := os.Getenv("ABC_BROWSER_FIXTURE"); path != "" {
		var out strings.Builder
		if err := New().RenderFencedCodeBlock(&out, "abc", nil, []byte(example)); err != nil {
			t.Fatal(err)
		}
		html := `<!doctype html><meta charset="utf-8"><style>` + string(mustAsset(t, "style.css")) + `</style>` + out.String() + `<script>` + string(mustAsset(t, "script.js")) + `</script>`
		if err := os.WriteFile(path, []byte(html), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func mustAsset(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestRepeatsChordsTiesAndTempo(t *testing.T) {
	for _, test := range []struct {
		music    string
		count    int
		duration float64
	}{
		{"|: C D :|", 4, .5},
		{"[CEG]2", 3, 1},
		{"C-C", 1, 1},
		{"[Q:1/4=60] C D", 2, 1},
	} {
		result, err := render("X:1\nM:4/4\nL:1/4\nK:C\n" + test.music + "\n")
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Events) != test.count || math.Abs(result.Events[0].Duration-test.duration) > .001 {
			t.Fatalf("%s: %+v", test.music, result.Events)
		}
	}
}

func TestIsolationAndUnsafeInput(t *testing.T) {
	for _, source := range []string{"%%beginjs\nthrow 1\n%%endjs", "I:beginml", "X:1\r%%beginjs\rthrow 1", "K:C\n[I:loadjs foo]", strings.Repeat("C", 65537)} {
		if _, err := render(source); err == nil {
			t.Fatal("accepted unsafe or oversized input")
		}
	}
	first, err := render(example)
	if err != nil {
		t.Fatal(err)
	}
	second, err := render(example)
	if err != nil {
		t.Fatal(err)
	}
	ids := regexp.MustCompile(`\bid="([^"]+)"`)
	seen := map[string]bool{}
	for _, match := range ids.FindAllStringSubmatch(first.SVG, -1) {
		seen[match[1]] = true
	}
	for _, match := range ids.FindAllStringSubmatch(second.SVG, -1) {
		if seen[match[1]] {
			t.Fatalf("duplicate SVG id: %s", match[1])
		}
	}
}

func TestSeekIntoTiedNote(t *testing.T) {
	source := "X:1\nL:1/4\nK:C\nC-C D\n"
	result, err := render(source)
	if err != nil {
		t.Fatal(err)
	}
	first := strings.Index(source, "C-C")
	if result.Seeks[first] != 0 || math.Abs(result.Seeks[first+2]-.5) > .001 {
		t.Fatalf("tie seek targets: %+v", result.Seeks)
	}
}

func TestMarkupInTitle(t *testing.T) {
	result, err := render("X:1\nT:</text><script>alert(1)</script>\nK:C\nCDEF|\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.SVG, "<script>") || strings.Contains(result.SVG, "</text><script") {
		t.Fatal("unescaped title")
	}
}

func TestAuditionOnlySelectedSymbol(t *testing.T) {
	source := "X:1\nL:1/4\nK:C\nV:1\n[CEG] D-D\nV:2\nG,4\n"
	result, err := render(source)
	if err != nil {
		t.Fatal(err)
	}
	chord := result.Previews[strings.Index(source, "[CEG]")]
	if len(chord) != 3 || chord[0].Pitch != 60 || chord[1].Pitch != 64 || chord[2].Pitch != 67 {
		t.Fatalf("chord preview: %+v", chord)
	}
	position := strings.Index(source, "D-D")
	for _, start := range []int{position, position + 2} {
		preview := result.Previews[start]
		if len(preview) != 1 || preview[0].Pitch != 62 || preview[0].Time != 0 || math.Abs(preview[0].Duration-.5) > .001 {
			t.Fatalf("single note preview: %+v", preview)
		}
	}
}
