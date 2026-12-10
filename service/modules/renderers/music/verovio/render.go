package verovio

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/movsb/taoblog/service/modules/renderers/music"
	"github.com/movsb/taoblog/service/modules/renderers/music/verovio/internal/vrv"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var renderer struct {
	sync.Mutex
	host *host
}
var scoreID atomic.Uint32

// The caller owns renderer's lock.
func getHost() *host {
	if renderer.host == nil {
		h := &host{files: map[string][]byte{}, fds: map[int32]*file{}, nextFD: 2}
		renderer.host = h
		h.module = vrv.New(h)
		h.module.SetStepLimit(500_000_000)
		vrv.Initialize(h.module)
	}
	return renderer.host
}

func validate(source []byte) error {
	if len(source) > maxXMLBytes {
		return fmt.Errorf("MusicXML 不能超过 1 MiB")
	}
	decoder := xml.NewDecoder(strings.NewReader(string(source)))
	root, depth, tokens := false, 0, 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("无效的 MusicXML：%w", err)
		}
		tokens++
		if tokens > 150000 {
			return fmt.Errorf("MusicXML 内容过多")
		}
		switch value := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				if root || value.Name.Local != "score-partwise" {
					return fmt.Errorf("需要 score-partwise 格式的 MusicXML")
				}
				root = true
			}
			depth++
			if depth > 64 {
				return fmt.Errorf("MusicXML 嵌套过深")
			}
		case xml.EndElement:
			depth--
		case xml.Directive:
			if strings.Contains(strings.ToUpper(string(value)), "ENTITY") {
				return fmt.Errorf("MusicXML 不支持自定义实体")
			}
		}
	}
	if !root {
		return fmt.Errorf("没有 MusicXML 乐谱")
	}
	return nil
}

