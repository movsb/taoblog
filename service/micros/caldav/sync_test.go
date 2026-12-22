package caldav

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/movsb/taoblog/setup/migration"
	"github.com/movsb/taorm"
)

type syncResult struct {
	Token string     `xml:"DAV: sync-token"`
	Items []syncItem `xml:"DAV: response"`
}
type syncItem struct {
	Href      string `xml:"DAV: href"`
	Status    string `xml:"DAV: status"`
	Propstats []struct {
		Status string `xml:"DAV: status"`
		Props  struct {
			ETag  string `xml:"DAV: getetag"`
			ICal  string `xml:"urn:ietf:params:xml:ns:caldav calendar-data"`
			Token string `xml:"DAV: sync-token"`
		} `xml:"DAV: prop"`
	} `xml:"DAV: propstat"`
}

func syncBody(token string) string {
	return `<D:sync-collection` + testNamespaces + `><D:sync-token>` + escape(token) + `</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/><C:calendar-data/></D:prop></D:sync-collection>`
}
func decodeSync(t *testing.T, body []byte) syncResult {
	t.Helper()
	var result syncResult
	if err := xml.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	return result
}
func synchronize(t *testing.T, h http.Handler, token string) syncResult {
	t.Helper()
	w := call(t, h, "REPORT", testCalendar, syncBody(token), 207)
	result := decodeSync(t, w.Body.Bytes())
	if result.Token == "" {
		t.Fatal("missing synchronization token")
	}
	return result
}
func currentToken(t *testing.T, h http.Handler) string {
	t.Helper()
	w := call(t, h, "PROPFIND", testCalendar, propfindBody(`<D:sync-token/>`), 207, "Depth", "0")
	result := decodeSync(t, w.Body.Bytes())
	if len(result.Items) != 1 || len(result.Items[0].Propstats) != 1 || result.Items[0].Propstats[0].Props.Token == "" {
		t.Fatal(w.Body.String())
	}
	return result.Items[0].Propstats[0].Props.Token
}
func historyCount(t *testing.T, db *taorm.DB) int {
	t.Helper()
	var count int
	if err := db.From(change{}).Count(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

// iPhone remindd 使用 Depth: 1 查询变更，再通过 calendar-multiget 取事项正文。
func TestAppleReminderSync(t *testing.T) {
	_, h := testService(t)
	createCalendar(t, h)
	appleSync := func(token string) syncResult {
		t.Helper()
		body := `<A:sync-collection xmlns:A="DAV:"><A:sync-token>` + escape(token) + `</A:sync-token><A:sync-level>1</A:sync-level><A:prop><A:getetag/><A:getcontenttype/></A:prop></A:sync-collection>`
		w := call(t, h, "REPORT", testCalendar, body, 207, "Depth", "1", "User-Agent", "iOS/27.2.1 (24B156) remindd/4080")
		return decodeSync(t, w.Body.Bytes())
	}
	call(t, h, "PUT", testCalendar+"old.ics", testICal("old", "已有事项"), 201)
	initial := appleSync("")
	if initial.Token == "" || len(initial.Items) != 1 {
		t.Fatal(initial)
	}
	data := testICal("mac", "Mac 新建事项")
	call(t, h, "PUT", testCalendar+"mac.ics", data, 201)
	changed := appleSync(initial.Token)
	if changed.Token == initial.Token || changed.Token == "" || len(changed.Items) != 1 || changed.Items[0].Href != testCalendar+"mac.ics" || len(changed.Items[0].Propstats) != 1 || changed.Items[0].Propstats[0].Props.ETag == "" {
		t.Fatal(changed)
	}
	body := `<C:calendar-multiget` + testNamespaces + `><D:prop><D:getetag/><C:calendar-data/></D:prop><D:href>` + escape(changed.Items[0].Href) + `</D:href></C:calendar-multiget>`
	w := call(t, h, "REPORT", testCalendar, body, 207, "Depth", "1")
	got := decodeSync(t, w.Body.Bytes())
	if len(got.Items) != 1 || len(got.Items[0].Propstats) != 1 || got.Items[0].Propstats[0].Props.ICal != data {
		t.Fatal(w.Body.String())
	}
	if unchanged := appleSync(changed.Token); len(unchanged.Items) != 0 || unchanged.Token != changed.Token {
		t.Fatal(unchanged)
	}
	call(t, h, "DELETE", testCalendar+"mac.ics", "", 204)
	deleted := appleSync(changed.Token)
	if len(deleted.Items) != 1 || deleted.Items[0].Href != testCalendar+"mac.ics" || deleted.Items[0].Status != "HTTP/1.1 404 Not Found" {
		t.Fatal(deleted)
	}
}

func TestIncrementalSync(t *testing.T) {
	db, h := testService(t)
	createCalendar(t, h)
	initial := synchronize(t, h, "")
	if len(initial.Items) != 0 || initial.Token != currentToken(t, h) {
		t.Fatal(initial)
	}
	call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "original"), 201)
	first := synchronize(t, h, initial.Token)
	if len(first.Items) != 1 || first.Items[0].Href != testCalendar+"a.ics" || first.Items[0].Status != "" {
		t.Fatal(first)
	}
	firstTag := first.Items[0].Propstats[0].Props.ETag
	call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "second"), 204)
	call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "third"), 204)
	call(t, h, "PUT", testCalendar+"b.ics", testICal("b", "deleted offline"), 201)
	call(t, h, "DELETE", testCalendar+"b.ics", "", 204)
	changed := synchronize(t, h, first.Token)
	if len(changed.Items) != 2 || changed.Token == first.Token {
		t.Fatal(changed)
	}
	a, b := changed.Items[0], changed.Items[1]
	if a.Href != testCalendar+"a.ics" || len(a.Propstats) != 1 || a.Propstats[0].Props.ETag == firstTag || !strings.Contains(a.Propstats[0].Props.ICal, "third") {
		t.Fatal(a)
	}
	if b.Href != testCalendar+"b.ics" || b.Status != "HTTP/1.1 404 Not Found" || len(b.Propstats) != 0 {
		t.Fatal(b)
	}
	unchanged := synchronize(t, h, changed.Token)
	if len(unchanged.Items) != 0 || unchanged.Token != changed.Token {
		t.Fatal(unchanged)
	}
	all := synchronize(t, h, "")
	if len(all.Items) != 1 || all.Items[0].Href != a.Href || all.Token != changed.Token {
		t.Fatal(all)
	}
	if count := historyCount(t, db); count != 5 {
		t.Fatalf("history count %d", count)
	}
	// 相同内容、冲突及非法资源都不能制造变更或推进同步 token。
	call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "third"), 204)
	call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "stale"), 412, "If-Match", firstTag)
	call(t, h, "PUT", testCalendar+"bad.ics", "invalid", 403)
	if currentToken(t, h) != changed.Token || historyCount(t, db) != 5 {
		t.Fatal("failed/unchanged write changed sync state")
	}
	// 删除并重建同名资源，以最新存在状态报告一次，UID 也可以换新。
	call(t, h, "DELETE", testCalendar+"a.ics", "", 204)
	call(t, h, "PUT", testCalendar+"a.ics", testICal("new-a", "recreated"), 201)
	recreated := synchronize(t, h, changed.Token)
	if len(recreated.Items) != 1 || recreated.Items[0].Status != "" || !strings.Contains(recreated.Items[0].Propstats[0].Props.ICal, "recreated") {
		t.Fatal(recreated)
	}
}

