package plantuml

import (
	"context"
	"embed"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/cache"
	"github.com/movsb/taoblog/service/modules/dynamic"
	"github.com/yuin/goldmark/parser"
)

//go:generate sass --style compressed --no-source-map style.scss style.css

//go:embed style.css
var _embed embed.FS
var _root = utils.NewOSDirFS(dir.SourceAbsoluteDir().Join())

func init() {
	dynamic.RegisterInit(func() {
		const module = `plantuml`
		dynamic.WithRoots(module, nil, nil, _embed, _root)
		dynamic.WithStyles(`plantuml`, `style.css`)
	})
}

type _PlantUMLRenderer struct {
	ctx   context.Context
	cache cache.Getter
}

func New(options ...Option) *_PlantUMLRenderer {
	p := &_PlantUMLRenderer{
		ctx:   context.Background(),
		cache: cache.DirectLoader,
	}
	for _, opt := range options {
		opt(p)
	}

	return p
}

func (p *_PlantUMLRenderer) RenderFencedCodeBlock(w io.Writer, _ string, _ parser.Attributes, source []byte) error {
	var value _CacheValue
	if err := p.cache(
		CacheKey{Source: string(source), Engine: engineVersion}, time.Hour*24*7, &value,
		func() (any, error) {
			log.Println(`未使用缓存渲染 PlantUML`)
			light, dark, err := renderThemes(p.ctx, source)
			if err != nil {
				return nil, err
			}
			return _CacheValue{Light: light, Dark: dark}, nil
		}); err != nil {
		p.error(w)
		log.Println(`渲染失败`, err)
		return nil
	}

	w.Write(value.Light)
	w.Write(value.Dark)

	return nil
}

func renderThemes(ctx context.Context, source []byte) ([]byte, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()
	light, err := Render(ctx, source, false)
	if err != nil {
		return nil, nil, err
	}
	dark, err := Render(ctx, source, true)
	if err != nil {
		return nil, nil, err
	}
	return style(light, false), style(dark, true), nil
}

func (p *_PlantUMLRenderer) error(w io.Writer) {
	fmt.Fprintln(w, `<p style="color:red">PlantUML 渲染失败。</p>`)
}
