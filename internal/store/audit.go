package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

type AuditLogEntry struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	ChainSeq    int64  `json:"chainSeq"`
	EventType   string `json:"eventType"`
	RiskLevel   string `json:"riskLevel"` // "L1" | "L2" | "L3"
	ActorID     string `json:"actorId"`
	ActorName   string `json:"actorName,omitempty"`
	ActorKind   string `json:"actorKind"` // "user" | "apikey" | "system"
	TargetType  string `json:"targetType,omitempty"`
	TargetID    string `json:"targetId,omitempty"`
	Result      string `json:"result"`
	Detail      string `json:"detail,omitempty"`
	PrevHash    string `json:"prevHash,omitempty"`
	EntryHash   string `json:"entryHash,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

type AuditVerifyResult struct {
	Intact        bool   `json:"intact"`
	VerifiedCount int    `json:"verifiedCount"`
	BrokenAtSeq   int64  `json:"brokenAtSeq,omitempty"`
	Reason        string `json:"reason,omitempty"`
}

func computeAuditEntryHash(prevHash string, e *AuditLogEntry) string {
	payload := fmt.Sprintf(
		"%s|%d|%s|%s|%s|%s|%s|%s|%s|%s",
		prevHash, e.ChainSeq, e.WorkspaceID, e.EventType, e.RiskLevel,
		e.ActorID, e.TargetType, e.TargetID, e.Result, e.CreatedAt,
	)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func (s *Store) AppendAuditLog(e AuditLogEntry) (*AuditLogEntry, error) {
	if strings.TrimSpace(e.WorkspaceID) == "" {
		e.WorkspaceID = DefaultWorkspaceID
	}
	if strings.TrimSpace(e.EventType) == "" {
		e.EventType = "system.event"
	}
	if strings.TrimSpace(e.RiskLevel) == "" {
		e.RiskLevel = "L1"
	}
	if strings.TrimSpace(e.ActorKind) == "" {
		e.ActorKind = "user"
	}
	if strings.TrimSpace(e.Result) == "" {
		e.Result = "已记录"
	}
	if e.ID == "" {
		e.ID = NewID("aud")
	}
	if e.CreatedAt == "" {
		e.CreatedAt = nowUTC()
	}

	s.auditMu.Lock()
	defer s.auditMu.Unlock()

	var lastSeq int64
	var prevHash string
	_ = s.db.QueryRow(
		`SELECT chain_seq, entry_hash FROM ig_audit_log WHERE workspace_id = ? ORDER BY chain_seq DESC LIMIT 1`,
		e.WorkspaceID,
	).Scan(&lastSeq, &prevHash)

	e.ChainSeq = lastSeq + 1
	e.PrevHash = prevHash
	e.EntryHash = computeAuditEntryHash(prevHash, &e)

	_, err := s.db.Exec(
		`INSERT INTO ig_audit_log (id, workspace_id, chain_seq, event_type, risk_level, actor_id, actor_name, actor_kind, target_type, target_id, result, detail, prev_hash, entry_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.WorkspaceID, e.ChainSeq, e.EventType, e.RiskLevel,
		e.ActorID, e.ActorName, e.ActorKind, e.TargetType, e.TargetID,
		e.Result, e.Detail, e.PrevHash, e.EntryHash, e.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (s *Store) ListAuditLogs(workspaceID, actionFilter string, limit int) ([]AuditLogEntry, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	actionFilter = strings.TrimSpace(actionFilter)

	q := `SELECT id, workspace_id, chain_seq, event_type, risk_level, actor_id, actor_name, actor_kind, target_type, target_id, result, detail, prev_hash, entry_hash, created_at
	      FROM ig_audit_log WHERE workspace_id = ?`
	args := []any{workspaceID}
	if actionFilter != "" {
		q += ` AND LOWER(event_type) LIKE ?`
		args = append(args, "%"+strings.ToLower(actionFilter)+"%")
	}
	q += ` ORDER BY chain_seq DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditLogEntry{}
	for rows.Next() {
		var e AuditLogEntry
		if err := rows.Scan(
			&e.ID, &e.WorkspaceID, &e.ChainSeq, &e.EventType, &e.RiskLevel,
			&e.ActorID, &e.ActorName, &e.ActorKind, &e.TargetType, &e.TargetID,
			&e.Result, &e.Detail, &e.PrevHash, &e.EntryHash, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) VerifyAuditChain(workspaceID string) (*AuditVerifyResult, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	rows, err := s.db.Query(
		`SELECT id, workspace_id, chain_seq, event_type, risk_level, actor_id, actor_name, actor_kind, target_type, target_id, result, detail, prev_hash, entry_hash, created_at
		 FROM ig_audit_log WHERE workspace_id = ? ORDER BY chain_seq ASC`,
		workspaceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var expectedSeq int64 = 1
	expectedPrev := ""
	count := 0
	for rows.Next() {
		var e AuditLogEntry
		if err := rows.Scan(
			&e.ID, &e.WorkspaceID, &e.ChainSeq, &e.EventType, &e.RiskLevel,
			&e.ActorID, &e.ActorName, &e.ActorKind, &e.TargetType, &e.TargetID,
			&e.Result, &e.Detail, &e.PrevHash, &e.EntryHash, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		if e.ChainSeq != expectedSeq {
			return &AuditVerifyResult{
				Intact:        false,
				VerifiedCount: count,
				BrokenAtSeq:   e.ChainSeq,
				Reason:        fmt.Sprintf("链序号不连续：期望 #%d，实际 #%d", expectedSeq, e.ChainSeq),
			}, nil
		}
		if e.PrevHash != expectedPrev {
			return &AuditVerifyResult{
				Intact:        false,
				VerifiedCount: count,
				BrokenAtSeq:   e.ChainSeq,
				Reason:        "前序哈希不匹配，可能存在篡改或删除",
			}, nil
		}
		want := computeAuditEntryHash(expectedPrev, &e)
		if e.EntryHash != want {
			return &AuditVerifyResult{
				Intact:        false,
				VerifiedCount: count,
				BrokenAtSeq:   e.ChainSeq,
				Reason:        "条目哈希校验失败，审计记录内容被修改",
			}, nil
		}
		expectedPrev = e.EntryHash
		expectedSeq++
		count++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &AuditVerifyResult{
		Intact:        true,
		VerifiedCount: count,
	}, nil
}
