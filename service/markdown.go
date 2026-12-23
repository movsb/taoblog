package service

import (
	"context"
	"fmt"
	"html"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/protocols/go/proto"
	"github.com/movsb/taoblog/service/models"
	"github.com/movsb/taoblog/service/modules/renderers"
	"github.com/movsb/taoblog/service/modules/renderers/alerts"
	"github.com/movsb/taoblog/service/modules/renderers/audio_player"
	"github.com/movsb/taoblog/service/modules/renderers/auto_image_border"
	"github.com/movsb/taoblog/service/modules/renderers/blur_image"
	"github.com/movsb/taoblog/service/modules/renderers/caption"
	"github.com/movsb/taoblog/service/modules/renderers/colors"
	"github.com/movsb/taoblog/service/modules/renderers/custom_break"
	"github.com/movsb/taoblog/service/modules/renderers/echarts"
	"github.com/movsb/taoblog/service/modules/renderers/emojis"
	"github.com/movsb/taoblog/service/modules/renderers/encrypted"
	"github.com/movsb/taoblog/service/modules/renderers/exif"
	"github.com/movsb/taoblog/service/modules/renderers/fenced_blockquote"
	"github.com/movsb/taoblog/service/modules/renderers/footnotes"
	"github.com/movsb/taoblog/service/modules/renderers/friends"
	"github.com/movsb/taoblog/service/modules/renderers/gallery"
	"github.com/movsb/taoblog/service/modules/renderers/genealogy"
	"github.com/movsb/taoblog/service/modules/renderers/graph_viz"
	"github.com/movsb/taoblog/service/modules/renderers/hashtags"
	"github.com/movsb/taoblog/service/modules/renderers/highlight"
	"github.com/movsb/taoblog/service/modules/renderers/iframe"
	"github.com/movsb/taoblog/service/modules/renderers/image"
	"github.com/movsb/taoblog/service/modules/renderers/inline_video"
	"github.com/movsb/taoblog/service/modules/renderers/invalid_scheme"
	"github.com/movsb/taoblog/service/modules/renderers/lazy"
	"github.com/movsb/taoblog/service/modules/renderers/link_target"
	"github.com/movsb/taoblog/service/modules/renderers/list_markers"
	"github.com/movsb/taoblog/service/modules/renderers/live_photo"
	"github.com/movsb/taoblog/service/modules/renderers/math"
	"github.com/movsb/taoblog/service/modules/renderers/media_size"
	"github.com/movsb/taoblog/service/modules/renderers/mermaid"
	"github.com/movsb/taoblog/service/modules/renderers/music/abc"
	"github.com/movsb/taoblog/service/modules/renderers/music/verovio"
	"github.com/movsb/taoblog/service/modules/renderers/page_link"
	"github.com/movsb/taoblog/service/modules/renderers/pikchr"
	"github.com/movsb/taoblog/service/modules/renderers/plantuml"
	"github.com/movsb/taoblog/service/modules/renderers/reminders"
	"github.com/movsb/taoblog/service/modules/renderers/rooted_path"
	"github.com/movsb/taoblog/service/modules/renderers/scoped_css"
	"github.com/movsb/taoblog/service/modules/renderers/stringify"
	"github.com/movsb/taoblog/service/modules/renderers/tables"
	"github.com/movsb/taoblog/service/modules/renderers/task_list"

	assetsParser "github.com/movsb/taoblog/service/modules/renderers/assets"

	wikitable "github.com/movsb/goldmark-wiki-table"
	_ "github.com/movsb/taoblog/theme/share/comments"
	_ "github.com/movsb/taoblog/theme/share/components"
	_ "github.com/movsb/taoblog/theme/share/lightbox"
	_ "github.com/movsb/taoblog/theme/share/loaded"
	_ "github.com/movsb/taoblog/theme/share/supplementary"
	_ "github.com/movsb/taoblog/theme/share/vim"
)

// 渲染用途独立于 secure：评论预览时可能尚无 ID，缓存展示时 secure 为 true。
type markdownKind uint8

const (
	markdownPost markdownKind = iota
	markdownComment
)

