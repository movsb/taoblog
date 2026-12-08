package mailer

import (
	"net/smtp"
	"strings"
	"testing"
)

func TestSenderIdentity(t *testing.T) {
	for _, from := range []string{"sender@example.com", ""} {
		t.Run(from, func(t *testing.T) {
			m := NewMailer("localhost:587", "smtp-user", "secret", from)
			_, response, err := m.auth.Start(&smtp.ServerInfo{Name: "localhost"})
			if err != nil || string(response) != "\x00smtp-user\x00secret" {
				t.Fatalf("unexpected authentication: %q, %v", response, err)
			}
			want := from
			if want == "" {
				want = "smtp-user"
			}
			if m.from != want {
				t.Fatalf("sender = %q, want %q", m.from, want)
			}
			body := writeBody("subject", "body", User{Name: "Blog", Address: m.from}, nil)
			if !strings.Contains(string(body), "<"+want+">\r\n") {
				t.Fatalf("unexpected From header: %s", body)
			}
		})
	}
}
