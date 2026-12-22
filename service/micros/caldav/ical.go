package caldav

import (
	"fmt"
	"io"
	"strings"

	ics "github.com/arran4/golang-ical"
)

// 仅校验，不序列化回写，客户端的扩展字段与原始字节保持不变。
func validateICal(data string) (string, error) {
	if err := validateComponents(data); err != nil {
		return "", err
	}
	c, err := ics.ParseCalendar(strings.NewReader(data))
	if err != nil {
		return "", err
	}
	for _, p := range c.CalendarProperties {
		if p.IANAToken == "METHOD" {
			return "", fmt.Errorf("不支持 METHOD")
		}
	}
	version := false
	for _, p := range c.CalendarProperties {
		if p.IANAToken == "VERSION" && p.Value == "2.0" {
			version = true
		}
	}
	if !version {
		return "", fmt.Errorf("需要 iCalendar 2.0")
	}
	uid := ""
	instances := map[string]bool{}
	for _, component := range c.Components {
		switch t := component.(type) {
		case *ics.VTodo:
			if len(t.GetProperties(ics.ComponentPropertyUniqueId)) != 1 {
				return "", fmt.Errorf("需要唯一 UID")
			}
			p := t.GetProperty(ics.ComponentPropertyUniqueId)
			if p == nil || strings.TrimSpace(p.Value) == "" {
				return "", fmt.Errorf("缺少 UID")
			}
			if uid != "" && uid != p.Value {
				return "", fmt.Errorf("一个资源只能包含同一 UID")
			}
			uid = p.Value
			rid := ""
			if p := t.GetProperty(ics.ComponentPropertyRecurrenceId); p != nil {
				rid = p.Value
			}
			if instances[rid] {
				return "", fmt.Errorf("重复的任务实例")
			}
			instances[rid] = true
		case *ics.VTimezone:
		default:
			return "", fmt.Errorf("只支持 VTODO 与 VTIMEZONE")
		}
	}
	if uid == "" {
		return "", fmt.Errorf("缺少 VTODO")
	}
	return uid, nil
}

// 上游解析器会忽略未知组件，也容许缺失外层 END；在存储前补上结构校验。
func validateComponents(data string) error {
	stream := ics.NewCalendarStream(strings.NewReader(data))
	var stack []string
	ended := false
	for {
		line, err := stream.ReadLine()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if line == nil || *line == "" {
			continue
		}
		p, err := ics.ParseProperty(*line)
		if err != nil {
			return err
		}
		if p == nil || ended {
			return fmt.Errorf("无效的 iCalendar 结构")
		}
		switch p.IANAToken {
		case "BEGIN":
			parent := ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			allowed := parent == "" && p.Value == "VCALENDAR" || parent == "VCALENDAR" && (p.Value == "VTODO" || p.Value == "VTIMEZONE") || parent == "VTODO" && p.Value == "VALARM" || parent == "VTIMEZONE" && (p.Value == "STANDARD" || p.Value == "DAYLIGHT")
			if !allowed {
				return fmt.Errorf("不支持的 iCalendar 组件")
			}
			stack = append(stack, p.Value)
		case "END":
			if len(stack) == 0 || stack[len(stack)-1] != p.Value {
				return fmt.Errorf("不匹配的组件结束")
			}
			stack = stack[:len(stack)-1]
			ended = len(stack) == 0
		default:
			if len(stack) == 0 {
				return fmt.Errorf("组件外的属性")
			}
		}
	}
	if !ended {
		return fmt.Errorf("组件未结束")
	}
	return nil
}
