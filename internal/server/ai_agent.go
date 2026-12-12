package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/tokeny-ai/inkgrid/internal/ai"
	"github.com/tokeny-ai/inkgrid/pkg/plugin"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// AI wiring: the report agent's tools run on the server's datasource manager (with its SaaS
// sandbox), the workspace's stored datasources and assets, and resolveDatasets.

// aiDatasetMaxRows caps rows pulled per dataset for agent previews; the agent keeps at most 200.
const aiDatasetMaxRows = 200

func (s *Server) aiDeps(ctx context.Context) ai.AgentDeps {
	return ai.AgentDeps{
		Datasources: aiDatasources{s},
		ResolveDatasets: func(ctx context.Context, tpl *schema.Template, params map[string]any) (map[string][]map[string]any, error) {
			return s.resolveDatasets(ctx, tpl, params, nil, aiDatasetMaxRows)
		},
		Fonts:        s.Fonts,
		ResolveAsset: s.assetResolverForWorkspace(s.currentWorkspaceID(ctx)),
	}
}

// aiDatasources exposes the workspace's datasources to the agent; ctx carries the workspace.
type aiDatasources struct{ s *Server }

func (d aiDatasources) List(ctx context.Context) ([]ai.DatasourceInfo, error) {
	list, err := d.s.Store.ListDatasourcesForWorkspace(d.s.currentWorkspaceID(ctx), true)
	if err != nil {
		return nil, err
	}
	out := make([]ai.DatasourceInfo, len(list))
	for i, rec := range list {
		out[i] = ai.DatasourceInfo{ID: rec.ID, Name: rec.Name, Type: rec.Type}
	}
	return out, nil
}

func (d aiDatasources) Schema(ctx context.Context, id string) (*plugin.SchemaInfo, error) {
	rec, err := d.s.Store.GetDatasourceForWorkspace(d.s.currentWorkspaceID(ctx), id, false)
	if err != nil {
		return nil, fmt.Errorf("unknown datasource %q", id)
	}
	return d.s.Datasources.Introspect(ctx, d.s.datasourceConfig(ctx, rec))
}

func (d aiDatasources) Query(ctx context.Context, id, query string, limit int) ([]map[string]any, error) {
	rec, err := d.s.Store.GetDatasourceForWorkspace(d.s.currentWorkspaceID(ctx), id, false)
	if err != nil {
		return nil, fmt.Errorf("unknown datasource %q", id)
	}
	return d.s.Datasources.Query(ctx, d.s.datasourceConfig(ctx, rec), query, "", nil, limit)
}

// writeAIRequestError answers a request the AI refused before calling a model; ok=false when err
// is not such a refusal.
func writeAIRequestError(w http.ResponseWriter, err error) bool {
	var re *ai.RequestError
	if errors.As(err, &re) {
		writeError(w, http.StatusBadRequest, re.Code, re.Message, nil)
		return true
	}
	if ai.IsInsufficientCreditsError(err) {
		writeError(w, http.StatusPaymentRequired, ai.ErrCodeInsufficientCredits, err.Error(), nil)
		return true
	}
	return false
}

// aiErrorEvent is the SSE error payload of a failed run.
func aiErrorEvent(err error) map[string]any {
	var (
		re *ai.RequestError
		ue *ai.UpstreamError
	)
	switch {
	case ai.IsInsufficientCreditsError(err):
		return map[string]any{"code": ai.ErrCodeInsufficientCredits, "message": err.Error()}
	case errors.As(err, &re):
		return map[string]any{"code": re.Code, "message": re.Message}
	case errors.Is(err, context.Canceled):
		return map[string]any{"code": "inkgrid.ai.aborted", "message": "已取消"}
	case errors.As(err, &ue):
		return map[string]any{"code": "inkgrid.ai.provider_error", "message": ue.Error()}
	}
	return map[string]any{"code": "inkgrid.ai.agent_failed", "message": err.Error()}
}

// sseWriter writes server-sent events, flushing each one.
func sseWriter(w http.ResponseWriter) func(event string, payload any) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)
	var mu sync.Mutex // tools and the agent loop emit from different goroutines
	return func(event string, payload any) {
		b, err := json.Marshal(payload)
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		if flusher != nil {
			flusher.Flush()
		}
	}
}
