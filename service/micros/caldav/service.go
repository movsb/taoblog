// Package caldav 提供仅支持 VTODO 的 CalDAV 服务。
package caldav

import (
	"context"
	"net/http"
	"path"
	"strings"

	"github.com/movsb/taorm"
)

// Authenticate 使用已有账户校验凭证，返回真实用户编号。游客与系统账户不能登录。
type Authenticate func(context.Context, string, string) (int64, error)

type Service struct {
	db     *taorm.DB
	prefix string
	auth   Authenticate
}

func New(db *taorm.DB, prefix string, auth Authenticate) *Service {
	if db == nil || auth == nil || !strings.HasPrefix(prefix, "/") || path.Clean(prefix) == "/" {
		panic("CalDAV 初始化参数无效")
	}
	return &Service{db: db, prefix: path.Clean(prefix) + "/", auth: auth}
}

func (s *Service) Register(mux *http.ServeMux) {
	// 明确注册无末尾斜杠的入口，避免 ServeMux 自动重定向 DAV 写请求。
	mux.Handle(strings.TrimSuffix(s.prefix, "/"), s)
	mux.Handle(s.prefix, s)
	mux.HandleFunc("/.well-known/caldav", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", s.prefix)
		w.WriteHeader(http.StatusMovedPermanently)
	})
}
