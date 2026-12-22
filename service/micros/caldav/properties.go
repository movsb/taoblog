package caldav

import (
	"encoding/xml"
	"strings"
)

type patchOp struct {
	Prop   *element
	Remove bool
	Code   int
}

func propertyWritable(e *element, remove, creating bool) bool {
	k := e.Name
	if k == (xml.Name{Space: dav, Local: "displayname"}) {
		return len(e.children()) == 0
	}
	if k == (xml.Name{Space: dav, Local: "resourcetype"}) {
		if !creating || remove {
			return false
		}
		collection, calendar := false, false
		for _, child := range e.children() {
			switch child.Name {
			case xml.Name{Space: dav, Local: "collection"}:
				collection = true
			case xml.Name{Space: cal, Local: "calendar"}:
				calendar = true
			default:
				return false
			}
		}
		return collection && calendar
	}
	if k == (xml.Name{Space: cal, Local: "supported-calendar-component-set"}) {
		if !creating || remove || len(e.children()) != 1 {
			return false
		}
		c := e.children()[0]
		return c.Name == (xml.Name{Space: cal, Local: "comp"}) && c.attr("name") == "VTODO"
	}
	if k.Space == dav || k.Space == "" {
		return false
	}
	switch k {
	case xml.Name{Space: cs, Local: "getctag"},
		xml.Name{Space: cal, Local: "calendar-data"},
		xml.Name{Space: cal, Local: "supported-calendar-data"},
		xml.Name{Space: cal, Local: "calendar-home-set"},
		xml.Name{Space: cal, Local: "max-resource-size"}:
		return false
	}
	return true
}

func (s *Service) patch(db store, t resource, c *calendar, root *element, creating bool) (reply, error) {
	name, space := "propertyupdate", dav
	if creating {
		name, space = "mkcalendar", cal
	}
	if root == nil {
		if !creating {
			return statusReply(400), nil
		}
	} else if root.Name != (xml.Name{Space: space, Local: name}) {
		return statusReply(400), nil
	}
	var ops []patchOp
	if root != nil {
		for _, group := range root.children() {
			if group.Name.Space != dav || group.Name.Local != "set" && group.Name.Local != "remove" || creating && group.Name.Local != "set" {
				return statusReply(400), nil
			}
			if len(group.children()) != 1 || group.children()[0].Name != (xml.Name{Space: dav, Local: "prop"}) {
				return statusReply(400), nil
			}
			for _, p := range group.children()[0].children() {
				op := patchOp{Prop: p, Remove: group.Name.Local == "remove", Code: 200}
				if !propertyWritable(p, op.Remove, creating) {
					op.Code = 403
				}
				ops = append(ops, op)
			}
		}
	}
	if !creating && len(ops) == 0 {
		return statusReply(400), nil
	}
	bad := false
	for _, op := range ops {
		if op.Code != 200 {
			bad = true
		}
	}
	if bad {
		var out strings.Builder
		for _, op := range ops {
			code := op.Code
			if code == 200 {
				code = 424
			}
			out.WriteString(propertyStatus(wrap(op.Prop.Name, ""), code))
		}
		if creating {
			return reply{Code: 403, Header: multi("").Header, Body: `<D:error xmlns:D="DAV:">` + out.String() + `</D:error>`}, nil
		}
		return multi("<D:response>" + href(t.Path) + out.String() + "</D:response>"), nil
	}
	if c == nil {
		c = &calendar{UserID: t.UserID, Path: t.CalendarName, DisplayName: "提醒事项", Properties: []property{
			{Namespace: apple, Name: "calendar-color", ValueXML: "#3478F6FF"},
			{Namespace: apple, Name: "calendar-order", ValueXML: "1"},
		}}
	}
	var out strings.Builder
	for _, op := range ops {
		k := op.Prop.Name
		if k == (xml.Name{Space: dav, Local: "displayname"}) {
			c.DisplayName = op.Prop.text()
			if op.Remove {
				c.DisplayName = ""
			}
		} else if k != (xml.Name{Space: dav, Local: "resourcetype"}) && k != (xml.Name{Space: cal, Local: "supported-calendar-component-set"}) {
			next := make([]property, 0, len(c.Properties)+1)
			for _, old := range c.Properties {
				if old.key() != k {
					next = append(next, old)
				}
			}
			if !op.Remove {
				next = append(next, property{Namespace: k.Space, Name: k.Local, ValueXML: op.Prop.innerXML()})
			}
			c.Properties = next
		}
		out.WriteString(wrap(k, ""))
	}
	if err := db.saveCalendar(c); err != nil {
		return reply{}, err
	}
	if creating {
		return statusReply(201), nil
	}
	return multi("<D:response>" + href(t.Path) + propertyStatus(out.String(), 200) + "</D:response>"), nil
}
