package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

type WorkspaceMemberItem struct {
	UserID      string `json:"userId"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	Role        string `json:"role"` // "owner" | "editor" | "viewer"
	JoinedAt    string `json:"joinedAt"`
}

type InviteLinkItem struct {
	ID            string `json:"id"`
	WorkspaceID   string `json:"workspaceId"`
	Role          string `json:"role"`
	CreatedBy     string `json:"createdBy"`
	CreatedByName string `json:"createdByName"`
	ExpiresAt     int64  `json:"expiresAt"` // unix ms, 0 = never expires
	MaxUses       int    `json:"maxUses"`   // 0 = unlimited
	UseCount      int    `json:"useCount"`
	Revoked       bool   `json:"revoked"`
	CreatedAt     string `json:"createdAt"`
	Token         string `json:"token,omitempty"` // plaintext returned only once on creation
}

type InviteLinkPreview struct {
	WorkspaceID   string `json:"workspaceId"`
	WorkspaceName string `json:"workspaceName"`
	Role          string `json:"role"`
	InviterName   string `json:"inviterName"`
	AlreadyMember bool   `json:"alreadyMember"`
	ExpiresAt     int64  `json:"expiresAt"`
}

type InviteLinkJoinResult struct {
	WorkspaceID string `json:"workspaceId"`
	Role        string `json:"role"`
	Joined      bool   `json:"joined"`
	Changed     bool   `json:"changed"`
}

var workspaceRoleRank = map[string]int{
	"":       0,
	"viewer": 1,
	"editor": 2,
	"owner":  3,
}

func hashInviteToken(tok string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(tok)))
	return hex.EncodeToString(sum[:])
}

func generateInviteToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "iginv_" + base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *Store) GetWorkspaceMemberRole(workspaceID, userID string) (string, bool) {
	if workspaceID == "" || userID == "" {
		return "", false
	}
	var role string
	err := s.db.QueryRow(
		`SELECT role FROM ig_workspace_member WHERE workspace_id = ? AND user_id = ?`,
		workspaceID, userID,
	).Scan(&role)
	if err != nil {
		return "", false
	}
	return role, true
}

func (s *Store) ListWorkspaceMembers(workspaceID string) ([]WorkspaceMemberItem, error) {
	rows, err := s.db.Query(
		`SELECT m.user_id, COALESCE(u.display_name, ''), COALESCE(u.email, ''), m.role, m.created_at
		 FROM ig_workspace_member m
		 LEFT JOIN ig_user u ON u.id = m.user_id
		 WHERE m.workspace_id = ?
		 ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'editor' THEN 1 ELSE 2 END, m.created_at ASC`,
		workspaceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkspaceMemberItem{}
	for rows.Next() {
		var item WorkspaceMemberItem
		if err := rows.Scan(&item.UserID, &item.DisplayName, &item.Email, &item.Role, &item.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) UpdateWorkspaceMemberRole(workspaceID, targetUserID, newRole string) error {
	newRole = strings.ToLower(strings.TrimSpace(newRole))
	if newRole != "owner" && newRole != "editor" && newRole != "viewer" {
		return errors.New("不支持的成员角色，仅支持 owner / editor / viewer")
	}
	var oldRole string
	if err := s.db.QueryRow(
		`SELECT role FROM ig_workspace_member WHERE workspace_id = ? AND user_id = ?`,
		workspaceID, targetUserID,
	).Scan(&oldRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if oldRole == "owner" && newRole != "owner" {
		var owners int
		_ = s.db.QueryRow(
			`SELECT COUNT(1) FROM ig_workspace_member WHERE workspace_id = ? AND role = 'owner'`,
			workspaceID,
		).Scan(&owners)
		if owners <= 1 {
			return errors.New("团队空间至少需要保留一名管理员")
		}
	}
	_, err := s.db.Exec(
		`UPDATE ig_workspace_member SET role = ? WHERE workspace_id = ? AND user_id = ?`,
		newRole, workspaceID, targetUserID,
	)
	return err
}

func (s *Store) RemoveWorkspaceMember(workspaceID, targetUserID string) error {
	var oldRole string
	if err := s.db.QueryRow(
		`SELECT role FROM ig_workspace_member WHERE workspace_id = ? AND user_id = ?`,
		workspaceID, targetUserID,
	).Scan(&oldRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if oldRole == "owner" {
		var owners int
		_ = s.db.QueryRow(
			`SELECT COUNT(1) FROM ig_workspace_member WHERE workspace_id = ? AND role = 'owner'`,
			workspaceID,
		).Scan(&owners)
		if owners <= 1 {
			return errors.New("无法移除团队空间的最后一名管理员")
		}
	}
	_, err := s.db.Exec(
		`DELETE FROM ig_workspace_member WHERE workspace_id = ? AND user_id = ?`,
		workspaceID, targetUserID,
	)
	return err
}

func (s *Store) CreateInviteLink(workspaceID, actorID, actorName, role string, expiresInHours, maxUses int) (*InviteLinkItem, error) {
	ws, err := s.GetWorkspace(workspaceID)
	if err != nil {
		return nil, ErrNotFound
	}
	if ws.Kind != "team" {
		return nil, errors.New("仅团队空间支持生成邀请链接，请先创建或切换到团队空间")
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if role != "editor" && role != "viewer" {
		role = "editor"
	}
	if maxUses < 0 {
		maxUses = 0
	}
	var expiresAt int64
	if expiresInHours > 0 {
		expiresAt = time.Now().Add(time.Duration(expiresInHours) * time.Hour).UnixMilli()
	}
	tok, err := generateInviteToken()
	if err != nil {
		return nil, err
	}
	id := NewID("inv")
	now := nowUTC()
	_, err = s.db.Exec(
		`INSERT INTO ig_workspace_invite_link (id, workspace_id, token_hash, role, created_by, created_by_name, expires_at, max_uses, use_count, revoked_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?)`,
		id, workspaceID, hashInviteToken(tok), role, actorID, strings.TrimSpace(actorName), expiresAt, maxUses, now,
	)
	if err != nil {
		return nil, err
	}
	return &InviteLinkItem{
		ID:            id,
		WorkspaceID:   workspaceID,
		Role:          role,
		CreatedBy:     actorID,
		CreatedByName: strings.TrimSpace(actorName),
		ExpiresAt:     expiresAt,
		MaxUses:       maxUses,
		UseCount:      0,
		Revoked:       false,
		CreatedAt:     now,
		Token:         tok,
	}, nil
}

func (s *Store) ListInviteLinks(workspaceID string) ([]InviteLinkItem, error) {
	rows, err := s.db.Query(
		`SELECT id, workspace_id, role, created_by, created_by_name, expires_at, max_uses, use_count, revoked_at, created_at
		 FROM ig_workspace_invite_link
		 WHERE workspace_id = ?
		 ORDER BY created_at DESC LIMIT 50`,
		workspaceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InviteLinkItem{}
	for rows.Next() {
		var item InviteLinkItem
		var revokedAt int64
		if err := rows.Scan(
			&item.ID, &item.WorkspaceID, &item.Role, &item.CreatedBy, &item.CreatedByName,
			&item.ExpiresAt, &item.MaxUses, &item.UseCount, &revokedAt, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.Revoked = revokedAt > 0
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) RevokeInviteLink(workspaceID, linkID string) error {
	res, err := s.db.Exec(
		`UPDATE ig_workspace_invite_link SET revoked_at = ? WHERE id = ? AND workspace_id = ? AND revoked_at = 0`,
		time.Now().UnixMilli(), linkID, workspaceID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type usableInviteRow struct {
	ID            string
	WorkspaceID   string
	WorkspaceName string
	Role          string
	CreatedByName string
	ExpiresAt     int64
	MaxUses       int
	UseCount      int
}

func (s *Store) lookupUsableInvite(token string) (*usableInviteRow, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, ErrNotFound
	}
	var row usableInviteRow
	var revokedAt int64
	err := s.db.QueryRow(
		`SELECT l.id, l.workspace_id, COALESCE(w.name, ''), l.role, l.created_by_name, l.expires_at, l.max_uses, l.use_count, l.revoked_at
		 FROM ig_workspace_invite_link l
		 INNER JOIN ig_workspace w ON w.id = l.workspace_id
		 WHERE l.token_hash = ?`,
		hashInviteToken(token),
	).Scan(&row.ID, &row.WorkspaceID, &row.WorkspaceName, &row.Role, &row.CreatedByName, &row.ExpiresAt, &row.MaxUses, &row.UseCount, &revokedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	nowMs := time.Now().UnixMilli()
	if revokedAt > 0 || (row.ExpiresAt > 0 && nowMs >= row.ExpiresAt) || (row.MaxUses > 0 && row.UseCount >= row.MaxUses) {
		return nil, ErrNotFound
	}
	return &row, nil
}

func (s *Store) PreviewInviteLink(token, viewerUserID string) (*InviteLinkPreview, error) {
	row, err := s.lookupUsableInvite(token)
	if err != nil {
		return nil, err
	}
	already := false
	if viewerUserID != "" {
		_, already = s.GetWorkspaceMemberRole(row.WorkspaceID, viewerUserID)
	}
	return &InviteLinkPreview{
		WorkspaceID:   row.WorkspaceID,
		WorkspaceName: row.WorkspaceName,
		Role:          row.Role,
		InviterName:   row.CreatedByName,
		AlreadyMember: already,
		ExpiresAt:     row.ExpiresAt,
	}, nil
}

func (s *Store) JoinViaInviteLink(token, userID string) (*InviteLinkJoinResult, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, errors.New("请先登录账号后再加入团队空间")
	}
	row, err := s.lookupUsableInvite(token)
	if err != nil {
		return nil, err
	}
	oldRole, _ := s.GetWorkspaceMemberRole(row.WorkspaceID, userID)
	if workspaceRoleRank[oldRole] >= workspaceRoleRank[row.Role] {
		return &InviteLinkJoinResult{
			WorkspaceID: row.WorkspaceID,
			Role:        oldRole,
			Joined:      true,
			Changed:     false,
		}, nil
	}
	upd, err := s.db.Exec(
		`UPDATE ig_workspace_invite_link
		 SET use_count = use_count + 1
		 WHERE id = ? AND workspace_id = ? AND revoked_at = 0 AND (max_uses = 0 OR use_count < max_uses)`,
		row.ID, row.WorkspaceID,
	)
	if err != nil {
		return nil, err
	}
	if n, _ := upd.RowsAffected(); n != 1 {
		return nil, ErrNotFound
	}
	now := nowUTC()
	if oldRole == "" {
		_, err = s.db.Exec(
			`INSERT INTO ig_workspace_member (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`,
			row.WorkspaceID, userID, row.Role, now,
		)
	} else {
		_, err = s.db.Exec(
			`UPDATE ig_workspace_member SET role = ? WHERE workspace_id = ? AND user_id = ?`,
			row.Role, row.WorkspaceID, userID,
		)
	}
	if err != nil {
		return nil, err
	}
	return &InviteLinkJoinResult{
		WorkspaceID: row.WorkspaceID,
		Role:        row.Role,
		Joined:      true,
		Changed:     true,
	}, nil
}
