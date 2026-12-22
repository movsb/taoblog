package caldav

import (
	"context"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/movsb/taoblog/modules/version"
	"github.com/movsb/taorm"
)

const maxBody = 512 << 10

type resource struct {
	Kind         string
	Path         string
	Principal    string
	Home         string
	CalendarName string
	Filename     string
	UserID       int64
}

func segmentOK(s string) bool {
	if s == "" || s == "." || s == ".." || len(s) > 255 {
		return false
	}
	return !strings.ContainsAny(s, "/\\\x00\r\n") && strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) < 0
}

func (s *Service) resolve(p string, id int64) (resource, bool) {
	idString := strconv.FormatInt(id, 10)
	t := resource{Kind: "root", Path: s.prefix, Principal: s.prefix + "principals/" + idString + "/", Home: s.prefix + "calendars/" + idString + "/", UserID: id}
	if p == strings.TrimSuffix(s.prefix, "/") || p == s.prefix {
		return t, true
	}
	if !strings.HasPrefix(p, s.prefix) {
		return t, false
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(p, s.prefix), "/"), "/")
	if len(parts) < 2 || parts[1] != idString {
		return t, false
	}
	if parts[0] == "principals" && len(parts) == 2 {
		t.Kind = "principal"
		t.Path = t.Principal
		return t, true
	}
	if parts[0] != "calendars" {
		return t, false
	}
	t.Kind = "home"
	t.Path = t.Home
	if len(parts) == 2 {
		return t, true
	}
	if !segmentOK(parts[2]) {
		return t, false
	}
	t.Kind = "calendar"
	t.CalendarName = parts[2]
	t.Path = t.Home + url.PathEscape(parts[2]) + "/"
	if len(parts) == 3 {
		return t, true
	}
	if len(parts) != 4 || !segmentOK(parts[3]) || !strings.HasSuffix(parts[3], ".ics") || strings.HasSuffix(p, "/") {
		return t, false
	}
	t.Kind = "object"
	t.Filename = parts[3]
	t.Path += url.PathEscape(parts[3])
	return t, true
}

type reply struct {
	Code   int
	Header http.Header
	Body   string
}

func statusReply(code int) reply { return reply{Code: code} }
func davError(code int, space, name string) reply {
	return reply{Code: code, Header: http.Header{"Content-Type": []string{"application/xml; charset=utf-8"}}, Body: `<?xml version="1.0" encoding="utf-8"?><D:error xmlns:D="DAV:">` + wrap(xml.Name{Space: space, Local: name}, "") + `</D:error>`}
}
func multi(body string) reply {
	return reply{Code: 207, Header: http.Header{"Content-Type": []string{"application/xml; charset=utf-8"}}, Body: `<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">` + body + `</D:multistatus>`}
}

