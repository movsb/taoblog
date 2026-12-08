package config_test

import (
	"testing"

	"github.com/movsb/taoblog/cmd/config"
)

func TestMailerIdentity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		account   string
		from      string
		wantError bool
	}{
		{"separate sender", "smtp-user", "sender@example.com", false},
		{"legacy sender", "sender@example.com", "", false},
		{"invalid sender", "smtp-user", "invalid", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := config.NotificationMailerConfig{Account: tc.account, From: tc.from}
			err := c.BeforeSet(nil, c)
			if (err != nil) != tc.wantError {
				t.Fatalf("BeforeSet() = %v, wantError %v", err, tc.wantError)
			}
		})
	}
}
