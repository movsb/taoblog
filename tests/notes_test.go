package e2e_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/protocols/go/proto"
)

func TestNotes(t *testing.T) {
	r := Serve(t.Context())
	get := func(path string, uid int64, want int) string {
		t.Helper()
		route, query, _ := strings.Cut(path, "?")
		req := utils.Must1(http.NewRequestWithContext(t.Context(), http.MethodGet, r.server.JoinPath(route), nil))
		req.URL.RawQuery = query
		if uid != 0 {
			r.addAuth(req, uid)
		}
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		rsp := utils.Must1(client.Do(req))
		defer rsp.Body.Close()
		body := string(utils.Must1(io.ReadAll(rsp.Body)))
		if rsp.StatusCode != want {
			t.Fatalf("%s: status %d, want %d: %s", path, rsp.StatusCode, want, body)
		}
		return body
	}
	get("admin/notes", 0, http.StatusFound)
	empty := get("admin/notes", r.user1ID, http.StatusOK)
	if !strings.Contains(empty, "开始记录你的想法") {
		t.Fatal("missing empty notebook")
	}
	post := utils.Must1(r.client.Blog.CreatePost(r.user1, &proto.Post{Type: "post", Status: "private", Source: "# Private note"}))
	draft := utils.Must1(r.client.Blog.CreateUntitledPost(r.user1, &proto.CreateUntitledPostRequest{Type: "markdown"})).Post
	page := utils.Must1(r.client.Blog.CreatePost(r.user1, &proto.Post{Type: "page", Slug: "test-page", Source: "# Page"}))
	tweet := utils.Must1(r.client.Blog.CreatePost(r.user1, &proto.Post{Type: "tweet", Source: "Tweet"}))
	other := utils.Must1(r.client.Blog.CreatePost(r.user2, &proto.Post{Type: "post", Status: "public", Source: "# Someone else's note"}))
	all := utils.Must1(r.client.Blog.ListPosts(r.user1, &proto.ListPostsRequest{Ownership: proto.Ownership_OwnershipMineAll, Kinds: []string{"post"}}))
	if len(all.Posts) != 2 {
		t.Fatalf("expected own article and draft only, got %v", all.Posts)
	}
	save := utils.Must1(http.NewRequestWithContext(t.Context(), http.MethodPatch, r.server.JoinPath(fmt.Sprintf("v3/posts/%d", draft.Id)), strings.NewReader(fmt.Sprintf(
		`{"post":{"id":%d,"modified":%d,"source":"# Autosaved note","source_type":"markdown"},"update_mask":"source,sourceType,modifiedTimezone"}`, draft.Id, draft.Modified))))
	save.Header.Set("Content-Type", "application/json")
	r.addAuth(save, r.user1ID)
	saved := utils.Must1(http.DefaultClient.Do(save))
	savedBody := string(utils.Must1(io.ReadAll(saved.Body)))
	saved.Body.Close()
	if saved.StatusCode != http.StatusOK {
		t.Fatalf("save failed: %d: %s", saved.StatusCode, savedBody)
	}
	current := utils.Must1(r.client.Blog.GetPost(r.user1, &proto.GetPostRequest{Id: int32(draft.Id)}))
	if current.Title != "Autosaved note" || current.Status != draft.Status || current.Category != draft.Category {
		t.Fatalf("autosave did not update the original while retaining settings: %v", current)
	}
	draft.Modified = current.Modified

	notebook := get(fmt.Sprintf("admin/notes?id=%d", draft.Id), r.user1ID, http.StatusOK)
	for _, text := range []string{"笔记本", "notes-sidebar", "Private note", "Autosaved note", `id="notes-edit-categories"`, `aria-label="分类管理"`, `id="notes-sort"`} {
		if !strings.Contains(notebook, text) {
			t.Fatalf("notebook missing %q", text)
		}
	}
	pane := get(fmt.Sprintf("admin/notes?id=%d&pane=1", draft.Id), r.user1ID, http.StatusOK)
	get(fmt.Sprintf("admin/notes?id=%d&pane=1", tweet.Id), r.user1ID, http.StatusOK)
	get(fmt.Sprintf("admin/notes?id=%d", tweet.Id), r.user1ID, http.StatusForbidden)
	if strings.Contains(pane, `id="notes-sidebar"`) || !strings.Contains(strings.ReplaceAll(pane, " ", ""), "TaoBlog.notebookPane=true;") || !strings.Contains(pane, "Autosaved note") {
		t.Fatal("editor pane must render independently without sidebar")
	}
	if strings.Contains(notebook, `id="open-save-dialog"`) {
		t.Fatal("notebook must not show save button")
	}
	if strings.Contains(notebook, "Someone else's note") {
		t.Fatal("another user's note leaked")
	}
	category := utils.Must1(r.client.Blog.CreateCategory(r.user1, &proto.Category{Name: "Notebook category"}))
	get(fmt.Sprintf("admin/notes?new=1&category=%d", category.Id), r.user1ID, http.StatusFound)
	inCategory := utils.Must1(r.client.Blog.ListPosts(r.user1, &proto.ListPostsRequest{Ownership: proto.Ownership_OwnershipMineAll, Categories: []int32{category.Id}}))
	if len(inCategory.Posts) != 1 || inCategory.Posts[0].Category != category.Id {
		t.Fatal("new note did not use the selected category")
	}
	get("admin/notes?new=1&category=invalid", r.user1ID, http.StatusBadRequest)
	if strings.Contains(notebook, `id="notes-category"`) {
		t.Fatal("notebook must not show the category selector")
	}
	move := utils.Must1(http.NewRequestWithContext(t.Context(), http.MethodPatch, r.server.JoinPath(fmt.Sprintf("v3/posts/%d", draft.Id)), strings.NewReader(fmt.Sprintf(
		`{"post":{"id":%d,"modified":%d,"category":%d},"update_mask":"modifiedTimezone","update_category":true}`, draft.Id, draft.Modified, category.Id))))
	move.Header.Set("Content-Type", "application/json")
	r.addAuth(move, r.user1ID)
	moved := utils.Must1(http.DefaultClient.Do(move))
	movedBody := string(utils.Must1(io.ReadAll(moved.Body)))
	moved.Body.Close()
	if moved.StatusCode != http.StatusOK {
		t.Fatalf("move failed: %d: %s", moved.StatusCode, movedBody)
	}
	retained := utils.Must1(r.client.Blog.GetPostDraft(r.user1, &proto.GetPostDraftRequest{PostId: int32(draft.Id)}))
	if retained.SavedAt != 0 {
		t.Fatal("notebook must not create temporary drafts")
	}
	get(fmt.Sprintf("admin/notes?id=%d", draft.Id), r.user1ID, http.StatusOK)
	get(fmt.Sprintf("admin/notes?id=%d", page.Id), r.user1ID, http.StatusForbidden)
	get(fmt.Sprintf("admin/notes?id=%d", other.Id), r.user1ID, http.StatusForbidden)
	get("admin/notes?id=invalid", r.user1ID, http.StatusBadRequest)
	editor := get(fmt.Sprintf("admin/editor?id=%d", post.Id), r.user1ID, http.StatusOK)
	if !strings.Contains(editor, `id="open-save-dialog"`) {
		t.Fatal("existing editor lost save button")
	}
	profile := get("admin/profile", r.user1ID, http.StatusOK)
	if !strings.Contains(profile, `href="notes"`) || !strings.Contains(profile, "文章管理") {
		t.Fatal("missing management entry")
	}
}
