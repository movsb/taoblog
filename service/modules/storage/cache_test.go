package storage

import (
	"io"
	"io/fs"
	"os"
	"sync"
	"testing"
	"time"
)

func testFileCache(t *testing.T) *FileCache {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fc := NewFileCache(root)
	t.Cleanup(func() { fc.Close(); root.Close() })
	return fc
}

func TestFileCacheRejectsTruncatedFile(t *testing.T) {
	fc := testFileCache(t)
	if err := fc.Create(1, "digest", []byte("ok")); err != nil {
		t.Fatal(err)
	}
	if _, err := fc.Open(1, "digest", 10); !os.IsNotExist(err) {
		t.Fatalf("invalid cache accepted: %v", err)
	}
	if _, err := fc.root.Stat(fc.pathOf(1, "digest")); !os.IsNotExist(err) {
		t.Fatalf("invalid cache retained: %v", err)
	}
}

func TestFileCacheEvictsLeastRecentlyUsed(t *testing.T) {
	fc := testFileCache(t)
	fc.maxSize = 6
	for _, digest := range []string{"old", "recent"} {
		if err := fc.Create(1, digest, []byte("abc")); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-time.Hour)
	if err := fc.root.Chtimes(fc.pathOf(1, "old"), past, past); err != nil {
		t.Fatal(err)
	}
	if err := fc.Create(1, "new", []byte("def")); err != nil {
		t.Fatal(err)
	}
	if _, err := fc.Open(1, "old", 3); !os.IsNotExist(err) {
		t.Fatalf("old cache retained: %v", err)
	}
	f, err := fc.Open(1, "recent", 3)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := fc.Create(1, "oversized", []byte("1234567")); err != nil {
		t.Fatal(err)
	}
	if _, err := fc.Open(1, "oversized", 7); !os.IsNotExist(err) {
		t.Fatalf("oversized cache stored: %v", err)
	}
}

func TestFileCacheStartupPreservesExpiry(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, name := range []string{"expired", ".cache-interrupted"} {
		if err := root.WriteFile(name, []byte("stale"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-25 * time.Hour)
	if err := root.Chtimes("expired", past, past); err != nil {
		t.Fatal(err)
	}
	fc := NewFileCache(root)
	defer fc.Close()
	for _, name := range []string{"expired", ".cache-interrupted"} {
		if _, err := root.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("stale file %s retained: %v", name, err)
		}
	}
}

func TestFileCacheConcurrentReadersAndWriters(t *testing.T) {
	fc := testFileCache(t)
	data := []byte("complete attachment")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				if err := fc.Create(1, "same", data); err != nil {
					t.Error(err)
					return
				}
				f, err := fc.Open(1, "same", int64(len(data)))
				if err != nil {
					t.Error(err)
					return
				}
				got, err := io.ReadAll(f)
				f.Close()
				if err != nil || string(got) != string(data) {
					t.Errorf("partial cache: %q, %v", got, err)
					return
				}
			}
		})
	}
	wg.Wait()
	entries, err := fs.ReadDir(fc.root.FS(), ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("temporary files retained: %v", entries)
	}
}

func TestFileCacheAccessPersistsAcrossRestart(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	fc := NewFileCache(root)
	if err := fc.Create(1, "hot", []byte("abc")); err != nil {
		fc.Close()
		t.Fatal(err)
	}
	past := time.Now().Add(-23 * time.Hour)
	if err := root.Chtimes(fc.pathOf(1, "hot"), past, past); err != nil {
		fc.Close()
		t.Fatal(err)
	}
	f, err := fc.Open(1, "hot", 3)
	fc.Close()
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	next := NewFileCache(root)
	defer next.Close()
	info, err := root.Stat(next.pathOf(1, "hot"))
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(info.ModTime()) > time.Minute {
		t.Fatal("last access did not survive restart")
	}
}

func TestFileCacheDeletePost(t *testing.T) {
	fc := testFileCache(t)
	for _, pid := range []int{101, 102} {
		for _, digest := range []string{"original", "generated", "orphan"} {
			if err := fc.Create(pid, digest, []byte("data")); err != nil {
				t.Fatal(err)
			}
		}
	}
	for range 2 {
		if err := fc.DeletePost(101); err != nil {
			t.Fatal(err)
		}
	}
	for _, digest := range []string{"original", "generated", "orphan"} {
		if _, err := fc.Open(101, digest, 4); !os.IsNotExist(err) {
			t.Fatalf("deleted cache: %v", err)
		}
		file, err := fc.Open(102, digest, 4)
		if err != nil {
			t.Fatal(err)
		}
		file.Close()
	}
}
