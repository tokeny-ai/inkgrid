package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/tokeny-ai/inkgrid/internal/datasource"
	"github.com/tokeny-ai/inkgrid/internal/store"
)

const (
	// maxRequestBodyBytes caps every request body (largest legitimate bodies: 16 MiB uploads plus
	// multipart overhead, 20 MiB inline render JSON).
	maxRequestBodyBytes = 32 << 20
	maxAssetBytes       = 16 << 20
	maxSpreadsheetBytes = 16 << 20
	// maxSpreadsheetUnzipBytes bounds the uncompressed size of an uploaded .xlsx.
	maxSpreadsheetUnzipBytes = 256 << 20
)

// withBodyLimit rejects oversized bodies up front and caps streamed ones, so no handler can be
// made to buffer or spool an unbounded upload.
func withBodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > maxRequestBodyBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "inkgrid.http.payload_too_large",
				fmt.Sprintf("请求体超过 %d MB 上限", maxRequestBodyBytes>>20), nil)
			return
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}

func isBodyTooLarge(err error) bool {
	var mbe *http.MaxBytesError
	return errors.As(err, &mbe)
}

// readUploadedFile reads the multipart "file" field, answering 413 when it exceeds limit instead of
// silently truncating it (a truncated CSV would render a partial batch as if it were complete).
func readUploadedFile(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, *multipart.FileHeader, bool) {
	tooLarge := func() {
		writeError(w, http.StatusRequestEntityTooLarge, "inkgrid.http.payload_too_large",
			fmt.Sprintf("上传文件超过 %d MB 上限", limit>>20), nil)
	}
	if err := r.ParseMultipartForm(limit); err != nil {
		if isBodyTooLarge(err) {
			tooLarge()
			return nil, nil, false
		}
		writeError(w, http.StatusBadRequest, "inkgrid.http.bad_request", "请使用 multipart/form-data 上传 file 文件", nil)
		return nil, nil, false
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.bad_request", "缺少 file 文件字段", nil)
		return nil, nil, false
	}
	defer file.Close()
	if hdr.Size > limit {
		tooLarge()
		return nil, nil, false
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.bad_request", err.Error(), nil)
		return nil, nil, false
	}
	if int64(len(data)) > limit {
		tooLarge()
		return nil, nil, false
	}
	return data, hdr, true
}

// sniffAssetContentType maps asset bytes to the formats the renderer can use: raster images it
// decodes (PNG/JPEG/GIF) and TrueType fonts it can embed.
func sniffAssetContentType(data []byte) (string, bool) {
	switch ct := http.DetectContentType(data); ct {
	case "image/png", "image/jpeg", "image/gif", "font/ttf":
		return ct, true
	default:
		return "", false
	}
}

// datasourceConfig builds the driver config for a stored datasource; private networks are only
// reachable for plans that include private SQL access.
func (s *Server) datasourceConfig(ctx context.Context, rec *store.DatasourceRecord) datasource.Config {
	return datasource.Config{
		ID:                  rec.ID,
		Name:                rec.Name,
		Type:                rec.Type,
		Settings:            rec.Settings,
		AllowPrivateNetwork: store.PlanSpecFor(tenantFromCtx(ctx).Workspace.Plan).AllowPrivateSQL,
	}
}

// canSwitchWorkspace reports whether a session user may act in workspaceID via X-Workspace-ID.
// The shared default workspace is open to everyone only on a self-hosted instance; under SaaS/SSO
// it holds the built-in templates every tenant sees, so it requires real membership like any other.
func (s *Server) canSwitchWorkspace(user *store.UserRecord, workspaceID string, enforceAuth bool) bool {
	if user == nil {
		return false
	}
	if workspaceID == store.DefaultWorkspaceID && !enforceAuth {
		return true
	}
	return s.Store.IsWorkspaceMember(workspaceID, user.ID)
}

var knownAPIKeyScopes = []string{"render", "template", "ai"}

// normalizeAPIKeyScopes validates a comma-separated scope list; empty means every scope.
func normalizeAPIKeyScopes(raw string) (string, error) {
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		sc := strings.ToLower(strings.TrimSpace(part))
		if sc == "" || seen[sc] {
			continue
		}
		known := false
		for _, k := range knownAPIKeyScopes {
			known = known || k == sc
		}
		if !known {
			return "", fmt.Errorf("未知的 API Key 权限范围 %q（可选：render, template, ai）", sc)
		}
		seen[sc] = true
		out = append(out, sc)
	}
	if len(out) == 0 {
		out = knownAPIKeyScopes
	}
	return strings.Join(out, ","), nil
}

// apiKeyAllows reports whether an API key with the given scopes may call method+path. Account,
// plan, workspace and key management always need an interactive session, so a leaked render key
// cannot mint new keys or change the workspace.
func apiKeyAllows(scopes, method, path string) bool {
	need := ""
	switch {
	case path == "/api/v1/health" || strings.HasPrefix(path, "/api/v1/fonts/"):
		return true
	case strings.HasPrefix(path, "/api/v1/saas/"):
		return method == http.MethodGet && (path == "/api/v1/saas/overview" || path == "/api/v1/saas/plans")
	case strings.HasPrefix(path, "/api/v1/auth/"):
		return method == http.MethodGet
	case strings.HasPrefix(path, "/api/v1/ai/"):
		need = "ai"
	case strings.Contains(path, "/render") || strings.HasSuffix(path, "/sample.csv") || strings.HasSuffix(path, "/excel-batch/preview"):
		need = "render"
	default:
		need = "template"
	}
	for _, sc := range strings.Split(scopes, ",") {
		if strings.TrimSpace(sc) == need {
			return true
		}
	}
	return false
}
