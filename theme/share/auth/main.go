package auth

import (
	"embed"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/dynamic"
)

//go:generate ../../../setup/scripts/build-typescript.sh cookies.ts login.ts utils.ts webauthn.ts
//go:embed cookies.js utils.js webauthn.js login.js
var root embed.FS
var source = utils.NewOSDirFS(string(dir.SourceAbsoluteDir()))

func init() {
	dynamic.RegisterInit("auth", func(mod *dynamic.Module) {
		mod.WithRoots(nil, nil, root, source)
		mod.WithScripts("cookies.js", "utils.js", "webauthn.js", "login.js")
	})
}
