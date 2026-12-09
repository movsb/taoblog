// Package music provides the shared notation UI, playback data and piano assets.
package music

import (
	"encoding/base64"
	"encoding/json"
	"html"
	"io"

	"github.com/movsb/taoblog/service/modules/dynamic"
)

// Event is a sounding note on the shared piano player's timeline.
type Event struct {
	Start    int     `json:"start"`
	Time     float64 `json:"time"`
	Pitch    float64 `json:"pitch"`
	Duration float64 `json:"duration"`
}

// Score contains server-rendered notation and its interaction data.
type Score struct {
	SVG      string          `json:"svg"`
	Events   []Event         `json:"events"`
	Seeks    map[int]float64 `json:"seeks"`
	Previews map[int][]Event `json:"previews"`
}

// WriteScore shares the notation UI and lazy player with other score renderers.
func WriteScore(w io.Writer, result Score) error {
	data, err := encodePlayback(result)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, `<div class="music-score" data-piano="`+html.EscapeString(dynamic.URL("music/piano/piano.json"))+`" data-events="`+data+`"><div class="music-notation" tabindex="0">`+result.SVG+`</div><div class="music-controls" hidden><span class="music-time"><span class="music-current">0:00</span> / <span class="music-duration">0:00</span></span><button type="button" class="music-play" title="播放" data-playing="false"></button></div></div>`)
	return err
}

// Compact keys are an internal wire format; keep descriptive names in the renderer.
type playbackEvent struct {
	Start    int     `json:"s"`
	Time     float64 `json:"t"`
	Pitch    float64 `json:"p"`
	Duration float64 `json:"d"`
}

type playbackData struct {
	Events   []playbackEvent         `json:"e"`
	Seeks    map[int]float64         `json:"s"`
	Previews map[int][]playbackEvent `json:"p"`
}

func encodePlayback(result Score) (string, error) {
	compact := func(events []Event) []playbackEvent {
		out := make([]playbackEvent, len(events))
		for i, event := range events {
			out[i] = playbackEvent{event.Start, event.Time, event.Pitch, event.Duration}
		}
		return out
	}
	data := playbackData{
		Events: compact(result.Events), Seeks: result.Seeks,
		Previews: make(map[int][]playbackEvent, len(result.Previews)),
	}
	for start, events := range result.Previews {
		data.Previews[start] = compact(events)
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	// Standard Base64 contains no quotes or HTML delimiters, so it can be
	// inserted into a quoted attribute without entity expansion.
	return base64.StdEncoding.EncodeToString(encoded), nil
}
