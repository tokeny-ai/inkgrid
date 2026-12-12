package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/internal/marketplace"
	"github.com/tokeny-ai/inkgrid/internal/seed"
	"github.com/tokeny-ai/inkgrid/internal/store"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func doReq(t *testing.T, method, url string, hdr map[string]string, body io.Reader) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}

func jsonBody(v any) io.Reader {
	b, _ := json.Marshal(v)
	return bytes.NewReader(b)
}

func registerTenant(t *testing.T, baseURL, email string) (token, wsID string) {
	t.Helper()
	res := postJSON(t, baseURL+"/api/v1/auth/register", "", "", map[string]any{
		"email": email, "password": "secret123", "workspaceName": email,
	}, http.StatusCreated)
	return res["token"].(string), res["workspace"].(map[string]any)["id"].(string)
}

func multipartFile(t *testing.T, filename string, data []byte) (io.Reader, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(data)
	_ = mw.Close()
	return &body, mw.FormDataContentType()
}

func TestSaaSTenantCannotSelfAssignPaidPlans(t *testing.T) {
	_, ts := newTestSaaSServer(t, true)
	token, _ := registerTenant(t, ts.URL, "mallory@evil.cn")
	auth := "Bearer " + token

	postJSON(t, ts.URL+"/api/v1/saas/plan", auth, "", map[string]any{"plan": "enterprise"}, http.StatusForbidden)

	// Extra workspaces would be Free (never the requested plan) and a user already owns one.
	postJSON(t, ts.URL+"/api/v1/saas/workspaces", auth, "", map[string]any{"name": "x", "plan": "enterprise"}, http.StatusPaymentRequired)

	// The Enterprise-only local SQLite datasource stays out of reach.
	postJSON(t, ts.URL+"/api/v1/datasources", auth, "", map[string]any{
		"name": "steal", "type": "sqlite", "settings": map[string]any{"path": "data/inkgrid.db"},
	}, http.StatusForbidden)
}

func TestSaaSUsersCannotEnterSharedDefaultWorkspace(t *testing.T) {
	_, ts := newTestSaaSServer(t, true)
	token, wsID := registerTenant(t, ts.URL, "alice@acme.cn")
	hdr := map[string]string{"Authorization": "Bearer " + token, "X-Workspace-ID": store.DefaultWorkspaceID}

	resp, _ := doReq(t, http.MethodDelete, ts.URL+"/api/v1/templates/tpl_builtin_delivery", hdr, nil)
	if got := resp.Header.Get("X-InkGrid-Workspace"); got != wsID {
		t.Fatalf("session must stay in its own workspace, got %q", got)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("deleting a built-in template from a tenant must be 404, got %d", resp.StatusCode)
	}
	resp, _ = doReq(t, http.MethodGet, ts.URL+"/api/v1/templates/tpl_builtin_delivery", map[string]string{"Authorization": "Bearer " + token}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("built-in template must survive, got %d", resp.StatusCode)
	}

	// Anonymous calls to public endpoints cannot pick a tenant workspace either.
	resp, _ = doReq(t, http.MethodGet, ts.URL+"/api/v1/marketplace", map[string]string{"X-Workspace-ID": wsID}, nil)
	if got := resp.Header.Get("X-InkGrid-Workspace"); got != store.DefaultWorkspaceID {
		t.Fatalf("anonymous request must not be bound to tenant %s, got %q", wsID, got)
	}
}

func TestAPIKeyScopesAreEnforced(t *testing.T) {
	_, ts := newTestSaaSServer(t, true)
	token, _ := registerTenant(t, ts.URL, "erp@acme.cn")
	auth := "Bearer " + token

	postJSON(t, ts.URL+"/api/v1/saas/api-keys", auth, "", map[string]any{"name": "bad", "scopes": "admin"}, http.StatusBadRequest)
	res := postJSON(t, ts.URL+"/api/v1/saas/api-keys", auth, "", map[string]any{"name": "render only", "scopes": "render"}, http.StatusCreated)
	key := res["rawKey"].(string)

	// A leaked render key cannot mint more keys nor edit templates.
	postJSON(t, ts.URL+"/api/v1/saas/api-keys", "", key, map[string]any{"name": "persist"}, http.StatusForbidden)
	resp, _ := doReq(t, http.MethodDelete, ts.URL+"/api/v1/templates/tpl_builtin_delivery", map[string]string{"X-API-Key": key}, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("render-scoped key must not reach template management, got %d", resp.StatusCode)
	}
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/v1/templates/tpl_builtin_delivery/render", map[string]string{"X-API-Key": key}, strings.NewReader(`{"format":"ir"}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("render-scoped key must render, got %d", resp.StatusCode)
	}
}

