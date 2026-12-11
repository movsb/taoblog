package image_test

import (
	"io"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/movsb/taoblog/service/modules/renderers"
	"github.com/movsb/taoblog/service/modules/renderers/gold_utils"
	"github.com/movsb/taoblog/service/modules/renderers/image"
)

func TestRenderByType(t *testing.T) {
	i := image.New(gold_utils.NewWebFileSystem(fstest.MapFS{
		`1.table`: &fstest.MapFile{Data: []byte(`{"version":1,"rows":[{"cols":[{"data":"A"}]}]}`)},
	}, &url.URL{Path: `/`}))
	i.DoNotAddTime()
	m := renderers.NewMarkdown(i)

	testCases := []struct {
		Markdown string
		HTML     string
	}{
		{
			Markdown: `![](1.jpg)`,
			HTML:     `<div class="image-scroll-outer"><p><img src="1.jpg" alt=""/></p></div>`,
		},
		{
			Markdown: `![](1.mp3)`,
			HTML:     `<p><audio controls="" src="1.mp3"></audio></p>`,
		},
		{
			Markdown: `![](1.mp4)`,
			HTML:     `<p><video controls="" src="1.mp4"></video></p>`,
		},
		{
			Markdown: `![](1.tldraw)`,
			HTML: `<div class="image-scroll-outer"><p><picture>
	<source media="(prefers-color-scheme: dark)" srcset="1.tldraw.dark.svg"/>
	<img src="1.tldraw.light.svg"/>
</picture></p></div>`,
		},
		{
			Markdown: `![](1.tldraw?w=500)`,
			HTML: `<div class="image-scroll-outer"><p><picture>
	<source media="(prefers-color-scheme: dark)" srcset="1.tldraw.dark.svg"/>
	<img src="1.tldraw.light.svg?w=500"/>
</picture></p></div>`,
		},
		{
			Markdown: `![](1.drawio?w=500)`,
			HTML:     `<div class="image-scroll-outer"><p><img src="1.drawio.svg?w=500"/></p></div>`,
		},
		{
			Markdown: `![](1.jpg?light&padding)`,
			HTML:     `<div class="image-scroll-outer"><p><img src="1.jpg" alt="" class="light-on-dark padding"/></p></div>`,
		},
		{
			Markdown: `![](1.jpg?border)`,
			HTML:     `<div class="image-scroll-outer"><p><img src="1.jpg" alt="" class="border"/></p></div>`,
		},
		{
			Markdown: `![](1.table)`,
			HTML:     `<table class="editor"><tbody><tr><td>A</td></tr></tbody></table>`,
		},
	}

	for _, tc := range testCases {
		output, err := m.Render(tc.Markdown)
		if err != nil {
			t.Errorf(`错误：%s`, tc.Markdown)
			continue
		}
		if strings.TrimSpace(output) != tc.HTML {
			t.Errorf("结果不一样：\n%s\n%s\n\n", output, tc.HTML)
			continue
		}
	}
}

type unexpectedResourceRenderer struct {
	t *testing.T
}

func (r unexpectedResourceRenderer) RenderImage(io.Writer, *url.URL) error {
	r.t.Fatal("disabled MXL preview must not invoke the score renderer")
	return nil
}

func TestDisabledPreviewResources(t *testing.T) {
	web := gold_utils.NewWebFileSystem(fstest.MapFS{}, &url.URL{Path: `/`})
	m := renderers.NewMarkdown(image.New(web, image.WithRenderer(unexpectedResourceRenderer{t}, ".mxl"), image.WithPreviewDisabled(true, true)))
	markup, err := m.Render("![](missing.mxl?v=1)\n\n![](movie.mp4)\n\n<video src=\"raw.mp4\" controls></video>\n\n![](photo.jpg)\n\n![](sound.mp3)")
	if err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"<video", "missing.mxl", "movie.mp4", "raw.mp4"} {
		if strings.Contains(markup, unwanted) {
			t.Fatalf("disabled preview contains %q: %s", unwanted, markup)
		}
	}
	for _, wanted := range []string{"mxl-placeholder", "video-placeholder", "photo.jpg", "<audio"} {
		if !strings.Contains(markup, wanted) {
			t.Fatalf("preview missing %q: %s", wanted, markup)
		}
	}
}
