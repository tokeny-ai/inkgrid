package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tokeny-ai/inkgrid/internal/ai"
	"github.com/tokeny-ai/inkgrid/internal/seed"
	"github.com/tokeny-ai/inkgrid/internal/store"
)

func newAITestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := seed.SeedBuiltins(st); err != nil {
		t.Fatal(err)
	}
	if err := seed.SeedDemoERPDatabase(st, dir); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(New(st, nil).Handler())
	t.Cleanup(ts.Close)
	return ts, st
}

// Without a model the AI endpoints answer with a clear configuration error instead of a run.
func TestAIEndpointsRequireConfiguredModel(t *testing.T) {
	ts, _ := newAITestServer(t)
	for path, body := range map[string]string{
		"/api/v1/ai/agent":    `{"prompt":"做一个销售报表"}`,
		"/api/v1/ai/generate": `{"prompt":"做一个销售报表","mode":"grid"}`,
		"/api/v1/ai/formula":  `{"prompt":"含税金额"}`,
	} {
		resp, err := http.Post(ts.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), ai.ErrCodeModelNotConfigured) {
			t.Fatalf("%s: expected 400 %s, got %d %s", path, ai.ErrCodeModelNotConfigured, resp.StatusCode, raw)
		}
	}
}

// The agent's data tools run on the workspace's stored datasources through the server's manager.
func TestAIAgentQueriesWorkspaceDatasource(t *testing.T) {
	var (
		mu   sync.Mutex
		obs  []string
		call int
	)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		call++
		n := call
		if last := req.Messages[len(req.Messages)-1]; last.Role == "tool" {
			obs = append(obs, last.Content.(string))
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			args, _ := json.Marshal(map[string]any{"datasourceId": store.DemoDatasourceID, "sql": "SELECT order_no FROM purchase_orders", "limit": 2})
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"tool_calls": []map[string]any{{
				"id": "c1", "type": "function", "function": map[string]any{"name": "datasource_query", "arguments": string(args)},
			}}}}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": "查到 2 张采购单。"}}}})
	}))
	defer model.Close()

	ts, _ := newAITestServer(t)
	body, _ := json.Marshal(map[string]any{"prompt": "看看采购单", "provider": map[string]any{"baseUrl": model.URL, "apiKey": "sk", "model": "deepseek-chat"}})
	resp, err := http.Post(ts.URL+"/api/v1/ai/agent", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	stream, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" || !strings.Contains(string(stream), "event: ai.tool_end") || !strings.Contains(string(stream), "event: ai.done") {
		t.Fatalf("unexpected stream: %s", stream)
	}
	if len(obs) != 1 || !strings.Contains(obs[0], `"rowCount":2`) {
		t.Fatalf("expected 2 rows from the demo datasource, got %v", obs)
	}
}

func postAI(t *testing.T, url, path, body string, sse bool) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if sse {
		req.Header.Set("Accept", "text/event-stream")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

// An exhausted monthly AI quota blocks every AI endpoint before any model call.
func TestAIQuotaExceededBlocksAllAIEndpoints(t *testing.T) {
	var calls int
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
	defer model.Close()
	ts, st := newAITestServer(t)
	st.IncrementUsage(store.DefaultWorkspaceID, 0, 0, 300, 0) // the default workspace allows 300 AI calls a month
	provider := `"provider":{"baseUrl":"` + model.URL + `","apiKey":"sk","model":"deepseek-chat"}`
	for path, body := range map[string]string{
		"/api/v1/ai/agent":    `{"prompt":"做报表",` + provider + `}`,
		"/api/v1/ai/generate": `{"prompt":"做报表",` + provider + `}`,
		"/api/v1/ai/formula":  `{"prompt":"含税金额",` + provider + `}`,
	} {
		status, body := postAI(t, ts.URL, path, body, false)
		if status != http.StatusPaymentRequired || !strings.Contains(body, `"code":"inkgrid.saas.ai_quota_exceeded"`) {
			t.Fatalf("%s: expected 402 quota error, got %d %s", path, status, body)
		}
	}
	if calls != 0 {
		t.Fatalf("a blocked request must not reach the model, got %d calls", calls)
	}
}

// Model failures reach the client: credit errors as INSUFFICIENT_CREDITS (402 for JSON answers),
// other provider errors as an SSE error event.
func TestAIModelFailuresReachClient(t *testing.T) {
	status, reply := http.StatusPaymentRequired, `{"error":{"code":"INSUFFICIENT_BALANCE","message":"余额不足"}}`
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	defer model.Close()
	ts, _ := newAITestServer(t)
	provider := `"provider":{"baseUrl":"` + model.URL + `","apiKey":"sk","model":"deepseek-chat"}`

	if code, body := postAI(t, ts.URL, "/api/v1/ai/formula", `{"prompt":"含税金额",`+provider+`}`, false); code != http.StatusPaymentRequired || !strings.Contains(body, ai.ErrCodeInsufficientCredits) {
		t.Fatalf("formula: expected 402 INSUFFICIENT_CREDITS, got %d %s", code, body)
	}
	if code, body := postAI(t, ts.URL, "/api/v1/ai/generate", `{"prompt":"做报表",`+provider+`}`, false); code != http.StatusPaymentRequired || !strings.Contains(body, ai.ErrCodeInsufficientCredits) {
		t.Fatalf("generate: expected 402 INSUFFICIENT_CREDITS, got %d %s", code, body)
	}
	for _, path := range []string{"/api/v1/ai/generate", "/api/v1/ai/agent"} {
		if _, body := postAI(t, ts.URL, path, `{"prompt":"做报表",`+provider+`}`, true); !strings.Contains(body, "event: error") || !strings.Contains(body, `"code":"INSUFFICIENT_CREDITS"`) {
			t.Fatalf("%s: expected an SSE error with INSUFFICIENT_CREDITS, got %s", path, body)
		}
	}

	status, reply = http.StatusUnauthorized, `{"error":{"code":"invalid_api_key","message":"bad key"}}`
	if _, body := postAI(t, ts.URL, "/api/v1/ai/agent", `{"prompt":"做报表",`+provider+`}`, true); !strings.Contains(body, "event: error") || !strings.Contains(body, `"code":"inkgrid.ai.provider_error"`) {
		t.Fatalf("agent: expected an SSE provider error, got %s", body)
	}
}
