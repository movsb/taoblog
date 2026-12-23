package service

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/movsb/taoblog/service/micros/auth/user"
	"github.com/movsb/taoblog/service/models"
	"github.com/phuslu/lru"
)

type mirrorTestGetter struct {
	country string
	calls   atomic.Int32
	lookup  func(context.Context) (string, string, bool, error)
}

func (g *mirrorTestGetter) GetCountry() string { return g.country }
func (g *mirrorTestGetter) GetFileURL(ctx context.Context, _ bool, _ *models.File, _ time.Duration) (string, string, bool, error) {
	g.calls.Add(1)
	return g.lookup(ctx)
}

type mirrorTestReader struct{ *bytes.Reader }

func (*mirrorTestReader) Close() error { return nil }

type mirrorTestFS struct{}

func (mirrorTestFS) Open(name string) (fs.File, error) {
	file := &models.File{PostID: 1, Path: name, Size: 128 << 10}
	return file.FsFile(&mirrorTestReader{bytes.NewReader(make([]byte, file.Size))}), nil
}

func mirrorTestRequest() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/1/file.jpg", nil)
	ctx := user.NewContext(r.Context(), user.Guest, user.Localhost, "test")
	user.Context(ctx).InChina = true
	return r.WithContext(ctx)
}

func mirrorTestService() *Service {
	return &Service{fileURLs: lru.NewLRUCache[_FileURLCacheKey, *_FileURLCacheValue](32)}
}

func mirrorTestLookup(context.Context) (string, string, bool, error) {
	return "https://example.com/file", "https://example.com/head", false, nil
}

func TestMirrorFailureSkipsOnlyFailedProvider(t *testing.T) {
	s := mirrorTestService()
	failed := &mirrorTestGetter{country: "china", lookup: func(context.Context) (string, string, bool, error) {
		return "", "", false, errors.New("storage unavailable")
	}}
	healthy := &mirrorTestGetter{country: "america", lookup: mirrorTestLookup}
	s.RegisterFileURLGetter("aliyun", failed)
	s.RegisterFileURLGetter("r2", healthy)
	r := mirrorTestRequest()
	post := &models.Post{ID: 1, Status: models.PostStatusPublic}
	for _, path := range []string{"a.jpg", "b.jpg"} {
		val := s.getFasterFileURL(r, mirrorTestFS{}, post, path)
		if val == nil || val.Get != "https://example.com/file" {
			t.Fatal("failed provider prevented using another mirror")
		}
	}
	if failed.calls.Load() != 1 || healthy.calls.Load() != 2 {
		t.Fatalf("failed=%d, healthy=%d", failed.calls.Load(), healthy.calls.Load())
	}
	raw, _ := s.fileURLGetters.Load("aliyun")
	state := raw.(*fileURLGetter)
	if remaining := time.Until(time.Unix(0, state.retryAt.Load())); remaining < 55*time.Second || remaining > time.Minute {
		t.Fatalf("unexpected provider cooldown: %v", remaining)
	}
	state.retryAt.Store(time.Now().Add(-time.Second).UnixNano())
	s.getFasterFileURL(r, mirrorTestFS{}, post, "c.jpg")
	if failed.calls.Load() != 2 {
		t.Fatal("provider was not retried after cooldown")
	}
}

func TestCachedMirrorFailureUsesAnotherProvider(t *testing.T) {
	var heads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		heads.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	s := mirrorTestService()
	china := &mirrorTestGetter{country: "china", lookup: mirrorTestLookup}
	s.RegisterFileURLGetter("aliyun", china)
	s.RegisterFileURLGetter("r2", &mirrorTestGetter{country: "america", lookup: mirrorTestLookup})
	raw, _ := s.fileURLGetters.Load("aliyun")
	state := raw.(*fileURLGetter)
	s.fileURLs.Set(_FileURLCacheKey{Pid: 1, Status: models.PostStatusPublic, Path: "file.jpg", China: true}, &_FileURLCacheValue{
		Time: time.Now(), Source: state, Get: server.URL, Head: server.URL,
	})
	val := s.getFasterFileURL(mirrorTestRequest(), mirrorTestFS{}, &models.Post{ID: 1, Status: models.PostStatusPublic}, "file.jpg")
	if val == nil || val.Get != "https://example.com/file" || heads.Load() != 1 || china.calls.Load() != 0 {
		t.Fatal("cached mirror failure did not fall back to another provider")
	}
	if state.retryAt.Load() <= time.Now().UnixNano() {
		t.Fatal("cached HEAD failure did not pause its provider")
	}
}

