package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/ai"
)

const SessionCookieName = "ig_session"

func requestCookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil || c == nil {
		return ""
	}
	return strings.TrimSpace(c.Value)
}

func (s *Server) handleAuthConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"saasMode":      s.SaaSMode,
		"ssoEnabled":    false,
		"managedAiOnly": false,
		"providerName":  "",
		"defaultModel":  "deepseek-chat",
		"rechargeUrl":   "",
	})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	tc := tenantFromCtx(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": tc.User != nil,
		"user":          tc.User,
		"workspace":     tc.Workspace,
		"authMode":      tc.AuthMode,
	})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if tok := requestCookie(r, SessionCookieName); tok != "" {
		_ = s.Store.RevokeSessionToken(tok)
	}
	if authHdr := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
		if tok := strings.TrimSpace(authHdr[7:]); tok != "" {
			_ = s.Store.RevokeSessionToken(tok)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"loggedOut": true})
}

func (s *Server) handleAIQuota(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":       false,
		"managedAiOnly": false,
		"defaultModel":  "deepseek-chat",
		"models":        []any{},
	})
}

// resolveManagedAIProvider in Community Edition simply uses the caller's BYOK provider config.
func (s *Server) resolveManagedAIProvider(_ context.Context, reqProvider ai.ProviderConfig) (ai.ProviderConfig, int, string, string) {
	return reqProvider, 0, "", ""
}
