package caldav

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type ifCondition struct {
	Value     string
	EntityTag bool
	Not       bool
}

type ifGroup struct {
	URI   string
	Lists [][]ifCondition
}

type ifParser struct {
	Text string
	Pos  int
}

func (p *ifParser) space() {
	for p.Pos < len(p.Text) && (p.Text[p.Pos] == ' ' || p.Text[p.Pos] == '\t') {
		p.Pos++
	}
}
func (p *ifParser) delimited(open, close byte) (string, error) {
	if p.Pos >= len(p.Text) || p.Text[p.Pos] != open {
		return "", fmt.Errorf("无效 If 条件")
	}
	p.Pos++
	end := strings.IndexByte(p.Text[p.Pos:], close)
	if end < 0 {
		return "", fmt.Errorf("未结束的 If 条件")
	}
	value := p.Text[p.Pos : p.Pos+end]
	p.Pos += end + 1
	if value == "" {
		return "", fmt.Errorf("空 If 条件")
	}
	return value, nil
}
func (p *ifParser) list() ([]ifCondition, error) {
	if p.Pos >= len(p.Text) || p.Text[p.Pos] != '(' {
		return nil, fmt.Errorf("缺少 If 条件列表")
	}
	p.Pos++
	var conditions []ifCondition
	for {
		p.space()
		if p.Pos >= len(p.Text) {
			return nil, fmt.Errorf("未结束的 If 列表")
		}
		if p.Text[p.Pos] == ')' {
			p.Pos++
			if len(conditions) == 0 {
				return nil, fmt.Errorf("空 If 列表")
			}
			return conditions, nil
		}
		var c ifCondition
		if len(p.Text)-p.Pos >= 3 && strings.EqualFold(p.Text[p.Pos:p.Pos+3], "Not") {
			p.Pos += 3
			before := p.Pos
			p.space()
			if before == p.Pos {
				return nil, fmt.Errorf("Not 后缺少空格")
			}
			c.Not = true
		}
		var err error
		if p.Pos < len(p.Text) && p.Text[p.Pos] == '[' {
			c.EntityTag = true
			c.Value, err = p.delimited('[', ']')
			if err == nil && (len(c.Value) < 2 || c.Value[0] != '"' || c.Value[len(c.Value)-1] != '"') {
				err = fmt.Errorf("无效实体标签")
			}
		} else {
			c.Value, err = p.delimited('<', '>')
			if err == nil {
				u, e := url.Parse(c.Value)
				if e != nil || !u.IsAbs() {
					err = fmt.Errorf("无效状态 token")
				}
			}
		}
		if err != nil {
			return nil, err
		}
		conditions = append(conditions, c)
	}
}

func parseIf(value string) ([]ifGroup, error) {
	p := ifParser{Text: value}
	p.space()
	if p.Pos == len(value) {
		return nil, fmt.Errorf("空 If 请求头")
	}
	tagged := value[p.Pos] == '<'
	var groups []ifGroup
	for p.Pos < len(value) {
		var group ifGroup
		if tagged {
			var err error
			group.URI, err = p.delimited('<', '>')
			if err != nil {
				return nil, err
			}
			p.space()
		}
		for p.Pos < len(value) && value[p.Pos] == '(' {
			list, err := p.list()
			if err != nil {
				return nil, err
			}
			group.Lists = append(group.Lists, list)
			p.space()
		}
		if len(group.Lists) == 0 {
			return nil, fmt.Errorf("缺少 If 列表")
		}
		groups = append(groups, group)
		if !tagged && p.Pos < len(value) {
			return nil, fmt.Errorf("混合 If 列表")
		}
	}
	return groups, nil
}

// RFC 6578 要求支持将清单 sync-token 用作 If 状态条件。
// 不提供锁，但仍按 WebDAV 语义处理未知状态 token、Not、AND/OR 和 ETag。
func (s *Service) ifConditions(r *http.Request, db store, t resource) (int, error) {
	if r.Header.Get("If") == "" {
		return 0, nil
	}
	groups, err := parseIf(strings.Join(r.Header.Values("If"), " "))
	if err != nil {
		return 400, nil
	}
	type target struct {
		Resource resource
		Lists    [][]ifCondition
	}
	targets := map[string]*target{}
	for _, group := range groups {
		ref := t
		if group.URI != "" {
			u, err := url.Parse(group.URI)
			if err != nil {
				return 400, nil
			}
			if u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Host != "" && u.Host != r.Host || u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" {
				return 412, nil
			}
			var ok bool
			ref, ok = s.resolve(u.Path, t.UserID)
			if !ok {
				return 412, nil
			}
		}
		if targets[ref.Path] == nil {
			targets[ref.Path] = &target{Resource: ref}
		}
		targets[ref.Path].Lists = append(targets[ref.Path].Lists, group.Lists...)
	}
	for _, target := range targets {
		ref := target.Resource
		token, etag := "", ""
		if ref.Kind == "calendar" || ref.Kind == "object" {
			c, err := db.getCalendar(ref.UserID, ref.CalendarName)
			if err != nil {
				return 0, err
			}
			if c != nil {
				if ref.Kind == "calendar" {
					token = c.syncToken()
				} else {
					o, err := db.getObject(c, ref.Filename)
					if err != nil {
						return 0, err
					}
					if o != nil {
						etag = o.ETag
					}
				}
			}
		}
		matched := false
		for _, list := range target.Lists {
			ok := true
			for _, condition := range list {
				value := token
				if condition.EntityTag {
					value = etag
				}
				match := value != "" && value == condition.Value
				if condition.Not {
					match = !match
				}
				ok = ok && match
			}
			matched = matched || ok
		}
		if !matched {
			return 412, nil
		}
	}
	return 0, nil
}