func TestSyncTokensAndLimits(t *testing.T) {
	db, h := testService(t)
	createCalendar(t, h)
	base := synchronize(t, h, "").Token
	for _, token := range []string{"invalid", base + "0", strings.TrimSuffix(base, ":1") + ":0"} {
		w := call(t, h, "REPORT", testCalendar, syncBody(token), 403)
		if !strings.Contains(w.Body.String(), "valid-sync-token") {
			t.Fatal(w.Body.String())
		}
	}
	other := testHome + "other/"
	call(t, h, "MKCALENDAR", other, "", 201)
	call(t, h, "REPORT", other, syncBody(base), 403)
	call(t, h, "REPORT", testPrefix+"calendars/3/other/", syncBody(base), 404)
	for _, name := range []string{"a", "b"} {
		call(t, h, "PUT", testCalendar+name+".ics", testICal(name, name), 201)
	}
	for _, token := range []string{"", base} {
		body := strings.Replace(syncBody(token), "</D:sync-collection>", `<D:limit><D:nresults>1</D:nresults></D:limit></D:sync-collection>`, 1)
		w := call(t, h, "REPORT", testCalendar, body, 507)
		if !strings.Contains(w.Body.String(), "number-of-matches-within-limits") || strings.Contains(w.Body.String(), "sync-token") {
			t.Fatal(w.Body.String())
		}
		body = strings.Replace(body, "<D:nresults>1", "<D:nresults>2", 1)
		call(t, h, "REPORT", testCalendar, body, 207)
	}
	call(t, h, "REPORT", testCalendar, strings.Replace(syncBody(base), ">1</D:sync-level>", ">infinite</D:sync-level>", 1), 207, "Depth", "0")
	call(t, h, "REPORT", testCalendar, syncBody(base), 207, "Depth", "1")
	call(t, h, "REPORT", testCalendar, syncBody(base), 400, "Depth", "infinity")
	for _, body := range []string{
		strings.Replace(syncBody(base), "<D:sync-level>1</D:sync-level>", "", 1),
		strings.Replace(syncBody(base), "<D:sync-level>1</D:sync-level>", "<D:sync-level>0</D:sync-level>", 1),
		strings.Replace(syncBody(base), "<D:sync-level>1</D:sync-level>", "<D:sync-level>1</D:sync-level><D:sync-token/>", 1),
		strings.Replace(syncBody(base), "</D:sync-collection>", "<D:limit><D:nresults>0</D:nresults></D:limit></D:sync-collection>", 1),
	} {
		call(t, h, "REPORT", testCalendar, body, 400)
	}
	call(t, h, "REPORT", testCalendar, strings.Replace(syncBody(base), "<C:calendar-data/>", `<C:calendar-data><C:expand start="20260101T000000Z" end="20270101T000000Z"/></C:calendar-data>`, 1), 403)
	w := call(t, h, "PROPFIND", testCalendar, `<D:propfind xmlns:D="DAV:"><D:allprop/></D:propfind>`, 207, "Depth", "0")
	if strings.Contains(w.Body.String(), "sync-token") {
		t.Fatal("allprop returned sync-token")
	}
	w = call(t, h, "PROPFIND", testCalendar, `<D:propfind xmlns:D="DAV:"><D:allprop/><D:include><D:sync-token/></D:include></D:propfind>`, 207, "Depth", "0")
	if !strings.Contains(w.Body.String(), base[:strings.LastIndexByte(base, ':')]) {
		t.Fatal(w.Body.String())
	}
	call(t, h, "DELETE", testCalendar, "", 204)
	if historyCount(t, db) != 0 {
		t.Fatal("collection deletion left history")
	}
	createCalendar(t, h)
	call(t, h, "REPORT", testCalendar, syncBody(base), 403)
	// 另一个数据库中相同 ID、相同路径的清单也不能接受此 token。
	_, otherHandler := testService(t)
	createCalendar(t, otherHandler)
	call(t, otherHandler, "REPORT", testCalendar, syncBody(base), 403)
}

