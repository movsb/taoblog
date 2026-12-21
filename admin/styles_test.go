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
