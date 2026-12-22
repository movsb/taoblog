package image

import (
	"bytes"
	"embed"
	_ "embed"
	"fmt"
	std_html "html"
	"html/template"
	"io"
	"log"
	"mime"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/service/modules/dynamic"
	"github.com/movsb/taoblog/service/modules/renderers/gold_utils"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

//go:generate ../../../../setup/scripts/build-typescript.sh script.ts
//go:generate sass --style compressed --no-source-map style.scss style.css

//go:embed style.css script.js
var _embed embed.FS
var _local = utils.NewOSDirFS(string(dir.SourceAbsoluteDir()))

func init() {
	dynamic.RegisterInit(`image`, func(mod *dynamic.Module) {
		mod.WithRoots(nil, nil, _embed, _local)
		mod.WithStyles(`style.css`)
		mod.WithScripts(`script.js`)
	})
}

type Image struct {
	noVideoPreview bool
	noMxlPreview   bool
	web            gold_utils.WebFileSystem
	doNotAddTime   bool
	renderers      map[string]ResourceRenderer
}

// ResourceRenderer replaces an image reference with an interactive resource.
type ResourceRenderer interface {
	RenderImage(io.Writer, *url.URL) error
}

type Option func(*Image)

func WithRenderer(renderer ResourceRenderer, extensions ...string) Option {
	return func(image *Image) {
		for _, extension := range extensions {
			image.renderers[strings.ToLower(extension)] = renderer
		}
	}
}

// WithPreviewDisabled skips expensive or embedded resources in editor previews.
func WithPreviewDisabled(video, mxl bool) Option {
	return func(image *Image) {
		image.noVideoPreview = video
		image.noMxlPreview = mxl
	}
}

func New(web gold_utils.WebFileSystem, options ...Option) *Image {
	image := &Image{
		web:       web,
		renderers: map[string]ResourceRenderer{},
	}
	for _, option := range options {
		option(image)
	}
	return image
}

func (e *Image) Extend(m goldmark.Markdown) {
	m.Renderer().AddOptions(renderer.WithNodeRenderers(
		util.Prioritized(e, 100),
	))
}

func (e *Image) RegisterFuncs(r renderer.NodeRendererFuncRegisterer) {
	r.Register(ast.KindImage, e.renderImage)
}

func (e *Image) TransformHtml(doc *goquery.Document) error {
	if e.noVideoPreview {
		doc.Find(`video`).ReplaceWithHtml(`<span class="preview-placeholder video-placeholder">预览时将不加载视频。</span>`)
	}
	makeImageScrollable(doc)
	fixImageTable(doc)
	return nil
}

func (e *Image) renderImage(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}

	n := node.(*ast.Image)

	// 解析可能的自定义。
	// 不是很严格，可能有转义错误。
	url, _ := url.Parse(string(n.Destination))
	if url == nil {
		w.WriteString(`<img>`)
		log.Println(`图片地址解析失败：`, string(n.Destination))
		return ast.WalkContinue, nil
	}

	if e.noMxlPreview && strings.EqualFold(path.Ext(url.Path), ".mxl") {
		w.WriteString(`<span class="preview-placeholder mxl-placeholder">预览时将不渲染乐谱。</span>`)
		return ast.WalkSkipChildren, nil
	}

	if resource := e.renderers[strings.ToLower(path.Ext(url.Path))]; resource != nil {
		return ast.WalkSkipChildren, resource.RenderImage(w, url)
	}
	fileType := mime.TypeByExtension(path.Ext(url.Path))
	switch {
	case strings.HasPrefix(fileType, `video/`):
		renderVideo(w, url)
	case strings.HasPrefix(fileType, `audio/`):
		renderAudio(w, url)
	default:
		if strings.HasSuffix(url.Path, `.table`) {
			e.renderTable(w, url)
		} else if strings.HasSuffix(url.Path, `.drawio`) {
			e.renderDrawio(w, url)
		} else if strings.HasSuffix(url.Path, `.tldraw`) {
			e.renderTldraw(w, url)
		} else {
			renderImage(w, url, n, source)
		}
	}

	return ast.WalkSkipChildren, nil
}

var (
	//go:embed picture.html
	pictureHTML []byte
	getPicture  = sync.OnceValue(func() *template.Template {
		return template.Must(template.New(`picture`).Parse(string(pictureHTML)))
	})
)

type _PictureData struct {
	LightURL string
	DarkURL  string
}

func (e *Image) DoNotAddTime() {
	e.doNotAddTime = true
}

