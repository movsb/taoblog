package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/fswatcher/fswatcher"
)

type dependencies struct {
	directories map[string]bool
	moduleFiles map[string]bool
}

func canonical(path string) string {
	abs, _ := filepath.Abs(path)
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return filepath.Clean(abs)
}

func listDependencies(ctx context.Context) (dependencies, error) {
	cmd := exec.CommandContext(ctx, "go", "list", "-deps", "-json", "main.go")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return dependencies{}, fmt.Errorf("查询 Go 依赖失败：%w", err)
	}
	return decodeDependencies(strings.NewReader(string(out)))
}

func decodeDependencies(reader io.Reader) (dependencies, error) {
	d := dependencies{directories: map[string]bool{}, moduleFiles: map[string]bool{}}
	decoder := json.NewDecoder(reader)
	for {
		var pkg struct {
			Dir      string
			Standard bool
			Module   *struct{ GoMod string }
		}
		if err := decoder.Decode(&pkg); err != nil {
			if err == io.EOF {
				break
			}
			return dependencies{}, err
		}
		// The installed Go toolchain is not a development input.
		if pkg.Standard || pkg.Dir == "" {
			continue
		}
		d.directories[canonical(pkg.Dir)] = true
		if pkg.Module != nil && pkg.Module.GoMod != "" {
			mod := canonical(pkg.Module.GoMod)
			d.moduleFiles[mod] = true
			d.moduleFiles[filepath.Join(filepath.Dir(mod), "go.sum")] = true
		}
	}
	if len(d.directories) == 0 {
		return dependencies{}, fmt.Errorf("go list 未返回依赖目录")
	}
	return d, nil
}

func (d dependencies) matches(path string) bool {
	return d.moduleFiles[path] || strings.HasSuffix(path, ".go") && d.directories[filepath.Dir(path)]
}

// Collapse nested recursive roots so backends never register overlapping trees.
func recursiveRoots(paths map[string]bool) []string {
	var sorted []string
	for path := range paths {
		sorted = append(sorted, path)
	}
	sort.Strings(sorted)
	var roots []string
	for _, path := range sorted {
		covered := false
		for _, root := range roots {
			rel, err := filepath.Rel(root, path)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				covered = true
				break
			}
		}
		if !covered {
			roots = append(roots, path)
		}
	}
	return roots
}

type recursiveWatcher interface {
	AddRecursive(string, fswatcher.Op) error
	Remove(string) error
}

type dependencyWatches struct {
	mu           sync.RWMutex
	watcher      recursiveWatcher
	root         string
	dependencies dependencies
	roots        []string
}

func (w *dependencyWatches) matches(path string) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.dependencies.matches(path)
}

func (w *dependencyWatches) update(d dependencies) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	paths := map[string]bool{w.root: true}
	for path := range d.directories {
		paths[path] = true
	}
	for path := range d.moduleFiles {
		paths[filepath.Dir(path)] = true
	}
	roots := recursiveRoots(paths)
	old := map[string]bool{}
	for _, path := range w.roots {
		old[path] = true
	}
	var added []string
	for _, path := range roots {
		if old[path] {
			continue
		}
		if err := w.watcher.AddRecursive(path, fswatcher.Create|fswatcher.Write|fswatcher.Remove|fswatcher.Rename); err != nil {
			for _, path := range added {
				_ = w.watcher.Remove(path)
			}
			return err
		}
		added = append(added, path)
	}
	// Commit only after all new registrations succeed.
	w.dependencies, w.roots = d, roots
	for _, path := range roots {
		delete(old, path)
	}
	for path := range old {
		_ = w.watcher.Remove(path)
	}
	return nil
}
