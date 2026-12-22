package vim

import (
	"embed"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/dynamic"
)

//go:generate ../../../setup/scripts/build-typescript.sh vim.ts
//go:embed vim.js
var _embed embed.FS
var _root = utils.NewOSDirFS(string(dir.SourceAbsoluteDir()))

func init() {
	dynamic.RegisterInit(`vim`, func(mod *dynamic.Module) {
		mod.WithRoots(nil, nil, _embed, _root)
		mod.WithScripts(`vim.js`)
	})
}
