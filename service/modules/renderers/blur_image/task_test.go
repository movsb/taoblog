package blur_image

import (
	"bytes"
	"os"
	"testing"

	"github.com/movsb/taoblog/service/models"
)

func TestVideoFirstFrame(t *testing.T) {
	b, err := os.ReadFile("testdata/red.mp4")
	if err != nil {
		t.Fatal(err)
	}
	img, err := decodeVideo(bytes.NewReader(b), ".mp4")
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 24 {
		t.Fatalf("unexpected dimensions: %v", img.Bounds())
	}
	r, g, blue, _ := img.At(16, 12).RGBA()
	if r < 240*257 || g > 10*257 || blue > 10*257 {
		t.Fatalf("expected red frame, got %d, %d, %d", r, g, blue)
	}
	fp, err := os.Open("testdata/red.mp4")
	if err != nil {
		t.Fatal(err)
	}
	hash, err := calcHash(&models.File{Path: "red.mp4"}, fp)
	if err != nil || hash == "" {
		t.Fatalf("video hash = %q, error = %v", hash, err)
	}
}

func TestVideoInvalid(t *testing.T) {
	for _, ext := range []string{".mp4", ".mov", ".m4v", ".mkv", ".avi", ".flv"} {
		t.Run(ext, func(t *testing.T) {
			if _, err := decodeVideo(bytes.NewReader([]byte("invalid")), ext); err == nil {
				t.Fatal("expected invalid video to fail")
			}
		})
	}
}

func TestCalcHashAVIF(t *testing.T) {
	// 与线上 avifdec 路径生成的 ThumbHash 对照。
	for _, tc := range []struct {
		file string
		want string
	}{
		{"../../../../gateway/handlers/avatar/avatar.avif", "NQgGBwAImIdyiniHeWaHqHiIBwAAAAAA"},
		{"../exif/testdata/rotate.avif", "ThgKFYQMdopmh3hzmph3dmB3Bmdo"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			fp, err := os.Open(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			got, err := calcHash(&models.File{Path: tc.file}, fp)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("ThumbHash = %q, want %q", got, tc.want)
			}
		})
	}
}
