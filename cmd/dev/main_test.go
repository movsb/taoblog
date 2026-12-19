package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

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

func TestSignalRebuildsOnlyOnRequestAndKeepsServerOnFailure(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	for _, directory := range []string{"setup/scripts", "tools"} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("setup/scripts/build-editor.sh", "#!/bin/sh\necho editor >> events\n[ ! -f editor-fail ]\n", 0700)
	write("tools/go", `#!/bin/sh
echo build >> events
[ ! -f go-fail ] || exit 1
cat > "$3" <<'SERVER'
#!/bin/sh
echo "start $*" >> events
trap 'echo stop >> events; exit 0' TERM
while :; do sleep .05; done
SERVER
chmod +x "$3"
`, 0700)
	t.Setenv("PATH", filepath.Join(root, "tools")+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	restarts := make(chan os.Signal, 1)
	go func() { done <- run(ctx, []string{"--demo"}, restarts) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("shutdown: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("supervisor did not stop")
		}
	})
	events := func() string { data, _ := os.ReadFile("events"); return string(data) }
	wait := func(predicate func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !predicate() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out: %s", events())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait(func() bool { return strings.Count(events(), "start server --demo") == 1 })
	write("main.go", "edited source", 0600)
	time.Sleep(2200 * time.Millisecond)
	if strings.Count(events(), "build\n") != 1 {
		t.Fatalf("file edit triggered a build: %s", events())
	}
	restarts <- syscall.SIGUSR1
	wait(func() bool { return strings.Count(events(), "start server --demo") == 2 })
	for _, failing := range []string{"editor-fail", "go-fail"} {
		write(failing, "", 0600)
		before := strings.Count(events(), "editor\n")
		restarts <- syscall.SIGUSR1
		wait(func() bool { return strings.Count(events(), "editor\n") > before })
		// Wait for the failing command to finish before changing the fixture.
		time.Sleep(100 * time.Millisecond)
		if strings.Count(events(), "stop\n") != 1 {
			t.Fatalf("failed build stopped old server: %s", events())
		}
		if err := os.Remove(failing); err != nil {
			t.Fatal(err)
		}
	}
	restarts <- syscall.SIGUSR1
	wait(func() bool { return strings.Count(events(), "start server --demo") == 3 })
}
