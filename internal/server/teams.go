package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/tokeny-ai/inkgrid/internal/store"
)

func (s *Server) requireWorkspaceOwner(w http.ResponseWriter, r *http.Request, wsID string) (*TenantContext, bool) {
	tc := tenantFromCtx(r.Context())
	if tc.User == nil {
		if s.SaaSMode {
			writeError(w, http.StatusUnauthorized, "inkgrid.auth.unauthorized", "请先登录后操作团队成员与邀请", nil)
			return nil, false
		}
		// Standalone local mode without auth session allows managing local workspaces
		return tc, true
	}
	role, ok := s.Store.GetWorkspaceMemberRole(wsID, tc.User.ID)
	if !ok || role != "owner" {
		writeError(w, http.StatusForbidden, "inkgrid.team.owner_required", "仅团队空间管理员可执行此操作", nil)
		return nil, false
	}
	return tc, true
}

func (s *Server) requireWorkspaceMember(w http.ResponseWriter, r *http.Request, wsID string) (*TenantContext, bool) {
	tc := tenantFromCtx(r.Context())
	if tc.User == nil {
		if s.SaaSMode {
			writeError(w, http.StatusUnauthorized, "inkgrid.auth.unauthorized", "请先登录后查看空间成员", nil)
			return nil, false
		}
		return tc, true
	}
	if _, ok := s.Store.GetWorkspaceMemberRole(wsID, tc.User.ID); !ok {
		writeError(w, http.StatusForbidden, "inkgrid.team.forbidden", "你不是该工作空间的成员", nil)
		return nil, false
	}
	return tc, true
}

func (s *Server) handleListWorkspaceMembers(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	if _, ok := s.requireWorkspaceMember(w, r, wsID); !ok {
		return
	}
	items, err := s.Store.ListWorkspaceMembers(wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.team.list_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleUpdateWorkspaceMemberRole(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	targetUserID := strings.TrimSpace(r.PathValue("userId"))
	if _, ok := s.requireWorkspaceOwner(w, r, wsID); !ok {
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	if err := s.Store.UpdateWorkspaceMemberRole(wsID, targetUserID, req.Role); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, "inkgrid.team.role_update_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleRemoveWorkspaceMember(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	targetUserID := strings.TrimSpace(r.PathValue("userId"))
	if _, ok := s.requireWorkspaceOwner(w, r, wsID); !ok {
		return
	}
	if err := s.Store.RemoveWorkspaceMember(wsID, targetUserID); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, "inkgrid.team.member_remove_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": true})
}

func (s *Server) handleListInviteLinks(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	if _, ok := s.requireWorkspaceOwner(w, r, wsID); !ok {
		return
	}
	items, err := s.Store.ListInviteLinks(wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.invite.list_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateInviteLink(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	tc, ok := s.requireWorkspaceOwner(w, r, wsID)
	if !ok {
		return
	}
	var req struct {
		Role           string `json:"role"`
		ExpiresInHours int    `json:"expiresInHours"`
		MaxUses        int    `json:"maxUses"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	actorID, actorName := "", "管理员"
	if tc.User != nil {
		actorID = tc.User.ID
		if tc.User.DisplayName != "" {
			actorName = tc.User.DisplayName
		} else if tc.User.Email != "" {
			actorName = tc.User.Email
		}
	}
	item, err := s.Store.CreateInviteLink(wsID, actorID, actorName, req.Role, req.ExpiresInHours, req.MaxUses)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, "inkgrid.invite.create_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleRevokeInviteLink(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	linkID := strings.TrimSpace(r.PathValue("linkId"))
	if _, ok := s.requireWorkspaceOwner(w, r, wsID); !ok {
		return
	}
	if err := s.Store.RevokeInviteLink(wsID, linkID); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, "inkgrid.invite.revoke_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

func (s *Server) handlePreviewInviteLink(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.PathValue("token"))
	tc := tenantFromCtx(r.Context())
	viewerID := ""
	if tc.User != nil {
		viewerID = tc.User.ID
	}
	preview, err := s.Store.PreviewInviteLink(tok, viewerID)
	if err != nil {
		status := http.StatusNotFound
		if !errors.Is(err, store.ErrNotFound) {
			status = http.StatusInternalServerError
		}
		writeError(w, status, "inkgrid.invite.not_found", "邀请链接无效、已过期、已撤销或使用次数已满", nil)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleJoinInviteLink(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.PathValue("token"))
	tc := tenantFromCtx(r.Context())
	if tc.User == nil {
		writeError(w, http.StatusUnauthorized, "inkgrid.auth.unauthorized", "请先登录后再加入团队空间", nil)
		return
	}
	res, err := s.Store.JoinViaInviteLink(tok, tc.User.ID)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, "inkgrid.invite.join_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
