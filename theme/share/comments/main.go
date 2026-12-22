package comments

import (
	"embed"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/dynamic"
)

//go:generate ../../../setup/scripts/build-typescript.sh comment.ts
//go:generate sass --style compressed --no-charset --no-source-map style.scss style.css

//go:embed comment.js style.css
var _embed embed.FS
var _root = utils.NewOSDirFS(string(dir.SourceAbsoluteDir()))

func init() {
	dynamic.RegisterInit(`comments`, func(mod *dynamic.Module) {
		mod.WithRoots(nil, nil, _embed, _root)
		mod.WithStyles(`style.css`)
		mod.WithScripts(`comment.js`)
	})
}
