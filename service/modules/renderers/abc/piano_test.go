package abc

import (
	"encoding/binary"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/movsb/taoblog/service/modules/dynamic"
)

func TestPianoAssets(t *testing.T) {
	var piano struct {
		SampleRate int `json:"sampleRate"`
		Zones      []struct {
			Low, High, Start, End int
			LoopStart, LoopEnd    int
			Root                  int
			Gain, Release         float64
		} `json:"zones"`
	}
	metadata, err := pianoAssets.ReadFile("piano/piano.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(metadata, &piano); err != nil {
		t.Fatal(err)
	}
	wav, err := pianoAssets.ReadFile("piano/piano.wav")
	if err != nil {
		t.Fatal(err)
	}
	if string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" || string(wav[36:40]) != "data" {
		t.Fatal("invalid WAV")
	}
	if binary.LittleEndian.Uint32(wav[24:28]) != uint32(piano.SampleRate) {
		t.Fatal("sample rate mismatch")
	}
	frames := int(binary.LittleEndian.Uint32(wav[40:44])) / 2
	covered := 0
	for _, zone := range piano.Zones {
		if zone.Low != covered || zone.End > frames || zone.End <= zone.Start || zone.LoopStart < 0 || zone.LoopEnd <= zone.LoopStart || zone.LoopEnd > zone.End-zone.Start || zone.Root < zone.Low || zone.Root > zone.High || zone.Gain <= 0 || zone.Release <= 0 {
			t.Fatalf("invalid piano zone: %+v", zone)
		}
		covered = zone.High + 1
	}
	if covered != 128 {
		t.Fatalf("only %d MIDI pitches covered", covered)
	}
	handler := dynamic.New(func() {})
	for _, path := range []string{"/abc/piano/piano.json", "/abc/piano/piano.wav"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 200 || response.Body.Len() == 0 {
			t.Fatalf("asset %s: %d", path, response.Code)
		}
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/abc/script.js", nil))
	if response.Code != 404 {
		t.Fatal("private assets exposed")
	}
}
