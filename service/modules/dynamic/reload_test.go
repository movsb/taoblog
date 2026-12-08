package dynamic

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestConcurrentReload(t *testing.T) {
	var builds atomic.Int32
	New(func() { builds.Add(1) })
	before := builds.Load()
	reloadAll.Store(true)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			InitAll()
			mod, _, _ := Snapshot()
			if mod.IsZero() {
				t.Error(`动态资源缺少修改时间`)
			}
		})
	}
	wg.Wait()
	if got := builds.Load() - before; got != 1 {
		t.Fatalf("动态资源构建了 %d 次，期望 1 次", got)
	}
}
