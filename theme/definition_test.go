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
				site := &Theme{name: name, cfg: config.DefaultConfig()}
				funcs := site.funcs()
				funcs["authorName"] = func(*data.Post) string { return "作者" }
				site.templates = utils.NewTemplateLoader(struct{ fs.FS }{pages}, funcs, nil)
				post := &data.Post{ID: 10, Post: &proto.Post{
					Id: 10, Date: 101, Modified: 102, UserId: 7, Status: "public", Type: "post", Title: "测试文章", Metas: &proto.Metas{},
				}}
				posts := []*data.Post{post}
				for page, sample := range map[string]any{
					"home":   &data.HomeData{Posts: posts, Grouped: []data.GroupedPosts{{Name: "测试分类", Posts: posts}}},
					"posts":  &data.PostsData{Posts: posts},
					"post":   &data.PostData{Post: post},
					"tweets": &data.TweetsData{Tweets: posts},
					"tag":    &data.TagData{Posts: posts},
					"error":  &data.ErrorData{Message: "测试错误"},
				} {
					d := &data.Data{User: &user.User{User: &models.User{ID: 42}}, Data: sample}
					if page == "error" {
						d.User = &user.User{User: &models.User{}}
					}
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
						!strings.Contains(buf.String(), `data-sort="date"`)) {
						t.Fatal("归档排序未绑定")
					}
					if page == "error" && !strings.Contains(buf.String(), "data-login-reload") {
						t.Fatal("访客登录入口缺失")
					}
					if name == "blog" && page == "home" {
						for _, attr := range []string{"data-search-nav"} {
							if strings.Count(buf.String(), attr) != 1 {
								t.Fatalf("搜索组件标记 %s 缺失或重复", attr)
							}
						}
					}
					if page == "post" || page == "tweets" {
						checkPostScript(t, buf.String(), page == "post")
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

func checkPostScript(t *testing.T, html string, single bool) {
	t.Helper()
	const post = `TaoBlog.posts["10"] = {"id":10,"date":101,"modified":102,"user_id":7};`
	start := strings.Index(html, post)
	if start < 0 || strings.Count(html, "TaoBlog.posts[") != 1 {
		t.Fatal("文章数据字段或初始化次数不符合约定")
	}
	id := strings.Index(html, `TaoBlog.post_id = +"10";`)
	if !single {
		if id >= 0 {
			t.Fatal("碎念列表不应设置单篇文章编号")
		}
		return
	}
	if id <= start || strings.Index(html, "__initComments()") <= id {
		t.Fatal("应在初始化评论之前注册文章和当前编号")
	}
}
