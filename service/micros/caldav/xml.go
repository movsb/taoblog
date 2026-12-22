package caldav

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	dav   = "DAV:"
	cal   = "urn:ietf:params:xml:ns:caldav"
	cs    = "http://calendarserver.org/ns/"
	apple = "http://apple.com/ns/ical/"
)

// 使用展开后的 namespace URI，不能依赖客户端选择的 XML 前缀。
type element struct {
	Name  xml.Name
	Attrs []xml.Attr
	Parts []any // string 或 *element，保留混合内容的顺序。
}

func parseXML(data []byte) (*element, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var root *element
	for {
		t, err := d.Token()
		if err == io.EOF {
			if root == nil {
				return nil, fmt.Errorf("缺少 XML 根元素")
			}
			return root, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := t.(type) {
		case xml.StartElement:
			if root != nil {
				return nil, fmt.Errorf("多个 XML 根元素")
			}
			root, err = readElement(d, t, 0, nil)
			if err != nil {
				return nil, err
			}
		case xml.CharData:
			if strings.TrimSpace(string(t)) != "" {
				return nil, fmt.Errorf("XML 根元素外有文本")
			}
		case xml.Directive:
			return nil, fmt.Errorf("不支持 XML directive")
		}
	}
}

func readElement(d *xml.Decoder, start xml.StartElement, depth int, parentNS map[string]string) (*element, error) {
	if depth > 32 {
		return nil, fmt.Errorf("XML 嵌套过深")
	}
	ns := make(map[string]string, len(parentNS))
	for k, v := range parentNS {
		ns[k] = v
	}
	n := &element{Name: start.Name}
	for _, a := range start.Attr {
		if a.Name.Space == "xmlns" {
			ns[a.Name.Local] = a.Value
			continue
		}
		if a.Name.Space == "" && a.Name.Local == "xmlns" {
			continue
		}
		n.Attrs = append(n.Attrs, a)
	}
	// 保留前缀绑定，包括仅在 QName 属性值里使用的前缀。
	keys := make([]string, 0, len(ns))
	for k := range ns {
		if k != "xml" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		n.Attrs = append(n.Attrs, xml.Attr{Name: xml.Name{Local: "xmlns:" + k}, Value: ns[k]})
	}
	for {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch t := t.(type) {
		case xml.StartElement:
			child, err := readElement(d, t, depth+1, ns)
			if err != nil {
				return nil, err
			}
			n.Parts = append(n.Parts, child)
		case xml.EndElement:
			return n, nil
		case xml.CharData:
			n.Parts = append(n.Parts, string(t))
		case xml.Directive:
			return nil, fmt.Errorf("不支持 XML directive")
		}
	}
}

func (n *element) children() []*element {
	var out []*element
	for _, p := range n.Parts {
		if e, ok := p.(*element); ok {
			out = append(out, e)
		}
	}
	return out
}
func (n *element) child(space, name string) *element {
	for _, c := range n.children() {
		if c.Name == (xml.Name{Space: space, Local: name}) {
			return c
		}
	}
	return nil
}
func (n *element) text() string {
	var b strings.Builder
	for _, p := range n.Parts {
		if s, ok := p.(string); ok {
			b.WriteString(s)
		}
	}
	return b.String()
}
func (n *element) attr(name string) string {
	for _, a := range n.Attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
func (n *element) encode(e *xml.Encoder) {
	start := xml.StartElement{Name: n.Name, Attr: n.Attrs}
	e.EncodeToken(start)
	for _, p := range n.Parts {
		switch p := p.(type) {
		case string:
			e.EncodeToken(xml.CharData(p))
		case *element:
			p.encode(e)
		}
	}
	e.EncodeToken(start.End())
}
func (n *element) innerXML() string {
	var b bytes.Buffer
	e := xml.NewEncoder(&b)
	for _, p := range n.Parts {
		switch p := p.(type) {
		case string:
			e.EncodeToken(xml.CharData(p))
		case *element:
			p.encode(e)
		}
	}
	e.Flush()
	return b.String()
}

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func wrap(k xml.Name, value string) string {
	return "<" + k.Local + ` xmlns="` + escape(k.Space) + `">` + value + "</" + k.Local + ">"
}
func href(p string) string { return "<D:href>" + escape(p) + "</D:href>" }

type propRequest struct {
	Names     []xml.Name
	All       bool
	NamesOnly bool
}

func requestedProps(root *element, propfind bool) (propRequest, error) {
	if root == nil {
		if propfind {
			return propRequest{All: true}, nil
		}
		return propRequest{}, fmt.Errorf("缺少属性列表")
	}
	var q propRequest
	count := 0
	for _, c := range root.children() {
		switch c.Name {
		case xml.Name{Space: dav, Local: "prop"}:
			count++
			for _, p := range c.children() {
				q.Names = append(q.Names, p.Name)
			}
		case xml.Name{Space: dav, Local: "allprop"}:
			if !propfind {
				return q, fmt.Errorf("不支持 allprop")
			}
			count++
			q.All = true
		case xml.Name{Space: dav, Local: "propname"}:
			if !propfind {
				return q, fmt.Errorf("不支持 propname")
			}
			count++
			q.NamesOnly = true
		case xml.Name{Space: dav, Local: "include"}:
			for _, p := range c.children() {
				q.Names = append(q.Names, p.Name)
			}
		default:
			if propfind {
				return q, fmt.Errorf("不支持的 PROPFIND 元素")
			}
		}
	}
	if count != 1 {
		return q, fmt.Errorf("需要唯一的属性选择方式")
	}
	return q, nil
}
