package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/ai"
	"github.com/tokeny-ai/inkgrid/internal/datasource"
	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/internal/marketplace"
	"github.com/tokeny-ai/inkgrid/internal/oauth21"
	"github.com/tokeny-ai/inkgrid/internal/seed"
	"github.com/tokeny-ai/inkgrid/internal/store"
	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/plugin"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

const Version = "0.1.0"

type Server struct {
	Store       *store.Store
	Datasources *datasource.Manager
	Fonts       *font.Registry
	WebFS       fs.FS // optional embedded frontend SPA
	Exporters   map[string]plugin.Exporter
	Hooks       []plugin.RenderHook
	SaaSMode    bool // when true (--saas / INKGRID_SAAS_MODE=true), enforce multi-tenant auth & cloud sandbox
	startedAt   time.Time
	limiter     *rpmLimiter
	previews    *svgPreviewCache
	oauth       *oauth21.Server
	mux         *http.ServeMux
}

func New(st *store.Store, webFS fs.FS) *Server {
	s := &Server{
		Store:       st,
		Datasources: datasource.NewManager(),
		Fonts:       font.Default(),
		WebFS:       webFS,
		Exporters:   make(map[string]plugin.Exporter),
		startedAt:   time.Now(),
		limiter:     newRPMLimiter(),
		previews:    newSVGPreviewCache(svgPreviewCacheSize),
		mux:         http.NewServeMux(),
	}
	s.oauth = s.initOAuth21()
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	// SaaS mode is final once the handler is built; the datasource sandbox follows it so every
	// caller of the manager (render, preview, AI agent) gets the same network guard.
	s.Datasources.Sandbox = s.SaaSMode
	return withCORS(withBodyLimit(s.withSaaS(s.mux)))
}

