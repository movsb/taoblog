package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/fswatcher/fswatcher"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInputRouting(t *testing.T) {
	for _, tc := range []struct {
		path             string
		goModule, editor bool
	}{
		{"main.go", true, false},
		{"go.mod", true, false},
		{"service/new/file.go", true, false},
		{"admin/editor/new.mjs", false, true},
		{"setup/scripts/build-editor.sh", false, true},
		{"admin/statics/editor.js", false, false},
		{"posts/1/file.go", false, false},
		{"admin/editor/node_modules/a.go", false, false},
	} {
		path := filepath.FromSlash(tc.path)
		active := !ignored(path)
		d := dependencies{directories: map[string]bool{filepath.Dir("main.go"): true, filepath.Dir(filepath.FromSlash("service/new/file.go")): true}, moduleFiles: map[string]bool{"go.mod": true}}
		if got := d.matches(path); got != tc.goModule {
			t.Errorf("Go routing %s: %v", path, got)
		}
		if got := active && editorInput(path); got != tc.editor {
			t.Errorf("editor routing %s: %v", path, got)
		}
	}
}

func TestDebounceResetsAndRetainsChangesDuringBuild(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	m := module{name: "test", changes: make(chan struct{}, 1), run: func(ctx context.Context) error {
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
		return nil
	}}
	done := make(chan struct{})
	go func() { defer close(done); m.watch(ctx) }()
	m.notify()
	time.Sleep(1500 * time.Millisecond)
	m.notify()
	select {
	case <-started:
		t.Fatal("build did not debounce the second change")
	case <-time.After(time.Second):
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("build never started")
	}
	m.notify()
	close(release)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("change during build was lost")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop")
	}
}

func TestServerStopsBeforeReplacement(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "server")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\ntrap 'exit 0' TERM\nwhile :; do sleep .1; done\n"), 0700); err != nil {
		t.Fatal(err)
	}
	var s server
	if err := s.start(binary, []string{"--demo"}); err != nil {
		t.Fatal(err)
	}
	s.stop()
	if s.cmd != nil {
		t.Fatal("server was not cleared")
	}
}

func TestDependencyDirectoriesIncludeNewFilesAndExcludeUnrelatedPackages(t *testing.T) {
	root := canonical(t.TempDir())
	input := fmt.Sprintf(`{"Dir":%q,"Module":{"GoMod":%q}} {"Dir":%q,"Module":{"GoMod":%q}} {"Dir":%q,"Standard":true}`,
		root, filepath.Join(root, "go.mod"), filepath.Join(root, "new-package"), filepath.Join(root, "go.mod"), filepath.Join(root, "toolchain"))
	d, err := decodeDependencies(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"new.go", "new-package/added.go", "go.mod", "go.sum"} {
		if !d.matches(filepath.Join(root, filepath.FromSlash(path))) {
			t.Errorf("missing input: %s", path)
		}
	}
	for _, path := range []string{"unrelated/file.go", "toolchain/file.go", "admin/statics/editor.js"} {
		if d.matches(filepath.Join(root, filepath.FromSlash(path))) {
			t.Errorf("unexpected input: %s", path)
		}
	}
	if _, err := decodeDependencies(strings.NewReader(`{"Dir":`)); err == nil {
		t.Fatal("invalid dependency listing accepted")
	}
}

func TestRecursiveRootsDoNotOverlap(t *testing.T) {
	root := canonical(t.TempDir())
	paths := map[string]bool{root: true, filepath.Join(root, "child"): true, root + "-other": true}
	got := recursiveRoots(paths)
	if len(got) != 2 || got[0] != root || got[1] != root+"-other" {
		t.Fatalf("unexpected roots: %v", got)
	}
}

type fakeWatcher struct {
	paths map[string]bool
	fail  string
}

func (w *fakeWatcher) AddRecursive(path string, _ fswatcher.Op) error {
	if path == w.fail {
		return errors.New("registration failed")
	}
	w.paths[path] = true
	return nil
}
func (w *fakeWatcher) Remove(path string) error { delete(w.paths, path); return nil }

func TestDependencyUpdateRetainsOldConfigurationOnFailure(t *testing.T) {
	root := canonical(t.TempDir())
	watcher := &fakeWatcher{paths: map[string]bool{}}
	w := dependencyWatches{root: root, watcher: watcher}
	old := dependencies{directories: map[string]bool{root: true}}
	if err := w.update(old); err != nil {
		t.Fatal(err)
	}
	added, failing := root+"-a", root+"-b"
	watcher.fail = failing
	next := dependencies{directories: map[string]bool{added: true, failing: true}}
	if err := w.update(next); err == nil {
		t.Fatal("expected registration failure")
	}
	if !w.matches(filepath.Join(root, "old.go")) || w.matches(filepath.Join(added, "new.go")) {
		t.Fatal("old configuration was replaced")
	}
	if len(watcher.paths) != 1 || !watcher.paths[root] {
		t.Fatalf("new registrations were not rolled back: %v", watcher.paths)
	}
	watcher.fail = ""
	if err := w.update(next); err != nil {
		t.Fatal(err)
	}
	if w.matches(filepath.Join(root, "old.go")) || !w.matches(filepath.Join(added, "new.go")) {
		t.Fatal("successful update did not replace inputs")
	}
}
