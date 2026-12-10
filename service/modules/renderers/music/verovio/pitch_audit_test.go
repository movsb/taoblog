package verovio

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/movsb/taoblog/service/modules/renderers/music/verovio/internal/vrv"
)

// Opt-in audit of the raw toolkit API for concert-pitch MusicXML.
// Test-only IDs associate source notes with toolkit results; expected pitches
// are never written into Verovio or substituted into its returned MIDI values.
func TestRawMusicXMLPitchAudit(t *testing.T) {
	path := os.Getenv("VEROVIO_PITCH_AUDIT_MXL")
	if path == "" {
		t.Skip("set VEROVIO_PITCH_AUDIT_MXL to audit a local MXL file")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	source, err := readMXL(file)
	if err != nil {
		t.Fatal(err)
	}
	source = auditNoteIDs(t, source)
	var document struct {
		Parts []struct {
			Measures []struct {
				Number string `xml:"number,attr"`
				Notes  []struct {
					ID    string `xml:"id,attr"`
					Pitch *struct {
						Step   string  `xml:"step"`
						Alter  float64 `xml:"alter"`
						Octave int     `xml:"octave"`
					} `xml:"pitch"`
					Staff int `xml:"staff"`
				} `xml:"note"`
			} `xml:"measure"`
		} `xml:"part"`
	}
	if err := xml.Unmarshal(source, &document); err != nil {
		t.Fatal(err)
	}
	renderer.Lock()
	defer renderer.Unlock()
	h := getHost()
	h.module.SetStepLimit(500_000_000)
	tk := vrv.Constructor(h.module)
	defer vrv.Destructor(h.module, tk)
	t.Logf("toolkit version: %s", h.text(vrv.GetVersion(h.module, tk)))
	options := h.cstring(`{"inputFrom":"musicxml","pageWidth":2087,"pageMarginLeft":0,"pageMarginRight":0,"pageMarginTop":0,"pageMarginBottom":0,"scale":40,"adjustPageHeight":true,"breaks":"auto","footer":"none","header":"auto","svgHtml5":true,"svgRemoveXlink":true,"svgViewBox":true}`)
	vrv.SetOptions(h.module, tk, options)
	vrv.Free(h.module, options)
	input := h.cstring(string(source))
	loaded := vrv.LoadData(h.module, tk, input)
	vrv.Free(h.module, input)
	if loaded == 0 {
		t.Fatalf("load: %s", h.logs.String())
	}
	empty := h.cstring("{}")
	h.text(vrv.RenderToTimemap(h.module, tk, empty))
	vrv.Free(h.module, empty)
	total, mismatches := 0, 0
	counts := map[string]int{}
	for _, part := range document.Parts {
		for _, measure := range part.Measures {
			for index, note := range measure.Notes {
				if note.Pitch == nil {
					continue
				}
				step, ok := map[string]float64{"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11}[note.Pitch.Step]
				if !ok {
					t.Fatalf("unknown pitch step: %s", note.Pitch.Step)
				}
				want := 12*float64(note.Pitch.Octave+1) + step + note.Pitch.Alter
				ptr := h.cstring(note.ID)
				raw := h.text(vrv.GetMIDIValuesForElement(h.module, tk, ptr))
				vrv.Free(h.module, ptr)
				var value struct {
					Pitch *float64 `json:"pitch"`
				}
				if err := json.Unmarshal([]byte(raw), &value); err != nil || value.Pitch == nil {
					t.Fatalf("note %s: %s (%v)", note.ID, raw, err)
				}
				total++
				if *value.Pitch != want {
					mismatches++
					counts[fmt.Sprintf("%s alter=%g", note.Pitch.Step, note.Pitch.Alter)]++
					t.Logf("mismatch measure=%s note=%d staff=%d %s%d alter=%g expected=%g raw=%g", measure.Number, index+1, note.Staff, note.Pitch.Step, note.Pitch.Octave, note.Pitch.Alter, want, *value.Pitch)
				}
			}
		}
	}
	t.Logf("raw audit: notes=%d mismatches=%d categories=%v", total, mismatches, counts)
	if total == 0 || mismatches != 0 {
		t.Fatalf("raw audit failed: notes=%d mismatches=%d", total, mismatches)
	}
}

func auditNoteIDs(t *testing.T, source []byte) []byte {
	t.Helper()
	prefix := "taoblog-audit-"
	for bytes.Contains(source, []byte(prefix)) {
		prefix += "x"
	}
	decoder := xml.NewDecoder(bytes.NewReader(source))
	var output bytes.Buffer
	encoder := xml.NewEncoder(&output)
	serial := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if element, ok := token.(xml.StartElement); ok {
			if element.Name.Local == "transpose" {
				t.Fatal("this audit expects concert-pitch MusicXML without transpose")
			}
			if element.Name.Local == "note" {
				id := ""
				for _, attr := range element.Attr {
					if attr.Name.Local == "id" {
						id = attr.Value
					}
				}
				if id == "" {
					serial++
					element.Attr = append(element.Attr, xml.Attr{Name: xml.Name{Local: "id"}, Value: fmt.Sprintf("%s%d", prefix, serial)})
				}
			}
			token = element
		}
		if err := encoder.EncodeToken(token); err != nil {
			t.Fatal(err)
		}
	}
	if err := encoder.Flush(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}