func TestAssetUploadRejectsActiveContentAndServesSafely(t *testing.T) {
	_, ts := newTestSaaSServer(t, false)

	body, ct := multipartFile(t, "logo.png", []byte("<html><script>alert(document.cookie)</script></html>"))
	resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/assets", map[string]string{"Content-Type": ct}, body)
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("HTML disguised as an image must be rejected, got %d %s", resp.StatusCode, raw)
	}

	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	body, ct = multipartFile(t, "logo.png", png)
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/v1/assets", map[string]string{"Content-Type": ct}, body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("png upload failed: %d %s", resp.StatusCode, raw)
	}
	var rec store.AssetRecord
	_ = json.Unmarshal(raw, &rec)
	resp, _ = doReq(t, http.MethodGet, ts.URL+"/api/v1/assets/"+rec.ID, nil, nil)
	if resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("asset served without safe headers: %v", resp.Header)
	}
}

func TestFontUploadCannotReplaceRegisteredFamily(t *testing.T) {
	srv, ts := newTestSaaSServer(t, false)
	srv.Fonts = font.NewRegistry()
	if err := srv.Fonts.RegisterBytes("NotoSansSC", goregular.TTF, ""); err != nil {
		t.Fatal(err)
	}
	body, ct := multipartFile(t, "NotoSansSC.ttf", gobold.TTF)
	resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/assets", map[string]string{"Content-Type": ct}, body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("font upload failed: %d %s", resp.StatusCode, raw)
	}
	if !bytes.Equal(srv.Fonts.Get("NotoSansSC").Data, goregular.TTF) {
		t.Fatal("an uploaded font replaced a registered family for every workspace")
	}
	body, ct = multipartFile(t, "MyBrand.ttf", gobold.TTF)
	doReq(t, http.MethodPost, ts.URL+"/api/v1/assets", map[string]string{"Content-Type": ct}, body)
	if !srv.Fonts.Has("MyBrand") || !bytes.Equal(srv.Fonts.Get("MyBrand").Data, gobold.TTF) {
		t.Fatal("a new font family should be registered with its own TTF data")
	}
}

func TestOversizedBodiesAreRejected(t *testing.T) {
	_, ts := newTestSaaSServer(t, false)

	padded := `{"name":"x","type":"csv","settings":{}}` + strings.Repeat(" ", maxRequestBodyBytes)
	resp, _ := doReq(t, http.MethodPost, ts.URL+"/api/v1/datasources", map[string]string{"Content-Type": "application/json"}, strings.NewReader(padded))
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for a body over the limit, got %d", resp.StatusCode)
	}

	// A spreadsheet just over the upload cap must not be silently truncated into a partial batch.
	var csv strings.Builder
	csv.WriteString("orderNo,customer\n")
	row := "SH-1," + strings.Repeat("x", 64<<10) + "\n"
	for csv.Len() <= maxSpreadsheetBytes {
		csv.WriteString(row)
	}
	body, ct := multipartFile(t, "orders.csv", []byte(csv.String()))
	resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/templates/tpl_builtin_delivery/excel-batch/preview", map[string]string{"Content-Type": ct}, body)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for an oversized spreadsheet, got %d %.200s", resp.StatusCode, raw)
	}
}

