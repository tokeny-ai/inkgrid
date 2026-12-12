package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/marketplace"
	"github.com/tokeny-ai/inkgrid/pkg/plugin"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// llmRequest is the part of an OpenAI chat request the scripted mock looks at.
type llmRequest struct {
	ToolChoice any `json:"tool_choice"`
	Messages   []struct {
		Role       string `json:"role"`
		Content    any    `json:"content"`
		ToolCallID string `json:"tool_call_id"`
	} `json:"messages"`
	Tools []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tools"`
	raw string
}

func (r llmRequest) toolResults() []string {
	var out []string
	for _, m := range r.Messages {
		if m.Role == "tool" {
			out = append(out, fmt.Sprint(m.Content))
		}
	}
	return out
}

func (r llmRequest) lastToolResult() string {
	res := r.toolResults()
	if len(res) == 0 {
		return ""
	}
	return res[len(res)-1]
}

func (r llmRequest) hasTool(name string) bool {
	for _, t := range r.Tools {
		if t.Function.Name == name {
			return true
		}
	}
	return false
}

func toolCall(id, name string, args any) map[string]any {
	raw, _ := json.Marshal(args)
	return map[string]any{
		"choices": []map[string]any{{"message": map[string]any{"tool_calls": []map[string]any{{
			"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": string(raw)},
		}}}}},
		"usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 50},
	}
}

func textReply(text string) map[string]any {
	return map[string]any{
		"choices": []map[string]any{{"message": map[string]any{"content": text}}},
		"usage":   map[string]any{"prompt_tokens": 100, "completion_tokens": 50},
	}
}

type turnFunc func(req llmRequest) map[string]any

