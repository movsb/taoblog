package admin

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalTldrawAssets(t *testing.T) {
	statics, err := fs.Sub(_embed, "statics")
	if err != nil {
		t.Fatal(err)
	}
	a := &Admin{prefix: "/manage/blog/", rootFS: statics}
	handler := a.Handler()
	for _, name := range []string{
		"fonts/Shantell_Sans-Informal_Regular.woff2",
		"icons/icon/0_merged.svg",
		"translations/zh-cn.json",
		"embed-icons/tldraw.png",
		"LICENSE.md",
	} {
		t.Run(name, func(t *testing.T) {
			file := "tldraw-assets/" + name
			want, err := fs.ReadFile(statics, file)
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, a.prefix+file, nil))
			if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), want) {
				t.Fatalf("embedded asset response: status=%d, bytes=%d", response.Code, response.Body.Len())
			}
		})
	}
}