func TestEmbedTokenRequiresTemplateInWorkspace(t *testing.T) {
	_, ts := newTestSaaSServer(t, true)
	tokenA, _ := registerTenant(t, ts.URL, "a@acme.cn")
	tokenB, _ := registerTenant(t, ts.URL, "b@beta.cn")
	inst := postJSON(t, ts.URL+"/api/v1/marketplace/"+marketplace.All()[0].ID+"/install", "Bearer "+tokenA, "", map[string]any{}, http.StatusCreated)
	tplA := inst["id"].(string)

	postJSON(t, ts.URL+"/api/v1/embed/token", "Bearer "+tokenB, "", map[string]any{"templateId": tplA}, http.StatusNotFound)
	postJSON(t, ts.URL+"/api/v1/embed/token", "Bearer "+tokenA, "", map[string]any{}, http.StatusBadRequest)
	postJSON(t, ts.URL+"/api/v1/embed/token", "Bearer "+tokenA, "", map[string]any{"templateId": tplA}, http.StatusOK)
}

func TestDatasourceSecretsNeverLeaveServerAndSurviveEdits(t *testing.T) {
	srv, ts := newTestSaaSServer(t, false)
	created := postJSON(t, ts.URL+"/api/v1/datasources", "", "", map[string]any{
		"name": "ERP API", "type": "http",
		"settings": map[string]any{
			"url":     "https://erp.example.com/api/orders",
			"headers": map[string]any{"Authorization": "Bearer erp-secret-token", "Accept": "application/json"},
		},
	}, http.StatusOK)
	id := created["id"].(string)

	_, raw := doReq(t, http.MethodGet, ts.URL+"/api/v1/datasources", nil, nil)
	if bytes.Contains(raw, []byte("erp-secret-token")) {
		t.Fatalf("datasource list leaked a header credential: %s", raw)
	}

	// Saving back exactly what the API returned must not clobber the stored credential.
	settings := created["settings"].(map[string]any)
	resp, raw := doReq(t, http.MethodPut, ts.URL+"/api/v1/datasources/"+id, map[string]string{"Content-Type": "application/json"},
		jsonBody(map[string]any{"name": "ERP API v2", "type": "http", "settings": settings}))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update failed: %d %s", resp.StatusCode, raw)
	}
	rec, err := srv.Store.GetDatasourceForWorkspace(store.DefaultWorkspaceID, id, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := rec.Settings["headers"].(map[string]any)["Authorization"]; got != "Bearer erp-secret-token" {
		t.Fatalf("stored credential overwritten by mask: %v", got)
	}
}

func TestDeletingUnknownRecordsIsNotFound(t *testing.T) {
	_, ts := newTestSaaSServer(t, false)
	for _, path := range []string{"/api/v1/templates/tpl_missing", "/api/v1/datasources/ds_missing"} {
		resp, _ := doReq(t, http.MethodDelete, ts.URL+path, nil, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("DELETE %s: expected 404, got %d", path, resp.StatusCode)
		}
	}
}

func TestSaaSSandboxBlocksInternalDatabaseHosts(t *testing.T) {
	srv, ts := newTestSaaSServer(t, true)
	token, wsID := registerTenant(t, ts.URL, "ops@acme.cn")
	ds, err := srv.Store.SaveDatasourceForWorkspace(wsID, "", "内网库", "mysql", map[string]any{"dsn": "root:root@tcp(127.0.0.1:3306)/inkgrid"})
	if err != nil {
		t.Fatal(err)
	}
	resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/datasources/"+ds.ID+"/test", map[string]string{"Authorization": "Bearer " + token}, nil)
	if resp.StatusCode != http.StatusBadRequest || !bytes.Contains(raw, []byte("ssrf_blocked")) {
		t.Fatalf("SaaS tenant reached an internal database host: %d %s", resp.StatusCode, raw)
	}
}

func TestPasswordLoginIsThrottled(t *testing.T) {
	_, ts := newTestSaaSServer(t, true)
	registerTenant(t, ts.URL, "victim@acme.cn")
	last := 0
	for i := 0; i <= maxLoginAttemptsPerMinute; i++ {
		resp, _ := doReq(t, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{"Content-Type": "application/json"},
			jsonBody(map[string]any{"email": "victim@acme.cn", "password": "guess" + string(rune('a'+i))}))
		last = resp.StatusCode
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("expected login throttling after %d attempts, got %d", maxLoginAttemptsPerMinute, last)
	}
}

