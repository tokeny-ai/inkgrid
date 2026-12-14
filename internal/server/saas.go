package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/store"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

type tenantCtxKey struct{}

type TenantContext struct {
	Workspace *store.WorkspaceRecord
	User      *store.UserRecord
	APIKey    *store.APIKeyRecord
	Embed     *embedClaims
	AuthMode  string // "apikey" | "embed" | "session" | "workspace_header" | "default"
}

func tenantFromCtx(ctx context.Context) *TenantContext {
	if tc, ok := ctx.Value(tenantCtxKey{}).(*TenantContext); ok && tc != nil && tc.Workspace != nil {
		return tc
	}
	return &TenantContext{
		Workspace: &store.WorkspaceRecord{
			ID:                 store.DefaultWorkspaceID,
			Name:               "默认工作空间",
			Plan:               store.PlanPro,
			MonthlyRenderLimit: 20000,
			MaxCustomTemplates: 100,
			MaxBatchSize:       500,
			MaxAPIKeys:         10,
			RPMLimit:           300,
			AIMonthlyLimit:     300,
		},
		AuthMode: "default",
	}
}

func (s *Server) currentWorkspaceID(ctx context.Context) string {
	return tenantFromCtx(ctx).Workspace.ID
}

// maxLoginAttemptsPerMinute throttles password guessing per account (keys "login:<email>").
const maxLoginAttemptsPerMinute = 10

// maxFreeWorkspacesPerUser caps Free workspaces a SaaS user owns (the one created at sign-up).
const maxFreeWorkspacesPerUser = 1

// rpmLimiterSweepSize bounds the bucket map: once exceeded, expired windows are dropped.
const rpmLimiterSweepSize = 10000

// Per-key sliding minute rate limiter (pure stdlib, zero external deps).
type rpmLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rpmBucket
}

type rpmBucket struct {
	windowStart time.Time
	count       int
}

func newRPMLimiter() *rpmLimiter {
	return &rpmLimiter{buckets: make(map[string]*rpmBucket)}
}