func (s *Server) routes() {
	s.registerOAuth21AndMCPRoutes()
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/fonts/{name}", s.handleFont)

	// Templates
	s.mux.HandleFunc("GET /api/v1/templates", s.handleListTemplates)
	s.mux.HandleFunc("POST /api/v1/templates", s.handleCreateTemplate)
	s.mux.HandleFunc("GET /api/v1/templates/{id}", s.handleGetTemplate)
	s.mux.HandleFunc("PUT /api/v1/templates/{id}", s.handleUpdateTemplate)
	s.mux.HandleFunc("DELETE /api/v1/templates/{id}", s.handleDeleteTemplate)
	s.mux.HandleFunc("GET /api/v1/templates/{id}/versions", s.handleListVersions)
	s.mux.HandleFunc("POST /api/v1/templates/{id}/versions/{ver}/restore", s.handleRestoreVersion)

	// Rendering (Template / Inline Stateless / Batch Merge / Excel-CSV Batch)
	s.mux.HandleFunc("POST /api/v1/templates/{id}/render", s.handleRenderTemplate)
	s.mux.HandleFunc("POST /api/v1/templates/{id}/render/batch", s.handleRenderBatch)
	s.mux.HandleFunc("GET /api/v1/templates/{id}/sample.csv", s.handleTemplateSampleCSV)
	s.mux.HandleFunc("GET /api/v1/templates/{id}/preview.svg", s.handleTemplatePreviewSVG)
	s.mux.HandleFunc("POST /api/v1/templates/{id}/excel-batch/preview", s.handleExcelBatchPreview)
	s.mux.HandleFunc("POST /api/v1/templates/{id}/render/excel-batch", s.handleRenderExcelBatch)
	s.mux.HandleFunc("POST /api/v1/render/inline", s.handleRenderInline)

	// SaaS Multi-Tenant Auth, SSO, Workspaces, Plans, API Keys & Usage Metering
	s.mux.HandleFunc("GET /api/v1/auth/config", s.handleAuthConfig)
	s.mux.HandleFunc("GET /api/v1/auth/me", s.handleAuthMe)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleAuthLogout)
	s.mux.HandleFunc("POST /api/v1/auth/register", s.handleAuthRegister)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("GET /api/v1/saas/plans", s.handleSaaSPlans)
	s.mux.HandleFunc("GET /api/v1/saas/overview", s.handleSaaSOverview)
	s.mux.HandleFunc("POST /api/v1/saas/workspaces", s.handleCreateWorkspace)
	s.mux.HandleFunc("POST /api/v1/workspaces", s.handleCreateWorkspace)
	s.mux.HandleFunc("GET /api/v1/users/search", s.handleSearchUsers)
	s.mux.HandleFunc("GET /api/v1/workspaces/{id}/members", s.handleListWorkspaceMembers)
	s.mux.HandleFunc("POST /api/v1/workspaces/{id}/members", s.handleAddWorkspaceMember)
	s.mux.HandleFunc("PATCH /api/v1/workspaces/{id}/members/{userId}", s.handleUpdateWorkspaceMemberRole)
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{id}/members/{userId}", s.handleRemoveWorkspaceMember)
	s.mux.HandleFunc("POST /api/v1/workspaces/{id}/leave", s.handleLeaveWorkspace)
	s.mux.HandleFunc("PATCH /api/v1/workspaces/{id}/settings", s.handleUpdateWorkspaceSettings)
	s.mux.HandleFunc("GET /api/v1/workspaces/{id}/audit-logs", s.handleListAuditLogs)
	s.mux.HandleFunc("POST /api/v1/workspaces/{id}/audit-logs/verify", s.handleVerifyAuditChain)
	s.mux.HandleFunc("GET /api/v1/workspaces/{id}/audit-logs/export.csv", s.handleExportAuditLogsCSV)
	s.mux.HandleFunc("GET /api/v1/workspaces/{id}/invite-links", s.handleListInviteLinks)
	s.mux.HandleFunc("POST /api/v1/workspaces/{id}/invite-links", s.handleCreateInviteLink)
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{id}/invite-links/{linkId}", s.handleRevokeInviteLink)
	s.mux.HandleFunc("GET /api/v1/invite-links/{token}", s.handlePreviewInviteLink)
	s.mux.HandleFunc("POST /api/v1/invite-links/{token}/join", s.handleJoinInviteLink)
	s.mux.HandleFunc("POST /api/v1/saas/plan", s.handleUpdateWorkspacePlan)
	s.mux.HandleFunc("GET /api/v1/saas/api-keys", s.handleListAPIKeys)
	s.mux.HandleFunc("POST /api/v1/saas/api-keys", s.handleCreateAPIKey)
	s.mux.HandleFunc("DELETE /api/v1/saas/api-keys/{id}", s.handleRevokeAPIKey)

	// Datasources
	s.mux.HandleFunc("GET /api/v1/datasources", s.handleListDatasources)
	s.mux.HandleFunc("POST /api/v1/datasources", s.handleSaveDatasource)
	s.mux.HandleFunc("PUT /api/v1/datasources/{id}", s.handleSaveDatasource)
	s.mux.HandleFunc("DELETE /api/v1/datasources/{id}", s.handleDeleteDatasource)
	s.mux.HandleFunc("POST /api/v1/datasources/{id}/test", s.handleTestDatasource)
	s.mux.HandleFunc("POST /api/v1/datasources/{id}/introspect", s.handleIntrospectDatasource)
	s.mux.HandleFunc("POST /api/v1/datasources/{id}/preview", s.handlePreviewDatasource)

	// Assets (background scans, logos, red seals, custom fonts)
	s.mux.HandleFunc("GET /api/v1/assets", s.handleListAssets)
	s.mux.HandleFunc("POST /api/v1/assets", s.handleUploadAsset)
	s.mux.HandleFunc("GET /api/v1/assets/{id}", s.handleGetAsset)

	// AI Copilot, Managed Quota & Multi-Step Agent
	s.mux.HandleFunc("GET /api/v1/ai/quota", s.handleAIQuota)
	s.mux.HandleFunc("POST /api/v1/ai/generate", s.handleAIGenerate)
	s.mux.HandleFunc("POST /api/v1/ai/formula", s.handleAIFormula)
	s.mux.HandleFunc("POST /api/v1/ai/agent", s.handleAIAgent)

	// Template Marketplace (39+ industry templates + cached live SVG thumbnails)
	s.mux.HandleFunc("GET /api/v1/marketplace", s.handleListMarketplace)
	s.mux.HandleFunc("GET /api/v1/marketplace/{id}/preview.svg", s.handleMarketplacePreviewSVG)
	s.mux.HandleFunc("GET /api/v1/marketplace/{id}/preview.pdf", s.handleMarketplacePreviewPDF)
	s.mux.HandleFunc("POST /api/v1/marketplace/{id}/install", s.handleMarketplaceInstall)

	// Utilities (Transparent Red Seal Generator)
	s.mux.HandleFunc("POST /api/v1/tools/seal", s.handleGenerateSeal)

	// Embed Short-Lived Token
	s.mux.HandleFunc("POST /api/v1/embed/token", s.handleIssueEmbedToken)

	// Static SPA fallback
	if s.WebFS != nil {
		fileServer := http.FileServer(http.FS(s.WebFS))
		s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, http.StatusNotFound, "inkgrid.http.not_found", "API 路径不存在", nil)
				return
			}
			p := strings.TrimPrefix(r.URL.Path, "/")
			if p == "" {
				p = "index.html"
			}
			if _, err := fs.Stat(s.WebFS, p); err == nil {
				fileServer.ServeHTTP(w, r)
				return
			}
			// SPA fallback to index.html
			if idx, err := fs.ReadFile(s.WebFS, "index.html"); err == nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write(idx)
				return
			}
			http.NotFound(w, r)
		})
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if s.Store != nil {
		if err := s.Store.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status":   "unhealthy",
				"product":  "InkGrid",
				"version":  Version,
				"dbDriver": s.Store.Driver(),
				"error":    "database ping failed",
			})
			return
		}
	}
	dbDriver := store.DriverSQLite
	if s.Store != nil {
		dbDriver = s.Store.Driver()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"product":  "InkGrid",
		"version":  Version,
		"dbDriver": dbDriver,
		"saasMode": s.SaaSMode,
		"fonts":    s.Fonts.List(),
		"modes":    []string{"grid", "form"},
		"formats":  []string{"ir", "pdf", "xlsx", "png", "svg"},
	})
}

