package theme

import (
	"net/http"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/movsb/taoblog/service/modules/dynamic"
)

func TestMergedUsesRefreshedSnapshot(t *testing.T) {
	dynamic.New(func() {})
	m := &Merged{root: fstest.MapFS{
		"style.css": {Data: []byte("body{}")},
	}}
	m.prepare(`/style.css`)
	dynamic.RegisterInit(`merged-test`, func(mod *dynamic.Module) {
		mod.WithHandler(http.NotFoundHandler())
	})
	first := m.prepare(`/style.css`)
	if !first.time.Equal(dynamic.ModTime()) {
		t.Fatal(`合并内容未使用刷新后的修改时间`)
	}
	second := m.prepare(`/style.css`)
	if !first.time.Equal(second.time) {
		t.Fatal(`未发生变化时重复刷新`)
	}

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			merged := m.prepare(`/style.css`)
			if !merged.time.Equal(first.time) {
				t.Error(`并发请求的缓存时间不一致`)
			}
		})
	}
	wg.Wait()
}
