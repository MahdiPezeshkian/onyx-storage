// Package auth provides API-key / bearer authentication for remote transports.
package auth

import (
	"crypto/subtle"
	"net/http"
	"strings"

	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
)

// Config holds accepted credentials for remote access.
type Config struct {
	// Enabled turns authentication on. When false, all requests pass.
	Enabled bool `yaml:"enabled" json:"enabled"`
	// APIKeys are accepted raw API keys (Authorization: ApiKey <key> or X-API-Key).
	APIKeys []string `yaml:"api_keys" json:"api_keys"`
	// BearerTokens are accepted bearer tokens (Authorization: Bearer <token>).
	BearerTokens []string `yaml:"bearer_tokens" json:"bearer_tokens"`
}

// Authenticator validates remote credentials.
type Authenticator struct {
	enabled bool
	keys    [][]byte
	bearers [][]byte
}

// New builds an Authenticator from config.
func New(cfg Config) *Authenticator {
	a := &Authenticator{enabled: cfg.Enabled}
	for _, k := range cfg.APIKeys {
		if k != "" {
			a.keys = append(a.keys, []byte(k))
		}
	}
	for _, t := range cfg.BearerTokens {
		if t != "" {
			a.bearers = append(a.bearers, []byte(t))
		}
	}
	if a.enabled && len(a.keys) == 0 && len(a.bearers) == 0 {
		// Enabled with no credentials would lock everyone out unintentionally
		// only if misconfigured; treat as enabled-deny.
	}
	return a
}

// Enabled reports whether authentication is required.
func (a *Authenticator) Enabled() bool {
	return a != nil && a.enabled
}

// Authorize validates an Authorization header value and optional API key header.
func (a *Authenticator) Authorize(authorization, apiKeyHeader string) error {
	if a == nil || !a.enabled {
		return nil
	}

	if apiKeyHeader != "" && matchAny(a.keys, []byte(apiKeyHeader)) {
		return nil
	}

	authz := strings.TrimSpace(authorization)
	if authz == "" {
		return storerr.ErrUnauthorized
	}

	const bearer = "Bearer "
	const apiKey = "ApiKey "
	switch {
	case strings.HasPrefix(authz, bearer):
		token := strings.TrimSpace(authz[len(bearer):])
		if matchAny(a.bearers, []byte(token)) || matchAny(a.keys, []byte(token)) {
			return nil
		}
	case strings.HasPrefix(authz, apiKey):
		key := strings.TrimSpace(authz[len(apiKey):])
		if matchAny(a.keys, []byte(key)) {
			return nil
		}
	default:
		// Accept raw token as bearer fallback.
		if matchAny(a.bearers, []byte(authz)) || matchAny(a.keys, []byte(authz)) {
			return nil
		}
	}
	return storerr.ErrUnauthorized
}

// Middleware enforces authentication on HTTP handlers.
func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	if a == nil || !a.enabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := a.Authorize(r.Header.Get("Authorization"), r.Header.Get("X-API-Key")); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("WWW-Authenticate", `Bearer realm="onyx-storage"`)
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized","code":"UNAUTHORIZED"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func matchAny(candidates [][]byte, got []byte) bool {
	for _, c := range candidates {
		if subtle.ConstantTimeCompare(c, got) == 1 {
			return true
		}
	}
	return false
}
