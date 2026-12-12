package store

import (
	"context"
	"strconv"
	"strings"
	"time"
)

type OpsStats struct {
	TotalWorkspaces  int64
	TotalUsers       int64
	ActiveUsers24h   int64
	ActiveUsers7d    int64
	TotalTemplates   int64
	CustomTemplates  int64
	TotalAssets      int64
	StorageBytes     int64
	Renders24h       int64
	TotalRenders     int64
	TotalDatasources int64
}

func (s *Store) CollectOpsStats(ctx context.Context) (OpsStats, int, bool) {
	start := time.Now()
	pCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := s.db.PingContext(pCtx); err != nil {
		return OpsStats{}, int(time.Since(start).Milliseconds()), false
	}
	latMs := int(time.Since(start).Milliseconds())

	var out OpsStats
	ago24h := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	ago7d := time.Now().UTC().Add(-7 * 24 * time.Hour).Format(time.RFC3339)

	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ig_workspace`).Scan(&out.TotalWorkspaces)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ig_user`).Scan(&out.TotalUsers)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ig_template`).Scan(&out.TotalTemplates)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ig_template WHERE is_builtin = 0`).Scan(&out.CustomTemplates)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(size_bytes), 0) FROM ig_asset`).Scan(&out.TotalAssets, &out.StorageBytes)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ig_render_audit`).Scan(&out.TotalRenders)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ig_render_audit WHERE created_at >= ?`, ago24h).Scan(&out.Renders24h)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ig_datasource`).Scan(&out.TotalDatasources)

	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ig_user WHERE updated_at >= ? OR created_at >= ?`, ago24h, ago24h).Scan(&out.ActiveUsers24h)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ig_user WHERE updated_at >= ? OR created_at >= ?`, ago7d, ago7d).Scan(&out.ActiveUsers7d)
	return out, latMs, true
}

func (s *Store) LookupExternalMemberID(ctx context.Context, userID string) int64 {
	if strings.TrimSpace(userID) == "" {
		return 0
	}
	var sub string
	if err := s.db.QueryRowContext(ctx, `SELECT external_subject FROM ig_user WHERE id = ?`, userID).Scan(&sub); err != nil {
		return 0
	}
	id, _ := strconv.ParseInt(strings.TrimSpace(sub), 10, 64)
	if id > 0 {
		return id
	}
	return 0
}
