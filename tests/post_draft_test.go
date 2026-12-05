package e2e_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/movsb/taoblog/modules/utils"
	co "github.com/movsb/taoblog/protocols/go/handy/content_options"
	"github.com/movsb/taoblog/protocols/go/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestTemporaryPostDraft(t *testing.T) {
	r := Serve(t.Context())
	post := utils.Must1(r.client.Blog.CreatePost(r.user1, &proto.Post{Source: "# Published"}))
	id := int32(post.Id)
	draftRequest := &proto.GetPostDraftRequest{PostId: id}
	getDraft := func() *proto.PostDraft {
		t.Helper()
		return utils.Must1(r.client.Blog.GetPostDraft(r.user1, draftRequest))
	}
	request := func(method, path, body string, want int) string {
		t.Helper()
		req := utils.Must1(http.NewRequestWithContext(t.Context(), method, r.server.JoinPath(path), strings.NewReader(body)))
		req.Header.Set("Content-Type", "application/json")
		r.addAuth(req, r.user1ID)
		rsp := utils.Must1(http.DefaultClient.Do(req))
		defer rsp.Body.Close()
		content := string(utils.Must1(io.ReadAll(rsp.Body)))
		if rsp.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, rsp.StatusCode, want, content)
		}
		return content
	}
	draftTime := time.Now().UnixMilli()
	preview := func(source string, want int) {
		t.Helper()
		draftTime++
		request(http.MethodPost, "v3/posts:preview", fmt.Sprintf(
			`{"id":%d,"type":"markdown","source":%q,"save_draft":true,"modified_at":%d,"draft_time":%d}`,
			id, source, post.Modified, draftTime), want)
	}

	initial := getDraft()
	if initial.SavedAt != 0 {
		t.Fatalf("unexpected initial draft: %v", initial)
	}
	const draftSource = "# New draft"
	preview("# First draft", http.StatusOK)
	preview(draftSource, http.StatusOK)
	draft := getDraft()
	if draft.GetSource() != draftSource {
		t.Fatalf("unexpected saved draft: %v", draft)
	}
	for _, source := range []string{"# Stale draft", post.Source} {
		utils.Must1(r.client.Blog.PreviewPost(r.user1, &proto.PreviewPostRequest{
			Id: id, Type: "markdown", Source: source, SaveDraft: true,
			ModifiedAt: post.Modified, DraftTime: draftTime - 1,
		}))
	}
	utils.Must1(r.client.Blog.PreviewPost(r.user1, &proto.PreviewPostRequest{
		Id: id, Type: "markdown", Source: "# Stale article", SaveDraft: true,
		ModifiedAt: post.Modified - 1, DraftTime: draftTime + 1,
	}))
	if got := getDraft().GetSource(); got != draftSource {
		t.Fatalf("stale request changed the latest draft: %q", got)
	}
	if _, err := r.client.Blog.GetPostDraft(r.user2, draftRequest); status.Code(err) != codes.NotFound {
		t.Fatalf("another user could access the draft: %v", err)
	}
	if _, err := r.client.Blog.PreviewPost(r.user2, &proto.PreviewPostRequest{
		Id: id, Type: "markdown", Source: "# Unauthorized", SaveDraft: true,
	}); status.Code(err) != codes.NotFound {
		t.Fatalf("another user could overwrite the draft: %v", err)
	}
	utils.Must1(r.client.Blog.DiscardPostDraft(r.user2, &proto.DiscardPostDraftRequest{PostId: id}))
	request(http.MethodPost, "v3/posts:preview", fmt.Sprintf(
		`{"id":%d,"type":"markdown","source":"# Preview only"}`, id), http.StatusOK)
	if got := getDraft().GetSource(); got != draftSource {
		t.Fatalf("draft changed without an authorized save: %q", got)
	}
	current := utils.Must1(r.client.Blog.GetPost(r.user1, &proto.GetPostRequest{
		Id: id, GetPostOptions: &proto.GetPostOptions{ContentOptions: co.For(co.Editor)},
	}))
	if current.Source != "# Published" || current.Modified != post.Modified {
		t.Fatalf("preview changed the article: %v", current)
	}
	editor := utils.Must1(http.NewRequestWithContext(t.Context(), http.MethodGet, r.server.JoinPath("admin/editor"), nil))
	editor.URL.RawQuery = fmt.Sprintf("id=%d", id)
	r.addAuth(editor, r.user1ID)
	rsp := utils.Must1(http.DefaultClient.Do(editor))
	defer rsp.Body.Close()
	page := string(utils.Must1(io.ReadAll(rsp.Body)))
	if rsp.StatusCode != http.StatusOK || !strings.Contains(page, draftSource) || !strings.Contains(page, "恢复草稿") {
		t.Fatal("reopened editor did not receive its draft")
	}

	request(http.MethodPost, fmt.Sprintf("v3/posts/%d/draft:discard", id), `{}`, http.StatusOK)
	if state := getDraft(); state.SavedAt != 0 {
		t.Fatalf("discard did not clear the draft: %v", state)
	}
	preview("# Unsaved draft", http.StatusOK)
	request(http.MethodPatch, fmt.Sprintf("v3/posts/%d", id), fmt.Sprintf(
		`{"post":{"modified":%d,"source_type":"markdown","source":%q},"update_mask":"source,sourceType"}`,
		post.Modified, draftSource), http.StatusOK)
	if state := getDraft(); state.SavedAt != 0 {
		t.Fatalf("manual save did not clear the draft: %v", state)
	}
}
