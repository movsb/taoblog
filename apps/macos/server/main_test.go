package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProtectLocalNotebook(t *testing.T) {
	const token = "local-test-session-token-for-notebook"
	const origin = "http://localhost:32100"
	called := 0
	handler := protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		if r.Header.Get("Authorization") != "owner-authorization" || r.Header.Get("Cookie") != "" {
			t.Fatal("admin injection failed")
		}
		w.WriteHeader(http.StatusNoContent)
	}), token, origin, "owner-authorization")
	for _, tc := range []struct {
		token, host, origin string
		status              int
	}{
		{"", "localhost:32100", "", 403},
		{"wrong", "localhost:32100", "", 403},
		{token, "other.example:32100", "", 403},
		{token, "localhost:32100", "https://other.example", 403},
		{token, "localhost:32100", origin, 204},
		{token, "localhost:32100", "", 204},
	} {
		r := httptest.NewRequest(http.MethodGet, origin+"/admin/notes", nil)
		r.Host = tc.host
		r.Header.Set("Origin", tc.origin)
		r.AddCookie(&http.Cookie{Name: "notebook-session", Value: tc.token})
		r.Header.Set("Authorization", "other-user")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		if response.Code != tc.status {
			t.Fatalf("got %d want %d", response.Code, tc.status)
		}
	}
	if called != 2 {
		t.Fatal(called)
	}
}

// 单独进程验证真实 SQLite、生命周期和目录隔离，避免服务全局状态影响测试。
func TestNotebookServerHelper(t *testing.T) {
	if os.Getenv("TAOBLOG_NOTEBOOK_HELPER") != "1" {
		return
	}
	if err := run(os.Stdin, os.Stdout); err != nil {
		json.NewEncoder(os.Stdout).Encode(map[string]string{"error": err.Error()})
		os.Exit(1)
	}
	os.Exit(0)
}

type localProcess struct {
	command *exec.Cmd
	input   io.WriteCloser
	origin  string
	token   string
}

func startLocal(t *testing.T, directory string) *localProcess {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(executable, "-test.run=^TestNotebookServerHelper$")
	command.Env = append(os.Environ(), "TAOBLOG_NOTEBOOK_HELPER=1")
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	process := &localProcess{command: command, input: input, token: fmt.Sprintf("notebook-test-token-%d-unique", time.Now().UnixNano())}
	// 兜底清理，正常流程通过 stdin EOF 退出。
	t.Cleanup(func() {
		input.Close()
		if command.ProcessState == nil {
			command.Process.Kill()
			command.Wait()
		}
	})
	if err := json.NewEncoder(input).Encode(launchRequest{Directory: directory, Token: process.token}); err != nil {
		t.Fatal(err)
	}
	ready := make(chan map[string]string, 1)
	go func() {
		scanner := bufio.NewScanner(output)
		for scanner.Scan() {
			var response map[string]string
			if json.Unmarshal(scanner.Bytes(), &response) == nil {
				ready <- response
				return
			}
		}
		ready <- nil
	}()
	select {
	case response := <-ready:
		if response["origin"] == "" {
			t.Fatalf("server did not start: %v", response)
		}
		process.origin = response["origin"]
	case <-time.After(30 * time.Second):
		t.Fatal("server startup timed out")
	}
	return process
}

func (p *localProcess) stop(t *testing.T) {
	t.Helper()
	p.input.Close()
	done := make(chan error, 1)
	go func() { done <- p.command.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not stop after stdin EOF")
	}
}

func (p *localProcess) request(t *testing.T, method, path, body string, authenticated bool) (int, string, http.Header) {
	t.Helper()
	request, err := http.NewRequest(method, p.origin+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if authenticated {
		request.AddCookie(&http.Cookie{Name: "notebook-session", Value: p.token})
	}
	request.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(data), response.Header
}

func TestNotebookPersistenceAndIsolation(t *testing.T) {
	create := func(name string) string {
		directory := filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(directory, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "notebook.json"), []byte(`{"format":"taoblog-notebook","version":1,"id":"local-test"}`), 0600); err != nil {
			t.Fatal(err)
		}
		return directory
	}
	directory := create("Personal")
	first := startLocal(t, directory)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	locked := exec.Command(executable, "-test.run=^TestNotebookServerHelper$")
	locked.Env = append(os.Environ(), "TAOBLOG_NOTEBOOK_HELPER=1")
	launch, err := json.Marshal(launchRequest{Directory: directory, Token: first.token})
	if err != nil {
		t.Fatal(err)
	}
	locked.Stdin = bytes.NewReader(append(launch, '\n'))
	if output, err := locked.Output(); err == nil || !strings.Contains(string(output), "已被另一个应用实例打开") {
		t.Fatal("same notebook can be opened by a second server")
	}
	if code, _, _ := first.request(t, "GET", "/admin/notes", "", false); code != 403 {
		t.Fatalf("local admin access: %d", code)
	}
	if code, body, _ := first.request(t, "GET", "/admin/notes", "", true); code != 200 || !strings.Contains(body, "开始记录你的想法") {
		t.Fatalf("empty notebook: %d", code)
	}
	code, _, header := first.request(t, "GET", "/admin/notes?new=1", "", true)
	if code != 302 {
		t.Fatalf("create note: %d", code)
	}
	location, err := url.Parse(header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	id := location.Query().Get("id")
	code, body, _ := first.request(t, "GET", "/admin/notes?id="+id+"&pane=1", "", true)
	var post struct {
		Modified int64 `json:"modified"`
	}
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "TaoBlog.posts[") {
			_, source, _ := strings.Cut(line, " = ")
			if err := json.Unmarshal([]byte(strings.TrimSuffix(source, ";")), &post); err != nil {
				t.Fatal(err)
			}
		}
	}
	if code != 200 || post.Modified == 0 {
		t.Fatalf("get note: %d: %s", code, body)
	}
	code, body, _ = first.request(t, "PATCH", "/v3/posts/"+id, fmt.Sprintf(`{"post":{"id":%s,"modified":%d,"source":"# Local persistence test","source_type":"markdown"},"update_mask":"source,sourceType"}`, id, post.Modified), true)
	if code != 200 {
		t.Fatalf("save note: %d: %s", code, body)
	}

	second := startLocal(t, create("Work"))
	if first.origin == second.origin {
		t.Fatal("independent notebooks must use independent ports")
	}
	if code, body, _ := second.request(t, "GET", "/admin/notes", "", true); code != 200 || !strings.Contains(body, "开始记录你的想法") || strings.Contains(body, "Local persistence test") {
		t.Fatal("second notebook is not empty and isolated")
	}
	second.stop(t)
	first.stop(t)
	for _, name := range []string{"posts.db", "files.db", "cache.db"} {
		if _, err := os.Stat(filepath.Join(directory, name)); err != nil {
			t.Fatal(err)
		}
	}
	reopened := startLocal(t, directory)
	if code, body, _ := reopened.request(t, "GET", "/admin/notes?id="+id, "", true); code != 200 || !strings.Contains(body, "Local persistence test") {
		t.Fatalf("saved note missing after reopen: %d", code)
	}
	reopened.stop(t)
}
