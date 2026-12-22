package caldav

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/movsb/taoblog/setup/migration"
	"github.com/movsb/taorm"
)

const testPrefix = "/v3/dav/"
const testHome = testPrefix + "calendars/2/"
const testCalendar = testHome + "A1B2-C3D4/"
const testNamespaces = ` xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:A="http://apple.com/ns/ical/"`

func testService(t *testing.T) (*taorm.DB, *http.ServeMux) {
	t.Helper()
	db := migration.InitPosts(filepath.Join(t.TempDir(), "posts.db"), false)
	t.Cleanup(func() { db.Close() })
	tdb := taorm.NewDB(db)
	return tdb, testMux(tdb)
}
func testMux(db *taorm.DB) *http.ServeMux {
	s := New(db, testPrefix, func(ctx context.Context, name, password string) (int64, error) {
		if password == "test-password" {
			if name == "2" {
				return 2, nil
			}
			if name == "3" {
				return 3, nil
			}
		}
		return 0, fmt.Errorf("凭证错误")
	})
	mux := http.NewServeMux()
	s.Register(mux)
	// 模拟 roots 与 v3 API 路由，确认具体路由优先且其他根文件继续可用。
	mux.HandleFunc("/.well-known/", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "root-file") })
	mux.HandleFunc("/v3/", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(418) })
	return mux
}
func call(t *testing.T, h http.Handler, method, p, body string, code int, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, p, strings.NewReader(body))
	r.SetBasicAuth("2", "test-password")
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != code {
		t.Fatalf("%s %s: status=%d want=%d body=%s", method, p, w.Code, code, w.Body.String())
	}
	if strings.Contains(w.Header().Get("Content-Type"), "xml") {
		d := xml.NewDecoder(strings.NewReader(w.Body.String()))
		for {
			_, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("invalid response XML: %v\n%s", err, w.Body.String())
			}
		}
	}
	return w
}
func createCalendar(t *testing.T, h http.Handler) {
	t.Helper()
	call(t, h, "MKCALENDAR", testCalendar, `<C:mkcalendar`+testNamespaces+`><D:set><D:prop><D:displayname>生活</D:displayname><D:resourcetype><D:collection/><C:calendar/></D:resourcetype><C:supported-calendar-component-set><C:comp name="VTODO"/></C:supported-calendar-component-set><A:calendar-color>#112233FF</A:calendar-color><C:calendar-timezone>BEGIN:VTIMEZONE</C:calendar-timezone><X:metadata xmlns:X="urn:test"><X:value key="a">one &amp; two</X:value></X:metadata></D:prop></D:set></C:mkcalendar>`, 201)
}
func testICal(uid, summary string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VTODO\r\nUID:" + uid + "\r\nDTSTAMP:20261222T020000Z\r\nSUMMARY:" + summary + "\r\nSTATUS:NEEDS-ACTION\r\nX-APPLE-SORT-ORDER:42\r\nBEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT15M\r\nDESCRIPTION:提醒\r\nEND:VALARM\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
}
func propfindBody(names string) string {
	return `<D:propfind` + testNamespaces + `><D:prop>` + names + `</D:prop></D:propfind>`
}
func ctag(t *testing.T, h http.Handler) string {
	t.Helper()
	w := call(t, h, "PROPFIND", testCalendar, propfindBody(`<S:getctag xmlns:S="http://calendarserver.org/ns/"/>`), 207, "Depth", "0")
	n, _ := parseXML(w.Body.Bytes())
	return n.child(dav, "response").child(dav, "propstat").child(dav, "prop").child(cs, "getctag").text()
}