// scriptedModel serves one scripted response per model call (the last one repeats) and records
// the requests.
func scriptedModel(t *testing.T, turns ...turnFunc) (string, *[]llmRequest) {
	t.Helper()
	var (
		mu   sync.Mutex
		reqs []llmRequest
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		var req llmRequest
		_ = json.Unmarshal(body, &req)
		req.raw = string(body)
		mu.Lock()
		reqs = append(reqs, req)
		n := len(reqs)
		mu.Unlock()
		out := turns[min(n, len(turns))-1](req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &reqs
}

type recordedEvent struct {
	name    string
	payload any
}

type eventLog struct {
	mu     sync.Mutex
	events []recordedEvent
}

func (l *eventLog) emit(name string, payload any) {
	l.mu.Lock()
	l.events = append(l.events, recordedEvent{name, payload})
	l.mu.Unlock()
}

func (l *eventLog) named(name string) []map[string]any {
	var out []map[string]any
	for _, ev := range l.events {
		if m, ok := ev.payload.(map[string]any); ok && ev.name == name {
			out = append(out, m)
		}
	}
	return out
}

func (l *eventLog) verifies() []map[string]any {
	var out []map[string]any
	for _, m := range l.named("ai.step") {
		if m["stage"] == "react_verify" {
			out = append(out, m)
		}
	}
	return out
}

func provider(url, model string) ProviderConfig {
	return ProviderConfig{BaseURL: url, APIKey: "sk-test", Model: model}
}

const testGridJSON = `{
  "schemaVersion": "1.0", "mode": "grid", "name": "销售报表",
  "pageSetup": {"paper": "A4", "margins": {"top": 10, "right": 10, "bottom": 10, "left": 10}},
  "datasets": [{"name": "orders", "type": "push", "sampleData": [
    {"region": "华东", "amount": 100}, {"region": "华北", "amount": 70}
  ]}],
  "grid": {
    "columns": [{"widthMm": 40}, {"widthMm": 40}],
    "rows": [{"heightMm": 10, "band": "reportHeader"}, {"heightMm": 8, "band": "detail"}],
    "cells": [
      {"row": 0, "col": 0, "kind": "text", "value": "销售报表"},
      {"row": 1, "col": 0, "kind": "field", "binding": {"dataset": "orders", "field": "region"}, "expand": "down"},
      {"row": 1, "col": 1, "kind": "field", "binding": {"dataset": "orders", "field": "amount"}, "leftParent": "A2"}
    ]
  }
}`

func testTemplate(t *testing.T) *schema.Template {
	t.Helper()
	tpl, err := schema.Parse([]byte(testGridJSON))
	if err != nil {
		t.Fatal(err)
	}
	return tpl
}

func templateObject(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(testGridJSON), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func cellValue(tpl *schema.Template, row, col int) string {
	for _, c := range tpl.Grid.Cells {
		if c.Row == row && c.Col == col {
			return c.Value
		}
	}
	return ""
}

const png1x1 = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+X2dIAAAAASUVORK5CYII="

// The agent reads, edits and finishes: the edit reaches the editor as a template step with its
// check, and the final template is checked once because the agent did not check it itself.
func TestReportAgent_EditFlowEmitsTemplateStepAndFinalCheck(t *testing.T) {
	url, reqs := scriptedModel(t,
		func(llmRequest) map[string]any { return toolCall("c1", "template_read", map[string]any{}) },
		func(llmRequest) map[string]any {
			return toolCall("c2", "template_edit", map[string]any{"stepLabel": "改标题", "ops": []map[string]any{
				{"op": "setCells", "cells": []map[string]any{{"ref": "A1", "value": "2026 销售报表"}}},
			}})
		},
		func(llmRequest) map[string]any { return textReply("已把标题改为「2026 销售报表」。") },
	)
	var log eventLog
	res, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{
		Prompt: "把标题改成 2026 销售报表", Template: testTemplate(t), Provider: provider(url, "deepseek-chat"),
	}, log.emit)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if len(*reqs) != 3 || !strings.Contains((*reqs)[1].lastToolResult(), "销售报表") {
		t.Fatalf("expected read -> edit -> reply with the view as observation, got %d calls", len(*reqs))
	}
	steps := log.named("ai.template_step")
	if len(steps) != 1 || steps[0]["toolCallId"] != "c2" || steps[0]["tool"] != "template_edit" || steps[0]["stageLabel"] != "改标题" {
		t.Fatalf("expected one template step for c2, got %+v", steps)
	}
	if check, _ := steps[0]["check"].(*CheckSummary); check == nil || !check.Valid || check.Pages != 1 {
		t.Fatalf("template step must carry the check of the new template, got %+v", steps[0]["check"])
	}
	if !strings.Contains((*reqs)[2].lastToolResult(), `"check"`) {
		t.Fatal("the edit observation must include the check report")
	}
	v := log.verifies()
	if len(v) != 1 || v[0]["tool"] != "final_check" {
		t.Fatalf("expected one final check, got %+v", v)
	}
	if !res.Changed || res.Template == nil || cellValue(res.Template, 0, 0) != "2026 销售报表" || res.Summary != "已把标题改为「2026 销售报表」。" {
		t.Fatalf("unexpected result %+v", res)
	}
	done := log.events[len(log.events)-1]
	if done.name != "ai.done" || done.payload.(*AgentResult) != res || res.Usage.TotalTokens != 450 {
		t.Fatalf("ai.done must close the stream with the result and usage, got %s %+v", done.name, res.Usage)
	}
}

// An explicit template_check after the last change is the only verify row.
func TestReportAgent_CheckedChangeHasNoFinalCheck(t *testing.T) {
	url, _ := scriptedModel(t,
		func(llmRequest) map[string]any {
			return toolCall("c1", "template_edit", map[string]any{"ops": []map[string]any{
				{"op": "setCells", "cells": []map[string]any{{"ref": "A1", "value": "新标题"}}},
			}})
		},
		func(llmRequest) map[string]any { return toolCall("c2", "template_check", map[string]any{"page": 1}) },
		func(llmRequest) map[string]any { return textReply("好了。") },
	)
	var log eventLog
	if _, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{
		Prompt: "改标题", Template: testTemplate(t), Provider: provider(url, "deepseek-chat"),
	}, log.emit); err != nil {
		t.Fatal(err)
	}
	v := log.verifies()
	if len(v) != 1 || v[0]["toolCallId"] != "c2" || v[0]["tool"] != "template_check" || v[0]["pages"] != 1 {
		t.Fatalf("expected only the explicit check, got %+v", v)
	}
}

// A broken template_write is a tool error the model sees and repairs; only the valid write is applied.
func TestReportAgent_WriteInvalidJSONIsRepaired(t *testing.T) {
	url, reqs := scriptedModel(t,
		func(llmRequest) map[string]any {
			return toolCall("c1", "template_write", map[string]any{"template": `{"schemaVersion": "1.0", "mode": "grid", `})
		},
		func(llmRequest) map[string]any {
			return toolCall("c2", "template_write", map[string]any{"template": templateObject(t), "stepLabel": "新建报表"})
		},
		func(llmRequest) map[string]any { return textReply("已新建销售报表。") },
	)
	var log eventLog
	res, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "做一个销售报表", Provider: provider(url, "deepseek-chat")}, log.emit)
	if err != nil {
		t.Fatal(err)
	}
	if obs := (*reqs)[1].lastToolResult(); !strings.Contains(obs, "解析失败") {
		t.Fatalf("the model must see the parse error, got %q", obs)
	}
	steps := log.named("ai.template_step")
	if len(steps) != 1 || steps[0]["toolCallId"] != "c2" || steps[0]["stepIndex"] != 1 {
		t.Fatalf("only the repaired write may reach the editor, got %+v", steps)
	}
	if !res.Changed || res.Template.Name != "销售报表" || !res.Check.Valid {
		t.Fatalf("unexpected result %+v", res)
	}
}

