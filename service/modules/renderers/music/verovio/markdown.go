// Package verovio renders MusicXML using the official Verovio WASM translated
// to Go. It shares the music score UI without a browser or Node.js on the server.
package verovio

import (
	"fmt"
	"io"

	"github.com/movsb/taoblog/service/modules/renderers/gold_utils"
	"github.com/movsb/taoblog/service/modules/renderers/music"
	"github.com/yuin/goldmark/parser"
)

//go:generate go run generate.go

type MusicXML struct{}

func New() *MusicXML { return &MusicXML{} }
func (*MusicXML) RenderFencedCodeBlock(w io.Writer, _ string, _ parser.Attributes, source []byte) error {
	score, err := render(source)
	if err != nil {
		gold_utils.RenderError(w, fmt.Errorf("MusicXML 渲染失败：%w", err))
		return nil
	}
	return music.WriteScore(w, score)
}