func (s *Server) handleFont(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSuffix(r.PathValue("name"), ".ttf")
	fe := s.Fonts.Get(name)
	if fe == nil || len(fe.Data) == 0 {
		writeError(w, http.StatusNotFound, "inkgrid.render.font_not_found", "字体不存在", nil)
		return
	}
	w.Header().Set("Content-Type", "font/ttf")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(fe.Data)
}

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("mode")
	list, err := s.Store.ListTemplatesForWorkspace(s.currentWorkspaceID(r.Context()), mode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.store.query_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	if err := s.checkTemplateQuota(r.Context()); err != nil {
		writeError(w, http.StatusPaymentRequired, "inkgrid.saas.template_quota_exceeded", err.Error(), nil)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.bad_request", err.Error(), nil)
		return
	}
	tpl, err := schema.Parse(raw)
	if err != nil {
		writeSchemaErr(w, err)
		return
	}
	if err := schema.Validate(tpl); err != nil {
		writeSchemaErr(w, err)
		return
	}
	rec, err := s.Store.SaveTemplateForWorkspace(s.currentWorkspaceID(r.Context()), "", tpl, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.store.save_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleGetTemplate(w http.ResponseWriter, r *http.Request) {
	rec, err := s.Store.GetTemplateForWorkspace(s.currentWorkspaceID(r.Context()), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) assetResolverForWorkspace(workspaceID string) func(string) ([]byte, string, error) {
	return func(id string) ([]byte, string, error) {
		return s.Store.GetAssetForWorkspace(workspaceID, id)
	}
}

func (s *Server) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	raw, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.bad_request", err.Error(), nil)
		return
	}
	tpl, err := schema.Parse(raw)
	if err != nil {
		writeSchemaErr(w, err)
		return
	}
	if err := schema.Validate(tpl); err != nil {
		writeSchemaErr(w, err)
		return
	}
	rec, err := s.Store.SaveTemplateForWorkspace(s.currentWorkspaceID(r.Context()), id, tpl, false)
	if err != nil {
		if errors.Is(err, store.ErrWorkspaceForbidden) {
			writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "inkgrid.store.save_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteTemplateForWorkspace(s.currentWorkspaceID(r.Context()), r.PathValue("id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "inkgrid.store.delete_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleListVersions(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.Store.GetTemplateForWorkspace(s.currentWorkspaceID(r.Context()), id); err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
		return
	}
	list, err := s.Store.ListTemplateVersions(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.store.query_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleRestoreVersion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	wsID := s.currentWorkspaceID(r.Context())
	if _, err := s.Store.GetTemplateForWorkspace(wsID, id); err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
		return
	}
	var ver int
	_, _ = fmt.Sscanf(r.PathValue("ver"), "%d", &ver)
	rec, err := s.Store.RestoreTemplateVersionForWorkspace(wsID, id, ver)
	if err != nil {
		if errors.Is(err, store.ErrWorkspaceForbidden) {
			writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
			return
		}
		writeError(w, http.StatusBadRequest, "inkgrid.store.restore_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleListMarketplace(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, cats := marketplace.List(q.Get("category"), q.Get("mode"), q.Get("tag"), q.Get("q"))
	writeJSON(w, http.StatusOK, map[string]any{
		"items":      items,
		"categories": cats,
		"total":      len(marketplace.All()),
	})
}

func (s *Server) handleMarketplacePreviewSVG(w http.ResponseWriter, r *http.Request) {
	svgStr, err := marketplace.PreviewSVG(r.PathValue("id"))
	if err != nil || svgStr == "" {
		writeError(w, http.StatusNotFound, "inkgrid.marketplace.not_found", "市场模板不存在", nil)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(svgStr))
}

func (s *Server) handleMarketplacePreviewPDF(w http.ResponseWriter, r *http.Request) {
	it, ok := marketplace.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "inkgrid.marketplace.not_found", "市场模板不存在", nil)
		return
	}
	pdfBytes, _, err := engine.RenderPDF(engine.RenderInput{
		Template:     it.Template,
		ResolveAsset: s.assetResolverForWorkspace(s.currentWorkspaceID(r.Context())),
		Fonts:        s.Fonts,
	})
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s.pdf"`, sanitizeFilename(it.Name)))
	_, _ = w.Write(pdfBytes)
}

func (s *Server) handleMarketplaceInstall(w http.ResponseWriter, r *http.Request) {
	if err := s.checkTemplateQuota(r.Context()); err != nil {
		writeError(w, http.StatusPaymentRequired, "inkgrid.saas.template_quota_exceeded", err.Error(), nil)
		return
	}
	it, ok := marketplace.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "inkgrid.marketplace.not_found", "市场模板不存在", nil)
		return
	}
	rec, err := s.Store.SaveTemplateForWorkspace(s.currentWorkspaceID(r.Context()), "", it.Template, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.store.save_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleGenerateSeal(w http.ResponseWriter, r *http.Request) {
	raw, dataURI := seed.GenerateRedSealPNG(240)
	rec, err := s.Store.PutAssetForWorkspace(s.currentWorkspaceID(r.Context()), "", "electronic-red-seal.png", "image/png", raw)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.store.save_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"assetId": rec.ID, "dataUri": dataURI})
}

