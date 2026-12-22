package admin

import (
	"net/http"
)

type Option func(a *Admin)

func WithCalDAV(enabled bool) Option {
	return func(a *Admin) { a.caldavEnabled = enabled }
}

func WithWebAuthnHandler(handler func() http.Handler) Option {
	return func(a *Admin) {
		a.webAuthnHandler = handler
	}
}
