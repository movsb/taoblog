package reminders

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/protocols/go/proto"
	"github.com/movsb/taoblog/service/modules/calendar"
)

type deleteTestStore struct {
	utils.PluginStorage
	posts string
}

func (s *deleteTestStore) SetString(key, value string) error {
	if key == "posts" {
		s.posts = value
	}
	return nil
}

func TestDeletePostReminders(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	cal := calendar.NewCalendarService(func() time.Time { return now })
	store := &deleteTestStore{}
	task := &Task{store: store, sched: NewScheduler(cal, func() time.Time { return now }), posts: map[int]struct{}{101: {}, 102: {}}}
	for _, id := range []int{101, 102} {
		r, err := ParseReminder([]byte("title: test\ndates:\n  start: 2026-12-18\nremind:\n  daily: true\n  every: [1d]\n"), time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if err := task.sched.AddReminder(id, 2, r); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := task.DeletePost(101); err != nil {
			t.Fatal(err)
		}
	}
	var ids []int
	if err := json.Unmarshal([]byte(store.posts), &ids); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != 102 {
		t.Fatalf("persisted posts: %v", ids)
	}
	// 午夜刷新不能重新生成已删除文章的每日/周期事件。
	task.sched.UpdateDaily()
	task.sched.UpdateEvery()
	count := 0
	cal.Each(calendar.AnyKind, func(e *calendar.Event) {
		if e.PostID == 101 {
			t.Error("deleted reminder reappeared")
		}
		if e.PostID == 102 {
			count++
		}
	})
	if count == 0 {
		t.Fatal("other post reminders lost")
	}
}

func (s *deleteTestStore) GetIntegerDefault(string, int64) (int64, error) { return 0, nil }
func (s *deleteTestStore) SetInteger(string, int64) error                 { return nil }

type deleteScanServer struct {
	proto.UnimplementedTaoBlogServer
	started chan struct{}
	resume  chan struct{}
}

func (s *deleteScanServer) ListPosts(context.Context, *proto.ListPostsRequest) (*proto.ListPostsResponse, error) {
	close(s.started)
	<-s.resume
	return &proto.ListPostsResponse{Posts: []*proto.Post{{
		Id: 101, UserId: 2, SourceType: "markdown",
		Source: "# reminder\n```reminder\ntitle: test\ndates:\n  start: 2026-12-18\nremind:\n  daily: true\n```\n",
	}}}, nil
}

func TestDeletePostDuringReminderScan(t *testing.T) {
	cal := calendar.NewCalendarService(time.Now)
	svc := &deleteScanServer{started: make(chan struct{}), resume: make(chan struct{})}
	store := &deleteTestStore{}
	task := &Task{svc: svc, store: store, sched: NewScheduler(cal, time.Now), timezone: func() *time.Location { return time.UTC }, posts: map[int]struct{}{}}
	scanned := make(chan error, 1)
	go func() { scanned <- task.runOnce(t.Context()) }()
	<-svc.started
	deleted := make(chan error, 1)
	go func() { deleted <- task.DeletePost(101) }()
	select {
	case err := <-deleted:
		t.Fatalf("deletion did not wait for the active scan: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(svc.resume)
	if err := <-scanned; err != nil {
		t.Fatal(err)
	}
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	task.sched.UpdateDaily()
	cal.Each(calendar.AnyKind, func(e *calendar.Event) {
		if e.PostID == 101 {
			t.Error("stale scan restored a deleted reminder")
		}
	})
	if _, ok := task.posts[101]; ok {
		t.Fatal("stale scan restored persisted reminder")
	}
}
