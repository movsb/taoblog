// Command dev manages editor builds and Go server restarts in one watcher process.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fswatcher/fswatcher"
)

const debounce = 2 * time.Second

type module struct {
	name    string
	changes chan struct{}
	run     func(context.Context) error
}

func (m *module) notify() {
	select {
	case m.changes <- struct{}{}:
	default:
	}
}

func (m *module) watch(ctx context.Context) {
	var timer *time.Timer
	var ready <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.changes:
			if timer != nil {
				timer.Stop()
			}
			timer = time.NewTimer(debounce)
			ready = timer.C
		case <-ready:
			ready = nil
			if err := m.run(ctx); err != nil && ctx.Err() == nil {
				log.Printf("[dev:%s] %v", m.name, err)
			}
		}
	}
}

func command(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

type server struct {
	cmd  *exec.Cmd
	done chan error
}

func (s *server) stop() {
	if s.cmd == nil {
		return
	}
	_ = s.cmd.Process.Signal(syscall.SIGTERM)
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-s.done:
	case <-timer.C:
		_ = s.cmd.Process.Kill()
		<-s.done
	}
	s.cmd = nil
}

func (s *server) start(binary string, args []string) error {
	s.cmd = exec.Command(binary, append([]string{"server"}, args...)...)
	s.cmd.Stdin, s.cmd.Stdout, s.cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := s.cmd.Start(); err != nil {
		s.cmd = nil
		return err
	}
	s.done = make(chan error, 1)
	cmd, done := s.cmd, s.done
	go func() {
		err := cmd.Wait()
		log.Printf("[dev:go] 服务退出：%v", err)
		done <- err
	}()
	return nil
}

func ignored(path string) bool {
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if strings.HasPrefix(part, ".") && part != "." || part == "node_modules" || part == "vendor" {
			return true
		}
	}
	return false
}

func editorInput(path string) bool {
	return strings.HasPrefix(filepath.ToSlash(path), "admin/editor/") || path == filepath.Join("setup", "scripts", "build-editor.sh")
}

func run(ctx context.Context, args []string) error {
	root, err := filepath.Abs(".")
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err != nil {
		return err
	}
	watcher, err := fswatcher.NewWatcher()
	if err != nil {
		return err
	}
	defer watcher.Close()
	inputs := &dependencyWatches{watcher: watcher, root: root}
	editor := &module{name: "editor", changes: make(chan struct{}, 1), run: func(ctx context.Context) error {
		log.Print("[dev:editor] 构建编辑器")
		return command(ctx, "./setup/scripts/build-editor.sh")
	}}
	// Build editor assets before Go embeds them on the first startup.
	if err := editor.run(ctx); err != nil {
		return err
	}
	initial, err := listDependencies(ctx)
	if err != nil {
		return err
	}
	if err := inputs.update(initial); err != nil {
		return err
	}

	directory, err := os.MkdirTemp("", "taoblog-dev-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	var service server
	defer service.stop()
	binary := filepath.Join(directory, "server")
	goModule := &module{name: "go", changes: make(chan struct{}, 1), run: func(ctx context.Context) error {
		log.Print("[dev:go] 编译服务")
		if err := command(ctx, "go", "build", "-o", binary, "main.go"); err != nil {
			return fmt.Errorf("编译失败，保留原服务：%w", err)
		}
		dependencies, err := listDependencies(ctx)
		if err != nil {
			return err
		}
		if err := inputs.update(dependencies); err != nil {
			return fmt.Errorf("更新监听目录失败，保留原配置和服务：%w", err)
		}
		service.stop()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return service.start(binary, args)
	}}
	workers, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	for _, m := range []*module{editor, goModule} {
		wg.Add(1)
		go func() { defer wg.Done(); m.watch(workers) }()
	}
	goModule.notify()
	log.Print("[dev] 监听编辑器和 Go 源码，连续 2 秒无变化后构建")
	for {
		select {
		case <-ctx.Done():
			return nil
		case err, ok := <-watcher.Errors:
			if !ok {
				return fmt.Errorf("文件监听已关闭")
			}
			return fmt.Errorf("文件监听失败：%w", err)
		case event, ok := <-watcher.Events:
			if !ok {
				return fmt.Errorf("文件监听已关闭")
			}
			path, err := filepath.Rel(root, event.Name)
			if err != nil {
				continue
			}
			if !ignored(path) && editorInput(path) {
				editor.notify()
			}
			if inputs.matches(event.Name) {
				goModule.notify()
			}
		}
	}
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