func (s *Server) handleAIAgent(w http.ResponseWriter, r *http.Request) {
	if err := s.checkAIQuota(r.Context()); err != nil {
		writeError(w, http.StatusPaymentRequired, "inkgrid.saas.ai_quota_exceeded", err.Error(), nil)
		return
	}
	var req ai.AgentRequest
	if err := decodeJSONNumber(r.Body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	if m := strings.TrimSpace(req.Model); m != "" {
		req.Provider.Model = m
	}
	provider, errStatus, errCode, errMsg := s.resolveManagedAIProvider(r.Context(), req.Provider)
	if errStatus != 0 {
		writeError(w, errStatus, errCode, errMsg, nil)
		return
	}
	req.Provider = provider
	wsID := s.currentWorkspaceID(r.Context())
	if req.Template == nil && strings.TrimSpace(req.TemplateID) != "" {
		rec, err := s.Store.GetTemplateForWorkspace(wsID, req.TemplateID)
		if err != nil {
			writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
			return
		}
		tpl, err := schema.Parse(rec.Definition)
		if err != nil {
			writeSchemaErr(w, err)
			return
		}
		req.Template = tpl
	}
	if err := req.Validate(); err != nil {
		writeAIRequestError(w, err)
		return
	}

	s.Store.IncrementUsage(wsID, 0, 0, 1, 0)
	send := sseWriter(w)
	if _, err := ai.RunReportAgent(r.Context(), s.aiDeps(r.Context()), req, send); err != nil {
		send("error", aiErrorEvent(err))
	}
}

type renderPayload struct {
	Format          string                      `json:"format"` // ir | pdf | xlsx | svg
	Page            int                         `json:"page,omitempty"`
	Params          map[string]any              `json:"params,omitempty"`
	Datasets        map[string]any              `json:"datasets,omitempty"` // accepts []object or single object!
	PrintOffset     schema.OffsetMm             `json:"printOffset,omitempty"`
	PrintBackground *bool                       `json:"printBackground,omitempty"`
	Template        *schema.Template            `json:"template,omitempty"` // for /render/inline
}

func (s *Server) handleRenderTemplate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rec, err := s.Store.GetTemplateForWorkspace(s.currentWorkspaceID(r.Context()), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
		return
	}
	tpl, err := schema.Parse(rec.Definition)
	if err != nil {
		writeSchemaErr(w, err)
		return
	}
	var p renderPayload
	if err := decodeJSONNumber(r.Body, &p); err != nil && err != io.EOF {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	s.executeRender(w, r.Context(), id, tpl, p)
}

func (s *Server) handleRenderInline(w http.ResponseWriter, r *http.Request) {
	var p renderPayload
	if err := decodeJSONNumber(r.Body, &p); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	if p.Template == nil {
		writeError(w, http.StatusBadRequest, "inkgrid.schema.validation_failed", "inline 渲染必须在请求体提供 template", nil)
		return
	}
	p.Template.Normalize()
	if err := schema.Validate(p.Template); err != nil {
		writeSchemaErr(w, err)
		return
	}
	s.executeRender(w, r.Context(), "inline", p.Template, p)
}

func (s *Server) executeRender(w http.ResponseWriter, ctx context.Context, tplID string, tpl *schema.Template, p renderPayload) {
	format := strings.ToLower(strings.TrimSpace(p.Format))
	if format == "" {
		format = "ir"
	}
	wsID := s.currentWorkspaceID(ctx)
	// Enforce monthly quota on billable output: PDF/XLSX exports always, SVG only when it is not an
	// interactive designer preview (API-key and embed renders are billed); IR is never billed.
	isMetered := format != "ir" && !(format == "svg" && isInteractiveSession(ctx))
	if isMetered {
		if err := s.checkRenderQuota(ctx, 1); err != nil {
			writeError(w, http.StatusPaymentRequired, "inkgrid.saas.quota_exceeded", err.Error(), nil)
			return
		}
	}

	// Merge Push JSON datasets + Pull DataSource queries
	dsData, err := s.resolveDatasets(ctx, tpl, p.Params, p.Datasets, 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.datasource.query_failed", err.Error(), nil)
		return
	}

	effectiveTpl := applySaaSPlanWatermark(ctx, tpl)
	in := engine.RenderInput{
		Template:        effectiveTpl,
		Params:          p.Params,
		Datasets:        dsData,
		PrintOffset:     p.PrintOffset,
		PrintBackground: p.PrintBackground,
		ResolveAsset:    s.assetResolverForWorkspace(wsID),
		Fonts:           s.Fonts,
	}

	start := time.Now()
	switch format {
	case "ir":
		out, err := engine.RenderLayout(in)
		s.Store.RecordAuditForWorkspace(wsID, tplID, "ir", pageCount(out), time.Since(start).Milliseconds(), err)
		if err != nil {
			writeEngineErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out.Document)

	case "pdf":
		pdfBytes, doc, err := engine.RenderPDF(in)
		pages := 0
		if doc != nil {
			pages = len(doc.Pages)
		}
		s.Store.RecordAuditForWorkspace(wsID, tplID, "pdf", pages, time.Since(start).Milliseconds(), err)
		if err != nil {
			writeEngineErr(w, err)
			return
		}
		s.Store.IncrementUsage(wsID, 1, pages, 0, 0)
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s.pdf"`, sanitizeFilename(tpl.Name)))
		_, _ = w.Write(pdfBytes)

	case "xlsx", "excel":
		xlsxBytes, err := engine.RenderExcel(in)
		s.Store.RecordAuditForWorkspace(wsID, tplID, "xlsx", 1, time.Since(start).Milliseconds(), err)
		if err != nil {
			writeEngineErr(w, err)
			return
		}
		s.Store.IncrementUsage(wsID, 1, 1, 0, 0)
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.xlsx"`, sanitizeFilename(tpl.Name)))
		_, _ = w.Write(xlsxBytes)

	case "png", "image":
		pngBytes, _, pagesRendered, err := engine.RenderPNG(in, p.Page)
		s.Store.RecordAuditForWorkspace(wsID, tplID, "png", pagesRendered, time.Since(start).Milliseconds(), err)
		if err != nil {
			writeEngineErr(w, err)
			return
		}
		s.Store.IncrementUsage(wsID, 1, max(1, pagesRendered), 0, 0)
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-InkGrid-Pages", fmt.Sprintf("%d", pagesRendered))
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.png"`, sanitizeFilename(tpl.Name)))
		_, _ = w.Write(pngBytes)

	case "svg":
		svgStr, err := engine.RenderSVG(in, p.Page)
		s.Store.RecordAuditForWorkspace(wsID, tplID, "svg", 1, time.Since(start).Milliseconds(), err)
		if err != nil {
			writeEngineErr(w, err)
			return
		}
		if isMetered {
			s.Store.IncrementUsage(wsID, 1, 1, 0, 0)
		}
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		_, _ = w.Write([]byte(svgStr))

	default:
		if exp, ok := s.Exporters[format]; ok {
			out, err := engine.RenderLayout(in)
			if err != nil {
				writeEngineErr(w, err)
				return
			}
			b, err := exp.Export(ctx, out.Document, plugin.ExportOptions{})
			if err != nil {
				writeEngineErr(w, err)
				return
			}
			w.Header().Set("Content-Type", exp.ContentType())
			_, _ = w.Write(b)
			return
		}
		writeError(w, http.StatusBadRequest, "inkgrid.render.unsupported_format", "不支持的输出格式: "+format, nil)
	}
}

func (s *Server) handleRenderBatch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ws := tenantFromCtx(ctx).Workspace
	id := r.PathValue("id")
	rec, err := s.Store.GetTemplateForWorkspace(ws.ID, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
		return
	}
	tpl, err := schema.Parse(rec.Definition)
	if err != nil {
		writeSchemaErr(w, err)
		return
	}
	var req struct {
		Items       []renderPayload `json:"items"`
		PrintOffset schema.OffsetMm `json:"printOffset,omitempty"`
	}
	if err := decodeJSONNumber(r.Body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	if len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "inkgrid.render.empty_batch", "批量合单渲染 items 不能为空", nil)
		return
	}
	if ws.MaxBatchSize > 0 && len(req.Items) > ws.MaxBatchSize {
		writeError(w, http.StatusPaymentRequired, "inkgrid.saas.batch_limit_exceeded",
			fmt.Sprintf("当前套餐单次批量合单上限为 %d 份，请升级套餐", ws.MaxBatchSize), nil)
		return
	}
	if err := s.checkRenderQuota(ctx, len(req.Items)); err != nil {
		writeError(w, http.StatusPaymentRequired, "inkgrid.saas.quota_exceeded", err.Error(), nil)
		return
	}
	inputs := make([]engine.RenderInput, 0, len(req.Items))
	for _, it := range req.Items {
		ds, err := s.resolveDatasets(ctx, tpl, it.Params, it.Datasets, 0)
		if err != nil {
			writeError(w, http.StatusBadRequest, "inkgrid.datasource.query_failed", err.Error(), nil)
			return
		}
		off := it.PrintOffset
		if off.X == 0 && off.Y == 0 {
			off = req.PrintOffset
		}
		inputs = append(inputs, engine.RenderInput{
			Params:      it.Params,
			Datasets:    ds,
			PrintOffset: off,
		})
	}
	effectiveTpl := applySaaSPlanWatermark(ctx, tpl)
	start := time.Now()
	pdfBytes, pages, err := engine.RenderBatchPDF(effectiveTpl, inputs, s.assetResolverForWorkspace(ws.ID), s.Fonts)
	s.Store.RecordAuditForWorkspace(ws.ID, id, "pdf_batch", pages, time.Since(start).Milliseconds(), err)
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	s.Store.IncrementUsage(ws.ID, len(req.Items), pages, 0, 1)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-InkGrid-Pages", fmt.Sprintf("%d", pages))
	_, _ = w.Write(pdfBytes)
}

