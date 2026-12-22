package music

import (
	"embed"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/dynamic"
)

//go:generate ../../../../setup/scripts/build-typescript.sh loader.ts script.ts
//go:generate go run generate.go
//go:generate sass --style compressed --no-source-map style.scss style.css

//go:embed loader.js script.js style.css
var assets embed.FS

//go:embed piano/*
var pianoAssets embed.FS

func init() {
	dynamic.RegisterInit("music", func(mod *dynamic.Module) {
		root := utils.NewOSDirFS(string(dir.SourceAbsoluteDir()))
		mod.WithRoots(pianoAssets, pianoAssets, assets, root)
		mod.WithScripts("loader.js")
		mod.WithStyles("style.css")
		mod.WithHandler(browserHandler(root, string(dir.SourceAbsoluteDir())))
	})
}
