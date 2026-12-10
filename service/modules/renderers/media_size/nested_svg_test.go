package media_size_test

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/movsb/taoblog/service/modules/renderers/media_size"
)

func TestNestedSVGViewport(t *testing.T) {
	for _, attributes := range []string{"", `width="100%" height="100%"`} {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<svg viewBox="0 0 835 1100"><svg ` + attributes + ` viewBox="0 0 20870 27500"><path d="M0 0L100 100"/></svg></svg>`))
		if err != nil {
			t.Fatal(err)
		}
		inner := doc.Find("svg svg")
		width, height := inner.AttrOr("width", ""), inner.AttrOr("height", "")
		if err := media_size.New(nil).TransformHtml(doc); err != nil {
			t.Fatal(err)
		}
		outer := doc.Find("svg").First()
		if outer.AttrOr("width", "") != "835" || outer.AttrOr("height", "") != "1100" {
			t.Fatal("outer image dimensions not inferred")
		}
		if inner.AttrOr("width", "") != width || inner.AttrOr("height", "") != height {
			t.Fatal("nested coordinate system resized as an image")
		}
	}
}
