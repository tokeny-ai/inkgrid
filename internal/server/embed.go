package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

const embedTokenPrefix = "ig_embed_"

// embedClaims is the payload of a short-lived embed token issued by POST /api/v1/embed/token.
type embedClaims struct {
	TemplateID  string `json:"tid"`
	WorkspaceID string `json:"wid"`
	Scope       string `json:"scope"` // view | design
	Exp         int64  `json:"exp"`
}

func (s *Server) embedMAC(payload string) []byte {
	mac := hmac.New(sha256.New, s.Store.SecretKey())
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func (s *Server) signEmbedToken(c embedClaims) string {
	raw, _ := json.Marshal(c)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return embedTokenPrefix + payload + "." + base64.RawURLEncoding.EncodeToString(s.embedMAC(payload))
}

// verifyEmbedToken checks signature and expiry and returns the bound workspace/template.
func (s *Server) verifyEmbedToken(token string) (*embedClaims, error) {
	body, ok := strings.CutPrefix(token, embedTokenPrefix)
	if !ok {
		return nil, errors.New("嵌入 Token 格式无效")
	}
	payload, sig, ok := strings.Cut(body, ".")
	if !ok {
		return nil, errors.New("嵌入 Token 格式无效")
	}
	want := base64.RawURLEncoding.EncodeToString(s.embedMAC(payload))
	if subtle.ConstantTimeCompare([]byte(want), []byte(sig)) != 1 {
		return nil, errors.New("嵌入 Token 签名无效")
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return nil, errors.New("嵌入 Token 格式无效")
	}
	var c embedClaims
	if err := json.Unmarshal(raw, &c); err != nil || c.TemplateID == "" || c.WorkspaceID == "" {
		return nil, errors.New("嵌入 Token 内容无效")
	}
	if time.Now().Unix() > c.Exp {
		return nil, errors.New("嵌入 Token 已过期，请重新签发")
	}
	return &c, nil
}

// embedAllows limits an embed token to read-only viewing of its own template: fetch, render,
// preview, and the workspace assets the rendered output references.
func embedAllows(c *embedClaims, method, path string) bool {
	tplPath := "/api/v1/templates/" + c.TemplateID
	switch {
	case path == "/api/v1/health" || strings.HasPrefix(path, "/api/v1/fonts/"):
		return true
	case path == tplPath || path == tplPath+"/preview.svg" || strings.HasPrefix(path, "/api/v1/assets/"):
		return method == http.MethodGet
	case path == tplPath+"/render":
		return method == http.MethodPost
	default:
		return false
	}
}

// isInteractiveSession reports a designer user (session or self-hosted anonymous) rather than a
// machine caller (API key) or an embedded viewer (embed token).
func isInteractiveSession(ctx context.Context) bool {
	tc := tenantFromCtx(ctx)
	return tc.APIKey == nil && tc.Embed == nil
}

const svgPreviewCacheSize = 512

// svgPreviewCache keeps rendered template thumbnails keyed by workspace, template id and version.
type svgPreviewCache struct {
	mu    sync.Mutex
	max   int
	items map[string]string
}

func newSVGPreviewCache(max int) *svgPreviewCache {
	return &svgPreviewCache{max: max, items: make(map[string]string)}
}

func (c *svgPreviewCache) get(key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.items[key]
	return v, ok
}

func (c *svgPreviewCache) put(key, svg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) >= c.max {
		for k := range c.items {
			delete(c.items, k)
			break
		}
	}
	c.items[key] = svg
}

// GET /api/v1/templates/{id}/preview.svg — first page rendered from the template's own sampleData
// (no datasource pull). A thumbnail, so neither metered nor audited; ?v= only busts browser caches.
func (s *Server) handleTemplatePreviewSVG(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ws := tenantFromCtx(ctx).Workspace
	rec, err := s.Store.GetTemplateForWorkspace(ws.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
		return
	}
	key := ws.ID + "\x00" + rec.ID + "\x00" + strconv.Itoa(rec.Version) + "\x00" + strconv.FormatBool(ws.WatermarkEnabled)
	svgStr, ok := s.previews.get(key)
	if !ok {
		tpl, err := schema.Parse(rec.Definition)
		if err != nil {
			writeSchemaErr(w, err)
			return
		}
		svgStr, err = engine.RenderSVG(engine.RenderInput{
			Template:     applySaaSPlanWatermark(ctx, tpl),
			ResolveAsset: s.assetResolverForWorkspace(ws.ID),
			Fonts:        s.Fonts,
		}, 1)
		if err != nil {
			writeEngineErr(w, err)
			return
		}
		s.previews.put(key, svgStr)
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write([]byte(svgStr))
}
