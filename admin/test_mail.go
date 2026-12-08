package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/movsb/taoblog/cmd/config"
	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/service/micros/auth/user"
	"github.com/movsb/taoblog/service/modules/notify/mailer"
)

func (a *Admin) postTestMail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fail := func(code int, message string) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": message})
	}
	if u := user.Context(r.Context()).User; !u.IsAdmin() && !u.IsSystem() {
		fail(http.StatusForbidden, "此操作无权限。")
		return
	}
	var in struct {
		To     string                          `json:"to"`
		Config config.NotificationMailerConfig `json:"config"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		fail(http.StatusBadRequest, "测试邮件请求格式不正确。")
		return
	}
	in.To = strings.TrimSpace(in.To)
	if !utils.IsEmail(in.To) {
		fail(http.StatusBadRequest, "请输入有效的收件地址。")
		return
	}
	c := in.Config
	if err := c.BeforeSet(nil, c); err != nil {
		fail(http.StatusBadRequest, err.Error())
		return
	}
	if c.Server == "" || c.Account == "" {
		fail(http.StatusBadRequest, "请填写邮件服务器和登录账号。")
		return
	}
	if c.From == "" && !utils.IsEmail(c.Account) {
		fail(http.StatusBadRequest, "登录账号不是邮箱，请填写发件地址。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	m := mailer.NewMailer(c.Server, c.Account, c.Password, c.From)
	if err := m.Send(ctx, "邮件通知测试", "这是一封测试邮件，用于确认邮件通知配置可以正常发送。", a.getName(), []mailer.User{{Address: in.To}}); err != nil {
		if ctx.Err() != nil {
			fail(http.StatusGatewayTimeout, "发送超时或请求已取消，请检查邮件配置及网络连接。")
		} else {
			fail(http.StatusBadGateway, err.Error())
		}
		return
	}
	json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}
