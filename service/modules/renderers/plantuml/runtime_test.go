package plantuml

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	"github.com/movsb/taoblog/service/modules/cache"
)

func TestLocalRender(t *testing.T) {
	for _, tc := range []struct {
		name, source, label string
	}{
		{"sequence", "@startuml\n用户 -> 服务 : 你好\n@enduml", "你好"},
		{"class", "@startuml\nclass User\nclass Post\nUser --> Post\n@enduml", "User"},
		{"component", "@startuml\n[Browser] --> [Server]\n@enduml", "Browser"},
		{"activity", "@startuml\nstart\n:Hello;\nstop\n@enduml", "Hello"},
		{"mindmap", "@startmindmap\n* 博客\n** 写作\n** 评论\n@endmindmap", "博客"},
		{"json", "@startjson\n{\"name\":\"Alice\"}\n@endjson", "Alice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			light, dark, err := renderThemes(context.Background(), []byte(tc.source))
			if err != nil {
				t.Fatal(err)
			}
			for _, svg := range [][]byte{light, dark} {
				if !bytes.Contains(svg, []byte(tc.label)) || !bytes.Contains(svg, []byte(`class="plantuml transparent`)) {
					t.Fatalf("missing label or styling: %s", svg)
				}
			}
			if !bytes.Contains(dark, []byte("display:none;")) || !bytes.Contains(dark, []byte(` dark"`)) || bytes.Equal(light, dark) {
				t.Fatalf("dark theme is missing: %s", dark)
			}
		})
	}
	light, err := Render(context.Background(), []byte("@startuml\nAlice -> Bob\n@enduml"), false)
	if err != nil {
		t.Fatal(err)
	}
	dark, err := Render(context.Background(), []byte("@startuml\nAlice -> Bob\n@enduml"), true)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(light, []byte("background:#FFFFFF")) || !bytes.Contains(dark, []byte("background:#000000")) {
		t.Fatal("native light/dark color mapping was not applied")
	}
	if _, err := Render(context.Background(), []byte("@startuml\nthis is invalid syntax !!!\n@enduml"), false); err == nil {
		t.Fatal("expected a syntax error")
	}
	for _, source := range []string{"Alice -> Bob : hello", "* Root\n** Child", `{"name":"Alice"}`} {
		if _, err := Render(context.Background(), []byte(source), false); err == nil {
			t.Fatalf("expected missing diagram markers to fail: %q", source)
		}
	}
	if _, err := Render(context.Background(), []byte("@startuml\nAlice -> Bob\n@enduml"), false); err != nil {
		t.Fatalf("render after syntax error: %v", err)
	}
}

func TestLocalConcurrentRender(t *testing.T) {
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			label := fmt.Sprintf("message_%d", i)
			svg, err := Render(context.Background(), []byte("@startuml\nAlice -> Bob : "+label+"\n@enduml"), i%2 == 1)
			if err != nil || !bytes.Contains(svg, []byte(label)) {
				t.Errorf("render %s: %v", label, err)
			}
		}()
	}
	wg.Wait()
}

func TestLocalCancellation(t *testing.T) {
	// Cancellation while queued must not wait for the previous render.
	engineLock <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Render(ctx, nil, false)
	<-engineLock
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("queued cancellation: %v", err)
	}
	// Exercise both executing JavaScript and an idle event loop with a timer.
	for _, body := range []string{`for (;;) {}`, `setTimeout(function(){ callback("late"); }, 60000);`} {
		vm := moejs.NewRuntime(moejs.Options{})
		loop, err := eventloop.New(vm, eventloop.Options{})
		if err != nil {
			t.Fatal(err)
		}
		script, err := moejs.CompileScript("blocked-render.js", `globalThis.plantumlRender = function(source, dark, callback) {`+body+`};`)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := vm.RunScript(script); err != nil {
			t.Fatal(err)
		}
		previous := currentRuntime
		currentRuntime = &localRuntime{vm: vm, loop: loop}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		_, err = Render(ctx, []byte("ignored"), false)
		cancel()
		if currentRuntime != nil {
			t.Fatal("interrupted runtime was retained")
		}
		if previous != nil {
			previous.loop.Terminate()
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("active cancellation: %v", err)
		}
		if _, err := Render(context.Background(), []byte("@startuml\nAlice -> Bob\n@enduml"), false); err != nil {
			t.Fatalf("render after cancellation: %v", err)
		}
	}
}

func TestLocalMarkdownRenderer(t *testing.T) {
	values := map[CacheKey]_CacheValue{}
	loads := 0
	p := New(WithFileCache(func(key any, _ time.Duration, out any, loader cache.Loader) error {
		k := key.(CacheKey)
		if k.Engine != engineVersion || k.Source != "@startuml\nAlice -> Bob\n@enduml" {
			t.Fatalf("unexpected cache key: %#v", k)
		}
		value, ok := values[k]
		if !ok {
			loaded, err := loader()
			if err != nil {
				return err
			}
			loads++
			value = loaded.(_CacheValue)
			values[k] = value
		}
		*out.(*_CacheValue) = value
		return nil
	}))

	var out bytes.Buffer
	if err := p.RenderFencedCodeBlock(&out, "plantuml", nil, []byte("@startuml\nAlice -> Bob\n@enduml")); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "<svg ") != 2 {
		t.Fatalf("expected two inline SVGs: %s", out.String())
	}
	var cached bytes.Buffer
	if err := p.RenderFencedCodeBlock(&cached, "plantuml", nil, []byte("@startuml\nAlice -> Bob\n@enduml")); err != nil {
		t.Fatal(err)
	}
	if loads != 1 || cached.String() != out.String() {
		t.Fatal("rendered SVG pair was not reused from cache")
	}
}
