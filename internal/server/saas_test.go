package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/internal/marketplace"
	"github.com/tokeny-ai/inkgrid/internal/seed"
	"github.com/tokeny-ai/inkgrid/internal/store"
)

func newTestSaaSServer(t *testing.T, saasMode bool) (*Server, *httptest.Server) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := seed.SeedBuiltins(st); err != nil {
		t.Fatalf("seed builtins: %v", err)
	}
	srv := New(st, nil)
	srv.SaaSMode = saasMode
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

func TestSaaSAuthIsolationAPIKeyAndExcelBatch(t *testing.T) {
	_, ts := newTestSaaSServer(t, true)

	// 1. Strict SaaS mode blocks unauthenticated template listing
	resp, err := http.Get(ts.URL + "/api/v1/templates")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 in SaaS mode without auth, got %d", resp.StatusCode)
	}

	// 2. Register Tenant A and Tenant B
	regA := postJSON(t, ts.URL+"/api/v1/auth/register", "", "", map[string]any{
		"email":         "alice@acme.cn",
		"displayName":   "Alice",
		"password":      "secret123",
		"workspaceName": "Acme 外贸团队",
	}, http.StatusCreated)
	tokenA := regA["token"].(string)
	wsA := regA["workspace"].(map[string]any)["id"].(string)

	regB := postJSON(t, ts.URL+"/api/v1/auth/register", "", "", map[string]any{
		"email":         "bob@beta.cn",
		"displayName":   "Bob",
		"password":      "secret123",
		"workspaceName": "Beta 仓储团队",
	}, http.StatusCreated)
	tokenB := regB["token"].(string)

	// 3. SaaS cloud sandbox blocks local SQLite datasource on Free plan
	reqSQLite, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/datasources", strings.NewReader(`{"name":"hack","type":"sqlite","settings":{"path":"/etc/passwd"}}`))
	reqSQLite.Header.Set("Authorization", "Bearer "+tokenA)
	reqSQLite.Header.Set("Content-Type", "application/json")
	rSQLite, err := http.DefaultClient.Do(reqSQLite)
	if err != nil {
		t.Fatal(err)
	}
	rSQLite.Body.Close()
	if rSQLite.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 sandbox block for sqlite in SaaS mode, got %d", rSQLite.StatusCode)
	}

	// 4. Tenant A installs a marketplace Form template -> Tenant B must NOT see Tenant A's private template
	mktID := marketplace.All()[0].ID
	for _, it := range marketplace.All() {
		if it.Mode == "form" {
			mktID = it.ID
			break
		}
	}
	instA := postJSON(t, ts.URL+"/api/v1/marketplace/"+mktID+"/install", "Bearer "+tokenA, "", map[string]any{}, http.StatusCreated)
	tplIDA := instA["id"].(string)

	reqGetB, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/templates/"+tplIDA, nil)
	reqGetB.Header.Set("Authorization", "Bearer "+tokenB)
	rGetB, err := http.DefaultClient.Do(reqGetB)
	if err != nil {
		t.Fatal(err)
	}
	rGetB.Body.Close()
	if rGetB.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant isolation for Tenant B reading Tenant A's template, got %d", rGetB.StatusCode)
	}

	// 5. Tenant A issues an API Key (ig_live_xxx) and renders PDF via X-API-Key
	keyRes := postJSON(t, ts.URL+"/api/v1/saas/api-keys", "Bearer "+tokenA, "", map[string]any{
		"name": "ERP 生产密钥",
	}, http.StatusCreated)
	rawKey := keyRes["rawKey"].(string)
	keyID := keyRes["key"].(map[string]any)["id"].(string)
	if !strings.HasPrefix(rawKey, "ig_live_") {
		t.Fatalf("unexpected api key prefix: %s", rawKey)
	}

	reqPDF, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/templates/"+tplIDA+"/render", strings.NewReader(`{"format":"pdf"}`))
	reqPDF.Header.Set("X-API-Key", rawKey)
	reqPDF.Header.Set("Content-Type", "application/json")
	rPDF, err := http.DefaultClient.Do(reqPDF)
	if err != nil {
		t.Fatal(err)
	}
	pdfBytes, _ := io.ReadAll(rPDF.Body)
	rPDF.Body.Close()
	if rPDF.StatusCode != http.StatusOK || !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("expected 200 PDF via X-API-Key, got %d (%d bytes)", rPDF.StatusCode, len(pdfBytes))
	}
	if rPDF.Header.Get("X-InkGrid-Workspace") != wsA || rPDF.Header.Get("X-InkGrid-Plan") != "free" {
		t.Fatalf("unexpected workspace/plan headers: %s / %s", rPDF.Header.Get("X-InkGrid-Workspace"), rPDF.Header.Get("X-InkGrid-Plan"))
	}

	// 6. Download sample CSV -> Upload to Excel-Batch Preview & Render 3-page PDF!
	reqCSV, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/templates/"+tplIDA+"/sample.csv", nil)
	reqCSV.Header.Set("X-API-Key", rawKey)
	rCSV, err := http.DefaultClient.Do(reqCSV)
	if err != nil {
		t.Fatal(err)
	}
	csvBytes, _ := io.ReadAll(rCSV.Body)
	rCSV.Body.Close()
	if rCSV.StatusCode != http.StatusOK || len(csvBytes) < 20 {
		t.Fatalf("sample.csv failed: %d", rCSV.StatusCode)
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "waybills.csv")
	_, _ = fw.Write(csvBytes)
	_ = mw.Close()

	reqBatch, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/templates/"+tplIDA+"/render/excel-batch", &body)
	reqBatch.Header.Set("X-API-Key", rawKey)
	reqBatch.Header.Set("Content-Type", mw.FormDataContentType())
	rBatch, err := http.DefaultClient.Do(reqBatch)
	if err != nil {
		t.Fatal(err)
	}
	batchPDF, _ := io.ReadAll(rBatch.Body)
	rBatch.Body.Close()
	if rBatch.StatusCode != http.StatusOK || !bytes.HasPrefix(batchPDF, []byte("%PDF-")) {
		t.Fatalf("excel-batch render failed: status=%d body=%s", rBatch.StatusCode, string(batchPDF))
	}
	if rBatch.Header.Get("X-InkGrid-Rows") != "3" || rBatch.Header.Get("X-InkGrid-Pages") != "3" {
		t.Fatalf("expected 3 rows / 3 pages, got rows=%s pages=%s", rBatch.Header.Get("X-InkGrid-Rows"), rBatch.Header.Get("X-InkGrid-Pages"))
	}

	// 7. Verify usage incremented (1 single render + 3 batch rows = 4 renders, 1 batch job)
	reqOv, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/saas/overview", nil)
	reqOv.Header.Set("Authorization", "Bearer "+tokenA)
	rOv, err := http.DefaultClient.Do(reqOv)
	if err != nil {
		t.Fatal(err)
	}
	var ov map[string]any
	_ = json.NewDecoder(rOv.Body).Decode(&ov)
	rOv.Body.Close()
	usage := ov["usage"].(map[string]any)
	if int(usage["renderCount"].(float64)) != 4 || int(usage["batchJobs"].(float64)) != 1 {
		t.Fatalf("unexpected usage summary: %+v", usage)
	}

	// 8. Tenants cannot change their own cloud plan; revoke API key -> revoked key must fail with 401
	postJSON(t, ts.URL+"/api/v1/saas/plan", "Bearer "+tokenA, "", map[string]any{"plan": "enterprise"}, http.StatusForbidden)

	reqRev, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/saas/api-keys/"+keyID, nil)
	reqRev.Header.Set("Authorization", "Bearer "+tokenA)
	rRev, err := http.DefaultClient.Do(reqRev)
	if err != nil {
		t.Fatal(err)
	}
	rRev.Body.Close()

	reqPDF2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/templates/"+tplIDA+"/render", strings.NewReader(`{"format":"pdf"}`))
	reqPDF2.Header.Set("X-API-Key", rawKey)
	rPDF2, err := http.DefaultClient.Do(reqPDF2)
	if err != nil {
		t.Fatal(err)
	}
	rPDF2.Body.Close()
	if rPDF2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after key revocation, got %d", rPDF2.StatusCode)
	}
}

func postJSON(t *testing.T, url, auth, apiKey string, payload any, wantStatus int) map[string]any {
	t.Helper()
	b, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST %s: want %d got %d body=%s", url, wantStatus, resp.StatusCode, string(raw))
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}