// resolveDatasets merges pushed datasets with pulled datasource queries. maxRows caps each pulled
// dataset (0 = datasource.DefaultMaxRows, the render default); pushed data is the caller's own.
// Pulled queries bind the template's parameter defaults for anything the caller left out, so a
// query filters on the same value the report prints (every render path and the AI agent go
// through here).
func (s *Server) resolveDatasets(ctx context.Context, tpl *schema.Template, params map[string]any, pushRaw map[string]any, maxRows int) (map[string][]map[string]any, error) {
	params = engine.ApplyParamDefaults(tpl, params)
	out := make(map[string][]map[string]any)
	// 1. Accept any Push JSON datasets (supports both array of objects and single object!)
	for name, val := range pushRaw {
		switch x := val.(type) {
		case []any:
			rows := make([]map[string]any, 0, len(x))
			for _, item := range x {
				if m, ok := item.(map[string]any); ok {
					rows = append(rows, m)
				}
			}
			out[name] = rows
		case map[string]any:
			out[name] = []map[string]any{x}
		}
	}
	// 2. Execute Pull queries for datasets not overridden by Push JSON
	for _, ds := range tpl.Datasets {
		if _, already := out[ds.Name]; already {
			continue
		}
		if ds.Type == "push" || ds.DatasourceID == "" {
			continue
		}
		dsRec, err := s.Store.GetDatasourceForWorkspace(s.currentWorkspaceID(ctx), ds.DatasourceID, false)
		if err != nil {
			// Fall back to sampleData if datasource not found in local preview
			continue
		}
		rows, err := s.Datasources.Query(ctx, s.datasourceConfig(ctx, dsRec), ds.Query, ds.JSONPath, params, maxRows)
		if err != nil {
			return nil, fmt.Errorf("数据集 %s 查询失败: %w", ds.Name, err)
		}
		out[ds.Name] = rows
	}
	return out, nil
}

