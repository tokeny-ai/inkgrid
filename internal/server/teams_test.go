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
}
