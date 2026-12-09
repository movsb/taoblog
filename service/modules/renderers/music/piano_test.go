package music

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/movsb/taoblog/service/modules/dynamic"
)

func TestPianoAssets(t *testing.T) {
	var piano struct {
		Zones []struct {
			Low, High, Root int
			File            string
			Bytes           int
			SHA256          string
		} `json:"zones"`
	}
	metadata, err := pianoAssets.ReadFile("piano/piano.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(metadata, &piano); err != nil {
		t.Fatal(err)
	}
	if len(piano.Zones) != 30 {
		t.Fatalf("expected 30 piano samples, got %d", len(piano.Zones))
	}
	covered, total := 0, 0
	paths := []string{"/music/piano/piano.json", "/music/piano/README", "/music/script.js", "/music/style.css"}
	for _, zone := range piano.Zones {
		if zone.Low != covered || zone.Root < zone.Low || zone.Root > zone.High || zone.High < zone.Low || !strings.HasSuffix(zone.File, ".mp3") {
			t.Fatalf("invalid piano zone: %+v", zone)
		}
		data, err := pianoAssets.ReadFile("piano/" + zone.File)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) != zone.Bytes || fmt.Sprintf("%x", sha256.Sum256(data)) != zone.SHA256 {
			t.Fatalf("sample mismatch: %s", zone.File)
		}
		for note := max(21, zone.Low); note <= min(108, zone.High); note++ {
			if math.Abs(float64(note-zone.Root)) > 1 {
				t.Fatalf("piano pitch %d uses distant sample %d", note, zone.Root)
			}
		}
		total += len(data)
		covered = zone.High + 1
		paths = append(paths, "/music/piano/"+zone.File)
	}
	if covered != 128 || total > 3<<20 {
		t.Fatalf("piano coverage %d, sample bytes %d", covered, total)
	}
	t.Logf("30 piano samples: %d bytes (%.2f MiB)", total, float64(total)/(1<<20))
	handler := dynamic.New(func() {})
	for _, path := range paths {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 200 || response.Body.Len() == 0 {
			t.Fatalf("asset %s: %d", path, response.Code)
		}
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/music/render.js", nil))
	if response.Code != 404 {
		t.Fatal("private assets exposed")
	}
}
