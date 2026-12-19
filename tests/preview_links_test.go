package e2e_test

import (
	"strings"
	"testing"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/protocols/go/proto"
)

func TestPreviewLinks(t *testing.T) {
	r := Serve(t.Context())
	source := "# Test\n\n[最后](#integration)\n\n[其他文章](/123/)\n\n## Integration"
	post := utils.Must1(r.client.Blog.CreatePost(r.user1, &proto.Post{Type: "post", Source: source}))
	preview := utils.Must1(r.client.Blog.PreviewPost(r.user1, &proto.PreviewPostRequest{Id: int32(post.Id), Type: "markdown", Source: source}))
	if !strings.Contains(preview.Html, `<a href="#integration">最后</a>`) {
		t.Fatalf("local fragment became an article URL: %s", preview.Html)
	}
	if !strings.Contains(preview.Html, `href="/123/"`) {
		t.Fatalf("explicit article reference was changed: %s", preview.Html)
	}
}