// A write that breaks a renderable template is refused and the template stays as it was.
func TestReportAgent_UnrenderableWriteIsRefused(t *testing.T) {
	broken := templateObject(t)
	broken["grid"].(map[string]any)["cells"] = []any{map[string]any{"row": 9, "col": 7, "kind": "text", "value": "越界"}}
	url, reqs := scriptedModel(t,
		func(llmRequest) map[string]any {
			return toolCall("c1", "template_write", map[string]any{"template": broken})
		},
		func(llmRequest) map[string]any { return textReply("模板无法渲染，未修改。") },
	)
	var log eventLog
	res, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "改", Template: testTemplate(t), Provider: provider(url, "deepseek-chat")}, log.emit)
	if err != nil {
		t.Fatal(err)
	}
	if obs := (*reqs)[1].lastToolResult(); !strings.Contains(obs, "not applied") {
		t.Fatalf("expected a refusal, got %q", obs)
	}
	if len(log.named("ai.template_step")) != 0 || res.Changed || res.Template != nil {
		t.Fatalf("a refused write must not change the template: %+v", res)
	}
}

type fakeDatasources struct {
	mu      sync.Mutex
	queries []string
	limits  []int
}

func (f *fakeDatasources) List(context.Context) ([]DatasourceInfo, error) {
	return []DatasourceInfo{{ID: "ds1", Name: "ERP", Type: "sqlite"}}, nil
}

func (f *fakeDatasources) Schema(context.Context, string) (*plugin.SchemaInfo, error) {
	return &plugin.SchemaInfo{Tables: []plugin.TableInfo{{Name: "orders", Columns: []plugin.ColumnInfo{{Name: "id", Type: "INTEGER"}}}}}, nil
}

// Query executes anything it is given: the agent alone must keep writes away from it.
func (f *fakeDatasources) Query(_ context.Context, _, q string, limit int) ([]map[string]any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, q)
	f.limits = append(f.limits, limit)
	return []map[string]any{{"id": 1}}, nil
}

func TestReportAgent_DatasourceQueryIsReadOnly(t *testing.T) {
	url, reqs := scriptedModel(t,
		func(llmRequest) map[string]any {
			return toolCall("c1", "datasource_query", map[string]any{"datasourceId": "ds1", "sql": "DELETE FROM orders"})
		},
		func(llmRequest) map[string]any {
			return toolCall("c2", "datasource_query", map[string]any{"datasourceId": "ds1", "sql": "SELECT id FROM orders", "limit": 500})
		},
		func(llmRequest) map[string]any { return textReply("查到 1 行。") },
	)
	ds := &fakeDatasources{}
	if _, err := RunReportAgent(context.Background(), AgentDeps{Datasources: ds}, AgentRequest{Prompt: "查订单", Provider: provider(url, "deepseek-chat")}, nil); err != nil {
		t.Fatal(err)
	}
	if obs := (*reqs)[1].lastToolResult(); !strings.Contains(obs, "readonly_violation") {
		t.Fatalf("expected the read-only violation as observation, got %q", obs)
	}
	if len(ds.queries) != 1 || ds.queries[0] != "SELECT id FROM orders" || ds.limits[0] != queryMaxLimit {
		t.Fatalf("only the SELECT may run, capped at %d rows: %v %v", queryMaxLimit, ds.queries, ds.limits)
	}
	if !strings.Contains((*reqs)[2].lastToolResult(), `"rowCount":1`) {
		t.Fatalf("expected the rows as observation, got %q", (*reqs)[2].lastToolResult())
	}
}