func usageRenders(t *testing.T, baseURL string, hdr map[string]string) (renders int, audits int) {
	t.Helper()
	resp, raw := doReq(t, http.MethodGet, baseURL+"/api/v1/saas/overview", hdr, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("overview: %d %s", resp.StatusCode, raw)
	}
	var ov struct {
		Usage struct {
			RenderCount int `json:"renderCount"`
		} `json:"usage"`
		RecentAudits []any `json:"recentAudits"`
	}
	_ = json.Unmarshal(raw, &ov)
	return ov.Usage.RenderCount, len(ov.RecentAudits)
}

func TestEmbedTokenAuthenticatesReadOnlyRenderOfItsTemplate(t *testing.T) {
	srv, ts := newTestSaaSServer(t, true)
	tokenA, wsA := registerTenant(t, ts.URL, "host@acme.cn")
	inst := postJSON(t, ts.URL+"/api/v1/marketplace/"+marketplace.All()[0].ID+"/install", "Bearer "+tokenA, "", map[string]any{}, http.StatusCreated)
	tplA := inst["id"].(string)
	embed := postJSON(t, ts.URL+"/api/v1/embed/token", "Bearer "+tokenA, "", map[string]any{"templateId": tplA}, http.StatusOK)["token"].(string)
	hdr := map[string]string{"X-InkGrid-Token": embed, "Content-Type": "application/json"}

	resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/templates/"+tplA+"/render", hdr, strings.NewReader(`{"format":"svg"}`))
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-InkGrid-Workspace") != wsA {
		t.Fatalf("embed token render failed: %d %.200s", resp.StatusCode, raw)
	}
	if n, _ := usageRenders(t, ts.URL, map[string]string{"Authorization": "Bearer " + tokenA}); n != 1 {
		t.Fatalf("embed renders are billed, expected 1 render, got %d", n)
	}

	// Bound to one template, read-only.
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/templates/tpl_builtin_delivery/render"},
		{http.MethodDelete, "/api/v1/templates/" + tplA},
		{http.MethodGet, "/api/v1/datasources"},
	} {
		resp, _ := doReq(t, c.method, ts.URL+c.path, hdr, strings.NewReader(`{}`))
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s %s with embed token: expected 403, got %d", c.method, c.path, resp.StatusCode)
		}
	}

	tampered := embed[:len(embed)-2] + "xx"
	expired := srv.signEmbedToken(embedClaims{TemplateID: tplA, WorkspaceID: wsA, Scope: "view", Exp: 1})
	for _, bad := range []string{tampered, expired} {
		resp, _ := doReq(t, http.MethodPost, ts.URL+"/api/v1/templates/"+tplA+"/render", map[string]string{"X-InkGrid-Token": bad}, strings.NewReader(`{"format":"ir"}`))
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("invalid embed token must be 401, got %d", resp.StatusCode)
		}
	}
}

