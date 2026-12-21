package admin

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/movsb/taoblog/service/modules/dynamic"
)

func TestAdminStylesAreLocal(t *testing.T) {
	dynamic.New(func() {})
	a := &Admin{prefix: "/manage/blog/"}
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/manage/blog/style.css", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("后台样式响应错误：%d %s", w.Code, w.Header())
	}
	if !strings.Contains(w.Body.String(), "body.admin.profile") {
		t.Fatal("后台样式入口缺少后台规则")
	}
	if strings.Contains(string(dynamic.GetStyles()), "body.admin.profile") {
		t.Fatal("后台样式不应进入公共动态样式")
	}
	files, err := fs.Glob(_embed, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		content, err := fs.ReadFile(_embed, file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(content), `href="{{adminStyleURL}}"`) || strings.Contains(string(content), `href="/style.css`) {
			t.Errorf("%s 仍依赖前台主题样式", file)
		}
	}
}

func TestAdminScriptsAreLocal(t *testing.T) {
	dynamic.New(func() {})
	a := &Admin{prefix: "/manage/blog/"}
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/manage/blog/script.js", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("后台脚本响应错误：%d %s", w.Code, w.Header())
	}
	for _, marker := range []string{"class PostManagementAPI", "WebAuthn.prototype.register", "checkingSession", "readFileAsDataURL"} {
		if !strings.Contains(w.Body.String(), marker) {
			t.Errorf("后台缺少脚本：%s", marker)
		}
		if strings.Contains(string(dynamic.GetScripts()), marker) {
			t.Errorf("后台脚本泄漏到全局：%s", marker)
		}
	}
	for _, marker := range []string{"class WebAuthn", "TaoBlog.login", "getUserID", "decodeResponse"} {
		if !strings.Contains(string(dynamic.GetScripts()), marker) {
			t.Errorf("公共登录缺少脚本：%s", marker)
		}
	}
	files, _ := fs.Glob(_embed, "templates/*.html")
	for _, file := range files {
		content, _ := fs.ReadFile(_embed, file)
		text := string(content)
		shared := strings.Index(text, `<script src="/script.js`)
		local := strings.Index(text, `<script src="{{adminScriptURL}}"`)
		if shared < 0 || local < shared {
			t.Errorf("%s 应先加载公共脚本，再加载后台脚本", file)
		}
	}
}