func (l *rpmLimiter) allow(key string, limit int) (allowed bool, remaining int, resetSec int) {
	if limit <= 0 {
		return true, 9999, 60
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[key]
	if !ok || now.Sub(b.windowStart) >= time.Minute {
		if !ok && len(l.buckets) >= rpmLimiterSweepSize {
			for k, old := range l.buckets {
				if now.Sub(old.windowStart) >= time.Minute {
					delete(l.buckets, k)
				}
			}
		}
		b = &rpmBucket{windowStart: now, count: 0}
		l.buckets[key] = b
	}
	if b.count >= limit {
		rem := int(time.Until(b.windowStart.Add(time.Minute)).Seconds())
		if rem < 1 {
			rem = 1
		}
		return false, 0, rem
	}
	b.count++
	remSec := int(time.Until(b.windowStart.Add(time.Minute)).Seconds())
	if remSec < 1 {
		remSec = 1
	}
	return true, limit - b.count, remSec
}

func (s *Server) isPublicAPIPath(method, path string) bool {
	if !strings.HasPrefix(path, "/api/") {
		return true
	}
	if method == http.MethodOptions {
		return true
	}
	switch {
	case path == "/api/v1/health":
		return true
	case strings.HasPrefix(path, "/api/v1/fonts/"):
		return true
	case strings.HasPrefix(path, "/api/v1/auth/"):
		return true
	case strings.HasPrefix(path, "/api/v1/marketplace") && method == http.MethodGet:
		return true
	case path == "/api/v1/saas/plans" && method == http.MethodGet:
		return true
	case strings.HasPrefix(path, "/api/v1/invite-links/") && method == http.MethodGet:
		return true
	}
	return false
}

func isMeteredRatePath(path string) bool {
	return strings.Contains(path, "/render") || strings.HasPrefix(path, "/api/v1/ai/")
}

func (s *Server) withSaaS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		tc := &TenantContext{AuthMode: "default"}
		apiKeyRaw := strings.TrimSpace(r.Header.Get("X-API-Key"))
		authHdr := strings.TrimSpace(r.Header.Get("Authorization"))
		bearer := ""
		if strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
			bearer = strings.TrimSpace(authHdr[7:])
		}
		if apiKeyRaw == "" && strings.HasPrefix(bearer, "ig_live_") {
			apiKeyRaw = bearer
			bearer = ""
		}
		cookieToken := requestCookie(r, SessionCookieName)

		var candidates []string
		if bearer != "" {
			candidates = append(candidates, bearer)
		}
		if cookieToken != "" && cookieToken != bearer {
			candidates = append(candidates, cookieToken)
		}

		enforceAuth := s.SaaSMode

		embedRaw := strings.TrimSpace(r.Header.Get("X-InkGrid-Token"))
		if embedRaw == "" && strings.HasPrefix(bearer, embedTokenPrefix) {
			embedRaw = bearer
		}

		// 0. Authenticate via OAuth 2.1 Bearer access token (ig_oa_...)
		if strings.HasPrefix(bearer, "ig_oa_") {
			user, ws, scopesStr, err := s.authenticateOAuthAccessToken(r.Context(), bearer)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "inkgrid.auth.invalid_oauth_token", err.Error(), nil)
				return
			}
			if hdr := strings.TrimSpace(r.Header.Get("X-Workspace-ID")); hdr != "" && hdr != ws.ID {
				writeError(w, http.StatusForbidden, "inkgrid.auth.workspace_mismatch", "该 OAuth 令牌仅限访问已授权的工作空间", nil)
				return
			}
			if !apiKeyAllows(scopesStr, r.Method, r.URL.Path) {
				writeError(w, http.StatusForbidden, "inkgrid.auth.scope_denied", fmt.Sprintf("该 OAuth 令牌（权限范围 %s）无权调用此接口", scopesStr), nil)
				return
			}
			tc.User = user
			tc.Workspace = ws
			tc.AuthMode = "oauth"
		} else if apiKeyRaw != "" {
			keyRec, ws, err := s.Store.VerifyAPIKey(apiKeyRaw)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "inkgrid.auth.invalid_api_key", err.Error(), nil)
				return
			}
			if !apiKeyAllows(keyRec.Scopes, r.Method, r.URL.Path) {
				writeError(w, http.StatusForbidden, "inkgrid.auth.scope_denied",
					fmt.Sprintf("该 API Key（权限范围 %s）无权调用此接口", keyRec.Scopes), nil)
				return
			}
			tc.APIKey = keyRec
			tc.Workspace = ws
			tc.AuthMode = "apikey"
		} else if embedRaw != "" {
			// 2. Embedded viewer: a signed short-lived token bound to one template in one workspace
			claims, err := s.verifyEmbedToken(embedRaw)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "inkgrid.auth.invalid_embed_token", err.Error(), nil)
				return
			}
			if !embedAllows(claims, r.Method, r.URL.Path) {
				writeError(w, http.StatusForbidden, "inkgrid.auth.scope_denied", "嵌入 Token 仅可只读渲染其绑定的模板", nil)
				return
			}
			ws, err := s.Store.GetWorkspace(claims.WorkspaceID)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "inkgrid.auth.invalid_embed_token", "嵌入 Token 绑定的工作空间不存在", nil)
				return
			}
			tc.Embed = claims
			tc.Workspace = ws
			tc.AuthMode = "embed"
		} else if len(candidates) > 0 {
			// 2. Authenticate via Session Token (HttpOnly cookie ig_session or Authorization: Bearer)
			var validClaims *store.SessionClaims
			for _, cand := range candidates {
				if cl, err := s.Store.VerifySessionToken(cand); err == nil {
					validClaims = cl
					break
				}
			}
			if validClaims == nil {
				if enforceAuth && !s.isPublicAPIPath(r.Method, r.URL.Path) {
					writeError(w, http.StatusUnauthorized, "inkgrid.auth.invalid_session", "登录态已过期，请重新登录", nil)
					return
				}
			} else {
				if u, err := s.Store.GetUser(validClaims.UserID); err == nil {
					tc.User = u
				}
				targetWS := validClaims.WorkspaceID
				if hdr := strings.TrimSpace(r.Header.Get("X-Workspace-ID")); hdr != "" && hdr != targetWS &&
					s.canSwitchWorkspace(tc.User, hdr, enforceAuth) {
					targetWS = hdr
				}
				if ws, err := s.Store.GetWorkspace(targetWS); err == nil {
					tc.Workspace = ws
					tc.AuthMode = "session"
				}
			}
		}

		// 3. Fallback / CE local workspace switcher via X-Workspace-ID
		if tc.Workspace == nil {
			if enforceAuth && !s.isPublicAPIPath(r.Method, r.URL.Path) {
				writeError(w, http.StatusUnauthorized, "inkgrid.auth.unauthorized", "请先使用账号登录或提供有效的 X-API-Key", nil)
				return
			}
			wsID := strings.TrimSpace(r.Header.Get("X-Workspace-ID"))
			if wsID == "" || enforceAuth {
				wsID = store.DefaultWorkspaceID
			}
			ws, err := s.Store.GetWorkspace(wsID)
			if err != nil {
				ws, _ = s.Store.GetWorkspace(store.DefaultWorkspaceID)
			}
			tc.Workspace = ws
			if wsID != store.DefaultWorkspaceID {
				tc.AuthMode = "workspace_header"
			}
		}

		if tc.Workspace != nil {
			w.Header().Set("X-InkGrid-Workspace", tc.Workspace.ID)
			w.Header().Set("X-InkGrid-Plan", string(tc.Workspace.Plan))

			// Apply per-workspace RPM limiter on compute-intensive endpoints
			if isMeteredRatePath(r.URL.Path) && s.limiter != nil {
				ok, rem, resetSec := s.limiter.allow(tc.Workspace.ID, tc.Workspace.RPMLimit)
				w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", tc.Workspace.RPMLimit))
				w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", rem))
				if !ok {
					w.Header().Set("Retry-After", fmt.Sprintf("%d", resetSec))
					writeError(w, http.StatusTooManyRequests, "inkgrid.saas.rate_limited",
						fmt.Sprintf("已触发当前套餐速率上限（%d 次/分钟），请 %d 秒后重试或升级套餐", tc.Workspace.RPMLimit, resetSec), nil)
					return
				}
			}
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), tenantCtxKey{}, tc)))
	})
}