func TestInteractiveSVGPreviewIsNotBilled(t *testing.T) {
	_, ts := newTestSaaSServer(t, true)
	token, _ := registerTenant(t, ts.URL, "designer@acme.cn")
	session := map[string]string{"Authorization": "Bearer " + token, "Content-Type": "application/json"}

	resp, _ := doReq(t, http.MethodPost, ts.URL+"/api/v1/templates/tpl_builtin_delivery/render", session, strings.NewReader(`{"format":"svg"}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("svg preview failed: %d", resp.StatusCode)
	}
	if n, _ := usageRenders(t, ts.URL, session); n != 0 {
		t.Fatalf("designer SVG preview must not be billed, got %d renders", n)
	}
	doReq(t, http.MethodPost, ts.URL+"/api/v1/templates/tpl_builtin_delivery/render", session, strings.NewReader(`{"format":"pdf"}`))
	if n, _ := usageRenders(t, ts.URL, session); n != 1 {
		t.Fatalf("PDF export must be billed, got %d renders", n)
	}

	key := postJSON(t, ts.URL+"/api/v1/saas/api-keys", "Bearer "+token, "", map[string]any{"name": "erp"}, http.StatusCreated)["rawKey"].(string)
	doReq(t, http.MethodPost, ts.URL+"/api/v1/templates/tpl_builtin_delivery/render", map[string]string{"X-API-Key": key}, strings.NewReader(`{"format":"svg"}`))
	if n, _ := usageRenders(t, ts.URL, session); n != 2 {
		t.Fatalf("API-key SVG render must be billed, got %d renders", n)
	}
}

func TestTemplatePreviewSVGIsWorkspaceScopedAndFree(t *testing.T) {
	_, ts := newTestSaaSServer(t, true)
	tokenA, _ := registerTenant(t, ts.URL, "a@preview.cn")
	tokenB, _ := registerTenant(t, ts.URL, "b@preview.cn")
	inst := postJSON(t, ts.URL+"/api/v1/marketplace/"+marketplace.All()[0].ID+"/install", "Bearer "+tokenA, "", map[string]any{}, http.StatusCreated)
	tplA := inst["id"].(string)
	authA := map[string]string{"Authorization": "Bearer " + tokenA}

	for i := 0; i < 2; i++ { // second call is served from the cache
		resp, raw := doReq(t, http.MethodGet, ts.URL+"/api/v1/templates/"+tplA+"/preview.svg?v=1", authA, nil)
		if resp.StatusCode != http.StatusOK || !bytes.Contains(raw, []byte("<svg")) ||
			resp.Header.Get("Cache-Control") != "private, max-age=300" {
			t.Fatalf("preview failed: %d %v", resp.StatusCode, resp.Header)
		}
	}
	if n, audits := usageRenders(t, ts.URL, authA); n != 0 || audits != 0 {
		t.Fatalf("preview must be neither billed nor audited, got renders=%d audits=%d", n, audits)
	}
	resp, _ := doReq(t, http.MethodGet, ts.URL+"/api/v1/templates/"+tplA+"/preview.svg", map[string]string{"Authorization": "Bearer " + tokenB}, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("other workspace must get 404, got %d", resp.StatusCode)
	}
}

func TestLogoutRevokesSessionToken(t *testing.T) {
	_, ts := newTestSaaSServer(t, true)
	bearerTok, _ := registerTenant(t, ts.URL, "leaver@acme.cn")
	cookieTok := postJSON(t, ts.URL+"/api/v1/auth/login", "", "", map[string]any{"email": "leaver@acme.cn", "password": "secret123"}, http.StatusOK)["token"].(string)

	cases := []map[string]string{
		{"Authorization": "Bearer " + bearerTok},
		{"Cookie": SessionCookieName + "=" + cookieTok},
	}
	for _, hdr := range cases {
		if resp, _ := doReq(t, http.MethodGet, ts.URL+"/api/v1/templates", hdr, nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("session should work before logout, got %d", resp.StatusCode)
		}
		if resp, _ := doReq(t, http.MethodPost, ts.URL+"/api/v1/auth/logout", hdr, nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("logout failed: %d", resp.StatusCode)
		}
		if resp, _ := doReq(t, http.MethodGet, ts.URL+"/api/v1/templates", hdr, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("token must be unusable after logout, got %d", resp.StatusCode)
		}
	}
}

func TestDemoDatasourceHidesServerDataPath(t *testing.T) {
	srv, ts := newTestSaaSServer(t, true)
	if err := seed.SeedDemoERPDatabase(srv.Store, srv.Store.DataDir()); err != nil {
		t.Fatal(err)
	}
	token, _ := registerTenant(t, ts.URL, "demo@acme.cn")
	auth := map[string]string{"Authorization": "Bearer " + token}

	_, raw := doReq(t, http.MethodGet, ts.URL+"/api/v1/datasources", auth, nil)
	if !bytes.Contains(raw, []byte(store.DemoDatasourceID)) || bytes.Contains(raw, []byte("demo_erp.db")) {
		t.Fatalf("demo datasource must be listed without its server path: %s", raw)
	}
	resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/datasources/"+store.DemoDatasourceID+"/preview", auth,
		strings.NewReader(`{"query":"SELECT order_no FROM purchase_orders"}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("demo datasource must stay queryable: %d %s", resp.StatusCode, raw)
	}
}

func TestSaaSUserCannotMultiplyFreeWorkspaces(t *testing.T) {
	_, ts := newTestSaaSServer(t, true)
	token, _ := registerTenant(t, ts.URL, "farmer@acme.cn")
	postJSON(t, ts.URL+"/api/v1/saas/workspaces", "Bearer "+token, "", map[string]any{"name": "second"}, http.StatusPaymentRequired)
}

func TestSVGRenderRejectsOutOfRangePage(t *testing.T) {
	_, ts := newTestSaaSServer(t, false)
	for _, page := range []string{"99", "-1"} {
		resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/v1/templates/tpl_builtin_delivery/render", nil,
			strings.NewReader(`{"format":"svg","page":`+page+`}`))
		if resp.StatusCode != http.StatusBadRequest || !bytes.Contains(raw, []byte("inkgrid.render.page_out_of_range")) {
			t.Fatalf("page %s: expected 400 page_out_of_range, got %d %.200s", page, resp.StatusCode, raw)
		}
	}
	if resp, _ := doReq(t, http.MethodPost, ts.URL+"/api/v1/templates/tpl_builtin_delivery/render", nil, strings.NewReader(`{"format":"svg"}`)); resp.StatusCode != http.StatusOK {
		t.Fatalf("default page must render, got %d", resp.StatusCode)
	}
}