func allow(kind string) string {
	switch kind {
	case "root", "principal", "home":
		return "OPTIONS, PROPFIND"
	case "calendar":
		return "OPTIONS, PROPFIND, PROPPATCH, MKCALENDAR, REPORT, DELETE"
	default:
		return "OPTIONS, PROPFIND, GET, HEAD, PUT, DELETE"
	}
}

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("DAV", "1, calendar-access")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "OPTIONS" && (r.URL.Path == s.prefix || r.URL.Path == strings.TrimSuffix(s.prefix, "/")) {
		w.Header().Set("Allow", allow("root"))
		w.WriteHeader(200)
		return
	}
	username, password, ok := r.BasicAuth()
	var id int64
	var err error
	if ok {
		id, err = s.auth(r.Context(), username, password)
	}
	if !ok || err != nil || id <= 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="TaoBlog CalDAV", charset="UTF-8"`)
		w.WriteHeader(401)
		return
	}
	t, ok := s.resolve(r.URL.Path, id)
	if !ok {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Allow", allow(t.Kind))
	if r.Method == "OPTIONS" {
		w.WriteHeader(200)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			w.WriteHeader(413)
		} else {
			w.WriteHeader(400)
		}
		return
	}
	var root *element
	if r.Method != "PUT" && len(body) > 0 {
		root, err = parseXML(body)
		if err != nil {
			w.WriteHeader(400)
			return
		}
	}
	// 查询和输出属性共享一个快照；提交成功前不向客户端发送成功响应。
	var res reply
	rollbackReply := errors.New("CalDAV 请求失败，回滚事务")
	err = s.db.TxCall(func(tx *taorm.DB) error {
		if err := r.Context().Err(); err != nil {
			return err
		}
		var err error
		res, err = s.dispatch(r, store{tx: tx}, t, root, body)
		if err != nil {
			return err
		}
		if res.Code >= 400 {
			return rollbackReply
		}
		return r.Context().Err()
	})
	if err != nil && !errors.Is(err, rollbackReply) {
		s.fail(w, err)
		return
	}
	if version.DevMode() {
		log.Printf("CalDAV %s %s → %d Depth=%q User-Agent=%q", r.Method, r.URL.Path, res.Code, r.Header.Get("Depth"), r.UserAgent())
	}
	for k, values := range res.Header {
		w.Header().Del(k)
		for _, value := range values {
			w.Header().Add(k, value)
		}
	}
	w.WriteHeader(res.Code)
	if r.Method != "HEAD" {
		io.WriteString(w, res.Body)
	}
}

func (s *Service) fail(w http.ResponseWriter, err error) {
	if !errors.Is(err, context.Canceled) {
		log.Printf("CalDAV 数据库操作失败：%v", err)
	}
	w.WriteHeader(500)
}

func etag(data string) string { return fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(data))) }

func tagMatches(value, tag string, weak bool) bool {
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "*" {
			return true
		}
		if weak {
			part = strings.TrimPrefix(part, "W/")
		}
		if tag != "" && part == tag {
			return true
		}
	}
	return false
}
func conditions(r *http.Request, exists bool, tag string) int {
	if h := r.Header.Get("If-Match"); h != "" && (!exists || !tagMatches(h, tag, false)) {
		return 412
	}
	if h := r.Header.Get("If-None-Match"); h != "" && exists && tagMatches(h, tag, true) {
		if r.Method == "GET" || r.Method == "HEAD" {
			return 304
		}
		return 412
	}
	return 0
}

func (s *Service) dispatch(r *http.Request, db store, t resource, root *element, body []byte) (reply, error) {
	var c *calendar
	var o *object
	var err error
	if t.Kind == "calendar" || t.Kind == "object" {
		c, err = db.getCalendar(t.UserID, t.CalendarName)
		if err != nil {
			return reply{}, err
		}
		if c != nil && t.Kind == "object" {
			o, err = db.getObject(c, t.Filename)
			if err != nil {
				return reply{}, err
			}
		}
	}
	exists := t.Kind != "calendar" && t.Kind != "object" || t.Kind == "calendar" && c != nil || t.Kind == "object" && o != nil
	tag := ""
	if o != nil {
		tag = o.ETag
	}
	if code := conditions(r, exists, tag); code != 0 {
		res := statusReply(code)
		if tag != "" {
			res.Header = http.Header{"ETag": []string{tag}}
		}
		return res, nil
	}
	if !exists && r.Method != "PUT" && r.Method != "MKCALENDAR" {
		return statusReply(404), nil
	}
	if code, err := s.ifConditions(r, db, t); err != nil {
		return reply{}, err
	} else if code != 0 {
		return statusReply(code), nil
	}
	switch r.Method {
	case "PROPFIND":
		if root != nil && root.Name != (xml.Name{Space: dav, Local: "propfind"}) {
			return statusReply(400), nil
		}
		q, err := requestedProps(root, true)
		if err != nil {
			return statusReply(400), nil
		}
		return s.propfind(r, db, t, c, o, q)
	case "REPORT":
		if t.Kind != "calendar" {
			return statusReply(405), nil
		}
		return s.report(r, db, t, c, root)
	case "GET", "HEAD":
		if o == nil {
			return statusReply(405), nil
		}
		return reply{Code: 200, Header: http.Header{"Content-Type": []string{"text/calendar; charset=utf-8"}, "ETag": []string{o.ETag}, "Content-Length": []string{strconv.Itoa(len(o.ICal))}}, Body: o.ICal}, nil
	case "MKCALENDAR", "PROPPATCH":
		if t.Kind != "calendar" {
			return statusReply(405), nil
		}
		if r.Method == "MKCALENDAR" && exists {
			return statusReply(403), nil
		}
		return s.patch(db, t, c, root, r.Method == "MKCALENDAR")
	case "PUT":
		if t.Kind != "object" {
			return statusReply(405), nil
		}
		if c == nil {
			return statusReply(409), nil
		}
		uid, err := validateICal(string(body))
		if err != nil {
			return davError(403, cal, "valid-calendar-data"), nil
		}
		if o != nil && o.UID != uid {
			return davError(403, cal, "no-uid-conflict"), nil
		}
		var other string
		err = db.tx.From(object{}).Select(`filename`).Where(`calendar_id=? AND uid=? AND filename<>?`, c.ID, uid, t.Filename).Find(&other)
		if err == nil {
			return davError(403, cal, "no-uid-conflict"), nil
		}
		if !taorm.IsNotFoundError(err) {
			return reply{}, err
		}
		next := &object{Filename: t.Filename, UID: uid, ICal: string(body), ETag: etag(string(body))}
		if o != nil {
			next.ID = o.ID
		}
		if o == nil || o.ICal != next.ICal {
			if err := db.put(c, next); err != nil {
				return reply{}, err
			}
		}
		code := 204
		if o == nil {
			code = 201
		}
		return reply{Code: code, Header: http.Header{"ETag": []string{next.ETag}}}, nil
	case "DELETE":
		if t.Kind != "calendar" && t.Kind != "object" {
			return statusReply(405), nil
		}
		if err := db.delete(c, o); err != nil {
			return reply{}, err
		}
		return statusReply(204), nil
	default:
		return statusReply(405), nil
	}
}
