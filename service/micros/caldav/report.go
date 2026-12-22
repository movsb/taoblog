package caldav

import (
	"encoding/xml"
	"net/http"
	"net/url"
	"strings"

	ics "github.com/arran4/golang-ical"
)

func (s *Service) report(r *http.Request, db store, t resource, c *calendar, root *element) (reply, error) {
	if root == nil {
		return statusReply(400), nil
	}
	if root.Name == (xml.Name{Space: dav, Local: "sync-collection"}) {
		return s.syncCollection(r, db, t, c, root)
	}
	if root.Name.Space != cal || root.Name.Local != "calendar-query" && root.Name.Local != "calendar-multiget" {
		return davError(403, dav, "supported-report"), nil
	}
	q, err := requestedProps(root, false)
	if err != nil {
		return statusReply(400), nil
	}
	if !validDataProps(root) {
		return davError(403, cal, "supported-calendar-data"), nil
	}
	filters := 0
	for _, p := range root.children() {
		if p.Name == (xml.Name{Space: dav, Local: "prop"}) {
			continue
		}
		if root.Name.Local == "calendar-query" && p.Name == (xml.Name{Space: cal, Local: "filter"}) {
			filters++
			continue
		}
		if root.Name.Local == "calendar-multiget" && p.Name == (xml.Name{Space: dav, Local: "href"}) {
			continue
		}
		return davError(403, cal, "supported-filter"), nil
	}
	var out strings.Builder
	if root.Name.Local == "calendar-multiget" {
		seen := map[string]bool{}
		for _, h := range root.children() {
			if h.Name != (xml.Name{Space: dav, Local: "href"}) {
				continue
			}
			u, err := url.Parse(strings.TrimSpace(h.text()))
			if err != nil || u.RawQuery != "" || u.Fragment != "" || u.Host != "" && u.Host != r.Host || u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http" {
				return statusReply(400), nil
			}
			child, ok := s.resolve(u.Path, t.UserID)
			if !ok || child.Kind != "object" || child.CalendarName != t.CalendarName {
				return statusReply(403), nil
			}
			if seen[child.Path] {
				continue
			}
			seen[child.Path] = true
			o, err := db.getObject(c, child.Filename)
			if err != nil {
				return reply{}, err
			}
			if o == nil {
				out.WriteString(missing(child.Path))
			} else {
				out.WriteString(s.response(child, c, o, q, true))
			}
		}
	} else {
		filter := root.child(cal, "filter")
		if filters != 1 || filter == nil || !onlyAttrs(filter) || len(filter.children()) != 1 || !validComponentFilter(filter.children()[0], true) {
			return davError(403, cal, "supported-filter"), nil
		}
		all, err := db.objects(c)
		if err != nil {
			return reply{}, err
		}
		for _, o := range all {
			parsed, err := ics.ParseCalendar(strings.NewReader(o.ICal))
			if err != nil {
				return reply{}, err
			}
			if !matchComponentFilter(filter.children()[0], "VCALENDAR", nil, parsed.Components) {
				continue
			}
			child := t
			child.Kind = "object"
			child.Filename = o.Filename
			child.Path = t.Path + url.PathEscape(o.Filename)
			out.WriteString(s.response(child, c, &o, q, true))
		}
	}
	return multi(out.String()), nil
}

// 只接受已实现的过滤器。时间范围、参数及重复展开不能悄悄忽略。
func validComponentFilter(n *element, root bool) bool {
	if !onlyAttrs(n, "name") || n.Name != (xml.Name{Space: cal, Local: "comp-filter"}) || n.attr("name") == "" {
		return false
	}
	if root && n.attr("name") != "VCALENDAR" {
		return false
	}
	children := n.children()
	for _, c := range children {
		switch c.Name {
		case xml.Name{Space: cal, Local: "is-not-defined"}:
			if root || len(children) != 1 || len(c.children()) != 0 || !onlyAttrs(c) {
				return false
			}
		case xml.Name{Space: cal, Local: "comp-filter"}:
			if !validComponentFilter(c, false) {
				return false
			}
		case xml.Name{Space: cal, Local: "prop-filter"}:
			if root || !validPropertyFilter(c) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func validPropertyFilter(n *element) bool {
	if !onlyAttrs(n, "name") || n.attr("name") == "" {
		return false
	}
	children := n.children()
	if len(children) == 0 {
		return true
	}
	if len(children) != 1 {
		return false
	}
	c := children[0]
	if c.Name == (xml.Name{Space: cal, Local: "is-not-defined"}) {
		return len(c.children()) == 0 && onlyAttrs(c)
	}
	if !onlyAttrs(c, "collation", "negate-condition") || c.Name != (xml.Name{Space: cal, Local: "text-match"}) || len(c.children()) != 0 {
		return false
	}
	if a := c.attr("negate-condition"); a != "" && a != "yes" && a != "no" {
		return false
	}
	if a := c.attr("collation"); a != "" && a != "i;ascii-casemap" && a != "i;octet" {
		return false
	}
	return true
}

func onlyAttrs(n *element, names ...string) bool {
	for _, a := range n.Attrs {
		if a.Name.Space == "" && strings.HasPrefix(a.Name.Local, "xmlns:") {
			continue
		}
		allowed := false
		for _, name := range names {
			if a.Name.Space == "" && a.Name.Local == name {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	return true
}
func componentName(c ics.Component) string {
	switch c.(type) {
	case *ics.VTodo:
		return "VTODO"
	case *ics.VTimezone:
		return "VTIMEZONE"
	case *ics.VAlarm:
		return "VALARM"
	}
	return ""
}
func matchComponentFilter(f *element, name string, props []ics.IANAProperty, children []ics.Component) bool {
	if f.attr("name") != name {
		return false
	}
	for _, condition := range f.children() {
		switch condition.Name.Local {
		case "is-not-defined":
			return false
		case "prop-filter":
			if !matchPropertyFilter(condition, props) {
				return false
			}
		case "comp-filter":
			found := false
			absent := condition.child(cal, "is-not-defined") != nil
			for _, child := range children {
				if componentName(child) != condition.attr("name") {
					continue
				}
				if absent {
					found = true
					break
				}
				if matchComponentFilter(condition, componentName(child), child.UnknownPropertiesIANAProperties(), child.SubComponents()) {
					found = true
					break
				}
			}
			if absent {
				found = !found
			}
			if !found {
				return false
			}
		}
	}
	return true
}
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}
func matchPropertyFilter(f *element, props []ics.IANAProperty) bool {
	var values []string
	for _, p := range props {
		if p.IANAToken == f.attr("name") {
			values = append(values, p.Value)
		}
	}
	if f.child(cal, "is-not-defined") != nil {
		return len(values) == 0
	}
	if len(values) == 0 {
		return false
	}
	m := f.child(cal, "text-match")
	if m == nil {
		return true
	}
	for _, value := range values {
		needle := m.text()
		if m.attr("collation") != "i;octet" {
			value, needle = asciiLower(value), asciiLower(needle)
		}
		match := strings.Contains(value, needle)
		if m.attr("negate-condition") == "yes" {
			match = !match
		}
		if match {
			return true
		}
	}
	return false
}
