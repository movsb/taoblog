package theme

import (
	"context"
	"net/http"

	"github.com/movsb/taoblog/cmd/config"
	"github.com/movsb/taoblog/protocols/go/proto"
	"github.com/movsb/taoblog/service"
	"github.com/movsb/taoblog/service/micros/auth"
	"github.com/movsb/taoblog/theme/modules/canonical"
)

// NewHandler 根据全站配置选择独立主题，配置保存后下一次请求立即生效。
func NewHandler(ctx context.Context, devMode bool, cfg *config.Config, server proto.TaoBlogServer, impl interface {
	service.ToBeImplementedByRpc
	canonical.FileServer
}, searcher proto.SearchServer, userManager *auth.UserManager, authFrontend *auth.Auth) http.Handler {
	handlers := make(map[string]http.Handler, len(definitions))
	for name := range definitions {
		t := newNamed(ctx, name, devMode, cfg, server, impl, searcher, userManager, authFrontend)
		handlers[name] = canonical.New(t, impl)
	}
	return &configuredHandler{cfg: cfg, handlers: handlers}
}

type configuredHandler struct {
	cfg      *config.Config
	handlers map[string]http.Handler
}

func (h *configuredHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	selected := h.handlers[string(h.cfg.Theme.Name)]
	if selected == nil {
		selected = h.handlers["blog"]
	}
	selected.ServeHTTP(w, r)
}
