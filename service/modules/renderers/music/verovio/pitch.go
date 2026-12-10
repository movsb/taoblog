package verovio

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
)

// MusicXML pitch is absolute: alter is independent of the key signature and
// earlier accidentals. Give anonymous notes IDs so Verovio's visual and repeated
// events can be mapped back to this authoritative pitch without changing layout.
func sourcePitches(source []byte) ([]byte, map[string]float64, error) {
	ids := map[string]bool{}
	decoder := xml.NewDecoder(bytes.NewReader(source))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if element, ok := token.(xml.StartElement); ok {
			for _, attr := range element.Attr {
				if attr.Name.Local == "id" {
					ids[attr.Value] = true
				}
			}
		}
	}
	pitches := map[string]float64{}
	steps := map[string]float64{"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11}
	transposes := map[int]float64{}
	var output bytes.Buffer
	copied, serial := 0, 0
	decoder = xml.NewDecoder(bytes.NewReader(source))
	for {
		begin := int(decoder.InputOffset())
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		element, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch element.Name.Local {
		case "part":
			transposes = map[int]float64{}
		case "attributes":
			var attributes struct {
				Transposes []struct {
					Number    int     `xml:"number,attr"`
					Chromatic float64 `xml:"chromatic"`
					Octave    int     `xml:"octave-change"`
				} `xml:"transpose"`
			}
			if err := decoder.DecodeElement(&attributes, &element); err != nil {
				return nil, nil, err
			}
			for _, transpose := range attributes.Transposes {
				if transpose.Number == 0 {
					transposes = map[int]float64{}
				}
				transposes[transpose.Number] = transpose.Chromatic + 12*float64(transpose.Octave)
			}
		case "note":
			var note struct {
				Pitch *struct {
					Step   string  `xml:"step"`
					Alter  float64 `xml:"alter"`
					Octave int     `xml:"octave"`
				} `xml:"pitch"`
				Staff int `xml:"staff"`
			}
			if err := decoder.DecodeElement(&note, &element); err != nil {
				return nil, nil, err
			}
			if note.Pitch == nil {
				continue
			}
			step, ok := steps[note.Pitch.Step]
			if !ok {
				return nil, nil, fmt.Errorf("无效的 MusicXML 音名：%s", note.Pitch.Step)
			}
			staff := note.Staff
			if staff == 0 {
				staff = 1
			}
			transpose, ok := transposes[staff]
			if !ok {
				transpose = transposes[0]
			}
			pitch := 12*float64(note.Pitch.Octave+1) + step + note.Pitch.Alter + transpose
			if math.IsNaN(pitch) || math.IsInf(pitch, 0) || pitch < 0 || pitch > 127 {
				return nil, nil, fmt.Errorf("无效的 MusicXML 音高：%g", pitch)
			}
			id := ""
			for _, attr := range element.Attr {
				if attr.Name.Local == "id" {
					id = attr.Value
				}
			}
			if id == "" {
				for {
					serial++
					id = "music-pitch-" + strconv.Itoa(serial)
					if !ids[id] {
						break
					}
				}
				ids[id] = true
				// Insert only an ID attribute; preserve the original XML verbatim.
				end := begin + 1
				for end < len(source) && source[end] != ' ' && source[end] != '\t' && source[end] != '\r' && source[end] != '\n' && source[end] != '>' && source[end] != '/' {
					end++
				}
				output.Write(source[copied:end])
				fmt.Fprintf(&output, ` id="%s"`, id)
				copied = end
			}
			if _, exists := pitches[id]; exists {
				return nil, nil, fmt.Errorf("重复的 MusicXML 音符编号：%s", id)
			}
			pitches[id] = pitch
		}
	}
	output.Write(source[copied:])
	return output.Bytes(), pitches, nil
}
