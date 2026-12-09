package music

import (
	"encoding/base64"
	"encoding/json"
	"html"
	"strings"
	"testing"
)

func TestCompactPlayback(t *testing.T) {
	result := Score{Events: []Event{{Start: 10, Time: 0, Pitch: 60, Duration: .5}, {Start: 11, Time: .5, Pitch: 64, Duration: 1}}, Seeks: map[int]float64{10: 0, 11: .5}, Previews: map[int][]Event{10: {{Start: 10, Pitch: 60, Duration: .5}}, 11: {{Start: 11, Pitch: 64, Duration: 1}}}}
	encoded, err := encodePlayback(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(encoded, `"<>&`) {
		t.Fatal("unsafe attribute encoding")
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	var data playbackData
	if err := json.Unmarshal(decoded, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Events) != len(result.Events) || len(data.Previews) != len(result.Previews) {
		t.Fatal("lost playback events")
	}
	check := func(got playbackEvent, want Event) {
		t.Helper()
		if got.Start != want.Start || got.Time != want.Time || got.Pitch != want.Pitch || got.Duration != want.Duration {
			t.Fatalf("changed event: %+v vs %+v", got, want)
		}
	}
	for i, event := range result.Events {
		check(data.Events[i], event)
	}
	for start, events := range result.Previews {
		if len(data.Previews[start]) != len(events) {
			t.Fatal("lost preview notes")
		}
		for i, event := range events {
			check(data.Previews[start][i], event)
		}
	}
	for start, time := range result.Seeks {
		if data.Seeks[start] != time {
			t.Fatal("changed seek target")
		}
	}
	previous, err := json.Marshal(struct {
		Events   []Event         `json:"events"`
		Seeks    map[int]float64 `json:"seeks"`
		Previews map[int][]Event `json:"previews"`
	}{result.Events, result.Seeks, result.Previews})
	if err != nil {
		t.Fatal(err)
	}
	oldSize := len(html.EscapeString(string(previous)))
	if len(encoded) >= oldSize {
		t.Fatalf("attribute did not shrink: %d >= %d", len(encoded), oldSize)
	}
	t.Logf("data-events: %d -> %d bytes (%.0f%% smaller)", oldSize, len(encoded), 100*(1-float64(len(encoded))/float64(oldSize)))
}
