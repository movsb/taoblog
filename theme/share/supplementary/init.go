package supplementary

import (
	"embed"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/dynamic"
)

//go:embed *.js
var _embed embed.FS
var _root = utils.NewOSDirFS(string(dir.SourceAbsoluteDir()))

func init() {
	dynamic.RegisterInit(`supplementary`, func(mod *dynamic.Module) {
		mod.WithRoots(nil, nil, _embed, _root)
		mod.WithScripts(`time.js`, `indent.js`)
	})
}
