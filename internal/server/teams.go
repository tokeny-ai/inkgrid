package server

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/tokeny-ai/inkgrid/internal/store"
)

func (s *Server) recordAudit(r *http.Request, wsID, eventType, riskLevel, targetType, targetID, detail string) {
	if s.Store == nil {
		return
	}
	tc := tenantFromCtx(r.Context())
	actorID := "system"
	actorName := "系统"
	actorKind := "system"
	if tc.User != nil {
		actorID = tc.User.ID
		actorName = tc.User.DisplayName
		if actorName == "" {
			actorName = tc.User.Email
		}
		actorKind = "user"
	} else if tc.APIKey != nil {
		actorID = tc.APIKey.KeyPrefix
		actorName = tc.APIKey.Name
		actorKind = "apikey"
	}
	if wsID == "" && tc.Workspace != nil {
		wsID = tc.Workspace.ID
	}
	_, _ = s.Store.AppendAuditLog(store.AuditLogEntry{
		WorkspaceID: wsID,
		EventType:   eventType,
		RiskLevel:   riskLevel,
		ActorID:     actorID,
		ActorName:   actorName,
		ActorKind:   actorKind,
		TargetType:  targetType,
		TargetID:    targetID,
		Result:      "已记录",
		Detail:      detail,
	})
}

func csvSafeCell(v string) string {
	if v == "" {
		return ""
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	default:
		return v
	}
}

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
	s.recordAudit(r, wsID, "team.member.role_update", "L2", "user", targetUserID, "role="+req.Role)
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
	s.recordAudit(r, wsID, "team.member.remove", "L3", "user", targetUserID, "")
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
	s.recordAudit(r, wsID, "team.invite.create", "L2", "invite", item.ID, "role="+item.Role)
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
	s.recordAudit(r, wsID, "team.invite.revoke", "L2", "invite", linkID, "")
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
	s.recordAudit(r, res.WorkspaceID, "team.invite.join", "L1", "user", tc.User.ID, "role="+res.Role)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSearchUsers(w http.ResponseWriter, r *http.Request) {
	tc := tenantFromCtx(r.Context())
	if tc.User == nil && s.SaaSMode {
		writeError(w, http.StatusUnauthorized, "inkgrid.auth.unauthorized", "请先登录后搜索用户", nil)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	wsID := strings.TrimSpace(r.URL.Query().Get("workspaceId"))
	items, err := s.Store.SearchUsers(q, wsID, 20)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.team.search_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAddWorkspaceMember(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	if _, ok := s.requireWorkspaceOwner(w, r, wsID); !ok {
		return
	}
	var req struct {
		UserID string `json:"userId"`
		Role   string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	item, err := s.Store.AddWorkspaceMember(wsID, req.UserID, req.Role)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, "inkgrid.team.member_add_failed", err.Error(), nil)
		return
	}
	s.recordAudit(r, wsID, "team.member.add", "L2", "user", item.UserID, "role="+item.Role)
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleLeaveWorkspace(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	tc := tenantFromCtx(r.Context())
	if tc.User == nil {
		writeError(w, http.StatusUnauthorized, "inkgrid.auth.unauthorized", "请先登录后再退出团队空间", nil)
		return
	}
	if err := s.Store.LeaveWorkspace(wsID, tc.User.ID); err != nil {
		status := http.StatusBadRequest
		code := "inkgrid.team.leave_failed"
		if errors.Is(err, store.ErrLastOwner) {
			status = http.StatusConflict
			code = "inkgrid.team.last_owner"
		} else if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, code, err.Error(), nil)
		return
	}
	s.recordAudit(r, wsID, "team.member.leave", "L2", "user", tc.User.ID, "")
	writeJSON(w, http.StatusOK, map[string]any{"left": true})
}

func (s *Server) handleUpdateWorkspaceSettings(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	if _, ok := s.requireWorkspaceOwner(w, r, wsID); !ok {
		return
	}
	var req struct {
		Name             *string  `json:"name"`
		WatermarkEnabled *bool    `json:"watermarkEnabled"`
		WatermarkText    *string  `json:"watermarkText"`
		WatermarkOpacity *float64 `json:"watermarkOpacity"`
		WatermarkAngle   *int     `json:"watermarkAngle"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.http.invalid_json", err.Error(), nil)
		return
	}
	ws, err := s.Store.UpdateWorkspaceSettings(wsID, req.Name, req.WatermarkEnabled, req.WatermarkText, req.WatermarkOpacity, req.WatermarkAngle)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, "inkgrid.workspace.settings_failed", err.Error(), nil)
		return
	}
	s.recordAudit(r, wsID, "workspace.settings.update", "L2", "workspace", wsID, fmt.Sprintf("watermark=%v", ws.WatermarkEnabled))
	writeJSON(w, http.StatusOK, ws)
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	if _, ok := s.requireWorkspaceMember(w, r, wsID); !ok {
		return
	}
	action := strings.TrimSpace(r.URL.Query().Get("action"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	items, err := s.Store.ListAuditLogs(wsID, action, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.audit.list_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleVerifyAuditChain(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	if _, ok := s.requireWorkspaceMember(w, r, wsID); !ok {
		return
	}
	res, err := s.Store.VerifyAuditChain(wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.audit.verify_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleExportAuditLogsCSV(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	if _, ok := s.requireWorkspaceMember(w, r, wsID); !ok {
		return
	}
	items, err := s.Store.ListAuditLogs(wsID, "", 500)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "inkgrid.audit.export_failed", err.Error(), nil)
		return
	}
	var buf bytes.Buffer
	// UTF-8 BOM for clean Chinese display in Excel
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"序号", "时间", "事件类型", "风险等级", "操作者", "操作者类型", "目标类型", "目标 ID", "状态", "详情", "条目哈希"})
	for _, item := range items {
		actor := item.ActorName
		if actor == "" {
			actor = item.ActorID
		}
		_ = cw.Write([]string{
			strconv.FormatInt(item.ChainSeq, 10),
			csvSafeCell(item.CreatedAt),
			csvSafeCell(item.EventType),
			csvSafeCell(item.RiskLevel),
			csvSafeCell(actor),
			csvSafeCell(item.ActorKind),
			csvSafeCell(item.TargetType),
			csvSafeCell(item.TargetID),
			csvSafeCell(item.Result),
			csvSafeCell(item.Detail),
			csvSafeCell(item.EntryHash),
		})
	}
	cw.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="inkgrid-audit-logs.csv"`)
	_, _ = w.Write(buf.Bytes())
}