func render(source []byte) (result music.Score, err error) {
	if err := validate(source); err != nil {
		return result, err
	}
	source, pitches, err := sourcePitches(source)
	if err != nil {
		return result, err
	}
	renderer.Lock()
	defer renderer.Unlock()
	defer func() {
		if problem := recover(); problem != nil {
			if renderer.host != nil && renderer.host.module != nil {
				vrv.ReleaseMemory(renderer.host.module)
			}
			renderer.host = nil
			err = fmt.Errorf("Verovio：%v", problem)
		}
	}()
	h := getHost()
	h.logs.Reset()
	h.module.SetStepLimit(500_000_000)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { h.module.Interrupt(); close(interrupted) })
	defer func() {
		if !stop() {
			<-interrupted
		}
	}()
	tk := vrv.Constructor(h.module)
	defer vrv.Destructor(h.module, tk)
	id := scoreID.Add(1)
	vrv.ResetXmlIdSeed(h.module, tk, int32(id))
	options := h.cstring(`{"inputFrom":"musicxml","pageWidth":2087,"pageMarginLeft":0,"pageMarginRight":0,"pageMarginTop":0,"pageMarginBottom":0,"scale":40,"adjustPageHeight":true,"breaks":"auto","footer":"none","header":"auto","svgHtml5":true,"svgRemoveXlink":true,"svgViewBox":true}`)
	vrv.SetOptions(h.module, tk, options)
	vrv.Free(h.module, options)
	input := h.cstring(string(source))
	loaded := vrv.LoadData(h.module, tk, input)
	vrv.Free(h.module, input)
	if loaded == 0 {
		return result, fmt.Errorf("无法读取乐谱：%s", strings.TrimSpace(h.logs.String()))
	}
	pages := vrv.GetPageCount(h.module, tk)
	if pages < 1 || pages > 64 {
		return result, fmt.Errorf("乐谱页数超出限制（1–64 页）")
	}
	empty := h.cstring("{}")
	mei := h.text(vrv.GetMEI(h.module, tk, empty))
	timeline := h.text(vrv.RenderToTimemap(h.module, tk, empty))
	vrv.Free(h.module, empty)
	var points []struct {
		Time float64  `json:"tstamp"`
		On   []string `json:"on"`
		Off  []string `json:"off"`
	}
	if err := json.Unmarshal([]byte(timeline), &points); err != nil {
		return result, err
	}
	result.Seeks = map[int]float64{}
	result.Previews = map[int][]music.Event{}
	positions := map[string]int{}
	position := func(id string) int {
		if positions[id] == 0 {
			positions[id] = len(positions) + 1
		}
		return positions[id]
	}
	notated := func(id string) string {
		ptr := h.cstring(id)
		original := h.text(vrv.GetNotatedIdForElement(h.module, tk, ptr))
		vrv.Free(h.module, ptr)
		if original == "" {
			return id
		}
		return original
	}
	midi := func(id string) (float64, float64, error) {
		ptr := h.cstring(id)
		data := h.text(vrv.GetMIDIValuesForElement(h.module, tk, ptr))
		vrv.Free(h.module, ptr)
		var value struct {
			Pitch    *float64 `json:"pitch"`
			Duration float64  `json:"duration"`
		}
		if err := json.Unmarshal([]byte(data), &value); err != nil {
			return 0, 0, err
		}
		if value.Pitch == nil || *value.Pitch < 0 || *value.Pitch > 127 {
			return 0, 0, fmt.Errorf("无效的音高：%s", id)
		}
		pitch := *value.Pitch
		original, ok := pitches[id]
		if !ok {
			original, ok = pitches[notated(id)]
		}
		if ok {
			pitch = original
		}
		return pitch, value.Duration / 1000, nil
	}
	active := map[string]int{}
	for _, point := range points {
		seconds := point.Time / 1000
		if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || seconds > 1800 {
			return result, fmt.Errorf("乐谱播放长度超出 30 分钟")
		}
		for _, id := range point.Off {
			if index, ok := active[id]; ok {
				result.Events[index].Duration = math.Max(.02, seconds-result.Events[index].Time)
				delete(active, id)
			}
		}
		for _, id := range point.On {
			pitch, duration, err := midi(id)
			if err != nil {
				return result, err
			}
			start := position(notated(id))
			if _, ok := result.Seeks[start]; !ok {
				result.Seeks[start] = seconds
			}
			active[id] = len(result.Events)
			result.Events = append(result.Events, music.Event{Start: start, Time: seconds, Pitch: pitch, Duration: math.Max(.05, duration)})
			if len(result.Events) > 20000 {
				return result, fmt.Errorf("乐谱音符过多")
			}
		}
	}
	var svg strings.Builder
	for page := int32(1); page <= pages; page++ {
		markup := h.text(vrv.RenderToSVG(h.module, tk, page, 0))
		markup, err = externalizeFonts(markup)
		if err != nil {
			return result, err
		}
		nodes, err := html.ParseFragment(strings.NewReader(markup), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
		if err != nil {
			return result, err
		}
		uniqueSVGIDs(nodes, fmt.Sprintf("vrv%d-p%d-", id, page))
		var visit func(*html.Node) error
		visit = func(node *html.Node) error {
			if node.Type == html.ElementNode {
				var id, class string
				for _, attr := range node.Attr {
					if attr.Key == "data-id" {
						id = attr.Val
					}
					if attr.Key == "class" {
						class = attr.Val
					}
				}
				if node.Data == "svg" && strings.Contains(" "+class+" ", " definition-scale ") {
					// This nested SVG maps engraving units into the outer viewport.
					// Explicit attributes also avoid Firefox's nested SVG sizing quirks.
					for _, key := range []string{"width", "height"} {
						found := false
						for i := range node.Attr {
							if node.Attr[i].Key == key {
								node.Attr[i].Val = "100%"
								found = true
							}
						}
						if !found {
							node.Attr = append(node.Attr, html.Attribute{Key: key, Val: "100%"})
						}
					}
				}
				if node.Data == "g" && strings.Contains(" "+class+" ", " note ") && id != "" {
					pitch, duration, err := midi(id)
					if err != nil {
						return err
					}
					start := position(id)
					if _, ok := result.Seeks[start]; !ok {
						ptr := h.cstring(id)
						result.Seeks[start] = vrv.GetTimeForElement(h.module, tk, ptr) / 1000
						vrv.Free(h.module, ptr)
					}
					result.Previews[start] = []music.Event{{Start: start, Pitch: pitch, Duration: math.Max(.15, math.Min(duration, 2))}}
					for i := range node.Attr {
						if node.Attr[i].Key == "class" {
							node.Attr[i].Val += " music-note"
						}
					}
					node.Attr = append(node.Attr, html.Attribute{Key: "data-start", Val: strconv.Itoa(start)})
				}
				// MusicXML hyperlinks/images must not introduce executable or
				// external SVG references into the rendered article.
				attrs := node.Attr[:0]
				for _, attr := range node.Attr {
					if strings.HasPrefix(strings.ToLower(attr.Key), "on") {
						continue
					}
					if (attr.Key == "href" || attr.Key == "src") && !strings.HasPrefix(attr.Val, "#") {
						continue
					}
					attrs = append(attrs, attr)
				}
				node.Attr = attrs
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				if err := visit(child); err != nil {
					return err
				}
			}
			return nil
		}
		for _, node := range nodes {
			if err := visit(node); err != nil {
				return result, err
			}
			if err := html.Render(&svg, node); err != nil {
				return result, err
			}
		}
	}
	sort.SliceStable(result.Events, func(i, j int) bool { return result.Events[i].Time < result.Events[j].Time })
	result.Events, err = joinTies(result.Events, positions, mei)
	if err != nil {
		return result, err
	}
	result.SVG = svg.String()
	return result, nil
}