func TestSyncHistoryRollback(t *testing.T) {
	db, h := testService(t)
	createCalendar(t, h)
	original := testICal("a", "original")
	call(t, h, "PUT", testCalendar+"a.ics", original, 201)
	token := currentToken(t, h)
	if _, err := db.Exec(`CREATE TRIGGER reject_sync_change BEFORE INSERT ON caldav_changes BEGIN SELECT RAISE(ABORT,'test sync history failure'); END`); err != nil {
		t.Fatal(err)
	}
	call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "must roll back"), 500)
	call(t, h, "DELETE", testCalendar+"a.ics", "", 500)
	if currentToken(t, h) != token || historyCount(t, db) != 1 {
		t.Fatal("sync state was partially committed")
	}
	w := call(t, h, "GET", testCalendar+"a.ics", "", 200)
	if w.Body.String() != original {
		t.Fatal("resource was partially committed")
	}
}

func TestSyncAfterDatabaseReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "posts.db")
	db := migration.InitPosts(path, false)
	h := testMux(taorm.NewDB(db))
	createCalendar(t, h)
	call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "a"), 201)
	token := synchronize(t, h, "").Token
	call(t, h, "DELETE", testCalendar+"a.ics", "", 204)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = migration.InitPosts(path, false)
	t.Cleanup(func() { db.Close() })
	result := synchronize(t, testMux(taorm.NewDB(db)), token)
	if len(result.Items) != 1 || result.Items[0].Status != "HTTP/1.1 404 Not Found" {
		t.Fatal(result)
	}
}