// Datasource Endpoints
func (s *Server) handleListDatasources(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListDatasourcesForWorkspace(s.currentWorkspaceID(r.Context()), true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.store.query_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleSaveDatasource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string         `json:"name"`
		Type     string         `json:"type"`
		Settings map[string]any `json:"settings"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	ctx := r.Context()
	wsID := s.currentWorkspaceID(ctx)
	// Cloud SaaS sandbox: block local SQLite file paths unless the plan allows private data sources
	if s.SaaSMode && strings.EqualFold(strings.TrimSpace(req.Type), "sqlite") && !store.PlanSpecFor(tenantFromCtx(ctx).Workspace.Plan).AllowPrivateSQL {
		writeError(w, http.StatusForbidden, "inkgrid.saas.sandbox_blocked", "云端环境不支持本地文件数据源，请使用在线数据库、HTTP 接口或 Excel 批量导入", nil)
		return
	}
	id := r.PathValue("id")
	if id != "" {
		// Clients get secrets back masked; an update that echoes the mask keeps the stored secret.
		if existing, err := s.Store.GetDatasourceForWorkspace(wsID, id, false); err == nil {
			req.Settings = store.RestoreMaskedSecrets(req.Settings, existing.Settings)
		}
	}
	rec, err := s.Store.SaveDatasourceForWorkspace(wsID, id, req.Name, req.Type, req.Settings)
	if err != nil {
		if errors.Is(err, store.ErrWorkspaceForbidden) {
			writeError(w, http.StatusForbidden, "inkgrid.store.forbidden", err.Error(), nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "inkgrid.store.save_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleDeleteDatasource(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteDatasourceForWorkspace(s.currentWorkspaceID(r.Context()), r.PathValue("id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "数据源不存在", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "inkgrid.store.delete_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleTestDatasource(w http.ResponseWriter, r *http.Request) {
	rec, err := s.Store.GetDatasourceForWorkspace(s.currentWorkspaceID(r.Context()), r.PathValue("id"), false)
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "数据源不存在", nil)
		return
	}
	if err := s.Datasources.Test(r.Context(), s.datasourceConfig(r.Context(), rec)); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.datasource.connection_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleIntrospectDatasource(w http.ResponseWriter, r *http.Request) {
	rec, err := s.Store.GetDatasourceForWorkspace(s.currentWorkspaceID(r.Context()), r.PathValue("id"), false)
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "数据源不存在", nil)
		return
	}
	info, err := s.Datasources.Introspect(r.Context(), s.datasourceConfig(r.Context(), rec))
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.datasource.query_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handlePreviewDatasource(w http.ResponseWriter, r *http.Request) {
	rec, err := s.Store.GetDatasourceForWorkspace(s.currentWorkspaceID(r.Context()), r.PathValue("id"), false)
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "数据源不存在", nil)
		return
	}
	var req struct {
		Query    string         `json:"query"`
		JSONPath string         `json:"jsonPath"`
		Params   map[string]any `json:"params"`
	}
	_ = decodeJSONNumber(r.Body, &req)
	rows, err := s.Datasources.Query(r.Context(), s.datasourceConfig(r.Context(), rec), req.Query, req.JSONPath, req.Params, 20)
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.datasource.query_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "count": len(rows)})
}

// Assets
func (s *Server) handleListAssets(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListAssetsForWorkspace(s.currentWorkspaceID(r.Context()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.store.query_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleUploadAsset(w http.ResponseWriter, r *http.Request) {
	data, hdr, ok := readUploadedFile(w, r, maxAssetBytes)
	if !ok {
		return
	}
	// The stored type comes from the bytes, never from the client: assets are served from the
	// application origin, so HTML/SVG/script uploads would be stored XSS.
	ct, ok := sniffAssetContentType(data)
	if !ok {
		writeError(w, http.StatusUnsupportedMediaType, "inkgrid.asset.unsupported_type", "仅支持上传 PNG / JPEG / GIF 图片或 TTF 字体", nil)
		return
	}
	rec, err := s.Store.PutAssetForWorkspace(s.currentWorkspaceID(r.Context()), "", hdr.Filename, ct, data)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.store.save_failed", err.Error(), nil)
		return
	}
	// Register an uploaded TTF in the process-wide font registry under a new family name only:
	// replacing an existing family would change every tenant's documents.
	if ct == "font/ttf" {
		fam := strings.TrimSuffix(hdr.Filename, filepath.Ext(hdr.Filename))
		if fam != "" && !s.Fonts.Has(fam) {
			_ = s.Fonts.RegisterBytes(fam, data, "")
		}
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	data, ct, err := s.Store.GetAssetForWorkspace(s.currentWorkspaceID(r.Context()), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.render.asset_not_found", "资产不存在", nil)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(data)
}

// AI Copilot Endpoints (SSE + JSON), both run on the report agent
func (s *Server) handleAIGenerate(w http.ResponseWriter, r *http.Request) {
	if err := s.checkAIQuota(r.Context()); err != nil {
		writeError(w, http.StatusPaymentRequired, "inkgrid.saas.ai_quota_exceeded", err.Error(), nil)
		return
	}
	var req ai.GenerateRequest
	if err := decodeJSONNumber(r.Body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	provider, errStatus, errCode, errMsg := s.resolveManagedAIProvider(r.Context(), req.Provider)
	if errStatus != 0 {
		writeError(w, errStatus, errCode, errMsg, nil)
		return
	}
	req.Provider = provider
	if err := req.Validate(); err != nil {
		writeAIRequestError(w, err)
		return
	}
	s.Store.IncrementUsage(s.currentWorkspaceID(r.Context()), 0, 0, 1, 0)
	deps := s.aiDeps(r.Context())

	if _, ok := w.(http.Flusher); !ok || !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		res, err := ai.Generate(r.Context(), deps, req, nil)
		if err != nil {
			if !writeAIRequestError(w, err) {
				writeError(w, http.StatusBadRequest, "inkgrid.ai.generate_failed", err.Error(), nil)
			}
			return
		}
		writeJSON(w, http.StatusOK, res)
		return
	}

	send := sseWriter(w)
	res, err := ai.Generate(r.Context(), deps, req, func(ev ai.ProgressEvent) {
		send("stage", ev)
	})
	if err != nil {
		send("error", aiErrorEvent(err))
		return
	}
	send("result", res)
}

func (s *Server) handleAIFormula(w http.ResponseWriter, r *http.Request) {
	if err := s.checkAIQuota(r.Context()); err != nil {
		writeError(w, http.StatusPaymentRequired, "inkgrid.saas.ai_quota_exceeded", err.Error(), nil)
		return
	}
	var req ai.FormulaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	provider, errStatus, errCode, errMsg := s.resolveManagedAIProvider(r.Context(), req.Provider)
	if errStatus != 0 {
		writeError(w, errStatus, errCode, errMsg, nil)
		return
	}
	req.Provider = provider
	if err := req.Provider.Configured(); err != nil {
		writeAIRequestError(w, err)
		return
	}
	s.Store.IncrementUsage(s.currentWorkspaceID(r.Context()), 0, 0, 1, 0)

	res, err := ai.GenerateFormula(r.Context(), s.aiDeps(r.Context()), req)
	if err != nil {
		if !writeAIRequestError(w, err) {
			writeError(w, http.StatusBadRequest, "inkgrid.ai.formula_failed", err.Error(), nil)
		}
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// Short-lived HMAC-SHA256 Embed Token
func (s *Server) handleIssueEmbedToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TemplateID string `json:"templateId"`
		Scope      string `json:"scope"` // view | design
		TTLSeconds int    `json:"ttlSeconds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	req.TemplateID = strings.TrimSpace(req.TemplateID)
	if req.TemplateID == "" {
		writeError(w, http.StatusBadRequest, "inkgrid.embed.missing_template", "templateId 不能为空", nil)
		return
	}
	if req.Scope == "" {
		req.Scope = "view"
	}
	if req.Scope != "view" && req.Scope != "design" {
		writeError(w, http.StatusBadRequest, "inkgrid.embed.invalid_scope", "scope 仅支持 view 或 design", nil)
		return
	}
	wsID := s.currentWorkspaceID(r.Context())
	if _, err := s.Store.GetTemplateForWorkspace(wsID, req.TemplateID); err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
		return
	}
	if req.TTLSeconds <= 0 || req.TTLSeconds > 86400 {
		req.TTLSeconds = 1800
	}
	token := s.signEmbedToken(embedClaims{
		TemplateID:  req.TemplateID,
		WorkspaceID: wsID,
		Scope:       req.Scope,
		Exp:         time.Now().Add(time.Duration(req.TTLSeconds) * time.Second).Unix(),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"token":     token,
		"expiresIn": req.TTLSeconds,
	})
}