func TestMirrorLookupsShareTimeout(t *testing.T) {
	s := mirrorTestService()
	stalled := func(ctx context.Context) (string, string, bool, error) {
		<-ctx.Done()
		return "", "", false, ctx.Err()
	}
	a, b := &mirrorTestGetter{country: "china", lookup: stalled}, &mirrorTestGetter{country: "china", lookup: stalled}
	s.RegisterFileURLGetter("aliyun", a)
	s.RegisterFileURLGetter("cos", b)
	start := time.Now()
	val := s.getFasterFileURL(mirrorTestRequest(), mirrorTestFS{}, &models.Post{ID: 1, Status: models.PostStatusPublic}, "file.jpg")
	if val != nil || time.Since(start) > fileURLLookupTimeout+time.Second {
		t.Fatal("unavailable mirrors did not return for local fallback within the shared timeout")
	}
	if a.calls.Load() != 1 || b.calls.Load() != 1 {
		t.Fatal("providers were not queried concurrently")
	}
}

func TestSelectingMirrorDoesNotPauseCanceledProvider(t *testing.T) {
	s := mirrorTestService()
	canceled := make(chan struct{})
	s.RegisterFileURLGetter("r2", &mirrorTestGetter{country: "america", lookup: func(ctx context.Context) (string, string, bool, error) {
		<-ctx.Done()
		defer close(canceled)
		return "", "", false, ctx.Err()
	}})
	s.RegisterFileURLGetter("aliyun", &mirrorTestGetter{country: "china", lookup: mirrorTestLookup})
	val := s.getFasterFileURL(mirrorTestRequest(), mirrorTestFS{}, &models.Post{ID: 1, Status: models.PostStatusPublic}, "file.jpg")
	if val == nil || val.Source.GetCountry() != "china" {
		t.Fatal("preferred mirror not selected")
	}
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("unused lookup was not canceled")
	}
	raw, _ := s.fileURLGetters.Load("r2")
	if raw.(*fileURLGetter).retryAt.Load() != 0 {
		t.Fatal("canceled provider should not be treated as unavailable")
	}
}

func TestMirrorTimeoutKeepsHealthyProvider(t *testing.T) {
	s := mirrorTestService()
	stalled := &mirrorTestGetter{country: "china", lookup: func(ctx context.Context) (string, string, bool, error) {
		<-ctx.Done()
		return "", "", false, ctx.Err()
	}}
	s.RegisterFileURLGetter("aliyun", stalled)
	s.RegisterFileURLGetter("r2", &mirrorTestGetter{country: "america", lookup: mirrorTestLookup})
	post := &models.Post{ID: 1, Status: models.PostStatusPublic}
	start := time.Now()
	val := s.getFasterFileURL(mirrorTestRequest(), mirrorTestFS{}, post, "a.jpg")
	if val == nil || val.Source.GetCountry() != "america" || time.Since(start) > fileURLLookupTimeout+time.Second {
		t.Fatal("timed-out provider prevented using the healthy mirror")
	}
	start = time.Now()
	val = s.getFasterFileURL(mirrorTestRequest(), mirrorTestFS{}, post, "b.jpg")
	if val == nil || time.Since(start) > time.Second || stalled.calls.Load() != 1 {
		t.Fatal("next file still waited for the unavailable provider")
	}
}

func TestMirrorPanicUsesAnotherProvider(t *testing.T) {
	s := mirrorTestService()
	s.RegisterFileURLGetter("aliyun", &mirrorTestGetter{country: "china", lookup: func(context.Context) (string, string, bool, error) {
		panic("storage adapter failed")
	}})
	s.RegisterFileURLGetter("r2", &mirrorTestGetter{country: "america", lookup: mirrorTestLookup})
	val := s.getFasterFileURL(mirrorTestRequest(), mirrorTestFS{}, &models.Post{ID: 1, Status: models.PostStatusPublic}, "file.jpg")
	if val == nil || val.Source.GetCountry() != "america" {
		t.Fatal("adapter panic prevented using another mirror")
	}
	raw, _ := s.fileURLGetters.Load("aliyun")
	if raw.(*fileURLGetter).retryAt.Load() <= time.Now().UnixNano() {
		t.Fatal("panicking adapter was not paused")
	}
}