// Edits made by a script reach the editor like tool edits.
func TestReportAgent_ScriptEditEmitsTemplateStep(t *testing.T) {
	code := `var r = ig.edit({ops: [{op: "setCells", cells: [{ref: "A1", value: "脚本标题"}]}]});
var w = ig.measure({text: "脚本标题", fontSizePt: 12});
return {valid: r.check.valid, wide: w.widthMm > 0, a4: ig.paper({preset: "A4", orientation: "landscape"}).widthMm};`
	url, reqs := scriptedModel(t,
		func(llmRequest) map[string]any { return toolCall("c1", "run_script", map[string]any{"code": code}) },
		func(llmRequest) map[string]any { return textReply("已用脚本改标题。") },
	)
	var log eventLog
	res, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "用脚本改标题", Template: testTemplate(t), Provider: provider(url, "deepseek-chat")}, log.emit)
	if err != nil {
		t.Fatal(err)
	}
	steps := log.named("ai.template_step")
	if len(steps) != 1 || steps[0]["tool"] != "run_script" || steps[0]["toolCallId"] != "c1" {
		t.Fatalf("expected one template step from the script, got %+v", steps)
	}
	if obs := (*reqs)[1].lastToolResult(); !strings.Contains(obs, `"valid":true`) || !strings.Contains(obs, `"wide":true`) || !strings.Contains(obs, `"a4":297`) {
		t.Fatalf("unexpected script result %q", obs)
	}
	if cellValue(res.Template, 0, 0) != "脚本标题" {
		t.Fatal("the script edit must be the working template")
	}
}

// template_preview is offered only to models that can see; its PNG reaches the model and the client.
func TestReportAgent_PreviewOnlyForVisionModels(t *testing.T) {
	for _, tc := range []struct {
		model  string
		vision *bool
		want   bool
	}{
		{"deepseek-chat", nil, false},
		{"gpt-4o", nil, true},
		{"gpt-4o", new(bool), false},
	} {
		url, reqs := scriptedModel(t, func(llmRequest) map[string]any { return textReply("ok") })
		if _, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "看看", Template: testTemplate(t), Provider: provider(url, tc.model), ModelVision: tc.vision}, nil); err != nil {
			t.Fatal(err)
		}
		if got := (*reqs)[0].hasTool("template_preview"); got != tc.want {
			t.Fatalf("%s vision=%v: template_preview offered=%v, want %v", tc.model, tc.vision, got, tc.want)
		}
	}

	url, reqs := scriptedModel(t,
		func(llmRequest) map[string]any { return toolCall("c1", "template_preview", map[string]any{"page": 1}) },
		func(llmRequest) map[string]any { return textReply("页面正常。") },
	)
	var log eventLog
	if _, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "看看第一页", Template: testTemplate(t), Provider: provider(url, "gpt-4o")}, log.emit); err != nil {
		t.Fatal(err)
	}
	previews := log.named("ai.preview")
	if len(previews) != 1 || previews[0]["toolCallId"] != "c1" || !strings.HasPrefix(previews[0]["dataUrl"].(string), "data:image/png;base64,") {
		t.Fatalf("expected one ai.preview, got %+v", previews)
	}
	if !strings.Contains((*reqs)[1].raw, `"type":"image_url"`) || !strings.Contains((*reqs)[1].raw, previews[0]["dataUrl"].(string)[:60]) {
		t.Fatal("the rendered page must reach the model as an image")
	}
}

func TestReportAgent_InsufficientCredits(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"error":{"code":"INSUFFICIENT_BALANCE","message":"余额不足"}}`))
	}))
	defer srv.Close()
	var log eventLog
	_, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "做报表", Provider: provider(srv.URL, "deepseek-chat")}, log.emit)
	if !IsInsufficientCreditsError(err) || calls != 1 {
		t.Fatalf("expected INSUFFICIENT_CREDITS without retries, got %v after %d calls", err, calls)
	}
	if len(log.named("ai.done")) != 0 {
		t.Fatal("a failed run must not report ai.done")
	}
}

// Transient gateway errors before anything streamed are retried.
func TestReportAgent_TransientErrorIsRetried(t *testing.T) {
	prev := streamRetryBaseDelay
	streamRetryBaseDelay = time.Millisecond
	defer func() { streamRetryBaseDelay = prev }()
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			http.Error(w, `{"error":{"message":"overloaded"}}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(textReply("好的。"))
	}))
	defer srv.Close()
	res, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "你好", Provider: provider(srv.URL, "deepseek-chat")}, nil)
	if err != nil || calls != 2 || res.Summary != "好的。" {
		t.Fatalf("expected a retried success, got err=%v calls=%d", err, calls)
	}
}

