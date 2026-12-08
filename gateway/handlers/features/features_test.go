package features

import (
	"context"
	"strings"
	"testing"
)

func TestPrepareLocalPlantUML(t *testing.T) {
	lock.Lock()
	defer lock.Unlock()
	if err := prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(light), "TaoBlog") || !strings.Contains(string(dark), "TaoBlog") {
		t.Fatal("feature mindmap did not render")
	}
	if string(light) == string(dark) {
		t.Fatal("light and dark themes are identical")
	}
}
