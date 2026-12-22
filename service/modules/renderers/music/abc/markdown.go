// Package abc renders scores and playback timelines on the server using abc2svg.
package abc

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/service/modules/dynamic"
	"github.com/movsb/taoblog/service/modules/renderers/gold_utils"
	"github.com/movsb/taoblog/service/modules/renderers/internal/jsruntime"
	"github.com/movsb/taoblog/service/modules/renderers/music"
	"github.com/yuin/goldmark/parser"
)

//go:generate ../../../../../setup/scripts/build-typescript.sh render.ts
//go:generate go run generate.go

//go:embed abc2svg-1.js sndgen.js render.js
var assets embed.FS

func init() {
	dynamic.RegisterInit("music/abc", func(mod *dynamic.Module) {
		mod.WithHandler(http.HandlerFunc(serveMusicFont))
	})
}

type ABC struct{}

func New() *ABC { return &ABC{} }

type event = music.Event
type score = music.Score

func (*ABC) RenderFencedCodeBlock(w io.Writer, _ string, _ parser.Attributes, source []byte) error {
	source = []byte(normalizeSource(string(source)))
	result, err := render(string(source))
	if err != nil {
		gold_utils.RenderError(w, fmt.Errorf("ABC 渲染失败：%w", err))
		return nil
	}
	return music.WriteScore(w, result)
}

var loadRuntime = sync.OnceValues(func() (*jsruntime.Runtime, error) {
	return jsruntime.New(context.Background(), false,
		utils.Must1(assets.ReadFile("abc2svg-1.js")),
		utils.Must1(assets.ReadFile("sndgen.js")),
	)
})

var scoreID atomic.Uint64

func normalizeSource(source string) string {
	return strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
}

func render(source string) (score, error) {
	source = normalizeSource(source)
	if len(source) > 64*1024 {
		return score{}, fmt.Errorf("乐谱不能超过 64 KiB")
	}
	// Directives can execute scripts, insert raw markup, or read external files.
	// Only notation is accepted until individual directives can be safely enabled.
	for _, line := range strings.Split(source, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "%%") || strings.HasPrefix(line, "I:") || strings.Contains(line, "[I:") {
			return score{}, fmt.Errorf("暂不支持 ABC 指令（%%%%、I: 或 [I:…]）")
		}
	}
	font, err := loadMusicFont()
	if err != nil {
		return score{}, err
	}
	rt, err := loadRuntime()
	if err != nil {
		return score{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	data, err := rt.Execute(ctx, string(utils.Must1(assets.ReadFile("render.js"))),
		jsruntime.Argument{Name: "source", Value: source},
		jsruntime.Argument{Name: "fontURL", Value: font.url()},
		jsruntime.Argument{Name: "fontFamily", Value: font.family},
		jsruntime.Argument{Name: "prefix", Value: fmt.Sprintf("abc%d", scoreID.Add(1))},
	)
	if err != nil {
		return score{}, err
	}
	var result score
	err = json.Unmarshal([]byte(data), &result)
	return result, err
}