// The turn guard is invisible to the model; when it trips, a tool-less wrap-up turn closes the run.
func TestReportAgent_StepGuardWrapsUp(t *testing.T) {
	const wrapUp = "标题已改好，其余部分发送「继续」即可接着完善。"
	turns := []turnFunc{func(llmRequest) map[string]any {
		return toolCall("c1", "template_edit", map[string]any{"ops": []map[string]any{
			{"op": "setCells", "cells": []map[string]any{{"ref": "A1", "value": "长任务"}}},
		}})
	}}
	for i := 2; i <= agentMaxTurns; i++ {
		id := fmt.Sprintf("c%d", i)
		turns = append(turns, func(llmRequest) map[string]any { return toolCall(id, "formula_eval", map[string]any{"expr": "=1+1"}) })
	}
	turns = append(turns, func(llmRequest) map[string]any { return textReply(wrapUp) })
	url, reqs := scriptedModel(t, turns...)
	var log eventLog
	res, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "做一个很大的报表", Template: testTemplate(t), Provider: provider(url, "deepseek-chat")}, log.emit)
	if err != nil {
		t.Fatal(err)
	}
	last := (*reqs)[len(*reqs)-1]
	if len(*reqs) != agentMaxTurns+1 || last.ToolChoice != "none" || !strings.Contains(fmt.Sprint(last.Messages[len(last.Messages)-1].Content), "不能再调用任何工具") {
		t.Fatalf("expected %d tool turns plus a tool-less wrap-up, got %d calls, choice=%v", agentMaxTurns, len(*reqs), last.ToolChoice)
	}
	if strings.Contains(fmt.Sprint((*reqs)[0].Messages[0].Content), fmt.Sprint(agentMaxTurns)) {
		t.Fatal("the model must not be told about the turn guard")
	}
	if v := log.verifies(); res.Summary != wrapUp || len(v) != 1 || v[0]["tool"] != "final_check" || !res.Changed {
		t.Fatalf("wrap-up reply must be the summary and the last template checked once: %q %+v", res.Summary, v)
	}
}

// Earlier messages and attached images reach the model; bad image requests never do.
func TestReportAgent_HistoryAndImagesReachModel(t *testing.T) {
	url, reqs := scriptedModel(t, func(llmRequest) map[string]any { return textReply("已看图。") })
	req := AgentRequest{
		Prompt:   "按这两张图做单据",
		History:  []ChatMessage{{Role: "user", Content: "我要做入库单"}, {Role: "assistant", Content: "好的，请发图片。"}, {Role: "system", Content: "ignored"}},
		Images:   []string{png1x1, png1x1},
		Provider: provider(url, "gpt-4o"),
	}
	if _, err := RunReportAgent(context.Background(), AgentDeps{}, req, nil); err != nil {
		t.Fatal(err)
	}
	first := (*reqs)[0]
	var roles []string
	for _, m := range first.Messages {
		roles = append(roles, m.Role)
	}
	if strings.Join(roles, ",") != "system,user,assistant,user" || fmt.Sprint(first.Messages[1].Content) != "我要做入库单" {
		t.Fatalf("history must precede the prompt, got roles %v", roles)
	}
	if strings.Count(first.raw, `"type":"image_url"`) != 2 || !strings.Contains(fmt.Sprint(first.Messages[0].Content), "attached 2 image(s)") {
		t.Fatal("both images must be attached to the user message and announced in the system prompt")
	}

	no := false
	for name, bad := range map[string]AgentRequest{
		"too many":         {Prompt: "x", Images: []string{png1x1, png1x1, png1x1, png1x1, png1x1}},
		"not an image":     {Prompt: "x", Images: []string{"data:text/html;base64,PGI+"}},
		"model cannot see": {Prompt: "x", Images: []string{png1x1}, ModelVision: &no},
		"empty prompt":     {Prompt: "  "},
	} {
		bad.Provider = provider(url, "gpt-4o")
		var re *RequestError
		if _, err := RunReportAgent(context.Background(), AgentDeps{}, bad, nil); !errors.As(err, &re) {
			t.Fatalf("%s: expected a request error, got %v", name, err)
		}
	}
	if len(*reqs) != 1 {
		t.Fatalf("refused requests must not reach the model, got %d calls", len(*reqs))
	}
}