// [朋友们 - 陪她去流浪](https://blog.twofei.com/608/#comment-1792)
func (e *Image) renderTldraw(w util.BufWriter, u *url.URL) {

	setT := func() func(u *url.URL) {
		t := fmt.Sprint(time.Now().Unix())
		return func(u *url.URL) {
			q := u.Query()
			q.Set(`_t`, t)
			u.RawQuery = q.Encode()
		}
	}()

	lightURL := *u
	lightURL.Path += `.light.svg`

	darkURL := *u
	darkURL.Path += `.dark.svg`
	// dark url 在 picture 中，不需要额外参数，复用 img 的。
	darkURL.RawQuery = ``

	if !e.doNotAddTime {
		setT(&lightURL)
		setT(&darkURL)
	}

	getPicture().Execute(w, _PictureData{
		LightURL: lightURL.String(),
		DarkURL:  darkURL.String(),
	})
}

// 写路径或者直接嵌入都可以。
func (e *Image) renderDrawio(w util.BufWriter, url *url.URL) {
	u := *url
	u.Path += `.svg`

	if !e.doNotAddTime {
		q := u.Query()
		q.Set(`_t`, fmt.Sprint(time.Now().Unix()))
		u.RawQuery = q.Encode()
	}

	w.WriteString(`<img src="` + std_html.EscapeString(u.String()) + `">`)
	// fp, err := e.web.OpenURL(imgPath)
	// if err != nil {
	// 	log.Println(err)
	// 	return
	// }
	// defer fp.Close()
	// // io.Copy(w, fp)
}

func (e *Image) renderTable(w util.BufWriter, url *url.URL) {
	fp, err := e.web.OpenURL(url.String())
	if err != nil {
		log.Println(err)
		return
	}
	defer fp.Close()
	renderTableFromJSON(w, fp)
}

func renderVideo(w util.BufWriter, url *url.URL) {
	fmt.Fprintf(w, `<video controls src="%s"></video>`, std_html.EscapeString(url.String()))
}

func renderAudio(w util.BufWriter, url *url.URL) {
	fmt.Fprintf(w, `<audio controls src="%s"></audio>`, std_html.EscapeString(url.String()))
}

func renderImage(w util.BufWriter, url *url.URL, n *ast.Image, source []byte) {
	styles := map[string]string{}
	classes := []string{}

	q := url.Query()
	if q.Has(`float`) {
		styles[`float`] = `right`
		classes = append(classes, `f-r`)
		q.Del(`float`)
	}
	if q.Has(`t`) {
		classes = append(classes, `transparent`)
		q.Del(`t`)
	}
	// 模糊效果/闪图。
	// 注意：不要给 live-photo 加，会自动去掉。
	if q.Has(`blur`) {
		classes = append(classes, `blur`)
	}
	// 自动在暗黑模式下使用日间模式。
	// 适用于一些自带透明但不支持暗黑模式的图片。
	if q.Has(`light`) {
		classes = append(classes, `light-on-dark`)
		q.Del(`light`)
	}
	if n := `padding`; q.Has(n) {
		classes = append(classes, n)
		q.Del(n)
	}
	if n := `border`; q.Has(n) {
		classes = append(classes, n)
		q.Del(n)
	}

	url.RawQuery = q.Encode()

	_, _ = w.WriteString("<img src=\"")
	// TODO 不知道 escape 几次了个啥。
	_, _ = w.Write(util.EscapeHTML(util.URLEscape([]byte(url.String()), true)))
	_, _ = w.WriteString(`" alt="`)
	_, _ = w.Write(nodeToHTMLText(n, source))
	_ = w.WriteByte('"')
	if n.Title != nil {
		_, _ = w.WriteString(` title="`)
		w.Write(util.EscapeHTML(n.Title))
		_ = w.WriteByte('"')
	}
	if n.Attributes() != nil {
		html.RenderAttributes(w, n, html.ImageAttributeFilter)
	}

	if len(styles) > 0 {
		b := strings.Builder{}
		b.WriteString(` style="`)
		for k, v := range styles {
			b.WriteString(fmt.Sprintf(`%s: %s;`, k, v))
		}
		b.WriteString(`"`)
		w.WriteString(b.String())
	}

	if len(classes) > 0 {
		w.WriteString(fmt.Sprintf(` class="%s"`, strings.Join(classes, " ")))
	}

	_, _ = w.WriteString(">")
}

func nodeToHTMLText(n ast.Node, source []byte) []byte {
	var buf bytes.Buffer
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if s, ok := c.(*ast.String); ok && s.IsCode() {
			buf.Write(s.Text(source))
		} else if !c.HasChildren() {
			buf.Write(util.EscapeHTML(c.Text(source)))
		} else {
			buf.Write(nodeToHTMLText(c, source))
		}
	}
	return buf.Bytes()
}
