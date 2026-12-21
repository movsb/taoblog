package theme

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"sync"
	"time"

	"github.com/golang/protobuf/jsonpb"
	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/protocols/go/proto"
	"github.com/movsb/taoblog/service/models"
	"github.com/movsb/taoblog/theme/data"
)

type _OpenGraphData struct {
	Title string
	Image template.URL
	URL   template.URL
}

var tmplOpenGraph = sync.OnceValue(func() *template.Template {
	return template.Must(template.New(`open graph`).Parse(`
<meta property="og:type" content="article">
<meta property="og:title" content="{{.Title}}">
<meta property="og:image" content="{{.Image}}">
<meta property="twitter:card" content="summary_large_image">
<meta property="twitter:title" content="{{.Title}}">
<meta property="twitter:image" content="{{.Image}}">
`))
})

func (t *Theme) funcs() map[string]any {
	menustr := createMenus(t.cfg.Menus, false)
	canSyncTwitterPost := func(d *data.Data) bool {
		p, ok := d.Data.(*data.PostData)
		return ok &&
			t.cfg.Others.Twitter.Valid() &&
			p.Post.UserId == int32(d.User.ID) &&
			p.Post.Type == "tweet" &&
			p.Post.IsPublic()
	}

	return map[string]any{
		"themeName": func() string { return t.name },
		// https://githut.com/golang/go/issues/14256
		"raw": func(s string) template.HTML {
			return template.HTML(s)
		},
		"menus": func() template.HTML {
			return template.HTML(menustr)
		},
		"render": func(name string, d *data.Data) error {
			return d.Execute(name, t.templates.GetPartial(name))
		},
		"partial": func(name string, data *data.Data, data2 any) error {
			if t := t.templates.GetPartial(name); t != nil {
				return data.ExecutePartial(t, data2)
			}
			// TODO 找不到应该报错。
			return nil
		},
		// https://developer.mozilla.org/en-US/docs/Web/HTML/Element/time
		"friendlyDateTime": func(s int32) template.HTML {
			tz := t.cfg.Site.GetTimezoneLocation()
			now := time.Now().In(tz)
			t := time.Unix(int64(s), 0).In(tz)
			r := t.Format(time.RFC3339)
			f := utils.RelativeDateFrom(t, now)
			return template.HTML(fmt.Sprintf(
				`<time class="date" datetime="%s" title="%s" data-unix="%d">%s</time>`,
				r, r, s, f,
			))
		},
		"authorName": func(p *data.Post) string {
			u, err := t.authFrontend.GetUserByID(int(p.UserId))
			if err != nil {
				panic(err)
			}
			return u.Nickname
		},
		// 服务器开始运行的时间。
		`siteSince`: func() string {
			t := time.Unix(int64(t.cfg.Site.Since), 0)
			return t.Format(`2006年01月02日`)
		},
		// 服务器已经运行了多少天。
		`siteDays`: func() int {
			t := time.Unix(int64(t.cfg.Site.Since), 0)
			return int(time.Since(t).Hours()/24) + 1
		},
		// 站点名。
		`siteName`: func() string {
			return t.cfg.Site.GetName()
		},
		`tmplOpenGraph`: func(p *data.Post) template.HTML {
			home := utils.Must1(url.Parse(t.cfg.Site.GetHome()))

			data := _OpenGraphData{
				Title: p.Title,
				Image: template.URL(home.JoinPath(`/v0/posts`, fmt.Sprint(p.ID), `open_graph.png`).String()),
			}

			buf := bytes.NewBuffer(nil)
			tmplOpenGraph().Execute(buf, data)
			return template.HTML(buf.String())
		},
		`sitePageTitle`: func(d *data.Data) string {
			name := t.cfg.Site.GetName()
			if d.Title() == `` {
				return name
			}

			// 非公开内容不返回 html title，以防止出现在浏览器地址栏的历史记录中（边输入边出现）。
			if p, ok := d.Data.(*data.PostData); ok && p.Post.Status != models.PostStatusPublic {
				return ``
			}

			return fmt.Sprintf(`%s - %s`, d.Title(), name)
		},
		`editLinkHTML`: func(d *data.Data) template.HTML {
			if p, ok := d.Data.(*data.PostData); ok {
				if p.Post.UserId == int32(d.User.ID) {
					return template.HTML(fmt.Sprintf(`<span class="edit-button"><a href="/admin/editor?id=%d">编辑</a></span>`, p.Post.ID))
				}
			}
			return ``
		},
		`twitterPostActionHTML`: func(d *data.Data) template.HTML {
			if !canSyncTwitterPost(d) {
				return ``
			}
			p := d.Data.(*data.PostData)
			if id := p.Post.GetMetas().GetTwitterPostId(); id != "" {
				return template.HTML(fmt.Sprintf(
					`<span class="twitter-post-action" data-twitter-action><a class="no-external" href="https://twitter.com/i/web/status/%s" target="_blank">推特</a></span>`,
					template.URLQueryEscaper(id),
				))
			}
			return template.HTML(fmt.Sprintf(
				`<span class="twitter-post-action" data-twitter-action><a href="#" data-twitter-post-id="%d">同步到推特</a></span>`, p.Post.Id))
		},
		`canSyncTwitterPost`: canSyncTwitterPost,
		"initPost":           func(p *data.Post) (template.HTML, error) { return postScript(p, true) },
		"initTweet":          func(p *data.Post) (template.HTML, error) { return postScript(p, false) },
		`comments`: func(d *data.Data) template.HTML {
			switch typed := d.Data.(type) {
			case *data.PostData:
				if len(typed.Comments) <= 0 {
					return `<script>TaoBlog.comments=[];__initComments();</script>`
				}
				buf := bytes.NewBuffer(nil)
				// PB 的 json 序列化是不支持数组的。
				buf.WriteString("<script>\nTaoBlog.comments = [\n")
				// NOTE: 这个  marshaller 会把 < > 给转义了，其实没必要。
				encoder := jsonpb.Marshaler{OrigName: true}
				for _, c := range typed.Comments {
					encoder.Marshal(buf, c)
					buf.WriteString(",\n")
				}
				buf.WriteString("];\n")
				buf.WriteString("__initComments();\n</script>")
				return template.HTML(buf.String())
			}
			return ``
		},
	}
}

// 只向客户端提供评论和任务列表需要的字段。评论初始化时会同步读取这段数据。
func postScript(p *data.Post, single bool) (template.HTML, error) {
	payload, err := json.Marshal(&proto.Post{
		Id: p.Id, Date: p.Date, Modified: p.Modified, UserId: p.UserId,
	})
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "<script>\nTaoBlog.posts[\"%d\"] = %s;\n", p.Id, payload)
	if single {
		fmt.Fprintf(&buf, "TaoBlog.post_id = +\"%d\";\n", p.Id)
	}
	buf.WriteString("</script>")
	return template.HTML(buf.String()), nil
}