// "attachment:N" places the user's N-th image in the template (e.g. a scan as form background).
func TestReportAgent_AttachmentReference(t *testing.T) {
	form := map[string]any{
		"schemaVersion": "1.0", "mode": "form", "name": "入库单",
		"pageSetup": map[string]any{"paper": "CUSTOM", "widthMm": 200, "heightMm": 100, "margins": map[string]any{"top": 0, "right": 0, "bottom": 0, "left": 0}},
		"form": map[string]any{
			"background": map[string]any{"dataUri": "attachment:1", "opacity": 0.4, "widthMm": 200, "heightMm": 100},
			"elements":   []any{map[string]any{"id": "t", "kind": "text", "xMm": 10, "yMm": 10, "widthMm": 50, "heightMm": 8, "value": "入库单"}},
		},
	}
	bad := map[string]any{"template": map[string]any{"mode": "form", "form": map[string]any{"background": map[string]any{"dataUri": "attachment:3"}}}}
	url, reqs := scriptedModel(t,
		func(llmRequest) map[string]any { return toolCall("c1", "template_write", bad) },
		func(llmRequest) map[string]any {
			return toolCall("c2", "template_write", map[string]any{"template": form})
		},
		func(llmRequest) map[string]any { return textReply("已按扫描件建好套打模板。") },
	)
	res, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "按扫描件做套打", Images: []string{png1x1}, Provider: provider(url, "gpt-4o")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if obs := (*reqs)[1].lastToolResult(); !strings.Contains(obs, "attachment:3 does not exist") {
		t.Fatalf("expected an unknown attachment error, got %q", obs)
	}
	if res.Template == nil || res.Template.Form.Background == nil || res.Template.Form.Background.DataURI != png1x1 {
		t.Fatalf("the background must be the attached image, got %+v", res.Template)
	}
}

