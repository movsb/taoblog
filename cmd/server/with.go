package server

import (
	"net"
	"net/http"
	"time"

	"github.com/movsb/taoblog/cmd/config"
	"google.golang.org/grpc"
)

type With func(s *Server)

// 本地笔记本始终从本机读取附件，不查询外部加速地址。
func WithLocalFilesOnly() With {
	return func(s *Server) { s.localFilesOnly = true }
}

// 禁用 HTTP 访问日志。
func WithoutAccessLog() With {
	return func(s *Server) { s.disableAccessLog = true }
}

// 使用已经绑定的监听器，供内嵌应用分配本机端口。
func WithHTTPListener(listener net.Listener) With {
	return func(s *Server) { s.httpListener = listener }
}

// 在现有认证和路由之外包装 HTTP 入口。
func WithHTTPHandler(wrapper func(http.Handler) http.Handler) With {
	return func(s *Server) { s.httpHandler = wrapper }
}

// 禁用文件存储的磁盘缓存，供本地笔记本直接读取文件数据库。
func WithoutFileCache() With {
	return func(s *Server) { s.disableFileCache = true }
}

// 请求节流器。
func WithRequestThrottler(throttler grpc.UnaryServerInterceptor) With {
	return func(s *Server) {
		s.throttler = throttler
		s.throttlerEnabled.Store(true)
	}
}

// 是否自动创建第一篇（自动生成的）文章。
func WithCreateFirstPost() With {
	return func(s *Server) {
		s.createFirstPost = true
	}
}

func WithTimezone(loc *time.Location) With {
	return func(s *Server) {
		s.initialTimezone = loc
	}
}

// 是否创建自动化 Git 仓库同步提交任务。
//
// 此任务自动把文章变更提交到 Git 仓库。
func WithGitSyncTask(b bool) With {
	return func(s *Server) {
		s.initGitSyncTask = b
	}
}

func WithBackupTasks(b bool) With {
	return func(s *Server) {
		s.initBackupTasks = b
	}
}

func WithRSS(b bool) With {
	return func(s *Server) {
		s.initRssTasks = b
	}
}

func WithMonitorDomain(b bool, initialDelay bool) With {
	return func(s *Server) {
		s.initMonitorDomain = b
		s.initMonitorDomainDelay = initialDelay
	}
}

func WithMonitorCerts(b bool) With {
	return func(s *Server) {
		s.initMonitorCerts = b
	}
}

// WithConfigOverride 设置一个函数来覆盖配置加载后的配置。
func WithConfigOverride(fn func(*config.Config) bool) With {
	return func(s *Server) {
		s.configOverride = fn
	}
}

func WithYearProgress() With {
	return func(s *Server) {
		s.initYearProgress = true
	}
}

func WithLiveCheck() With {
	return func(s *Server) {
		s.initLiveCheck = true
	}
}

func WithReviewerTask() With {
	return func(s *Server) {
		s.initReviewerTask = true
	}
}

// 显式接入 CalDAV 提醒事项服务；默认不注册任何 DAV/发现路由。
func WithCalDAV() With {
	return func(s *Server) { s.initCalDAV = true }
}
