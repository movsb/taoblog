package lazy

import (
	"embed"

	"github.com/PuerkitoBio/goquery"
	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/dynamic"
)

//go:generate ../../../../setup/scripts/build-typescript.sh load.ts
//go:embed load.js
var _embed embed.FS
var _local = utils.NewOSDirFS(dir.SourceAbsoluteDir().Join())

func init() {
	dynamic.RegisterInit(`lazy`, func(mod *dynamic.Module) {
		mod.WithRoots(nil, nil, _embed, _local)
		mod.WithScripts(`load.js`)
	})
}

type Lazy struct{}

var lazy = &Lazy{}

func New() *Lazy {
	return lazy
}

func (m *Lazy) TransformHtml(doc *goquery.Document) error {
	doc.Find(`img,iframe`).Each(func(i int, s *goquery.Selection) {
		// 仅针对未设置的元素进行设置。
		_, ok := s.Attr(`loading`)
		if ok {
			return
		}

		s.SetAttr(`loading`, `lazy`)
	})

	doc.Find(`audio,video`).Each(func(i int, s *goquery.Selection) {
		_, ok := s.Attr(`preload`)
		if ok {
			return
		}
		s.SetAttr(`preload`, `none`)
	})

	return nil
}
