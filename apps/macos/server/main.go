// 本地笔记本服务由 macOS App 启动；标准输入关闭时自动停止。
package main

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/movsb/taoblog/cmd/config"
	"github.com/movsb/taoblog/cmd/server"
	"github.com/movsb/taoblog/modules/version"
	"github.com/movsb/taoblog/service/micros/auth/user"
	"golang.org/x/sys/unix"
)

type launchRequest struct {
	Directory string `json:"directory"`
	Token     string `json:"token"`
}

type manifest struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	ID      string `json:"id"`
}

//go:generate ../../../setup/scripts/build-typescript.sh ../Sources/NotebookApp/Resources/Bridge.ts
func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		json.NewEncoder(os.Stdout).Encode(map[string]string{"error": err.Error()})
		os.Exit(1)
	}
}

func run(input io.Reader, output io.Writer) error {
	scanner := bufio.NewScanner(input)
	if !scanner.Scan() {
		return fmt.Errorf("缺少笔记本启动参数")
	}
	var request launchRequest
	if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
		return err
	}
	if len(request.Token) < 32 {
		return fmt.Errorf("无效的本机会话")
	}
	directory, err := filepath.Abs(request.Directory)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(directory, "notebook.json"))
	if err != nil {
		return fmt.Errorf("无法打开笔记本：%w", err)
	}
	var book manifest
	if err := json.Unmarshal(data, &book); err != nil || book.Format != "taoblog-notebook" || book.Version != 1 || book.ID == "" {
		return fmt.Errorf("不是受支持的笔记本目录")
	}
	lock, err := os.OpenFile(filepath.Join(directory, ".notebook.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return fmt.Errorf("此笔记本已被另一个应用实例打开")
	}
	defer unix.Flock(int(lock.Fd()), unix.LOCK_UN)
	if err := os.Chdir(directory); err != nil {
		return err
	}

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	origin := "http://localhost:" + port
	cfg := config.DefaultConfig()
	cfg.Database = config.DatabaseConfig{
		Posts: filepath.Join(directory, "posts.db"),
		Files: filepath.Join(directory, "files.db"),
		Cache: filepath.Join(directory, "cache.db"),
	}
	cfg.Site.Home = origin + "/"
	cfg.Site.Name = filepath.Base(directory)
	cfg.Server.HTTPListen = listener.Addr().String()
	version.ForceEnableDevMode = "0"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for scanner.Scan() {
		}
		cancel()
	}()

	var instance *server.Server
	instance = server.NewServer(
		server.WithHTTPListener(listener),
		server.WithoutFileCache(),
		server.WithoutAccessLog(),
		server.WithLocalFilesOnly(),
		server.WithConfigOverride(func(config *config.Config) bool {
			// 本机地址由每次启动分配，不能被数据库里的站点设置覆盖。
			config.Site.Home = origin + "/"
			config.Site.Name = filepath.Base(directory)
			// 复用网站数据库时，不启动其中配置的云存储同步。
			config.Site.Sync.R2.Enabled = false
			config.Site.Sync.COS.Enabled = false
			config.Site.Sync.Aliyun.Enabled = false
			config.Site.Sync.Minio.Enabled = false
			return true
		}),
		server.WithHTTPHandler(func(next http.Handler) http.Handler {
			owner, err := instance.Auth().GetUserByID(ctx, int(user.AdminID))
			if err != nil {
				panic(err)
			}
			return protect(next, request.Token, origin, owner.AuthorizationValue())
		}),
	)
	ready := make(chan struct{})
	done := make(chan struct{})
	go func() { defer close(done); instance.Serve(ctx, false, cfg, ready) }()
	select {
	case <-ready:
		if err := json.NewEncoder(output).Encode(map[string]string{"origin": origin}); err != nil {
			cancel()
			<-done
			return err
		}
	case <-ctx.Done():
		<-done
		return ctx.Err()
	}
	<-done
	return nil
}

func protect(next http.Handler, token, origin, authorization string) http.Handler {
	host := strings.TrimPrefix(origin, "http://")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("notebook-session")
		if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(token)) != 1 || r.Host != host {
			http.Error(w, "本机会话无效", http.StatusForbidden)
			return
		}
		if source := r.Header.Get("Origin"); source != "" && source != origin {
			http.Error(w, "请求来源无效", http.StatusForbidden)
			return
		}
		// 前端读取用户编号；接口认证直接使用本地笔记本管理员身份。
		http.SetCookie(w, &http.Cookie{Name: "taoblog.user_id", Value: "2", Path: "/", SameSite: http.SameSiteStrictMode})
		r.Header.Del("Cookie")
		r.Header.Set("Authorization", authorization)
		next.ServeHTTP(w, r)
	})
}
