// Package abc renders scores and playback timelines on the server using abc2svg.
package abc

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/dynamic"
	"github.com/movsb/taoblog/service/modules/renderers/gold_utils"
	"github.com/movsb/taoblog/service/modules/renderers/internal/jsruntime"
	"github.com/yuin/goldmark/parser"
)

//go:generate go run generate.go
//go:generate sass --style compressed --no-source-map style.scss style.css

//go:embed abc2svg-1.js sndgen.js render.js script.js style.css
var assets embed.FS

//go:embed piano/*
var pianoAssets embed.FS

func init() {
	dynamic.RegisterInit("abc", func(mod *dynamic.Module) {
		root := utils.NewOSDirFS(string(dir.SourceAbsoluteDir()))
		mod.WithRoots(pianoAssets, pianoAssets, assets, root)
		mod.WithStyles("style.css")
		mod.WithScripts("script.js")
		mod.WithHandler(http.HandlerFunc(serveMusicFont))
	})
}

type ABC struct{}

func New() *ABC { return &ABC{} }

type event struct {
	Start    int     `json:"start"`
	Time     float64 `json:"time"`
	Pitch    float64 `json:"pitch"`
	Duration float64 `json:"duration"`
}

type score struct {
	SVG      string          `json:"svg"`
	Events   []event         `json:"events"`
	Seeks    map[int]float64 `json:"seeks"`
	Previews map[int][]event `json:"previews"`
}

func (*ABC) RenderFencedCodeBlock(w io.Writer, _ string, _ parser.Attributes, source []byte) error {
	source = []byte(normalizeSource(string(source)))
	result, err := render(string(source))
	if err != nil {
		gold_utils.RenderError(w, fmt.Errorf("ABC 渲染失败：%w", err))
		return nil
	}
	data, err := encodePlayback(result)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, `<div class="abc-score" data-piano="`+html.EscapeString(dynamic.URL("abc/piano/piano.json"))+`" data-events="`+data+`"><div class="abc-notation" tabindex="0">`+result.SVG+`</div><div class="abc-controls" hidden><span class="abc-time"><span class="abc-current">0:00</span> / <span class="abc-duration">0:00</span></span><button type="button" class="abc-play" title="播放" data-playing="false"></button></div></div>`)
	return err
}

// Compact keys are an internal wire format; keep descriptive names in the renderer.
type playbackEvent struct {
	Start    int     `json:"s"`
	Time     float64 `json:"t"`
	Pitch    float64 `json:"p"`
	Duration float64 `json:"d"`
}

type playbackData struct {
	Events   []playbackEvent         `json:"e"`
	Seeks    map[int]float64         `json:"s"`
	Previews map[int][]playbackEvent `json:"p"`
}

func encodePlayback(result score) (string, error) {
	compact := func(events []event) []playbackEvent {
		out := make([]playbackEvent, len(events))
		for i, event := range events {
			out[i] = playbackEvent{event.Start, event.Time, event.Pitch, event.Duration}
		}
		return out
	}
	data := playbackData{
		Events: compact(result.Events), Seeks: result.Seeks,
		Previews: make(map[int][]playbackEvent, len(result.Previews)),
	}
	for start, events := range result.Previews {
		data.Previews[start] = compact(events)
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	// Standard Base64 contains no quotes or HTML delimiters, so it can be
	// inserted into a quoted attribute without entity expansion.
	return base64.StdEncoding.EncodeToString(encoded), nil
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
