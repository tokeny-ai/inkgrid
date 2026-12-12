package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tokeny-ai/inkgrid/internal/datasource"
	"github.com/tokeny-ai/inkgrid/internal/seed"
	"github.com/tokeny-ai/inkgrid/internal/store"
)

func TestEndToEndBuiltinTemplatesAndSecurity(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := seed.SeedBuiltins(st); err != nil {
		t.Fatalf("seed builtins: %v", err)
	}

	srv := New(st, nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Verify all 6 built-in templates list and render cleanly to IR + PDF (+ Excel for Grid)
	resp, err := http.Get(ts.URL + "/api/v1/templates")
	if err != nil {
		t.Fatalf("list templates: %v", err)
	}
	var listRes struct {
		Items []store.TemplateRecord `json:"items"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	resp.Body.Close()
	if len(listRes.Items) != 12 {
		t.Fatalf("expected 12 builtin templates, got %d", len(listRes.Items))
	}

	for _, item := range listRes.Items {
		// IR render
		r1, err := http.Post(ts.URL+"/api/v1/templates/"+item.ID+"/render", "application/json", bytes.NewBufferString(`{"format":"ir"}`))
		if err != nil || r1.StatusCode != 200 {
			t.Fatalf("template %s IR render failed: status=%v err=%v", item.ID, r1.StatusCode, err)
		}
		r1.Body.Close()

		// PDF render
		r2, err := http.Post(ts.URL+"/api/v1/templates/"+item.ID+"/render", "application/json", bytes.NewBufferString(`{"format":"pdf"}`))
		if err != nil || r2.StatusCode != 200 {
			t.Fatalf("template %s PDF render failed: status=%v err=%v", item.ID, r2.StatusCode, err)
		}
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(r2.Body)
		r2.Body.Close()
		if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
			t.Fatalf("template %s did not return valid PDF", item.ID)
		}

		// PNG render (supported for both grid and form templates!)
		rp, err := http.Post(ts.URL+"/api/v1/templates/"+item.ID+"/render", "application/json", bytes.NewBufferString(`{"format":"png","page":1}`))
		if err != nil || rp.StatusCode != 200 || rp.Header.Get("Content-Type") != "image/png" {
			t.Fatalf("template %s PNG render failed: status=%v ct=%s err=%v", item.ID, rp.StatusCode, rp.Header.Get("Content-Type"), err)
		}
		pbuf := new(bytes.Buffer)
		_, _ = pbuf.ReadFrom(rp.Body)
		rp.Body.Close()
		if !bytes.HasPrefix(pbuf.Bytes(), []byte("\x89PNG\r\n\x1a\n")) {
			t.Fatalf("template %s did not return valid PNG header", item.ID)
		}

		// Excel render for grid templates
		if item.Mode == "grid" {
			r3, err := http.Post(ts.URL+"/api/v1/templates/"+item.ID+"/render", "application/json", bytes.NewBufferString(`{"format":"xlsx"}`))
			if err != nil || r3.StatusCode != 200 {
				t.Fatalf("template %s XLSX render failed: status=%v err=%v", item.ID, r3.StatusCode, err)
			}
			r3.Body.Close()
		}
	}

	// 2. Verify Batch Merge PDF (3 delivery notes -> 1 merged PDF)
	batchBody := `{"items":[{"datasets":{"order":{"orderNo":"SH-001","customer":"甲公司","date":"2026-12-03"}}},{"datasets":{"order":{"orderNo":"SH-002","customer":"乙公司","date":"2026-12-03"}}}]}`
	rb, err := http.Post(ts.URL+"/api/v1/templates/tpl_builtin_delivery/render/batch", "application/json", bytes.NewBufferString(batchBody))
	if err != nil || rb.StatusCode != 200 {
		t.Fatalf("batch PDF failed: status=%v err=%v", rb.StatusCode, err)
	}
	if rb.Header.Get("X-InkGrid-Pages") != "2" {
		t.Fatalf("expected 2 merged pages, got %s", rb.Header.Get("X-InkGrid-Pages"))
	}
	rb.Body.Close()

	// 3. Verify SQL Read-Only Sandbox blocks injection/writes
	badSQLs := []string{
		"DELETE FROM users",
		"SELECT 1; DROP TABLE ig_template",
		"UPDATE orders SET amount = 0",
		"INSERT INTO logs VALUES (1)",
	}
	for _, q := range badSQLs {
		if err := datasource.ValidateReadOnlySQL(q); err == nil {
			t.Fatalf("expected readonly_violation for SQL %q", q)
		}
	}
	if err := datasource.ValidateReadOnlySQL("WITH t AS (SELECT 'DROP' AS label) SELECT * FROM t WHERE id = :id"); err != nil {
		t.Fatalf("legitimate CTE with string literal 'DROP' should pass, got %v", err)
	}
}

// Saving an official sample never changes the shared sample, also on a self-hosted (default
// workspace) install: the save becomes the user's own report, and saving that report again updates
// it instead of creating another copy.
func TestSavingSampleCreatesOwnReport(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := seed.SeedBuiltins(st); err != nil {
		t.Fatalf("seed builtins: %v", err)
	}
	ts := httptest.NewServer(New(st, nil).Handler())
	defer ts.Close()

	get := func(id string) store.TemplateRecord {
		resp, err := http.Get(ts.URL + "/api/v1/templates/" + id)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var rec store.TemplateRecord
		_ = json.NewDecoder(resp.Body).Decode(&rec)
		return rec
	}
	put := func(id, name string) store.TemplateRecord {
		var def map[string]any
		_ = json.Unmarshal(get("tpl_builtin_delivery").Definition, &def)
		def["name"] = name
		raw, _ := json.Marshal(def)
		req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/templates/"+id, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("save %s: %v %v", id, err, resp.Status)
		}
		defer resp.Body.Close()
		var rec store.TemplateRecord
		_ = json.NewDecoder(resp.Body).Decode(&rec)
		return rec
	}

	mine := put("tpl_builtin_delivery", "我的送货单")
	if mine.ID == "tpl_builtin_delivery" || mine.IsBuiltin {
		t.Fatalf("saving a sample must create the user's own report, got id=%s builtin=%v", mine.ID, mine.IsBuiltin)
	}
	if s := get("tpl_builtin_delivery"); s.Name == "我的送货单" || !s.IsBuiltin {
		t.Fatalf("the shared sample must stay unchanged, got name=%q builtin=%v", s.Name, s.IsBuiltin)
	}
	again := put(mine.ID, "我的送货单 v2")
	if again.ID != mine.ID || again.Version != 2 {
		t.Fatalf("saving the own report again must update it, got id=%s version=%d", again.ID, again.Version)
	}
}
