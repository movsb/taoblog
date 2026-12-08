package blur_image

import (
	"bytes"
	"fmt"
	"image"
	"io"
	"strings"

	"github.com/gen2brain/demux/avi"
	"github.com/gen2brain/demux/flv"
	"github.com/gen2brain/demux/mkv"
	"github.com/gen2brain/demux/mp4"
	"github.com/gen2brain/h264/avc"
)

func isVideoExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case `.mp4`, `.m4v`, `.mov`, `.mkv`, `.avi`, `.flv`:
		return true
	}
	return false
}

// decodeVideo 只提取第一个显示帧，不解码整个视频。
func decodeVideo(r io.Reader, ext string) (image.Image, error) {
	const maxBytes = 101 << 20
	buf, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(buf) > maxBytes {
		return nil, fmt.Errorf("视频超过 %d 字节", maxBytes)
	}
	rd, size := bytes.NewReader(buf), int64(len(buf))
	var track avc.Samples
	switch ext {
	case `.mp4`, `.m4v`, `.mov`:
		f, err := mp4.Open(rd, size)
		if err != nil {
			return nil, err
		}
		if v := f.Video(); v != nil {
			track = v
		}
	case `.mkv`:
		f, err := mkv.Open(rd, size)
		if err != nil {
			return nil, err
		}
		if v := f.Video(); v != nil {
			track = v
		}
	case `.avi`:
		f, err := avi.Open(rd, size)
		if err != nil {
			return nil, err
		}
		if v := f.Video(); v != nil {
			track = v
		}
	case `.flv`:
		f, err := flv.Open(rd, size)
		if err != nil {
			return nil, err
		}
		if v := f.Video(); v != nil {
			track = v
		}
	}
	if track == nil {
		return nil, fmt.Errorf("视频没有可用的视频轨道：%s", ext)
	}
	v, err := avc.NewVideo(track)
	if err != nil {
		return nil, err
	}
	v.Decoder.SizeLimit = 50_000_000
	defer v.Decoder.Reset()
	pic, _, err := v.Next()
	if err != nil {
		return nil, err
	}
	defer pic.Release()
	out := image.NewRGBA(image.Rect(0, 0, pic.CropW, pic.CropH))
	pic.ToRGBA(out)
	return out, nil
}