func (s *Server) checkRenderQuota(ctx context.Context, units int) error {
	ws := tenantFromCtx(ctx).Workspace
	if ws == nil || ws.MonthlyRenderLimit <= 0 {
		return nil
	}
	usage, err := s.Store.GetUsageSummary(ws.ID)
	if err != nil {
		return nil
	}
	if usage.RenderCount+units > ws.MonthlyRenderLimit {
		return fmt.Errorf("本月渲染配额已用尽（%d/%d），请在「云工作台」升级至 Pro/Team 套餐", usage.RenderCount, ws.MonthlyRenderLimit)
	}
	return nil
}

func (s *Server) checkAIQuota(ctx context.Context) error {
	ws := tenantFromCtx(ctx).Workspace
	if ws == nil || ws.AIMonthlyLimit <= 0 {
		return nil
	}
	usage, err := s.Store.GetUsageSummary(ws.ID)
	if err != nil {
		return nil
	}
	if usage.AICalls >= ws.AIMonthlyLimit {
		return fmt.Errorf("本月 AI 建模板额度已用尽（%d/%d），请升级套餐或配置自有模型 Key", usage.AICalls, ws.AIMonthlyLimit)
	}
	return nil
}

func (s *Server) checkTemplateQuota(ctx context.Context) error {
	ws := tenantFromCtx(ctx).Workspace
	if ws == nil || ws.MaxCustomTemplates <= 0 {
		return nil
	}
	usage, err := s.Store.GetUsageSummary(ws.ID)
	if err != nil {
		return nil
	}
	if usage.CustomTemplates >= ws.MaxCustomTemplates {
		return fmt.Errorf("当前套餐（%s）最多保存 %d 套自定义模板，请升级套餐或删除旧模板", ws.Plan, ws.MaxCustomTemplates)
	}
	return nil
}

