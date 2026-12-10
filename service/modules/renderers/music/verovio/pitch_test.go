package verovio

import (
	"regexp"
	"strconv"
	"testing"
)

// Reproduce Op. 9 No. 2, bar 14: a natural B4 must not turn Bb5 or
// the lower staff's Bb3/Bb4 into naturals. Include anonymous exported notes.
func TestVerovioAccidentalPitch(t *testing.T) {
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
	for id, want := range map[string]float64{"natural": 71, "": 82, "bass": 58, "middle": 70} {
		start := 0
		if id == "" {
			for position, preview := range score.Previews {
				if len(preview) == 1 && preview[0].Pitch == want {
					start = position
				}
			}
			if start == 0 {
				t.Fatal("missing anonymous Bb5 note")
			}
		} else {
			match := regexp.MustCompile(`<g[^>]*data-id="` + id + `"[^>]*data-start="([0-9]+)"`).FindStringSubmatch(score.SVG)
			if match == nil {
				t.Fatalf("missing note %s", id)
			}
			start, _ = strconv.Atoi(match[1])
		}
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
