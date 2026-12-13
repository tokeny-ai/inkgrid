package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tokeny-ai/inkgrid/internal/store"
)

func TestTeamsPersonalSpaceAndInviteLinks(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	srv := New(st, nil)

	// 1. Register user A (owner) & user B (invitee)
	uA, wsA, tokA, err := st.RegisterUser("alice@example.com", "Alice", "Passw0rd123!", "Alice 空间")
	if err != nil {
		t.Fatalf("register A: %v", err)
	}
	if wsA.Kind != "personal" {
		t.Fatalf("expected registration default workspace kind=personal, got %q", wsA.Kind)
	}
	uB, _, tokB, err := st.RegisterUser("bob@example.com", "Bob", "Passw0rd123!", "Bob 空间")
	if err != nil {
		t.Fatalf("register B: %v", err)
	}

	// 2. Personal workspace rejects invite link creation
	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+wsA.ID+"/invite-links", bytes.NewBufferString(`{"role":"editor"}`))
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on personal workspace invite link, got %d: %s", rr.Code, rr.Body.String())
	}

	// 3. Create team workspace via unified POST /api/v1/workspaces
	req = httptest.NewRequest(http.MethodPost, "/api/v1/workspaces", bytes.NewBufferString(`{"name":"财务报表研发组","kind":"team"}`))
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create team workspace failed: %d %s", rr.Code, rr.Body.String())
	}
	var teamWS store.WorkspaceRecord
	if err := json.Unmarshal(rr.Body.Bytes(), &teamWS); err != nil {
		t.Fatalf("decode team ws: %v", err)
	}
	if teamWS.Kind != "team" || teamWS.Name != "财务报表研发组" {
		t.Fatalf("unexpected team workspace: %+v", teamWS)
	}

	// 4. Create invite link on team workspace
	req = httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+teamWS.ID+"/invite-links", bytes.NewBufferString(`{"role":"editor","expiresInHours":24,"maxUses":5}`))
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create invite link failed: %d %s", rr.Code, rr.Body.String())
	}
	var link store.InviteLinkItem
	if err := json.Unmarshal(rr.Body.Bytes(), &link); err != nil {
		t.Fatalf("decode link: %v", err)
	}
	if link.Token == "" || link.Role != "editor" {
		t.Fatalf("expected plaintext token & role=editor, got %+v", link)
	}

	// 5. Bob previews & joins via invite link
	req = httptest.NewRequest(http.MethodGet, "/api/v1/invite-links/"+link.Token, nil)
	req.Header.Set("Authorization", "Bearer "+tokB)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("preview invite link failed: %d %s", rr.Code, rr.Body.String())
	}
	var prev store.InviteLinkPreview
	_ = json.Unmarshal(rr.Body.Bytes(), &prev)
	if prev.WorkspaceID != teamWS.ID || prev.AlreadyMember {
		t.Fatalf("unexpected preview: %+v", prev)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/invite-links/"+link.Token+"/join", nil)
	req.Header.Set("Authorization", "Bearer "+tokB)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("join invite link failed: %d %s", rr.Code, rr.Body.String())
	}

	// 6. List members shows Alice (owner) + Bob (editor)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+teamWS.ID+"/members", nil)
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("list members failed: %d %s", rr.Code, rr.Body.String())
	}
	var memResp struct {
		Items []store.WorkspaceMemberItem `json:"items"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &memResp)
	if len(memResp.Items) != 2 || memResp.Items[0].UserID != uA.ID || memResp.Items[1].UserID != uB.ID {
		t.Fatalf("unexpected members: %+v", memResp.Items)
	}

	// 7. Revoke link -> preview returns 404
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/"+teamWS.ID+"/invite-links/"+link.ID, nil)
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("revoke invite link failed: %d %s", rr.Code, rr.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/invite-links/"+link.Token, nil)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after revoke, got %d", rr.Code)
	}

	// 8. Register user C, search users & add directly
	uC, _, tokC, err := st.RegisterUser("charlie@example.com", "Charlie", "Passw0rd123!", "Charlie 空间")
	if err != nil {
		t.Fatalf("register C: %v", err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/search?q=charlie&workspaceId="+teamWS.ID, nil)
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("search users failed: %d %s", rr.Code, rr.Body.String())
	}
	var searchResp struct {
		Items []store.UserSearchItem `json:"items"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &searchResp)
	if len(searchResp.Items) != 1 || searchResp.Items[0].ID != uC.ID || searchResp.Items[0].MemberRole != "" {
		t.Fatalf("unexpected search result: %+v", searchResp.Items)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+teamWS.ID+"/members", bytes.NewBufferString(`{"userId":"`+uC.ID+`","role":"viewer"}`))
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("add member failed: %d %s", rr.Code, rr.Body.String())
	}

	// 9. Sole owner cannot leave (409), viewer Charlie can leave (200)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+teamWS.ID+"/leave", nil)
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409 when sole owner tries to leave, got %d: %s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+teamWS.ID+"/leave", nil)
	req.Header.Set("Authorization", "Bearer "+tokC)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 when viewer leaves, got %d: %s", rr.Code, rr.Body.String())
	}

	// 10. Update workspace watermark settings
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/"+teamWS.ID+"/settings", bytes.NewBufferString(`{"watermarkEnabled":true,"watermarkText":"仅供财务审计","watermarkOpacity":0.2,"watermarkAngle":-30}`))
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("update settings failed: %d %s", rr.Code, rr.Body.String())
	}
	var updatedWS store.WorkspaceRecord
	_ = json.Unmarshal(rr.Body.Bytes(), &updatedWS)
	if !updatedWS.WatermarkEnabled || updatedWS.WatermarkText != "仅供财务审计" || updatedWS.WatermarkAngle != -30 {
		t.Fatalf("unexpected updated settings: %+v", updatedWS)
	}

	// 11. Audit logs list + hash chain verify + CSV export
	req = httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+teamWS.ID+"/audit-logs?limit=20", nil)
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("list audit logs failed: %d %s", rr.Code, rr.Body.String())
	}
	var auditResp struct {
		Items []store.AuditLogEntry `json:"items"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &auditResp)
	if len(auditResp.Items) < 5 {
		t.Fatalf("expected >=5 audit records, got %d", len(auditResp.Items))
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+teamWS.ID+"/audit-logs/verify", nil)
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("verify audit chain failed: %d %s", rr.Code, rr.Body.String())
	}
	var verifyResp store.AuditVerifyResult
	_ = json.Unmarshal(rr.Body.Bytes(), &verifyResp)
	if !verifyResp.Intact || verifyResp.VerifiedCount != len(auditResp.Items) {
		t.Fatalf("expected intact audit chain with %d items, got %+v", len(auditResp.Items), verifyResp)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+teamWS.ID+"/audit-logs/export.csv", nil)
	req.Header.Set("Authorization", "Bearer "+tokA)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte("workspace.settings.update")) {
		t.Fatalf("export audit csv failed: %d", rr.Code)
	}
}