// applySaaSPlanWatermark overlays a subtle non-intrusive Free-plan watermark without mutating the stored template.
func applySaaSPlanWatermark(ctx context.Context, tpl *schema.Template) *schema.Template {
	ws := tenantFromCtx(ctx).Workspace
	if ws == nil || !ws.WatermarkEnabled || tpl == nil {
		return tpl
	}
	if tpl.PageSetup.Watermark != nil && tpl.PageSetup.Watermark.Enabled && strings.TrimSpace(tpl.PageSetup.Watermark.Text) != "" {
		return tpl
	}
	cp := *tpl
	cp.PageSetup.Watermark = &schema.Watermark{
		Enabled:  true,
		Text:     "InkGrid Cloud Free · 升级 Pro 去水印",
		Color:    "#94a3b8",
		Opacity:  0.14,
		FontSize: 18,
		Angle:    -28,
	}
	return &cp
}

// ---- SaaS & Auth HTTP Handlers ----

func (s *Server) handleSaaSPlans(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"saasMode": s.SaaSMode,
		"plans":    store.AllPlanSpecs(),
	})
}

func (s *Server) handleAuthRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email         string `json:"email"`
		DisplayName   string `json:"displayName"`
		Password      string `json:"password"`
		WorkspaceName string `json:"workspaceName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	user, ws, tok, err := s.Store.RegisterUser(req.Email, req.DisplayName, req.Password, req.WorkspaceName)
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.auth.register_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":     tok,
		"user":      user,
		"workspace": ws,
	})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	if ok, _, resetSec := s.limiter.allow("login:"+strings.ToLower(strings.TrimSpace(req.Email)), maxLoginAttemptsPerMinute); !ok {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", resetSec))
		writeError(w, http.StatusTooManyRequests, "inkgrid.auth.too_many_attempts",
			fmt.Sprintf("登录尝试过于频繁，请 %d 秒后重试", resetSec), nil)
		return
	}
	user, workspaces, tok, err := s.Store.AuthenticateUser(req.Email, req.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "inkgrid.auth.login_failed", err.Error(), nil)
		return
	}
	var currentWS *store.WorkspaceRecord
	if len(workspaces) > 0 {
		currentWS = &workspaces[0]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      tok,
		"user":       user,
		"workspace":  currentWS,
		"workspaces": workspaces,
	})
}

func (s *Server) handleSaaSOverview(w http.ResponseWriter, r *http.Request) {
	tc := tenantFromCtx(r.Context())
	wsID := tc.Workspace.ID
	userID := ""
	if tc.User != nil {
		userID = tc.User.ID
	}
	workspaces, _ := s.Store.ListWorkspaces(userID)
	usage, _ := s.Store.GetUsageSummary(wsID)
	keys, _ := s.Store.ListAPIKeys(wsID)
	audits, _ := s.Store.ListRenderAudits(wsID, 15)

	writeJSON(w, http.StatusOK, map[string]any{
		"saasMode":     s.SaaSMode,
		"ssoEnabled":   false,
		"authMode":     tc.AuthMode,
		"user":         tc.User,
		"workspace":    tc.Workspace,
		"workspaces":   workspaces,
		"usage":        usage,
		"plans":        store.AllPlanSpecs(),
		"apiKeys":      keys,
		"recentAudits": audits,
	})
}

func (s *Server) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string         `json:"name"`
		Plan store.PlanTier `json:"plan"`
		Kind string         `json:"kind"` // "team" (default when creating a new space) | "personal"
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	tc := tenantFromCtx(r.Context())
	ownerID := ""
	if tc.User != nil {
		ownerID = tc.User.ID
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		if r.URL.Path == "/api/v1/workspaces" {
			kind = "team"
		} else {
			kind = "personal"
		}
	}
	switch {
	case s.SaaSMode:
		// Paid tiers are granted by billing, never chosen by the tenant itself.
		req.Plan = store.PlanFree
	case req.Plan == "":
		req.Plan = store.PlanPro
	}
	if s.SaaSMode {
		if tc.User == nil {
			writeError(w, http.StatusForbidden, "inkgrid.auth.session_required", "创建工作空间需要登录账号", nil)
			return
		}
		// Quotas are per workspace, so extra Free workspaces would multiply a user's free quota.
		if req.Plan == store.PlanFree {
			owned, err := s.Store.CountOwnedWorkspaces(tc.User.ID, store.PlanFree)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "inkgrid.store.query_failed", err.Error(), nil)
				return
			}
			if owned >= maxFreeWorkspacesPerUser {
				writeError(w, http.StatusPaymentRequired, "inkgrid.saas.free_workspace_limit",
					fmt.Sprintf("每个账号最多拥有 %d 个 Free 工作空间，请升级套餐后再创建", maxFreeWorkspacesPerUser), nil)
				return
			}
		}
	}
	ws, err := s.Store.CreateWorkspaceWithKind(req.Name, req.Plan, kind, ownerID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.saas.workspace_create_failed", err.Error(), nil)
		return
	}
	s.recordAudit(r, ws.ID, "workspace.create", "L2", "workspace", ws.ID, "kind="+ws.Kind)
	writeJSON(w, http.StatusCreated, ws)
}

func (s *Server) handleUpdateWorkspacePlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Plan store.PlanTier `json:"plan"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	// On the cloud, the plan drives quotas and the private-datasource sandbox; letting tenants set
	// it themselves would hand out Enterprise (local SQLite files, internal networks) for free.
	if s.SaaSMode {
		writeError(w, http.StatusForbidden, "inkgrid.saas.plan_change_forbidden", "云端套餐由计费系统开通，不支持自助修改套餐等级", nil)
		return
	}
	switch req.Plan {
	case store.PlanFree, store.PlanPro, store.PlanTeam, store.PlanEnterprise:
	default:
		writeError(w, http.StatusBadRequest, "inkgrid.saas.invalid_plan", "不支持的套餐等级", nil)
		return
	}
	ws, err := s.Store.UpdateWorkspacePlan(s.currentWorkspaceID(r.Context()), req.Plan)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.saas.plan_update_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, ws)
}

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.Store.ListAPIKeys(s.currentWorkspaceID(r.Context()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.store.query_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": keys})
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string `json:"name"`
		Scopes string `json:"scopes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	scopes, err := normalizeAPIKeyScopes(req.Scopes)
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.saas.invalid_scopes", err.Error(), nil)
		return
	}
	rec, rawKey, err := s.Store.CreateAPIKey(s.currentWorkspaceID(r.Context()), req.Name, scopes)
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.saas.apikey_create_failed", err.Error(), nil)
		return
	}
	s.recordAudit(r, s.currentWorkspaceID(r.Context()), "apikey.create", "L3", "apikey", rec.ID, "name="+rec.Name)
	writeJSON(w, http.StatusCreated, map[string]any{
		"key":    rec,
		"rawKey": rawKey, // Shown only once!
	})
}

func (s *Server) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	keyID := r.PathValue("id")
	if err := s.Store.RevokeAPIKey(s.currentWorkspaceID(r.Context()), keyID); err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.store.delete_failed", err.Error(), nil)
		return
	}
	s.recordAudit(r, s.currentWorkspaceID(r.Context()), "apikey.revoke", "L3", "apikey", keyID, "")
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}