// Helpers
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-InkGrid-Token, X-API-Key, X-Workspace-ID, MCP-Protocol-Version, Mcp-Session-Id, Last-Event-ID, X-Request-Id")
		w.Header().Set("Access-Control-Expose-Headers", "WWW-Authenticate, Mcp-Session-Id, X-InkGrid-Pages, X-InkGrid-Rows, X-InkGrid-Workspace, X-InkGrid-Plan, X-RateLimit-Limit, X-RateLimit-Remaining")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func decodeJSONNumber(r io.Reader, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r, 20<<20))
	dec.UseNumber()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, code, msg string, details any) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": msg,
			"details": details,
		},
	})
}

func writeSchemaErr(w http.ResponseWriter, err error) {
	if ve, ok := err.(*schema.ValidationError); ok {
		writeError(w, http.StatusBadRequest, ve.Code, ve.Message, ve.Issues)
		return
	}
	writeError(w, http.StatusBadRequest, "inkgrid.schema.validation_failed", err.Error(), nil)
}

func writeEngineErr(w http.ResponseWriter, err error) {
	code := "inkgrid.render.failed"
	msg := err.Error()
	if idx := strings.Index(msg, ":"); idx > 0 && strings.HasPrefix(msg, "inkgrid.") {
		code = msg[:idx]
		msg = strings.TrimSpace(msg[idx+1:])
	}
	writeError(w, http.StatusBadRequest, code, msg, nil)
}

func pageCount(out *engine.RenderOutput) int {
	if out == nil || out.Document == nil {
		return 0
	}
	return len(out.Document.Pages)
}

func sanitizeFilename(name string) string {
	s := strings.Map(func(r rune) rune {
		if r == '"' || r == '/' || r == '\\' || r == '\r' || r == '\n' {
			return '_'
		}
		return r
	}, name)
	if s == "" {
		return "report"
	}
	return s
}
