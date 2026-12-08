package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/movsb/taoblog/service/micros/auth/user"
)

func TestMailValidation(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		actor      *user.User
		status     int
	}{
		{"guest", `{}`, user.Guest, http.StatusForbidden},
		{"invalid JSON", `{`, user.System, http.StatusBadRequest},
		{"invalid recipient", `{"to":"invalid"}`, user.System, http.StatusBadRequest},
		{"missing config", `{"to":"to@example.com"}`, user.System, http.StatusBadRequest},
		{"invalid server", `{"to":"to@example.com","config":{"server":"invalid","account":"smtp-user"}}`, user.System, http.StatusBadRequest},
		{"missing sender", `{"to":"to@example.com","config":{"server":"localhost:587","account":"smtp-user"}}`, user.System, http.StatusBadRequest},
		{"invalid sender", `{"to":"to@example.com","config":{"server":"localhost:587","account":"smtp-user","from":"invalid"}}`, user.System, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/config/test-mail", strings.NewReader(tc.body))
			r = r.WithContext(user.TestingUserContextForServer(tc.actor))
			w := httptest.NewRecorder()
			(&Admin{}).postTestMail(w, r)
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tc.status, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), `"error"`) {
				t.Fatalf("missing error: %s", w.Body.String())
			}
		})
	}
}
