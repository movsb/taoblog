package components

import (
	"embed"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/dynamic"
)

//go:generate ../../../setup/scripts/build-typescript.sh datetime-picker.ts geo-link.ts toggle.ts
//go:generate sass --style compressed --no-charset --no-source-map style.scss style.css

//go:embed geo-link.js datetime-picker.js toggle.js style.css
var _embed embed.FS
var _root = utils.NewOSDirFS(string(dir.SourceAbsoluteDir()))

func init() {
	dynamic.RegisterInit(`components`, func(mod *dynamic.Module) {
		mod.WithRoots(nil, nil, _embed, _root)
		mod.WithScripts(`geo-link.js`, `datetime-picker.js`, `toggle.js`)
		mod.WithStyles(`style.css`)
	})
}
