package inline_video

import "github.com/PuerkitoBio/goquery"

type InlineVideo struct{}

func New() *InlineVideo {
	return &InlineVideo{}
}

func (m *InlineVideo) TransformHtml(doc *goquery.Document) error {
	doc.Find(`video`).SetAttr(`playsinline`, ``)
	return nil
}