type syncSnapshotWriter struct {
	*httptest.ResponseRecorder
	BeforeHeader func()
}

func (w *syncSnapshotWriter) WriteHeader(code int) {
	if w.BeforeHeader != nil {
		callback := w.BeforeHeader
		w.BeforeHeader = nil
		callback()
	}
	w.ResponseRecorder.WriteHeader(code)
}

func TestSyncSnapshotBeforeConcurrentWrite(t *testing.T) {
	_, h := testService(t)
	createCalendar(t, h)
	base := synchronize(t, h, "").Token
	written := call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "snapshot"), 201)
	snapshotTag := written.Header().Get("ETag")
	// 在报告事务已提交、但响应尚未发送时写入：这次应返回旧快照，下一次必须看到新变更。
	w := &syncSnapshotWriter{ResponseRecorder: httptest.NewRecorder(), BeforeHeader: func() { call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "concurrent"), 204) }}
	r := httptest.NewRequest("REPORT", testCalendar, strings.NewReader(syncBody(base)))
	r.SetBasicAuth("2", "test-password")
	h.ServeHTTP(w, r)
	if w.Code != 207 {
		t.Fatal(w.Code, w.Body.String())
	}
	old := decodeSync(t, w.Body.Bytes())
	if len(old.Items) != 1 || old.Items[0].Propstats[0].Props.ETag != snapshotTag || old.Token == currentToken(t, h) {
		t.Fatal(old)
	}
	next := synchronize(t, h, old.Token)
	if len(next.Items) != 1 || !strings.Contains(next.Items[0].Propstats[0].Props.ICal, "concurrent") {
		t.Fatal("concurrent write was lost", next)
	}
}

func TestSyncIfConditions(t *testing.T) {
	_, h := testService(t)
	createCalendar(t, h)
	base := currentToken(t, h)
	condition := "<http://example.com" + testCalendar + "> (<" + base + ">)"
	call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "a"), 201, "If", condition)
	call(t, h, "PUT", testCalendar+"b.ics", testICal("b", "b"), 412, "If", condition)
	token := currentToken(t, h)
	call(t, h, "PROPFIND", testCalendar, propfindBody(`<D:sync-token/>`), 207, "Depth", "0", "If", "(<"+token+">)")
	call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "wrong resource token"), 412, "If", "(<"+token+">)")
	current := call(t, h, "GET", testCalendar+"a.ics", "", 200)
	tag := current.Header().Get("ETag")
	call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "etag condition"), 204, "If", "(["+tag+"]) (Not <urn:unknown>)")
	call(t, h, "DELETE", testCalendar+"a.ics", "", 412, "If", "(["+tag+"])")
	call(t, h, "PUT", testCalendar+"b.ics", testICal("b", "bad"), 400, "If", "()")
	call(t, h, "PUT", testCalendar+"b.ics", testICal("b", "bad"), 400, "If", "(<urn:bad>")
	call(t, h, "PUT", testCalendar+"b.ics", testICal("b", "bad"), 412, "If", "<http://other.example"+testCalendar+"> (Not <urn:bad>)")
}