// 发表/更新评论时：普通用户不能发表 HTML 评论，管理员可以。
// 一旦发表/更新成功：始终认为评论是合法的。
//
// 换言之，发表/更新调用此接口，把评论转换成 html 时用 cached 接口。
// 前者用请求身份，后者不限身份。
//
// NOTE: 创建评论、预览评论、创建文章等一些地方可能是没有 postID 和 commentID 的。
// 严格情况下，不能光靠这两个字段来区别是文章还是评论。
func (s *Service) renderMarkdown(
	ctx context.Context,
	kind markdownKind,
	secure bool, // Markdown 内容是否被认定是安全的。如果安全，将会允许HTML等内容，游客评论则不允许。
	postId,
	commentID int64,
	sourceType,
	source string,
	_ models.PostMeta,
	co *proto.PostContentOptions,
	postIsPublic bool, // postIsPublic: 是否为公开文章。非公开文章会处理图片等资源的加密/解密。
) (string, error) {
	switch sourceType {
	case `html`:
		tr := &renderers.HTML{}
		return tr.Render(source)
	case `plain`:
		return html.EscapeString(source), nil
	// 老旧的格式，已弃用。
	case `blocknote`:
		return html.EscapeString(source), nil
	}

	if sourceType != `markdown` {
		return ``, fmt.Errorf(`unknown source type`)
	}

	assets := s.openAsset(ctx, postId)

	options := []renderers.Option2{}
	if postId > 0 {
		if link := s.GetLink(postId); link != s.plainLink(postId) {
			options = append(options, renderers.WithModifiedAnchorReference(link))
		}
		if !co.KeepTitleHeading {
			options = append(options, renderers.WithRemoveTitleHeading())
		}

		options = append(options, audio_player.New(assets))
		// Inline styles must also apply when the rendered fragment is inserted
		// into the editor preview instead of the published article layout.
		options = append(options, scoped_css.New(fmt.Sprintf(`:is(article.post-%d .entry .content, #preview-container)`, postId)))
	}
	if !secure {
		options = append(options,
			renderers.WithDisableHeadings(true),
			renderers.WithDisableHTML(true),
		)
	}
	if co.RenderCodeBlocks {
		options = append(options, highlight.New())
	}
	if co.PrettifyHtml {
		options = append(options, renderers.WithHtmlPrettifier(stringify.New()))
	}
	if co.UseAbsolutePaths {
		options = append(options, rooted_path.New(assets))
	}

	var renderMarkdown func(markdown string) (string, error)

	options = append(options,
		media_size.New(assets, media_size.WithLocalOnly()),
		image.New(assets, image.WithRenderer(verovio.New(assets), ".mxl"), image.WithPreviewDisabled(co.NoVideoPreview, co.NoMxlPreview)),
		caption.New(assets),
		gallery.New(),
		task_list.New(),
		hashtags.New(s.hashtagResolver, nil),
		custom_break.New(),
		list_markers.New(),
		iframe.New(!co.NoIframePreview),
		math.New(),
		exif.New(assets, s.exifTask, int(postId)),
		live_photo.New(ctx, assets),
		emojis.New(emojis.BaseURLForDynamic),
		wikitable.New(),
		footnotes.New(
			utils.IIF(commentID > 0, footnotes.Comment, footnotes.Article),
			int(utils.IIF(commentID > 0, commentID, postId)),
		),
		alerts.New(),
		colors.New(),
		blur_image.New(assets),
		auto_image_border.New(assets),
		// 测试起来没问题，但是目前只支持了空格处理，所以暂时先关闭。
		// 等到“Han.js”多数兼容了再说。
		// typesetting.NewSpace(),

		page_link.New(ctx, s.getPostTitle, nil),

		renderers.WithFencedCodeBlockRenderer(`friends`, friends.New(s.friendsTask, int(postId))),
		renderers.WithFencedCodeBlockRenderer(`reminder`, reminders.New()),
		renderers.WithFencedCodeBlockRenderer(`plantuml`, plantuml.New(plantuml.WithContext(ctx), plantuml.WithFileCache(s.fileCache.GetOrLoad))),
		renderers.WithFencedCodeBlockRenderer(`pikchr`, pikchr.New()),
		renderers.WithFencedCodeBlockRenderer(`abc`, abc.New()),
		renderers.WithFencedCodeBlockRenderer(`dot`, graph_viz.New()),
		renderers.WithFencedCodeBlockRenderer(`genealogy`, genealogy.New()),
		// renderers.WithFencedCodeBlockRenderer(`rss`, rss.New(s.rssTask, int(postId))),
		renderers.WithFencedCodeBlockRenderer(`echarts`, echarts.New(s.fileCache.GetOrLoad)),
		renderers.WithFencedCodeBlockRenderer(`csv`, tables.NewCSV()),
		renderers.WithFencedCodeBlockRenderer(`yaml+table`, tables.NewYAML(func(text string) (string, error) {
			return renderMarkdown(text)
		})),

		// 所有人禁止贴无效协议的链接。
		invalid_scheme.New(),

		// 其它选项可能会插入链接，所以放后面。
		// BUG: 放在 html 的最后执行，不然无效，对 hashtags。
		link_target.New(link_target.OpenLinksInNewTabKind(co.OpenLinksInNewTab)),

		// 其它选项可能会插入图片/音视频，所以放后面。
		lazy.New(),
		inline_video.New(),
	)

	// 普通用户的评论检查/预览遇到 Mermaid 时返回错误；管理员允许使用。
	// 已保存的评论按可信内容展示，不使用当前阅读者的权限重新限制。
	options = append(options, renderers.WithFencedCodeBlockRenderer(`mermaid`,
		mermaid.New(mermaid.WithDisabled(kind == markdownComment && !secure))))

	if !postIsPublic {
		options = append(options, encrypted.New())
	}

	options = append(options, fenced_blockquote.New())

	tr := renderers.NewMarkdown(options...)

	tr.AddHtmlTransformers(
		tables.NewTableWrapper(),
	)

	if ap := assetsParser.FromContext(ctx); ap != nil {
		// TODO 同时也实现了 EnteringWalker，也在这里添加了。
		tr.AddHtmlTransformers(ap)
	}

	// 不知道多次渲染会不会有数据冲突。
	renderMarkdown = func(markdown string) (string, error) {
		// 临时免表格产生的 html 被 transform 一次后再被最终的 html transform 一次。
		tr.EnableTransform(false)
		t, err := tr.Render(markdown)
		tr.EnableTransform(true)
		return t, err
	}

	rendered, err := tr.Render(source)
	if err != nil {
		return "", err
	}

	return rendered, nil
}
