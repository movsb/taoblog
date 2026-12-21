package theme

import (
	"io/fs"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/theme/modules/sass"
	"github.com/movsb/taoblog/theme/skins/blog"
	"github.com/movsb/taoblog/theme/skins/paper"
)

// 每个主题独立提供全部模板和静态资源。开发模式从源目录读取。
type definition struct {
	root           fs.FS
	source         dir.Dir
	scss           bool
	homeCategories bool
}

var definitions = map[string]definition{
	"paper": {root: paper.Root, source: paper.SourceRelativeDir},
	"blog":  {root: blog.Root, source: blog.SourceRelativeDir, scss: true, homeCategories: true},
}

func (def definition) files(dev bool) (templates, statics fs.FS) {
	root := def.root
	if dev {
		root = utils.NewOSDirFS(string(def.source))
	}
	return utils.Must1(fs.Sub(root, "templates")), utils.Must1(fs.Sub(root, "statics"))
}

func (def definition) watchStyles() {
	if def.scss {
		sass.WatchAsync(def.source.Join("styles"), "style.scss", "../statics/style.css")
	}
}