// Embedded images never reach the model as base64: tool output carries stable "embedded:N" tokens
// that template_write / template_edit turn back into the original data URIs.
func TestReportAgent_EmbeddedImagesAreTokens(t *testing.T) {
	live, err := schema.Parse([]byte(`{"schemaVersion":"1.0","mode":"form","name":"带章单据",
	  "pageSetup":{"paper":"CUSTOM","widthMm":200,"heightMm":100,"margins":{"top":0,"right":0,"bottom":0,"left":0}},
	  "form":{"background":{"dataUri":"` + png1x1 + `","opacity":0.4,"widthMm":200,"heightMm":100},
	    "elements":[{"id":"seal","kind":"image","xMm":150,"yMm":60,"widthMm":30,"heightMm":30,"dataUri":"` + png1x1 + `"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	item, ok := marketplace.Get("mkt_cash_receipt")
	if !ok {
		t.Fatal("marketplace fixture missing")
	}
	var sealURI string
	for _, el := range item.Template.Form.Elements {
		if el.ID == "r_seal" {
			sealURI = el.DataURI
		}
	}
	if len(sealURI) < 1000 {
		t.Fatal("expected the marketplace receipt to embed its seal")
	}

	url, reqs := scriptedModel(t,
		func(llmRequest) map[string]any { return toolCall("c1", "template_read", map[string]any{}) },
		func(llmRequest) map[string]any {
			return toolCall("c2", "marketplace_get", map[string]any{"id": "mkt_cash_receipt"})
		},
		func(req llmRequest) map[string]any {
			var got struct {
				Template json.RawMessage `json:"template"`
			}
			_ = json.Unmarshal([]byte(req.lastToolResult()), &got)
			return toolCall("c3", "template_write", map[string]any{"template": got.Template})
		},
		func(llmRequest) map[string]any {
			return toolCall("c4", "template_edit", map[string]any{"ops": []map[string]any{{"op": "setElements", "elements": []map[string]any{
				{"id": "logo", "kind": "image", "xMm": 10, "yMm": 80, "widthMm": 10, "heightMm": 10, "dataUri": "embedded:1"},
			}}}})
		},
		func(llmRequest) map[string]any {
			return toolCall("c5", "template_edit", map[string]any{"ops": []map[string]any{{"op": "setElements", "elements": []map[string]any{
				{"id": "logo", "dataUri": "embedded:9"},
			}}}})
		},
		func(llmRequest) map[string]any { return textReply("已改编收款收据并保留印章。") },
	)
	res, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "改用市场里的收款收据", Template: live, Provider: provider(url, "deepseek-chat")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range map[int]string{1: "embedded:1", 2: "embedded:2"} {
		obs := (*reqs)[i].lastToolResult()
		if !strings.Contains(obs, `"`+want+`"`) || strings.Contains(obs, "base64") {
			t.Fatalf("observation %d must carry %s instead of base64: %.300s", i, want, obs)
		}
	}
	if obs := (*reqs)[5].lastToolResult(); !strings.Contains(obs, "embedded:9 is unknown") {
		t.Fatalf("expected an unknown token error, got %q", obs)
	}
	byID := map[string]string{}
	for _, el := range res.Template.Form.Elements {
		byID[el.ID] = el.DataURI
	}
	if byID["r_seal"] != sealURI || byID["logo"] != png1x1 {
		t.Fatalf("tokens must resolve to the original images: seal ok=%v logo=%.40q", byID["r_seal"] == sealURI, byID["logo"])
	}
}

func TestReportAgent_RequiresConfiguredModel(t *testing.T) {
	_, err := RunReportAgent(context.Background(), AgentDeps{}, AgentRequest{Prompt: "做报表"}, nil)
	var re *RequestError
	if !errors.As(err, &re) || re.Code != ErrCodeModelNotConfigured {
		t.Fatalf("expected %s, got %v", ErrCodeModelNotConfigured, err)
	}
}

func TestGenerate_ReturnsFinalTemplate(t *testing.T) {
	url, _ := scriptedModel(t,
		func(llmRequest) map[string]any {
			return toolCall("c1", "template_write", map[string]any{"template": templateObject(t)})
		},
		func(llmRequest) map[string]any { return textReply("已生成销售报表。") },
	)
	var stages []string
	res, err := Generate(context.Background(), AgentDeps{}, GenerateRequest{Prompt: "销售报表", Mode: schema.ModeGrid, Provider: provider(url, "deepseek-chat")}, func(ev ProgressEvent) {
		stages = append(stages, ev.Stage)
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Template == nil || res.Template.Name != "销售报表" || res.Attempts != 1 || res.Summary != "已生成销售报表。" {
		t.Fatalf("unexpected result %+v", res)
	}
	if !strings.Contains(strings.Join(stages, ","), "template") {
		t.Fatalf("progress must report the template step, got %v", stages)
	}

	url, _ = scriptedModel(t, func(llmRequest) map[string]any { return textReply("我只帮助做报表。") })
	if _, err := Generate(context.Background(), AgentDeps{}, GenerateRequest{Prompt: "讲个笑话", Provider: provider(url, "deepseek-chat")}, nil); err == nil || !strings.Contains(err.Error(), "no_template") {
		t.Fatalf("a run without a template must fail, got %v", err)
	}
}

func TestGenerateFormula_VerifiedByExpr(t *testing.T) {
	url, reqs := scriptedModel(t,
		func(llmRequest) map[string]any {
			return toolCall("c1", "formula_eval", map[string]any{"expr": "=ROUND(price * 1.13, 2)", "row": map[string]any{"price": 100}})
		},
		func(llmRequest) map[string]any {
			return textReply("```json\n{\"formula\":\"=ROUND(F3 * 1.13, 2)\",\"explanation\":\"含税金额\"}\n```")
		},
	)
	res, err := GenerateFormula(context.Background(), AgentDeps{}, FormulaRequest{Prompt: "含 13% 税", Provider: provider(url, "deepseek-chat")})
	if err != nil || res.Formula != "=ROUND(F3 * 1.13, 2)" || res.Explanation != "含税金额" {
		t.Fatalf("unexpected %+v %v", res, err)
	}
	if obs := (*reqs)[1].lastToolResult(); !strings.Contains(obs, `"value":113`) {
		t.Fatalf("formula_eval must evaluate with the row, got %q", obs)
	}

	url, _ = scriptedModel(t, func(llmRequest) map[string]any { return textReply(`{"formula":"=ROUND(F3 *","explanation":"x"}`) })
	if _, err := GenerateFormula(context.Background(), AgentDeps{}, FormulaRequest{Prompt: "x", Provider: provider(url, "deepseek-chat")}); err == nil {
		t.Fatal("a formula that does not parse must be refused")
	}
}
