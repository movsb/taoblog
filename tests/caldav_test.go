package e2e_test

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/movsb/taoblog/cmd/server"
)

// 经过真实 Server 路由和认证中间件，确保 Basic Auth 不被 v3 网关吞掉。
func TestCalDAVAccount(t *testing.T) {
	r := Serve(t.Context(), WithServerOptions(server.WithCalDAV()))
	request := func(method, p, body string, want int) string {
		t.Helper()
		req, err := http.NewRequest(method, r.server.JoinPath(p), strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth(fmt.Sprint(r.user1ID), r.user1Password)
		req.Header.Set("Depth", "0")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s %s: %d %s", method, p, res.StatusCode, data)
		}
		return string(data)
	}
	root := request("PROPFIND", "/v3/dav/", `<D:propfind xmlns:D="DAV:"><D:prop><D:current-user-principal/></D:prop></D:propfind>`, 207)
	if !strings.Contains(root, fmt.Sprintf("/v3/dav/principals/%d/", r.user1ID)) {
		t.Fatal(root)
	}
	profile := caldavProfile(t, r)
	if !strings.Contains(profile, `id="caldav-heading"`) || !strings.Contains(profile, `/v3/dav/`) || !strings.Contains(profile, fmt.Sprintf(`id="caldav-username" type="text" value="%d"`, r.user1ID)) {
		t.Fatal("missing personalized iPhone connection guide")
	}
	if strings.Contains(profile, r.user1Password) {
		t.Fatal("profile exposed login password")
	}
	calendar := fmt.Sprintf("/v3/dav/calendars/%d/client-generated-id/", r.user1ID)
	request("MKCALENDAR", calendar, `<C:mkcalendar xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:D="DAV:"><D:set><D:prop><D:displayname>手机清单</D:displayname></D:prop></D:set></C:mkcalendar>`, 201)
	syncRequest := func(token string) string {
		return `<D:sync-collection xmlns:D="DAV:"><D:sync-token>` + token + `</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`
	}
	getToken := func(body string) string {
		t.Helper()
		var result struct {
			Token string `xml:"DAV: sync-token"`
		}
		if err := xml.Unmarshal([]byte(body), &result); err != nil || result.Token == "" {
			t.Fatalf("missing sync-token: %s (%v)", body, err)
		}
		return result.Token
	}
	token := getToken(request("REPORT", calendar, syncRequest(""), 207))
	data := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VTODO\r\nUID:test-1\r\nDTSTAMP:20261222T020000Z\r\nSUMMARY:测试\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
	request("PUT", calendar+"task.ics", data, 201)
	if got := request("GET", calendar+"task.ics", "", 200); got != data {
		t.Fatal(got)
	}
	changes := request("REPORT", calendar, syncRequest(token), 207)
	if !strings.Contains(changes, calendar+"task.ics") || strings.Count(changes, "<D:response>") != 1 {
		t.Fatal(changes)
	}
	token = getToken(changes)
	request("DELETE", calendar+"task.ics", "", 204)
	changes = request("REPORT", calendar, syncRequest(token), 207)
	if !strings.Contains(changes, "404 Not Found") || !strings.Contains(changes, calendar+"task.ics") {
		t.Fatal(changes)
	}
	request("PROPFIND", fmt.Sprintf("/v3/dav/calendars/%d/", r.user2ID), "", 404)
	request("DELETE", calendar, "", 204)
}

func TestCalDAVDisabledByDefault(t *testing.T) {
	r := Serve(t.Context())
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, path := range []string{`/v3/dav/`, `/.well-known/caldav`} {
		req, err := http.NewRequest(`OPTIONS`, r.server.JoinPath(path), nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.Header.Get(`DAV`) != `` || res.Header.Get(`Location`) == `/v3/dav/` {
			t.Fatalf(`CalDAV is enabled without WithCalDAV: %s %v`, path, res.Header)
		}
	}
	if strings.Contains(caldavProfile(t, r), `id="caldav-heading"`) {
		t.Fatal("connection guide shown with CalDAV disabled")
	}
}

func caldavProfile(t *testing.T, r *R) string {
	t.Helper()
	req, err := http.NewRequest("GET", r.server.JoinPath("admin/profile"), nil)
	if err != nil {
		t.Fatal(err)
	}
	r.addAuth(req, r.user1ID)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("profile: %d %s", res.StatusCode, body)
	}
	return string(body)
}