func TestDiscoveryAndIsolation(t *testing.T) {
	_, h := testService(t)
	w := call(t, h, "PROPFIND", "/.well-known/caldav", "", 301)
	if w.Header().Get("Location") != testPrefix {
		t.Fatal(w.Header())
	}
	call(t, h, "GET", "/.well-known/security.txt", "", 200)
	r := httptest.NewRequest("PROPFIND", testPrefix, nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 || w.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("missing challenge: %v", w)
	}
	call(t, h, "OPTIONS", testPrefix, "", 200)
	w = call(t, h, "PROPFIND", strings.TrimSuffix(testPrefix, "/"), propfindBody(`<D:current-user-principal/>`), 207, "Depth", "0")
	if !strings.Contains(w.Body.String(), testPrefix+"principals/2/") {
		t.Fatal(w.Body.String())
	}
	w = call(t, h, "PROPFIND", testPrefix+"principals/2", propfindBody(`<C:calendar-home-set/>`), 207, "Depth", "0")
	if !strings.Contains(w.Body.String(), testHome) {
		t.Fatal(w.Body.String())
	}
	createCalendar(t, h)
	w = call(t, h, "PROPFIND", testHome, propfindBody(`<D:resourcetype/><D:displayname/>`), 207, "Depth", "0")
	if strings.Contains(w.Body.String(), "生活") || strings.Contains(w.Body.String(), "<C:calendar/>") {
		t.Fatal("home returned calendar child at Depth 0")
	}
	w = call(t, h, "PROPFIND", testHome, propfindBody(`<D:resourcetype/><D:displayname/>`), 207, "Depth", "1")
	if !strings.Contains(w.Body.String(), "生活") || strings.Count(w.Body.String(), "<D:response>") != 2 {
		t.Fatal(w.Body.String())
	}
	call(t, h, "PROPFIND", testHome, ``, 403)
	call(t, h, "PROPFIND", testPrefix+"calendars/3/", "", 404, "Depth", "1")
	r = httptest.NewRequest("PROPFIND", testCalendar, nil)
	r.SetBasicAuth("3", "test-password")
	r.Header.Set("Depth", "0")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal("cross-user access", w.Code)
	}
	for _, p := range []string{testHome + "../", testHome + "a%2Fb/", testCalendar + "item.ics/"} {
		// ServeMux 清理 .. 的行为另有重定向，此处直接检查服务解析器。
		u := httptest.NewRequest("GET", p, nil).URL
		if _, ok := (&Service{prefix: testPrefix}).resolve(u.Path, 2); ok {
			t.Fatalf("accepted path %s", p)
		}
	}
}

