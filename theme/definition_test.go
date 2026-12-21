package theme

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"

	"github.com/movsb/taoblog/cmd/config"
	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/protocols/go/proto"
	"github.com/movsb/taoblog/service/micros/auth/user"
	"github.com/movsb/taoblog/service/models"
	"github.com/movsb/taoblog/theme/data"
)

func TestIndependentThemes(t *testing.T) {
	for name, def := range definitions {
		t.Run(name, func(t *testing.T) {
			for _, dev := range []bool{false, true} {
				pages, assets := def.files(dev)
				// 仅检查磁盘和嵌入文件，不在测试中开启监听。
				site := &Theme{cfg: config.DefaultConfig()}
				funcs := site.funcs()
				funcs["authorName"] = func(*data.Post) string { return "作者" }
				site.templates = utils.NewTemplateLoader(struct{ fs.FS }{pages}, funcs, nil)
				post := &data.Post{ID: 10, Post: &proto.Post{
					Id: 10, Status: "public", Type: "post", Title: "测试文章", Metas: &proto.Metas{},
				}}
				posts := []*data.Post{post}
				for page, sample := range map[string]any{
					"home":   &data.HomeData{Posts: posts, Grouped: []data.GroupedPosts{{Name: "测试分类", Posts: posts}}},
					"posts":  &data.PostsData{Posts: posts},
					"post":   &data.PostData{Post: post},
					"tweets": &data.TweetsData{Tweets: posts},
					"tag":    &data.TagData{Posts: posts},
					"search": &data.SearchData{},
					"error":  &data.ErrorData{Message: "测试错误"},
				} {
					d := &data.Data{User: &user.User{User: &models.User{ID: 42}}, Data: sample}
					tmpl := site.templates.GetNamed(page + ".html")
					if tmpl == nil {
						t.Fatalf("缺少 %s 模板", page)
					}
					var buf bytes.Buffer
					d.SetWriterAndTemplate(&buf, tmpl)
					if err := tmpl.Execute(&buf, d); err != nil {
						t.Fatalf("%s dev=%t: %v", page, dev, err)
					}
					if page == "posts" && (!strings.Contains(buf.String(), "data-post-sort") ||
						!strings.Contains(buf.String(), "TaoBlog.bindPostSort")) {
						t.Fatal("归档排序未绑定")
					}
					if page == "tweets" && (!strings.Contains(buf.String(), "data-tweet-toggle") ||
						!strings.Contains(buf.String(), `aria-controls="tweet-content-10"`)) {
						t.Fatal("碎念折叠未绑定")
					}
					if page == "home" && (!strings.Contains(buf.String(), "测试文章") ||
						strings.Contains(buf.String(), "测试分类") != def.homeCategories) {
						t.Fatalf("首页文章或分类显示错误: dev=%t", dev)
					}
				}
				if !def.scss {
					if _, err := fs.Stat(assets, "style.css"); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}
