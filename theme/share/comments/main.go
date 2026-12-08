package comments

import (
	"embed"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/dynamic"
)

//go:embed comment.js
var _embed embed.FS
var _root = utils.NewOSDirFS(string(dir.SourceAbsoluteDir()))

func init() {
	dynamic.RegisterInit(`comments`, func(mod *dynamic.Module) {
		mod.WithRoots(nil, nil, _embed, _root)
		mod.WithScripts(`comment.js`)
	})
}
