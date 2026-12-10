package verovio

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Reproduce Op. 9 No. 2, bar 14: a natural B4 must not turn Bb5 or
// the lower staff's Bb3/Bb4 into naturals. Include anonymous exported notes.
func TestMusicXMLAuthoritativePitch(t *testing.T) {
	source := `<score-partwise version="4.0"><part-list><score-part id="P1"><part-name>Piano</part-name></score-part></part-list><part id="P1"><measure number="14"><attributes><divisions>1</divisions><key><fifths>-3</fifths></key><time><beats>2</beats><beat-type>4</beat-type></time><staves>2</staves><clef number="1"><sign>G</sign><line>2</line></clef><clef number="2"><sign>F</sign><line>4</line></clef></attributes>
	<note id="natural"><pitch><step>B</step><octave>4</octave></pitch><duration>1</duration><voice>1</voice><type>quarter</type><accidental>natural</accidental><staff>1</staff></note>
	<note><pitch><step>B</step><alter>-1</alter><octave>5</octave></pitch><duration>1</duration><voice>1</voice><type>quarter</type><staff>1</staff></note>
	<backup><duration>2</duration></backup>
	<note id="bass"><pitch><step>B</step><alter>-1</alter><octave>3</octave></pitch><duration>1</duration><voice>2</voice><type>quarter</type><staff>2</staff></note>
	<note id="middle"><pitch><step>B</step><alter>-1</alter><octave>4</octave></pitch><duration>1</duration><voice>2</voice><type>quarter</type><staff>2</staff></note>
	<barline location="right"><repeat direction="backward"/></barline></measure></part></score-partwise>`
	score, err := render([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]float64{"natural": 71, "music-pitch-1": 82, "bass": 58, "middle": 70} {
		match := regexp.MustCompile(`<g[^>]*data-id="` + id + `"[^>]*data-start="([0-9]+)"`).FindStringSubmatch(score.SVG)
		if match == nil {
			t.Fatalf("missing note %s", id)
		}
		start, _ := strconv.Atoi(match[1])
		if preview := score.Previews[start]; len(preview) != 1 || preview[0].Pitch != want {
			t.Fatalf("preview %s: %v, want %g", id, preview, want)
		}
		count := 0
		for _, event := range score.Events {
			if event.Start == start {
				count++
				if event.Pitch != want {
					t.Fatalf("timeline %s: %g, want %g", id, event.Pitch, want)
				}
			}
		}
		if count != 2 {
			t.Fatalf("%s: want original and repeated event, got %d", id, count)
		}
	}
}

func TestSourcePitches(t *testing.T) {
	source := []byte(`<score-partwise><part id="P1"><measure><attributes><transpose><chromatic>-2</chromatic><octave-change>-1</octave-change></transpose><transpose number="2"><chromatic>3</chromatic></transpose></attributes><note id="music-pitch-1"><pitch><step>C</step><octave>4</octave></pitch></note><note><pitch><step>C</step><alter>0.5</alter><octave>4</octave></pitch><staff>2</staff></note><attributes><transpose><chromatic>0</chromatic></transpose></attributes><note id="reset"><pitch><step>C</step><octave>4</octave></pitch><staff>2</staff></note></measure></part><part id="P2"><measure><note id="next"><pitch><step>C</step><octave>4</octave></pitch></note></measure></part></score-partwise>`)
	annotated, pitches, err := sourcePitches(source)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]float64{"music-pitch-1": 46, "music-pitch-2": 63.5, "reset": 60, "next": 60} {
		if pitches[id] != want {
			t.Errorf("%s: %g, want %g", id, pitches[id], want)
		}
	}
	if got := strings.Replace(string(annotated), ` id="music-pitch-2"`, "", 1); got != string(source) {
		t.Fatal("annotation changed original XML beyond the added note ID")
	}
}