func TestObjectsPersistenceAndFullSync(t *testing.T) {
	db, h := testService(t)
	createCalendar(t, h)
	before := ctag(t, h)
	data := testICal("milk", "买牛奶")
	w := call(t, h, "PUT", testCalendar+"milk.ics", data, 201, "If-None-Match", "*")
	tag := w.Header().Get("ETag")
	if tag == "" || before == ctag(t, h) {
		t.Fatal("missing ETag/ctag change")
	}
	h = testMux(db) // 重建服务，不能依赖内存状态。
	w = call(t, h, "GET", testCalendar+"milk.ics", "", 200)
	if w.Body.String() != data || w.Header().Get("ETag") != tag {
		t.Fatal("ICS bytes were not preserved")
	}
	call(t, h, "HEAD", testCalendar+"milk.ics", "", 200)
	call(t, h, "GET", testCalendar+"milk.ics", "", 304, "If-None-Match", "W/"+tag)
	call(t, h, "PUT", testCalendar+"milk.ics", data, 412, "If-None-Match", "*")
	call(t, h, "PUT", testCalendar+"other.ics", data, 403)
	call(t, h, "PUT", testCalendar+"milk.ics", testICal("changed", "改 UID"), 403)
	call(t, h, "PUT", testCalendar+"bad.ics", strings.ReplaceAll(data, "VTODO", "VEVENT"), 403)
	call(t, h, "PUT", testCalendar+"bad.ics", strings.TrimSuffix(data, "END:VCALENDAR\r\n"), 403)
	call(t, h, "PUT", testHome+"absent/item.ics", data, 409)
	call(t, h, "PUT", testCalendar+"milk.ics", data, 412, "If-Match", `"stale"`)
	call(t, h, "PUT", testCalendar+"milk.ics", data, 204, "If-Match", `"other", `+tag)
	w = call(t, h, "PROPFIND", testCalendar, propfindBody(`<D:getetag/>`), 207, "Depth", "1")
	if !strings.Contains(w.Body.String(), "milk.ics") {
		t.Fatal(w.Body.String())
	}
	before = ctag(t, h)
	call(t, h, "DELETE", testCalendar+"milk.ics", "", 204, "If-Match", tag)
	if before == ctag(t, h) {
		t.Fatal("delete did not change ctag")
	}
	w = call(t, h, "PROPFIND", testCalendar, propfindBody(`<D:getetag/>`), 207, "Depth", "1")
	if strings.Contains(w.Body.String(), "milk.ics") {
		t.Fatal("deleted object still enumerated")
	}
	call(t, h, "DELETE", testCalendar, "", 204)
	var count int
	if err := db.From(object{}).Count(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	createCalendar(t, h)
	if before == ctag(t, h) {
		t.Fatal("recreated collection reused ctag")
	}
}

func TestAtomicProperties(t *testing.T) {
	db, h := testService(t)
	createCalendar(t, h)
	w := call(t, h, "PROPFIND", testCalendar, propfindBody(`<A:calendar-color/><C:calendar-timezone/><X:metadata xmlns:X="urn:test"/><D:sync-token/><D:supported-report-set/>`), 207, "Depth", "0")
	if !strings.Contains(w.Body.String(), "sync-collection") {
		t.Fatal("incremental sync not advertised")
	}
	n, err := parseXML(w.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	p := n.child(dav, "response").child(dav, "propstat").child(dav, "prop")
	metadata := p.child("urn:test", "metadata")
	if metadata == nil || metadata.child("urn:test", "value").text() != "one & two" {
		t.Fatal(w.Body.String())
	}
	patch := `<D:propertyupdate` + testNamespaces + `><D:set><D:prop><D:displayname>日常</D:displayname></D:prop></D:set><D:remove><D:prop><A:calendar-color/></D:prop></D:remove></D:propertyupdate>`
	call(t, h, "PROPPATCH", testCalendar, patch, 207)
	var saved calendar
	if err := db.Find(&saved); err != nil {
		t.Fatal(err)
	}
	if saved.DisplayName != "日常" || strings.Contains(fmt.Sprint(saved.Properties), "calendar-color") {
		t.Fatal(saved)
	}
	patch = `<D:propertyupdate` + testNamespaces + `><D:set><D:prop><D:displayname>不该保存</D:displayname><D:getetag>forbidden</D:getetag></D:prop></D:set></D:propertyupdate>`
	w = call(t, h, "PROPPATCH", testCalendar, patch, 207)
	if !strings.Contains(w.Body.String(), "424 Failed Dependency") || !strings.Contains(w.Body.String(), "403 Forbidden") {
		t.Fatal(w.Body.String())
	}
	if err := db.Find(&saved); err != nil {
		t.Fatal(err)
	}
	if saved.DisplayName != "日常" {
		t.Fatal("partial PROPPATCH committed")
	}
	call(t, h, "PROPPATCH", testCalendar, `<D:propertyupdate xmlns:D="DAV:"><D:set><D:prop><D:displayname>broken`, 400)
	call(t, h, "PUT", testCalendar+"large.ics", strings.Repeat("x", maxBody+1), 413)
}

func TestConcurrentETag(t *testing.T) {
	_, h := testService(t)
	createCalendar(t, h)
	w := call(t, h, "PUT", testCalendar+"a.ics", testICal("a", "original"), 201)
	tag := w.Header().Get("ETag")
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, title := range []string{"one", "two"} {
		wg.Go(func() {
			r := httptest.NewRequest("PUT", testCalendar+"a.ics", strings.NewReader(testICal("a", title)))
			r.SetBasicAuth("2", "test-password")
			r.Header.Set("If-Match", tag)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			codes <- w.Code
		})
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	if counts[204] != 1 || counts[412] != 1 {
		t.Fatal(counts)
	}
}

func TestCalendarPropertyIsolation(t *testing.T) {
	_, h := testService(t)
	for _, name := range []string{"first", "second"} {
		body := `<C:mkcalendar` + testNamespaces + `><D:set><D:prop><A:calendar-color>` + name + `</A:calendar-color></D:prop></D:set></C:mkcalendar>`
		call(t, h, "MKCALENDAR", testHome+name+"/", body, 201)
	}
	w := call(t, h, "PROPFIND", testHome, propfindBody(`<A:calendar-color/>`), 207, "Depth", "1")
	var result struct {
		Items []struct {
			Href      string `xml:"DAV: href"`
			Propstats []struct {
				Props struct {
					Color string `xml:"http://apple.com/ns/ical/ calendar-color"`
				} `xml:"DAV: prop"`
			} `xml:"DAV: propstat"`
		} `xml:"DAV: response"`
	}
	if err := xml.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	colors := map[string]string{}
	for _, item := range result.Items {
		for _, stats := range item.Propstats {
			if stats.Props.Color != "" {
				colors[item.Href] = stats.Props.Color
			}
		}
	}
	if colors[testHome+"first/"] != "first" || colors[testHome+"second/"] != "second" {
		t.Fatal(colors)
	}
}

func TestReportsAndRecurrence(t *testing.T) {
	_, h := testService(t)
	createCalendar(t, h)
	data := testICal("a", "重复提醒")
	exception := "BEGIN:VTODO\r\nUID:a\r\nDTSTAMP:20261222T020000Z\r\nRECURRENCE-ID:20261223T100000Z\r\nSUMMARY:例外\r\nEND:VTODO\r\n"
	data = strings.Replace(data, "END:VCALENDAR", exception+"END:VCALENDAR", 1)
	call(t, h, "PUT", testCalendar+"a.ics", data, 201)
	multiget := `<C:calendar-multiget` + testNamespaces + `><D:prop><D:getetag/><C:calendar-data/></D:prop><D:href>` + testCalendar + `a.ics</D:href><D:href>` + testCalendar + `missing.ics</D:href></C:calendar-multiget>`
	w := call(t, h, "REPORT", testCalendar, multiget, 207)
	if !strings.Contains(w.Body.String(), "404 Not Found") || !strings.Contains(w.Body.String(), "RECURRENCE-ID") {
		t.Fatal(w.Body.String())
	}
	query := func(filter string) string {
		return `<C:calendar-query` + testNamespaces + `><D:prop><D:getetag/><C:calendar-data/></D:prop><C:filter><C:comp-filter name="VCALENDAR">` + filter + `</C:comp-filter></C:filter></C:calendar-query>`
	}
	w = call(t, h, "REPORT", testCalendar, query(`<C:comp-filter name="VTODO"/>`), 207)
	if !strings.Contains(w.Body.String(), "a.ics") {
		t.Fatal(w.Body.String())
	}
	w = call(t, h, "REPORT", testCalendar, query(`<C:comp-filter name="VEVENT"/>`), 207)
	if strings.Contains(w.Body.String(), "a.ics") {
		t.Fatal(w.Body.String())
	}
	w = call(t, h, "REPORT", testCalendar, query(`<C:comp-filter name="VTODO"><C:prop-filter name="STATUS"><C:text-match>needs-action</C:text-match></C:prop-filter></C:comp-filter>`), 207)
	if !strings.Contains(w.Body.String(), "a.ics") {
		t.Fatal(w.Body.String())
	}
	call(t, h, "REPORT", testCalendar, query(`<C:comp-filter name="VTODO"><C:time-range start="20261222T000000Z"/></C:comp-filter>`), 403)
	call(t, h, "REPORT", testCalendar, query(`<C:comp-filter name="VTODO" test="anyof"/>`), 403)
	call(t, h, "REPORT", testCalendar, `<D:sync-collection xmlns:D="DAV:"><D:sync-token/></D:sync-collection>`, 400)
	call(t, h, "REPORT", testCalendar, strings.Replace(multiget, testCalendar+"a.ics", testPrefix+"calendars/3/secret/a.ics", 1), 403)
}
