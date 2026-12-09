package utils

import (
	"errors"
	"testing"
	"testing/fstest"
)

func TestListFilesUnsupported(t *testing.T) {
	_, err := ListFiles(fstest.MapFS{})
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("got %v, want errors.ErrUnsupported", err)
	}
}