// Verovio reuses the document's root/glyph IDs on each page. Inline pages and
// multiple scores share one HTML document, so scope every actual SVG ID.
func uniqueSVGIDs(nodes []*html.Node, prefix string) {
	ids := map[string]string{}
	var walk func(*html.Node, func(*html.Node))
	walk = func(node *html.Node, fn func(*html.Node)) {
		fn(node)
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child, fn)
		}
	}
	for _, node := range nodes {
		walk(node, func(node *html.Node) {
			for i := range node.Attr {
				if node.Attr[i].Key == "id" {
					original := node.Attr[i].Val
					ids[original] = prefix + original
					node.Attr[i].Val = prefix + original
				}
			}
		})
	}
	keys := make([]string, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	pairs := make([]string, 0, len(keys)*2)
	for _, id := range keys {
		pairs = append(pairs, "#"+id, "#"+ids[id])
	}
	references := strings.NewReplacer(pairs...)
	for _, node := range nodes {
		walk(node, func(node *html.Node) {
			for i := range node.Attr {
				if node.Attr[i].Key == "href" {
					if id, ok := ids[strings.TrimPrefix(node.Attr[i].Val, "#")]; ok {
						node.Attr[i].Val = "#" + id
					}
				}
			}
			if node.Type == html.TextNode && node.Parent != nil && node.Parent.Data == "style" {
				node.Data = references.Replace(node.Data)
			}
		})
	}
}

// The timemap includes tied continuation notes as separate visual events.
// Merge them into a single sound while keeping each visual note's seek/preview.
func joinTies(events []music.Event, positions map[string]int, mei string) ([]music.Event, error) {
	ties := map[int]int{}
	decoder := xml.NewDecoder(strings.NewReader(mei))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if element, ok := token.(xml.StartElement); ok && element.Name.Local == "tie" {
			var from, to string
			for _, attr := range element.Attr {
				if attr.Name.Local == "startid" {
					from = strings.TrimPrefix(attr.Value, "#")
				}
				if attr.Name.Local == "endid" {
					to = strings.TrimPrefix(attr.Value, "#")
				}
			}
			if positions[from] != 0 && positions[to] != 0 {
				ties[positions[from]] = positions[to]
			}
		}
	}
	indices := map[int][]int{}
	for i, event := range events {
		indices[event.Start] = append(indices[event.Start], i)
	}
	removed := make([]bool, len(events))
	for i := range events {
		if removed[i] {
			continue
		}
		current := events[i].Start
		visited := map[int]bool{}
		for ties[current] != 0 && !visited[current] {
			visited[current] = true
			target, found := ties[current], false
			for _, j := range indices[target] {
				if !removed[j] && events[j].Pitch == events[i].Pitch && math.Abs(events[j].Time-events[i].Time-events[i].Duration) < .003 {
					events[i].Duration = events[j].Time + events[j].Duration - events[i].Time
					removed[j], found = true, true
					break
				}
			}
			if !found {
				break
			}
			current = target
		}
	}
	merged := make([]music.Event, 0, len(events))
	for i, event := range events {
		if !removed[i] {
			merged = append(merged, event)
		}
	}
	return merged, nil
}
