// Command dev rebuilds and restarts the server when it receives SIGUSR1.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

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
	s.cmd.Stdout, s.cmd.Stderr = os.Stdout, os.Stderr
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

func run(ctx context.Context, args []string, restarts <-chan os.Signal) error {
	directory, err := os.MkdirTemp("", "taoblog-dev-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	var service server
	defer service.stop()
	binary := filepath.Join(directory, "server")
	rebuild := func() error {
		log.Print("[dev] 构建编辑器")
		if err := command(ctx, "./setup/scripts/build-editor.sh"); err != nil {
			return fmt.Errorf("编辑器构建失败，保留原服务：%w", err)
		}
		log.Print("[dev] 编译服务")
		if err := command(ctx, "go", "build", "-o", binary, "main.go"); err != nil {
			return fmt.Errorf("Go 编译失败，保留原服务：%w", err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		service.stop()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return service.start(binary, args)
	}
	if err := rebuild(); err != nil {
		return err
	}

	log.Printf("[dev] Ctrl+R 重建重启，Ctrl+C 退出；PID %d（外部触发：kill -USR1 %d）", os.Getpid(), os.Getpid())
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-restarts:
			err := rebuild()
			if err != nil {
				log.Printf("[dev] %v", err)
			}
		}
	}
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	restarts := make(chan os.Signal, 1)
	signal.Notify(restarts, syscall.SIGUSR1)
	defer signal.Stop(restarts)
	restoreTerminal := keyboardRestarts(restarts)
	defer restoreTerminal()
	if err := run(ctx, os.Args[1:], restarts); err != nil && ctx.Err() == nil {
		log.Print(err)
		restoreTerminal()
		os.Exit(1)
	}
}
