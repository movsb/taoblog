// Package verovio renders compressed MusicXML attachments with the official
// Verovio WASM translated to Go, sharing the music score UI.
package verovio

import (
	"fmt"
	"io"
	"net/url"

	"github.com/movsb/taoblog/service/modules/renderers/gold_utils"
	"github.com/movsb/taoblog/service/modules/renderers/music"
)

//go:generate go run generate.go

type MusicXML struct {
	web gold_utils.WebFileSystem
}

func New(web gold_utils.WebFileSystem) *MusicXML { return &MusicXML{web: web} }

func (m *MusicXML) RenderImage(w io.Writer, url *url.URL) error {
	if err := m.renderImage(w, url); err != nil {
		gold_utils.RenderError(w, fmt.Errorf("MXL 乐谱渲染失败：%w", err))
	}
	return nil
}

func (m *MusicXML) renderImage(w io.Writer, url *url.URL) error {
	file, err := m.web.OpenURL(url.String())
	if err != nil {
		return fmt.Errorf("无法读取附件：%w", err)
	}
	defer file.Close()
	source, err := readMXL(file)
	if err != nil {
		return err
	}
	score, err := render(source)
	if err != nil {
		return err
	}
	return music.WriteScore(w, score)
}
