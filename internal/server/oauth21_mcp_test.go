package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/internal/marketplace"
	"github.com/tokeny-ai/inkgrid/internal/store"
)

func TestInkGridOAuth21AndMCPFullFlow(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "inkgrid.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	noRedir := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	// 1. Discovery RFC 9728 + RFC 8414
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server", "/.well-known/openid-configuration"} {
		resp, err := http.Get(ts.URL + p)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("GET %s failed: %v %v", p, resp, err)
		}
		resp.Body.Close()
	}

	// 2. Unauth /mcp -> 401 with WWW-Authenticate resource_metadata
	req401, _ := http.NewRequest("POST", ts.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	resp401, err := noRedir.Do(req401)
	if err != nil {
		t.Fatal(err)
	}
	resp401.Body.Close()
	if resp401.StatusCode != 401 || !strings.Contains(resp401.Header.Get("WWW-Authenticate"), "oauth-protected-resource") {
		t.Fatalf("expected 401 with WWW-Authenticate, got %d %q", resp401.StatusCode, resp401.Header.Get("WWW-Authenticate"))
	}

	// 3. DCR
	regResp, err := http.Post(ts.URL+"/oauth/register", "application/json", strings.NewReader(`{
		"client_name": "Tokeny Desktop",
		"redirect_uris": ["http://127.0.0.1:49301/callback"]
	}`))
	if err != nil || regResp.StatusCode != 201 {
		t.Fatalf("DCR failed: %v %v", regResp, err)
	}
	var dcr struct {
		ClientID string `json:"client_id"`
	}
	_ = json.NewDecoder(regResp.Body).Decode(&dcr)
	regResp.Body.Close()

	// 4. Authorize GET + POST (standalone local mode)
	verifier := "inkgrid_pkce_verifier_0123456789_ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {dcr.ClientID},
		"redirect_uri":          {"http://127.0.0.1:49301/callback"},
		"scope":                 {"mcp:invoke template render ai"},
		"state":                 {"ig_st_1"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	getAuth, err := noRedir.Get(ts.URL + "/oauth/authorize?" + q.Encode())
	if err != nil || getAuth.StatusCode != 200 {
		t.Fatalf("GET authorize failed: %v %v", getAuth, err)
	}
	hb, _ := io.ReadAll(getAuth.Body)
	getAuth.Body.Close()
	csrf := regexp.MustCompile(`name="csrf_token" value="([^"]+)"`).FindStringSubmatch(string(hb))[1]
	wsID := regexp.MustCompile(`<option value="([^"]+)"`).FindStringSubmatch(string(hb))[1]

	form := url.Values{
		"csrf_token":            {csrf},
		"client_id":             {dcr.ClientID},
		"redirect_uri":          {"http://127.0.0.1:49301/callback"},
		"state":                 {"ig_st_1"},
		"scope":                 {"mcp:invoke template render ai"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"workspace_id":          {wsID},
		"decision":              {"approve"},
	}
	postAuth, _ := http.NewRequest("POST", ts.URL+"/oauth/authorize", strings.NewReader(form.Encode()))
	postAuth.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range getAuth.Cookies() {
		postAuth.AddCookie(c)
	}
	appResp, _ := noRedir.Do(postAuth)
	appResp.Body.Close()
	if appResp.StatusCode != 302 {
		t.Fatalf("POST authorize expected 302, got %d", appResp.StatusCode)
	}
	loc, _ := url.Parse(appResp.Header.Get("Location"))
	code := loc.Query().Get("code")

	// 5. Token Exchange
	tokResp, _ := http.PostForm(ts.URL+"/oauth/token", url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {dcr.ClientID},
		"redirect_uri":  {"http://127.0.0.1:49301/callback"},
		"code":          {code},
		"code_verifier": {verifier},
	})
	if tokResp.StatusCode != 200 {
		t.Fatalf("token exchange expected 200, got %d", tokResp.StatusCode)
	}
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.NewDecoder(tokResp.Body).Decode(&tok)
	tokResp.Body.Close()

	// 6. MCP tool calls: initialize, notifications/initialized, create_template, render_template_preview, list_marketplace_templates
	callMCP := func(payload string) (int, string) {
		req, _ := http.NewRequest("POST", ts.URL+"/mcp", bytes.NewBufferString(payload))
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		r, err := noRedir.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		return r.StatusCode, string(b)
	}
	if st, _ := callMCP(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`); st != 200 {
		t.Fatalf("init status=%d", st)
	}
	if st, _ := callMCP(`{"jsonrpc":"2.0","method":"notifications/initialized"}`); st != 202 {
		t.Fatalf("notif status=%d", st)
	}
	stCreate, bodyCreate := callMCP(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"create_template","arguments":{"name":"OAuth 财务对账单","mode":"grid"}}}`)
	if stCreate != 200 || !strings.Contains(bodyCreate, "OAuth 财务对账单") {
		t.Fatalf("create_template failed: %d %s", stCreate, bodyCreate)
	}
	// Extract template id from JSON text
	idM := regexp.MustCompile(`\\"id\\":\\"([^\\"]+)\\"`).FindStringSubmatch(bodyCreate)
	if len(idM) < 2 {
		t.Fatalf("could not extract created template id from %s", bodyCreate)
	}
	if st, body := callMCP(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"render_template_preview","arguments":{"id":"` + idM[1] + `","includeSvg":true}}}`); st != 200 || !strings.Contains(body, "pages") {
		t.Fatalf("render_template_preview failed: %d %s", st, body)
	}
	if st, body := callMCP(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"list_marketplace_templates","arguments":{}}}`); st != 200 || !strings.Contains(body, "items") {
		t.Fatalf("list_marketplace_templates failed: %d %s", st, body)
	}
	// 6b. Test all 9 newly expanded InkGrid MCP tools
	if st, body := callMCP(`{"jsonrpc":"2.0","id":10,"method":"tools/list","params":{}}`); st != 200 || !strings.Contains(body, "install_marketplace_template") || !strings.Contains(body, "patch_template") || !strings.Contains(body, "get_template_sample_csv") {
		t.Fatalf("tools/list missing expanded tools: %d %s", st, body)
	}
	if st, body := callMCP(`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"patch_template","arguments":{"id":"` + idM[1] + `","ops":[{"op":"setMeta","name":"OAuth 财务对账单 v2"}]}}}`); st != 200 || !strings.Contains(body, "OAuth 财务对账单 v2") || strings.Contains(body, `"isError":true`) {
		t.Fatalf("patch_template failed: %d %s", st, body)
	}
	if st, body := callMCP(`{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"update_template","arguments":{"id":"` + idM[1] + `","description":"MCP 更新描述"}}}`); st != 200 || !strings.Contains(body, "MCP 更新描述") || strings.Contains(body, `"isError":true`) {
		t.Fatalf("update_template failed: %d %s", st, body)
	}
	if st, body := callMCP(`{"jsonrpc":"2.0","id":13,"method":"tools/call","params":{"name":"list_template_versions","arguments":{"id":"` + idM[1] + `"}}}`); st != 200 || !strings.Contains(body, "versions") || strings.Contains(body, `"isError":true`) {
		t.Fatalf("list_template_versions failed: %d %s", st, body)
	}
	if st, body := callMCP(`{"jsonrpc":"2.0","id":14,"method":"tools/call","params":{"name":"restore_template_version","arguments":{"id":"` + idM[1] + `","version":1}}}`); st != 200 || !strings.Contains(body, `"restored\":true`) || strings.Contains(body, `"isError":true`) {
		t.Fatalf("restore_template_version failed: %d %s", st, body)
	}
	if st, body := callMCP(`{"jsonrpc":"2.0","id":15,"method":"tools/call","params":{"name":"get_template_sample_csv","arguments":{"id":"` + idM[1] + `","rows":2}}}`); st != 200 || !strings.Contains(body, "sampleCsv") || strings.Contains(body, `"isError":true`) {
		t.Fatalf("get_template_sample_csv failed: %d %s", st, body)
	}
	if st, body := callMCP(`{"jsonrpc":"2.0","id":16,"method":"tools/call","params":{"name":"list_datasources","arguments":{}}}`); st != 200 || !strings.Contains(body, "datasources") || strings.Contains(body, `"isError":true`) {
		t.Fatalf("list_datasources failed: %d %s", st, body)
	}
	// Install first marketplace template & verify delete_template
	mkItems, _ := marketplace.List("", "", "", "")
	if len(mkItems) > 0 {
		stInst, bodyInst := callMCP(`{"jsonrpc":"2.0","id":17,"method":"tools/call","params":{"name":"install_marketplace_template","arguments":{"marketplaceId":"` + mkItems[0].ID + `","name":"MCP 安装示例"}}}`)
		if stInst != 200 || !strings.Contains(bodyInst, "MCP 安装示例") || strings.Contains(bodyInst, `"isError":true`) {
			t.Fatalf("install_marketplace_template failed: %d %s", stInst, bodyInst)
		}
		instIDM := regexp.MustCompile(`\\"id\\":\\"(tpl_[^\\"]+)\\"`).FindStringSubmatch(bodyInst)
		if len(instIDM) >= 2 {
			if stDel, bodyDel := callMCP(`{"jsonrpc":"2.0","id":18,"method":"tools/call","params":{"name":"delete_template","arguments":{"id":"` + instIDM[1] + `"}}}`); stDel != 200 || !strings.Contains(bodyDel, `"deleted\":true`) {
				t.Fatalf("delete_template failed: %d %s", stDel, bodyDel)
			}
		}
	}
	// Verify delete_template rejects non-existent/other workspace template
	if stDelBad, bodyDelBad := callMCP(`{"jsonrpc":"2.0","id":19,"method":"tools/call","params":{"name":"delete_template","arguments":{"id":"tpl_nonexistent_other_ws"}}}`); stDelBad != 200 || !strings.Contains(bodyDelBad, `"isError":true`) {
		t.Fatalf("delete_template should reject nonexistent id: %d %s", stDelBad, bodyDelBad)
	}

	// 7. REST API /api/v1/templates with OAuth Bearer token
	apiReq, _ := http.NewRequest("GET", ts.URL+"/api/v1/templates", nil)
	apiReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	apiResp, _ := noRedir.Do(apiReq)
	apiResp.Body.Close()
	if apiResp.StatusCode != 200 {
		t.Fatalf("REST /api/v1/templates expected 200, got %d", apiResp.StatusCode)
	}

	// 8. Refresh & Revoke
	rotResp, _ := http.PostForm(ts.URL+"/oauth/token", url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {dcr.ClientID},
		"refresh_token": {tok.RefreshToken},
	})
	if rotResp.StatusCode != 200 {
		t.Fatalf("refresh expected 200, got %d", rotResp.StatusCode)
	}
	var tok2 struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(rotResp.Body).Decode(&tok2)
	rotResp.Body.Close()

	revResp, _ := http.PostForm(ts.URL+"/oauth/revoke", url.Values{
		"client_id": {dcr.ClientID},
		"token":     {tok2.AccessToken},
	})
	revResp.Body.Close()
	reqAfter, _ := http.NewRequest("POST", ts.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":9,"method":"ping"}`))
	reqAfter.Header.Set("Authorization", "Bearer "+tok2.AccessToken)
	rAfter, _ := noRedir.Do(reqAfter)
	rAfter.Body.Close()
	if rAfter.StatusCode != 401 {
		t.Fatalf("revoked token expected 401, got %d", rAfter.StatusCode)
	}
}
