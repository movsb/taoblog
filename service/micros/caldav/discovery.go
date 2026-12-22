package caldav

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

func propertyStatus(body string, code int) string {
	if body == "" {
		return ""
	}
	return fmt.Sprintf("<D:propstat><D:prop>%s</D:prop><D:status>HTTP/1.1 %d %s</D:status></D:propstat>", body, code, http.StatusText(code))
}
func missing(p string) string {
	return "<D:response>" + href(p) + "<D:status>HTTP/1.1 404 Not Found</D:status></D:response>"
}

func (s *Service) properties(t resource, c *calendar, o *object, includeData bool) map[xml.Name]string {
	m := map[xml.Name]string{}
	put := func(space, name, value string) { m[xml.Name{Space: space, Local: name}] = value }
	put(dav, "current-user-principal", href(t.Principal))
	put(dav, "owner", href(t.Principal))
	put(dav, "current-user-privilege-set", `<D:privilege><D:read/></D:privilege><D:privilege><D:write/></D:privilege>`)
	put(dav, "displayname", escape("提醒事项"))
	switch t.Kind {
	case "root":
		put(dav, "resourcetype", `<D:collection/>`)
		put(cal, "calendar-home-set", href(t.Home))
	case "principal":
		put(dav, "resourcetype", `<D:principal/>`)
		put(dav, "principal-URL", href(t.Principal))
		put(cal, "calendar-home-set", href(t.Home))
	case "home":
		put(dav, "resourcetype", `<D:collection/>`)
		put(cal, "calendar-home-set", href(t.Home))
	case "calendar":
		put(dav, "resourcetype", `<D:collection/><C:calendar/>`)
		put(dav, "displayname", escape(c.DisplayName))
		put(cal, "supported-calendar-component-set", `<C:comp name="VTODO"/>`)
		put(cal, "supported-calendar-data", `<C:calendar-data content-type="text/calendar" version="2.0"/>`)
		put(cal, "max-resource-size", fmt.Sprint(maxBody))
		put(cs, "getctag", fmt.Sprintf("%d-%d", c.ID, c.Revision))
		put(dav, "sync-token", escape(c.syncToken()))
		put(dav, "supported-report-set", `<D:supported-report><D:report><C:calendar-query/></D:report></D:supported-report><D:supported-report><D:report><C:calendar-multiget/></D:report></D:supported-report><D:supported-report><D:report><D:sync-collection/></D:report></D:supported-report>`)
		for _, p := range c.Properties {
			if _, exists := m[p.key()]; !exists {
				m[p.key()] = p.ValueXML
			}
		}
	case "object":
		put(dav, "resourcetype", "")
		put(dav, "displayname", escape(o.Filename))
		put(dav, "getetag", o.ETag)
		put(dav, "getcontenttype", "text/calendar; charset=utf-8")
		put(dav, "getcontentlength", fmt.Sprint(len(o.ICal)))
		if includeData {
			put(cal, "calendar-data", escape(o.ICal))
		}
	}
	return m
}

func (s *Service) response(t resource, c *calendar, o *object, q propRequest, includeData bool) string {
	m := s.properties(t, c, o, includeData)
	names := append([]xml.Name(nil), q.Names...)
	if q.All || q.NamesOnly {
		for k := range m {
			// RFC 6578：allprop 不主动包含 sync-token，但允许 include 显式请求。
			if q.All && k == (xml.Name{Space: dav, Local: "sync-token"}) {
				continue
			}
			names = append(names, k)
		}
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i].Space == names[j].Space {
			return names[i].Local < names[j].Local
		}
		return names[i].Space < names[j].Space
	})
	var yes, no strings.Builder
	seen := map[xml.Name]bool{}
	for _, k := range names {
		if seen[k] {
			continue
		}
		seen[k] = true
		if v, ok := m[k]; ok {
			if q.NamesOnly {
				v = ""
			}
			yes.WriteString(wrap(k, v))
		} else {
			no.WriteString(wrap(k, ""))
		}
	}
	// 空的 DAV:prop 也是有效查询，返回一个空成功属性集。
	stats := propertyStatus(yes.String(), 200) + propertyStatus(no.String(), 404)
	if stats == "" {
		stats = "<D:propstat><D:prop/><D:status>HTTP/1.1 200 OK</D:status></D:propstat>"
	}
	return "<D:response>" + href(t.Path) + stats + "</D:response>"
}

func (s *Service) propfind(r *http.Request, db store, t resource, c *calendar, o *object, q propRequest) (reply, error) {
	depth := r.Header.Get("Depth")
	if depth == "" || depth == "infinity" {
		return davError(403, dav, "propfind-finite-depth"), nil
	}
	if depth != "0" && depth != "1" {
		return statusReply(400), nil
	}
	var out strings.Builder
	out.WriteString(s.response(t, c, o, q, false))
	if depth == "1" {
		switch t.Kind {
		case "root":
			p := t
			p.Kind = "principal"
			p.Path = t.Principal
			out.WriteString(s.response(p, nil, nil, q, false))
			p.Kind = "home"
			p.Path = t.Home
			out.WriteString(s.response(p, nil, nil, q, false))
		case "home":
			all, err := db.calendars(t.UserID)
			if err != nil {
				return reply{}, err
			}
			for _, c := range all {
				child := t
				child.Kind = "calendar"
				child.CalendarName = c.Path
				child.Path = t.Home + url.PathEscape(c.Path) + "/"
				out.WriteString(s.response(child, &c, nil, q, false))
			}
		case "calendar":
			all, err := db.objects(c)
			if err != nil {
				return reply{}, err
			}
			for _, o := range all {
				child := t
				child.Kind = "object"
				child.Filename = o.Filename
				child.Path = t.Path + url.PathEscape(o.Filename)
				out.WriteString(s.response(child, c, &o, q, false))
			}
		}
	}
	return multi(out.String()), nil
}
