package caldav

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (c *calendar) syncToken() string {
	return fmt.Sprintf("urn:taoblog:caldav:%s:%d", c.SyncID, c.Revision)
}

func (c *calendar) syncRevision(token string) (int64, bool) {
	prefix := "urn:taoblog:caldav:" + c.SyncID + ":"
	if !strings.HasPrefix(token, prefix) {
		return 0, false
	}
	number := strings.TrimPrefix(token, prefix)
	rev, err := strconv.ParseInt(number, 10, 64)
	return rev, err == nil && rev >= 1 && rev <= c.Revision && strconv.FormatInt(rev, 10) == number
}

type syncRequest struct {
	Token string
	Limit int64 // 0 表示客户端未指定上限。
	Props propRequest
}

func parseSyncRequest(root *element) (syncRequest, error) {
	var q syncRequest
	counts := map[string]int{}
	for _, child := range root.children() {
		if child.Name.Space != dav {
			return q, fmt.Errorf("未知同步元素")
		}
		counts[child.Name.Local]++
		if counts[child.Name.Local] > 1 {
			return q, fmt.Errorf("重复同步元素")
		}
		switch child.Name.Local {
		case "sync-token", "sync-level":
			if len(child.children()) != 0 {
				return q, fmt.Errorf("同步元素需要文本")
			}
			text := strings.TrimSpace(child.text())
			if child.Name.Local == "sync-token" {
				q.Token = text
			} else if text != "1" && text != "infinite" {
				return q, fmt.Errorf("无效 sync-level")
			}
		case "prop":
			for _, p := range child.children() {
				q.Props.Names = append(q.Props.Names, p.Name)
			}
		case "limit":
			children := child.children()
			if len(children) != 1 || children[0].Name != (xml.Name{Space: dav, Local: "nresults"}) || len(children[0].children()) != 0 {
				return q, fmt.Errorf("无效结果上限")
			}
			n, err := strconv.ParseInt(strings.TrimSpace(children[0].text()), 10, 64)
			if err != nil || n <= 0 {
				return q, fmt.Errorf("无效结果上限")
			}
			q.Limit = n
		default:
			return q, fmt.Errorf("未知同步元素")
		}
	}
	if counts["sync-token"] != 1 || counts["sync-level"] != 1 || counts["prop"] != 1 {
		return q, fmt.Errorf("缺少同步元素")
	}
	return q, nil
}

func validDataProps(root *element) bool {
	prop := root.child(dav, "prop")
	if prop == nil {
		return true
	}
	for _, p := range prop.children() {
		if p.Name != (xml.Name{Space: cal, Local: "calendar-data"}) {
			continue
		}
		if !onlyAttrs(p, "content-type", "version") || len(p.children()) != 0 || p.attr("content-type") != "" && p.attr("content-type") != "text/calendar" || p.attr("version") != "" && p.attr("version") != "2.0" {
			return false
		}
	}
	return true
}

func (s *Service) syncCollection(r *http.Request, db store, t resource, c *calendar, root *element) (reply, error) {
	// RFC 6578 使用 Depth: 0；Apple remindd 实际发送 Depth: 1。
	// 兼容该请求，同步范围仍由 sync-level 决定，不向其他清单递归。
	if depth := r.Header.Get("Depth"); depth != "" && depth != "0" && depth != "1" {
		return statusReply(400), nil
	}
	q, err := parseSyncRequest(root)
	if err != nil {
		return statusReply(400), nil
	}
	if !validDataProps(root) {
		return davError(403, cal, "supported-calendar-data"), nil
	}
	var changes []change
	if q.Token == "" {
		objects, err := db.objects(c)
		if err != nil {
			return reply{}, err
		}
		// 首次同步只列出现存成员；旧删除记录不属于初始快照。
		if q.Limit > 0 && int64(len(objects)) > q.Limit {
			return davError(507, dav, "number-of-matches-within-limits"), nil
		}
		var out strings.Builder
		for _, o := range objects {
			out.WriteString(s.syncResponse(t, c, &o, q.Props))
		}
		return multi(out.String() + wrap(xml.Name{Space: dav, Local: "sync-token"}, escape(c.syncToken()))), nil
	}
	after, ok := c.syncRevision(q.Token)
	if !ok {
		return davError(403, dav, "valid-sync-token"), nil
	}
	changes, err = db.changes(c, after)
	if err != nil {
		return reply{}, err
	}
	if q.Limit > 0 && int64(len(changes)) > q.Limit {
		return davError(507, dav, "number-of-matches-within-limits"), nil
	}
	var out strings.Builder
	for _, ch := range changes {
		if ch.Deleted {
			out.WriteString(missing(t.Path + url.PathEscape(ch.Filename)))
			continue
		}
		o, err := db.getObject(c, ch.Filename)
		if err != nil {
			return reply{}, err
		}
		if o == nil {
			return reply{}, fmt.Errorf("同步历史缺少对应资源：%s", ch.Filename)
		}
		out.WriteString(s.syncResponse(t, c, o, q.Props))
	}
	// c、变更记录、资源数据均由 dispatch 打开的同一事务快照读取。
	return multi(out.String() + wrap(xml.Name{Space: dav, Local: "sync-token"}, escape(c.syncToken()))), nil
}

func (s *Service) syncResponse(t resource, c *calendar, o *object, q propRequest) string {
	child := t
	child.Kind = "object"
	child.Filename = o.Filename
	child.Path = t.Path + url.PathEscape(o.Filename)
	return s.response(child, c, o, q, true)
}