func TestAIDatasetPullIsCappedAtTheQuery(t *testing.T) {
	srv, _ := newTestSaaSServer(t, false)
	path := filepath.Join(t.TempDir(), "big.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE orders AS WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n LIMIT 500) SELECT x AS id FROM n`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	ds, err := srv.Store.SaveDatasourceForWorkspace(store.DefaultWorkspaceID, "", "big", "sqlite", map[string]any{"path": path})
	if err != nil {
		t.Fatal(err)
	}
	tpl := &schema.Template{Datasets: []schema.DatasetDef{{Name: "orders", Type: "sql", DatasourceID: ds.ID, Query: "SELECT id FROM orders ORDER BY id"}}}

	ctx := context.Background()
	got, err := srv.aiDeps(ctx).ResolveDatasets(ctx, tpl, nil)
	if err != nil || len(got["orders"]) != aiDatasetMaxRows {
		t.Fatalf("AI pull must stop at %d rows, got %d (%v)", aiDatasetMaxRows, len(got["orders"]), err)
	}
	render, err := srv.resolveDatasets(ctx, tpl, nil, nil, 0)
	if err != nil || len(render["orders"]) != 500 {
		t.Fatalf("render pulls keep the default cap, got %d (%v)", len(render["orders"]), err)
	}
}

func TestPulledDatasetsBindParameterDefaults(t *testing.T) {
	srv, _ := newTestSaaSServer(t, false)
	path := filepath.Join(t.TempDir(), "sales.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE orders (day TEXT, amount REAL);
		INSERT INTO orders VALUES ('2025-12-31', 1), ('2026-01-01', 2), ('2026-02-01', 3);`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	ds, err := srv.Store.SaveDatasourceForWorkspace(store.DefaultWorkspaceID, "", "sales", "sqlite", map[string]any{"path": path})
	if err != nil {
		t.Fatal(err)
	}
	tpl := &schema.Template{
		Parameters: []schema.Parameter{{Name: "startDate", Type: "date", DefaultValue: "2026-01-01"}},
		Datasets: []schema.DatasetDef{{Name: "orders", Type: "sql", DatasourceID: ds.ID,
			Query: "SELECT day, amount FROM orders WHERE day >= :startDate ORDER BY day"}},
	}

	ctx := context.Background()
	for name, resolve := range map[string]func(map[string]any) (map[string][]map[string]any, error){
		"render": func(p map[string]any) (map[string][]map[string]any, error) {
			return srv.resolveDatasets(ctx, tpl, p, nil, 0)
		},
		"ai": func(p map[string]any) (map[string][]map[string]any, error) {
			return srv.aiDeps(ctx).ResolveDatasets(ctx, tpl, p)
		},
	} {
		got, err := resolve(nil)
		if err != nil || len(got["orders"]) != 2 {
			t.Fatalf("%s: omitted :startDate must bind its default (2 rows), got %d (%v)", name, len(got["orders"]), err)
		}
		got, err = resolve(map[string]any{"startDate": "2026-02-01"})
		if err != nil || len(got["orders"]) != 1 {
			t.Fatalf("%s: an explicit parameter must win over the default, got %d (%v)", name, len(got["orders"]), err)
		}
	}
}
