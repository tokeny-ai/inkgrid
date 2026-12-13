package store

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

const DefaultWorkspaceID = "ws_default"

// ErrWorkspaceForbidden indicates a cross-workspace access or mutation attempt.
var ErrWorkspaceForbidden = errors.New("无权访问或修改其他工作空间的资源")

// ErrNotFound indicates the addressed record does not exist in the caller's workspace.
var ErrNotFound = errors.New("记录不存在")

type PlanTier string

const (
	PlanFree       PlanTier = "free"
	PlanPro        PlanTier = "pro"
	PlanTeam       PlanTier = "team"
	PlanEnterprise PlanTier = "enterprise"
)

type PlanSpec struct {
	Tier               PlanTier `json:"tier"`
	Name               string   `json:"name"`
	PriceMonthlyCNY    int      `json:"priceMonthlyCny"`
	MonthlyRenderLimit int      `json:"monthlyRenderLimit"`
	MaxCustomTemplates int      `json:"maxCustomTemplates"`
	MaxBatchSize       int      `json:"maxBatchSize"`
	MaxAPIKeys         int      `json:"maxApiKeys"`
	RPMLimit           int      `json:"rpmLimit"`
	AIMonthlyLimit     int      `json:"aiMonthlyLimit"`
	WatermarkEnabled   bool     `json:"watermarkEnabled"`
	AllowPrivateSQL    bool     `json:"allowPrivateSql"`
	Highlights         []string `json:"highlights"`
}

func AllPlanSpecs() []PlanSpec {
	return []PlanSpec{
		{
			Tier:               PlanFree,
			Name:               "Free 体验版",
			PriceMonthlyCNY:    0,
			MonthlyRenderLimit: 500,
			MaxCustomTemplates: 10,
			MaxBatchSize:       20,
			MaxAPIKeys:         2,
			RPMLimit:           30,
			AIMonthlyLimit:     20,
			WatermarkEnabled:   true,
			AllowPrivateSQL:    false,
			Highlights:         []string{"500 次/月云端渲染", "20 份/批 Excel 套打", "39+ 行业模板库", "轻度品牌角标水印"},
		},
		{
			Tier:               PlanPro,
			Name:               "Pro 专业版",
			PriceMonthlyCNY:    99,
			MonthlyRenderLimit: 20000,
			MaxCustomTemplates: 100,
			MaxBatchSize:       500,
			MaxAPIKeys:         10,
			RPMLimit:           300,
			AIMonthlyLimit:     300,
			WatermarkEnabled:   false,
			AllowPrivateSQL:    false,
			Highlights:         []string{"20,000 次/月云端渲染", "500 份/批 Excel 批量套打", "完全去水印", "10 个独立 API Key"},
		},
		{
			Tier:               PlanTeam,
			Name:               "Team 团队版",
			PriceMonthlyCNY:    399,
			MonthlyRenderLimit: 150000,
			MaxCustomTemplates: 1000,
			MaxBatchSize:       5000,
			MaxAPIKeys:         50,
			RPMLimit:           1200,
			AIMonthlyLimit:     2000,
			WatermarkEnabled:   false,
			AllowPrivateSQL:    false,
			Highlights:         []string{"150,000 次/月高速渲染", "5,000 份/批超大批量套打", "多成员团队协作", "1,200 RPM 高并发限额"},
		},
		{
			Tier:               PlanEnterprise,
			Name:               "Enterprise 私有化/旗舰",
			PriceMonthlyCNY:    1999,
			MonthlyRenderLimit: 10000000,
			MaxCustomTemplates: 100000,
			MaxBatchSize:       50000,
			MaxAPIKeys:         500,
			RPMLimit:           10000,
			AIMonthlyLimit:     100000,
			WatermarkEnabled:   false,
			AllowPrivateSQL:    true,
			Highlights:         []string{"不限次渲染 & 白标 OEM", "开放私有 SQL/内网数据源", "独立集群 & 审计合规", "专属企业 SLA"},
		},
	}
}

func PlanSpecFor(tier PlanTier) PlanSpec {
	for _, p := range AllPlanSpecs() {
		if p.Tier == tier {
			return p
		}
	}
	return AllPlanSpecs()[0]
}

type WorkspaceRecord struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Slug               string   `json:"slug"`
	Kind               string   `json:"kind"` // "personal" | "team"
	Plan               PlanTier `json:"plan"`
	MyRole             string   `json:"myRole,omitempty"`
	MemberCount        int      `json:"memberCount"`
	MonthlyRenderLimit int      `json:"monthlyRenderLimit"`
	MaxCustomTemplates int      `json:"maxCustomTemplates"`
	MaxBatchSize       int      `json:"maxBatchSize"`
	MaxAPIKeys         int      `json:"maxApiKeys"`
	RPMLimit           int      `json:"rpmLimit"`
	AIMonthlyLimit     int      `json:"aiMonthlyLimit"`
	WatermarkEnabled   bool     `json:"watermarkEnabled"`
	WatermarkText      string   `json:"watermarkText"`
	WatermarkOpacity   float64  `json:"watermarkOpacity"`
	WatermarkAngle     int      `json:"watermarkAngle"`
	CreatedAt          string   `json:"createdAt"`
	UpdatedAt          string   `json:"updatedAt"`
}

type UserRecord struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	DisplayName  string `json:"displayName"`
	AvatarURL    string `json:"avatarUrl,omitempty"`
	MobileMasked string `json:"mobileMasked,omitempty"`
	Provider     string `json:"provider,omitempty"`
	KeyLast4     string `json:"keyLast4,omitempty"`
	CreatedAt    string `json:"createdAt"`
}

type SSOUserProfile struct {
	Provider       string
	Subject        string
	Nickname       string
	Email          string
	AvatarURL      string
	MobileMasked   string
	GatewayAPIKey  string
	KeyLast4       string
	GatewayBaseURL string
	RechargeURL    string
}

type UserGatewayCredentials struct {
	APIKey         string
	KeyLast4       string
	GatewayBaseURL string
	RechargeURL    string
}

type APIKeyRecord struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	KeyPrefix   string `json:"keyPrefix"`
	Scopes      string `json:"scopes"`
	Status      string `json:"status"`
	LastUsedAt  string `json:"lastUsedAt,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

type UsageSummary struct {
	WorkspaceID     string `json:"workspaceId"`
	Month           string `json:"month"`
	RenderCount     int    `json:"renderCount"`
	PagesCount      int    `json:"pagesCount"`
	AICalls         int    `json:"aiCalls"`
	BatchJobs       int    `json:"batchJobs"`
	CustomTemplates int    `json:"customTemplates"`
	ActiveAPIKeys   int    `json:"activeApiKeys"`
	UpdatedAt       string `json:"updatedAt"`
}

type SessionClaims struct {
	UserID      string `json:"uid"`
	Email       string `json:"email"`
	WorkspaceID string `json:"wid"`
	Exp         int64  `json:"exp"`
	// ID makes every issued session distinct, so revoking one login never revokes another that
	// happened to share user, workspace and expiry second.
	ID string `json:"jti,omitempty"`
}

func (s *Store) migrateSaaS() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS ig_workspace (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			slug TEXT NOT NULL UNIQUE,
			plan TEXT NOT NULL DEFAULT 'free',
			monthly_render_limit INTEGER NOT NULL DEFAULT 500,
			max_custom_templates INTEGER NOT NULL DEFAULT 10,
			max_batch_size INTEGER NOT NULL DEFAULT 20,
			max_api_keys INTEGER NOT NULL DEFAULT 2,
			rpm_limit INTEGER NOT NULL DEFAULT 30,
			ai_monthly_limit INTEGER NOT NULL DEFAULT 20,
			watermark_enabled INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_user (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			display_name TEXT NOT NULL,
			password_hash TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_workspace_member (
			workspace_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'owner',
			created_at TEXT NOT NULL,
			PRIMARY KEY (workspace_id, user_id)
		);`,
		`CREATE TABLE IF NOT EXISTS ig_api_key (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			name TEXT NOT NULL,
			key_prefix TEXT NOT NULL,
			key_hash TEXT NOT NULL UNIQUE,
			scopes TEXT NOT NULL DEFAULT 'render,template,ai',
			status TEXT NOT NULL DEFAULT 'active',
			last_used_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_usage_monthly (
			workspace_id TEXT NOT NULL,
			month TEXT NOT NULL,
			render_count INTEGER NOT NULL DEFAULT 0,
			pages_count INTEGER NOT NULL DEFAULT 0,
			ai_calls INTEGER NOT NULL DEFAULT 0,
			batch_jobs INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (workspace_id, month)
		);`,
		`CREATE TABLE IF NOT EXISTS ig_session_revoked (
			token_hash TEXT PRIMARY KEY,
			expires_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_workspace_invite_link (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			role TEXT NOT NULL DEFAULT 'editor',
			created_by TEXT NOT NULL DEFAULT '',
			created_by_name TEXT NOT NULL DEFAULT '',
			expires_at INTEGER NOT NULL DEFAULT 0,
			max_uses INTEGER NOT NULL DEFAULT 0,
			use_count INTEGER NOT NULL DEFAULT 0,
			revoked_at INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_audit_log (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			chain_seq INTEGER NOT NULL DEFAULT 0,
			event_type TEXT NOT NULL,
			risk_level TEXT NOT NULL DEFAULT 'L1',
			actor_id TEXT NOT NULL DEFAULT '',
			actor_name TEXT NOT NULL DEFAULT '',
			actor_kind TEXT NOT NULL DEFAULT 'user',
			target_type TEXT NOT NULL DEFAULT '',
			target_id TEXT NOT NULL DEFAULT '',
			result TEXT NOT NULL DEFAULT 'ok',
			detail TEXT NOT NULL DEFAULT '',
			prev_hash TEXT NOT NULL DEFAULT '',
			entry_hash TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
	}
	for _, st := range stmts {
		if _, err := s.db.Exec(st); err != nil {
			return err
		}
	}

	// Smoothly add kind & watermark columns to ig_workspace
	if err := s.ensureColumn("ig_workspace", "kind", "TEXT NOT NULL DEFAULT 'personal'"); err != nil {
		return err
	}
	if err := s.ensureColumn("ig_workspace", "watermark_text", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("ig_workspace", "watermark_opacity", "REAL NOT NULL DEFAULT 0.14"); err != nil {
		return err
	}
	if err := s.ensureColumn("ig_workspace", "watermark_angle", "INTEGER NOT NULL DEFAULT -24"); err != nil {
		return err
	}

	// Smoothly add workspace_id column to existing core tables if absent
	for _, tbl := range []string{"ig_template", "ig_datasource", "ig_asset", "ig_render_audit"} {
		if err := s.ensureColumn(tbl, "workspace_id", "TEXT NOT NULL DEFAULT 'ws_default'"); err != nil {
			return err
		}
	}

	// Idempotently migrate ig_user columns for SSO identity & AES-256-GCM encrypted gateway credentials
	userCols := [][2]string{
		{"avatar_url", "TEXT NOT NULL DEFAULT ''"},
		{"mobile_masked", "TEXT NOT NULL DEFAULT ''"},
		{"external_provider", "TEXT NOT NULL DEFAULT ''"},
		{"external_subject", "TEXT NOT NULL DEFAULT ''"},
		{"gateway_key_enc", "TEXT NOT NULL DEFAULT ''"},
		{"gateway_key_last4", "TEXT NOT NULL DEFAULT ''"},
		{"gateway_base_url", "TEXT NOT NULL DEFAULT ''"},
		{"recharge_url", "TEXT NOT NULL DEFAULT ''"},
		{"updated_at", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range userCols {
		if err := s.ensureColumn("ig_user", c[0], c[1]); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_ig_user_ext_identity
		 ON ig_user(external_provider, external_subject)
		 WHERE external_provider <> '' AND external_subject <> '';`,
	); err != nil {
		return err
	}

	// Ensure default workspace exists (starts on Pro for zero-friction self-hosted & demo evaluation)
	var cnt int
	_ = s.db.QueryRow(`SELECT COUNT(1) FROM ig_workspace WHERE id = ?`, DefaultWorkspaceID).Scan(&cnt)
	if cnt == 0 {
		spec := PlanSpecFor(PlanPro)
		now := nowUTC()
		wm := 0
		if spec.WatermarkEnabled {
			wm = 1
		}
		_, err := s.db.Exec(
			`INSERT INTO ig_workspace (id, name, slug, plan, monthly_render_limit, max_custom_templates, max_batch_size, max_api_keys, rpm_limit, ai_monthly_limit, watermark_enabled, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			DefaultWorkspaceID, "默认工作空间（墨格云）", "default", string(spec.Tier),
			spec.MonthlyRenderLimit, spec.MaxCustomTemplates, spec.MaxBatchSize, spec.MaxAPIKeys,
			spec.RPMLimit, spec.AIMonthlyLimit, wm, now, now,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensureColumn(table, column, def string) error {
	rows, err := s.db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	_, err = s.db.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, def))
	return err
}

// ---- Workspaces ----

func normalizeWorkspaceKind(kind, id string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == "team" && id != DefaultWorkspaceID {
		return "team"
	}
	return "personal"
}

func (s *Store) GetWorkspace(id string) (*WorkspaceRecord, error) {
	if id == "" {
		id = DefaultWorkspaceID
	}
	var w WorkspaceRecord
	var plan, kind string
	var wm int
	err := s.db.QueryRow(
		`SELECT w.id, w.name, w.slug, w.kind, w.plan, w.monthly_render_limit, w.max_custom_templates, w.max_batch_size, w.max_api_keys, w.rpm_limit, w.ai_monthly_limit, w.watermark_enabled, w.watermark_text, w.watermark_opacity, w.watermark_angle, w.created_at, w.updated_at,
		        (SELECT COUNT(1) FROM ig_workspace_member m WHERE m.workspace_id = w.id)
		 FROM ig_workspace w WHERE w.id = ?`, id,
	).Scan(&w.ID, &w.Name, &w.Slug, &kind, &plan, &w.MonthlyRenderLimit, &w.MaxCustomTemplates, &w.MaxBatchSize, &w.MaxAPIKeys, &w.RPMLimit, &w.AIMonthlyLimit, &wm, &w.WatermarkText, &w.WatermarkOpacity, &w.WatermarkAngle, &w.CreatedAt, &w.UpdatedAt, &w.MemberCount)
	if err != nil {
		return nil, err
	}
	w.Kind = normalizeWorkspaceKind(kind, w.ID)
	w.Plan = PlanTier(plan)
	w.WatermarkEnabled = wm == 1
	if w.WatermarkOpacity <= 0 {
		w.WatermarkOpacity = 0.14
	}
	if w.WatermarkAngle == 0 {
		w.WatermarkAngle = -24
	}
	return &w, nil
}

func (s *Store) ListWorkspaces(userID string) ([]WorkspaceRecord, error) {
	var rows *sql.Rows
	var err error
	if userID != "" {
		rows, err = s.db.Query(
			`SELECT w.id, w.name, w.slug, w.kind, w.plan, m.role,
			        (SELECT COUNT(1) FROM ig_workspace_member m2 WHERE m2.workspace_id = w.id),
			        w.monthly_render_limit, w.max_custom_templates, w.max_batch_size, w.max_api_keys, w.rpm_limit, w.ai_monthly_limit, w.watermark_enabled, w.watermark_text, w.watermark_opacity, w.watermark_angle, w.created_at, w.updated_at
			 FROM ig_workspace w
			 INNER JOIN ig_workspace_member m ON m.workspace_id = w.id
			 WHERE m.user_id = ?
			 ORDER BY CASE WHEN w.kind = 'personal' THEN 0 ELSE 1 END, w.created_at ASC`, userID,
		)
	} else {
		rows, err = s.db.Query(
			`SELECT w.id, w.name, w.slug, w.kind, w.plan, 'owner',
			        (SELECT COUNT(1) FROM ig_workspace_member m2 WHERE m2.workspace_id = w.id),
			        w.monthly_render_limit, w.max_custom_templates, w.max_batch_size, w.max_api_keys, w.rpm_limit, w.ai_monthly_limit, w.watermark_enabled, w.watermark_text, w.watermark_opacity, w.watermark_angle, w.created_at, w.updated_at
			 FROM ig_workspace w
			 ORDER BY CASE WHEN w.kind = 'personal' THEN 0 ELSE 1 END, w.created_at ASC`,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkspaceRecord{}
	for rows.Next() {
		var w WorkspaceRecord
		var plan, kind string
		var wm int
		if err := rows.Scan(&w.ID, &w.Name, &w.Slug, &kind, &plan, &w.MyRole, &w.MemberCount, &w.MonthlyRenderLimit, &w.MaxCustomTemplates, &w.MaxBatchSize, &w.MaxAPIKeys, &w.RPMLimit, &w.AIMonthlyLimit, &wm, &w.WatermarkText, &w.WatermarkOpacity, &w.WatermarkAngle, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		w.Kind = normalizeWorkspaceKind(kind, w.ID)
		w.Plan = PlanTier(plan)
		w.WatermarkEnabled = wm == 1
		if w.WatermarkOpacity <= 0 {
			w.WatermarkOpacity = 0.14
		}
		if w.WatermarkAngle == 0 {
			w.WatermarkAngle = -24
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) CreateWorkspace(name string, tier PlanTier, ownerUserID string) (*WorkspaceRecord, error) {
	return s.CreateWorkspaceWithKind(name, tier, "personal", ownerUserID)
}

func (s *Store) CreateWorkspaceWithKind(name string, tier PlanTier, kind string, ownerUserID string) (*WorkspaceRecord, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("工作空间名称不能为空")
	}
	if tier == "" {
		tier = PlanFree
	}
	spec := PlanSpecFor(tier)
	id := NewID("ws")
	slug := strings.ToLower(id)
	normKind := normalizeWorkspaceKind(kind, id)
	now := nowUTC()
	wm := 0
	if spec.WatermarkEnabled {
		wm = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO ig_workspace (id, name, slug, kind, plan, monthly_render_limit, max_custom_templates, max_batch_size, max_api_keys, rpm_limit, ai_monthly_limit, watermark_enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, name, slug, normKind, string(spec.Tier),
		spec.MonthlyRenderLimit, spec.MaxCustomTemplates, spec.MaxBatchSize, spec.MaxAPIKeys,
		spec.RPMLimit, spec.AIMonthlyLimit, wm, now, now,
	)
	if err != nil {
		return nil, err
	}
	if ownerUserID != "" {
		_, _ = s.db.Exec(
			s.insertIgnorePrefix()+` ig_workspace_member (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`,
			id, ownerUserID, now,
		)
	}
	ws, err := s.GetWorkspace(id)
	if err == nil && ownerUserID != "" {
		ws.MyRole = "owner"
	}
	return ws, err
}

func (s *Store) UpdateWorkspacePlan(workspaceID string, tier PlanTier) (*WorkspaceRecord, error) {
	spec := PlanSpecFor(tier)
	wm := 0
	if spec.WatermarkEnabled {
		wm = 1
	}
	_, err := s.db.Exec(
		`UPDATE ig_workspace SET plan=?, monthly_render_limit=?, max_custom_templates=?, max_batch_size=?, max_api_keys=?, rpm_limit=?, ai_monthly_limit=?, watermark_enabled=?, updated_at=?
		 WHERE id=?`,
		string(spec.Tier), spec.MonthlyRenderLimit, spec.MaxCustomTemplates, spec.MaxBatchSize, spec.MaxAPIKeys,
		spec.RPMLimit, spec.AIMonthlyLimit, wm, nowUTC(), workspaceID,
	)
	if err != nil {
		return nil, err
	}
	return s.GetWorkspace(workspaceID)
}

// ---- Users & Auth ----

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk := derivePasswordKey(password, salt)
	return hex.EncodeToString(salt) + ":" + hex.EncodeToString(dk), nil
}

func verifyPassword(password, stored string) bool {
	parts := strings.Split(stored, ":")
	if len(parts) != 2 {
		return false
	}
	salt, err := hex.DecodeString(parts[0])
	if err != nil {
		return false
	}
	want, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	got := derivePasswordKey(password, salt)
	return subtle.ConstantTimeCompare(got, want) == 1
}

func derivePasswordKey(password string, salt []byte) []byte {
	mac := hmac.New(sha256.New, salt)
	mac.Write([]byte(password))
	dk := mac.Sum(nil)
	for i := 0; i < 12000; i++ {
		mac.Reset()
		mac.Write(dk)
		mac.Write(salt)
		dk = mac.Sum(dk[:0])
	}
	return dk
}

func (s *Store) RegisterUser(email, displayName, password, workspaceName string) (*UserRecord, *WorkspaceRecord, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	displayName = strings.TrimSpace(displayName)
	if !strings.Contains(email, "@") || len(email) < 5 {
		return nil, nil, "", errors.New("请输入有效的邮箱地址")
	}
	if len(password) < 6 {
		return nil, nil, "", errors.New("密码长度至少为 6 位")
	}
	if displayName == "" {
		displayName = strings.Split(email, "@")[0]
	}
	if strings.TrimSpace(workspaceName) == "" {
		workspaceName = displayName + " 的工作空间"
	}

	pwHash, err := hashPassword(password)
	if err != nil {
		return nil, nil, "", err
	}
	uid := NewID("usr")
	now := nowUTC()
	// gateway_key_enc is TEXT NOT NULL without a default on MySQL (TEXT columns cannot carry one),
	// so strict-mode MySQL rejects the insert unless it is given explicitly.
	_, err = s.db.Exec(
		`INSERT INTO ig_user (id, email, display_name, password_hash, gateway_key_enc, created_at, updated_at) VALUES (?, ?, ?, ?, '', ?, ?)`,
		uid, email, displayName, pwHash, now, now,
	)
	if err != nil {
		if isDuplicateKeyErr(err) {
			return nil, nil, "", errors.New("该邮箱已注册，请直接登录")
		}
		return nil, nil, "", err
	}

	ws, err := s.CreateWorkspace(workspaceName, PlanFree, uid)
	if err != nil {
		return nil, nil, "", err
	}
	user := &UserRecord{ID: uid, Name: displayName, Email: email, DisplayName: displayName, CreatedAt: now}
	tok := s.SignSessionToken(uid, email, ws.ID)
	return user, ws, tok, nil
}

func (s *Store) AuthenticateUser(email, password string) (*UserRecord, []WorkspaceRecord, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var u UserRecord
	var pwHash string
	err := s.db.QueryRow(
		`SELECT id, email, display_name, avatar_url, mobile_masked, external_provider, gateway_key_last4, password_hash, created_at FROM ig_user WHERE email = ?`, email,
	).Scan(&u.ID, &u.Email, &u.DisplayName, &u.AvatarURL, &u.MobileMasked, &u.Provider, &u.KeyLast4, &pwHash, &u.CreatedAt)
	if err != nil {
		return nil, nil, "", errors.New("邮箱或密码错误")
	}
	u.Name = u.DisplayName
	if !verifyPassword(password, pwHash) {
		return nil, nil, "", errors.New("邮箱或密码错误")
	}
	workspaces, err := s.ListWorkspaces(u.ID)
	if err != nil {
		return nil, nil, "", err
	}
	wsID := DefaultWorkspaceID
	if len(workspaces) > 0 {
		wsID = workspaces[0].ID
	}
	tok := s.SignSessionToken(u.ID, u.Email, wsID)
	return &u, workspaces, tok, nil
}

func (s *Store) GetUser(id string) (*UserRecord, error) {
	var u UserRecord
	err := s.db.QueryRow(
		`SELECT id, email, display_name, avatar_url, mobile_masked, external_provider, gateway_key_last4, created_at FROM ig_user WHERE id = ?`, id,
	).Scan(&u.ID, &u.Email, &u.DisplayName, &u.AvatarURL, &u.MobileMasked, &u.Provider, &u.KeyLast4, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	u.Name = u.DisplayName
	return &u, nil
}

func (s *Store) UpsertSSOUser(in SSOUserProfile) (*UserRecord, *WorkspaceRecord, string, error) {
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	subject := strings.TrimSpace(in.Subject)
	if provider == "" || subject == "" {
		return nil, nil, "", errors.New("SSO 身份缺少 provider 或 subject")
	}
	nickname := strings.TrimSpace(in.Nickname)
	if nickname == "" {
		if strings.TrimSpace(in.MobileMasked) != "" {
			nickname = strings.TrimSpace(in.MobileMasked)
		} else {
			nickname = "Tokeny 用户 " + subject
		}
	}
	keyLast4 := strings.TrimSpace(in.KeyLast4)
	if keyLast4 == "" && len(in.GatewayAPIKey) >= 4 {
		keyLast4 = in.GatewayAPIKey[len(in.GatewayAPIKey)-4:]
	}
	var keyEnc string
	if strings.TrimSpace(in.GatewayAPIKey) != "" {
		enc, err := s.encryptMaster([]byte(strings.TrimSpace(in.GatewayAPIKey)))
		if err != nil {
			return nil, nil, "", fmt.Errorf("encrypt gateway key: %w", err)
		}
		keyEnc = enc
	}

	now := nowUTC()
	var uid string
	err := s.db.QueryRow(
		`SELECT id FROM ig_user WHERE external_provider = ? AND external_subject = ?`,
		provider, subject,
	).Scan(&uid)

	if err == sql.ErrNoRows {
		uid = NewID("usr")
		email := strings.ToLower(strings.TrimSpace(in.Email))
		if email == "" {
			email = fmt.Sprintf("%s_%s@sso.tokeny-ai.local", provider, subject)
		}
		_, err = s.db.Exec(
			`INSERT INTO ig_user (id, email, display_name, password_hash, avatar_url, mobile_masked, external_provider, external_subject, gateway_key_enc, gateway_key_last4, gateway_base_url, recharge_url, created_at, updated_at)
			 VALUES (?, ?, ?, '!sso_only!', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			uid, email, nickname, strings.TrimSpace(in.AvatarURL), strings.TrimSpace(in.MobileMasked),
			provider, subject, keyEnc, keyLast4, strings.TrimSpace(in.GatewayBaseURL), strings.TrimSpace(in.RechargeURL),
			now, now,
		)
		if isDuplicateKeyErr(err) {
			// Concurrent first-login race across K8s pods: recover existing uid and update
			if qerr := s.db.QueryRow(
				`SELECT id FROM ig_user WHERE external_provider = ? AND external_subject = ?`,
				provider, subject,
			).Scan(&uid); qerr == nil && uid != "" {
				err = nil
			}
		}
		if err != nil {
			return nil, nil, "", err
		}
	} else if err != nil {
		return nil, nil, "", err
	}
	if uid != "" {
		if keyEnc != "" {
			_, err = s.db.Exec(
				`UPDATE ig_user SET display_name=?, avatar_url=?, mobile_masked=?, gateway_key_enc=?, gateway_key_last4=?, gateway_base_url=?, recharge_url=?, updated_at=? WHERE id=?`,
				nickname, strings.TrimSpace(in.AvatarURL), strings.TrimSpace(in.MobileMasked),
				keyEnc, keyLast4, strings.TrimSpace(in.GatewayBaseURL), strings.TrimSpace(in.RechargeURL),
				now, uid,
			)
		} else {
			_, err = s.db.Exec(
				`UPDATE ig_user SET display_name=?, avatar_url=?, mobile_masked=?, gateway_base_url=?, recharge_url=?, updated_at=? WHERE id=?`,
				nickname, strings.TrimSpace(in.AvatarURL), strings.TrimSpace(in.MobileMasked),
				strings.TrimSpace(in.GatewayBaseURL), strings.TrimSpace(in.RechargeURL),
				now, uid,
			)
		}
		if err != nil {
			return nil, nil, "", err
		}
	}

	// Ensure personal workspace ws_u_<id> with generous free report/PDF/Excel quota (PlanPro, zero watermark)
	workspaces, err := s.ListWorkspaces(uid)
	if err != nil {
		return nil, nil, "", err
	}
	var ws *WorkspaceRecord
	for i := range workspaces {
		if workspaces[i].ID != DefaultWorkspaceID {
			ws = &workspaces[i]
			break
		}
	}
	if ws == nil {
		wsID := "ws_u_" + strings.TrimPrefix(uid, "usr_")
		wsName := nickname + " 的工作台"
		_, err = s.db.Exec(
			s.insertIgnorePrefix()+` ig_workspace (id, name, slug, plan, monthly_render_limit, max_custom_templates, max_batch_size, max_api_keys, rpm_limit, ai_monthly_limit, watermark_enabled, created_at, updated_at)
			 VALUES (?, ?, ?, ?, 10000000, 10000, 5000, 50, 1000, 10000000, 0, ?, ?)`,
			wsID, wsName, strings.ToLower(wsID), string(PlanPro), now, now,
		)
		if err != nil {
			return nil, nil, "", err
		}
		_, err = s.db.Exec(
			s.insertIgnorePrefix()+` ig_workspace_member (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`,
			wsID, uid, now,
		)
		if err != nil {
			return nil, nil, "", err
		}
		ws, err = s.GetWorkspace(wsID)
		if err != nil {
			return nil, nil, "", err
		}
	}

	u, err := s.GetUser(uid)
	if err != nil {
		return nil, nil, "", err
	}
	tok := s.SignSessionToken(u.ID, u.Email, ws.ID)
	return u, ws, tok, nil
}

func (s *Store) GetUserGatewayCredentials(userID string) (*UserGatewayCredentials, error) {
	var enc, last4, baseURL, rechargeURL string
	err := s.db.QueryRow(
		`SELECT gateway_key_enc, gateway_key_last4, gateway_base_url, recharge_url FROM ig_user WHERE id = ?`, userID,
	).Scan(&enc, &last4, &baseURL, &rechargeURL)
	if err != nil {
		return nil, err
	}
	var apiKey string
	if strings.TrimSpace(enc) != "" {
		plain, err := s.decryptMaster(enc)
		if err != nil {
			return nil, fmt.Errorf("decrypt gateway key: %w", err)
		}
		apiKey = string(plain)
	}
	return &UserGatewayCredentials{
		APIKey:         apiKey,
		KeyLast4:       last4,
		GatewayBaseURL: baseURL,
		RechargeURL:    rechargeURL,
	}, nil
}

// CountOwnedWorkspaces counts workspaces on the given plan where userID is the owner.
func (s *Store) CountOwnedWorkspaces(userID string, tier PlanTier) (int, error) {
	var cnt int
	err := s.db.QueryRow(
		`SELECT COUNT(1) FROM ig_workspace w INNER JOIN ig_workspace_member m ON m.workspace_id = w.id
		 WHERE m.user_id = ? AND m.role = 'owner' AND w.plan = ?`, userID, string(tier),
	).Scan(&cnt)
	return cnt, err
}

// IsWorkspaceMember reports real membership; callers decide whether the shared default workspace
// is open to everyone (self-hosted) or not (SaaS).
func (s *Store) IsWorkspaceMember(workspaceID, userID string) bool {
	var cnt int
	_ = s.db.QueryRow(`SELECT COUNT(1) FROM ig_workspace_member WHERE workspace_id = ? AND user_id = ?`, workspaceID, userID).Scan(&cnt)
	return cnt > 0
}

func (s *Store) SignSessionToken(userID, email, workspaceID string) string {
	claims := SessionClaims{
		UserID:      userID,
		Email:       email,
		WorkspaceID: workspaceID,
		Exp:         time.Now().Add(7 * 24 * time.Hour).Unix(),
		ID:          NewID("ses"),
	}
	raw, _ := json.Marshal(claims)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("ig_sess_v1." + payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig
}

// parseSessionToken checks signature and expiry only.
func (s *Store) parseSessionToken(token string) (*SessionClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, errors.New("invalid session token")
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("ig_sess_v1." + parts[0]))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(want), []byte(parts[1])) != 1 {
		return nil, errors.New("invalid session signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	var claims SessionClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, err
	}
	if time.Now().Unix() > claims.Exp {
		return nil, errors.New("session expired")
	}
	return &claims, nil
}

// VerifySessionToken accepts a validly signed, unexpired session that has not been logged out.
func (s *Store) VerifySessionToken(token string) (*SessionClaims, error) {
	claims, err := s.parseSessionToken(token)
	if err != nil {
		return nil, err
	}
	var revoked int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM ig_session_revoked WHERE token_hash = ?`, hashAPIKey(token)).Scan(&revoked); err != nil {
		return nil, fmt.Errorf("check session revocation: %w", err)
	}
	if revoked > 0 {
		return nil, errors.New("session revoked")
	}
	return claims, nil
}

// RevokeSessionToken makes a session token unusable until its natural expiry (logout). Tokens that
// are invalid or already expired need no record. Expired revocations are pruned on the way.
func (s *Store) RevokeSessionToken(token string) error {
	claims, err := s.parseSessionToken(token)
	if err != nil {
		return nil
	}
	if _, err := s.db.Exec(s.insertIgnorePrefix()+` ig_session_revoked (token_hash, expires_at) VALUES (?, ?)`,
		hashAPIKey(token), claims.Exp); err != nil {
		return err
	}
	_, _ = s.db.Exec(`DELETE FROM ig_session_revoked WHERE expires_at < ?`, time.Now().Unix())
	return nil
}

// ---- API Keys ----

func hashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateAPIKey(workspaceID, name, scopes string) (*APIKeyRecord, string, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "默认生产密钥"
	}
	if strings.TrimSpace(scopes) == "" {
		scopes = "render,template,ai"
	}
	ws, err := s.GetWorkspace(workspaceID)
	if err != nil {
		return nil, "", err
	}
	var activeCnt int
	_ = s.db.QueryRow(`SELECT COUNT(1) FROM ig_api_key WHERE workspace_id = ? AND status = 'active'`, workspaceID).Scan(&activeCnt)
	if activeCnt >= ws.MaxAPIKeys {
		return nil, "", fmt.Errorf("当前套餐（%s）最多支持 %d 个有效 API Key，请先吊销旧密钥或升级套餐", ws.Plan, ws.MaxAPIKeys)
	}

	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, "", err
	}
	rawKey := "ig_live_" + hex.EncodeToString(buf)
	prefix := rawKey[:16] + "..."
	id := NewID("key")
	now := nowUTC()
	_, err = s.db.Exec(
		`INSERT INTO ig_api_key (id, workspace_id, name, key_prefix, key_hash, scopes, status, last_used_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, 'active', '', ?)`,
		id, workspaceID, name, prefix, hashAPIKey(rawKey), scopes, now,
	)
	if err != nil {
		return nil, "", err
	}
	rec := &APIKeyRecord{
		ID:          id,
		WorkspaceID: workspaceID,
		Name:        name,
		KeyPrefix:   prefix,
		Scopes:      scopes,
		Status:      "active",
		CreatedAt:   now,
	}
	return rec, rawKey, nil
}

func (s *Store) ListAPIKeys(workspaceID string) ([]APIKeyRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	rows, err := s.db.Query(
		`SELECT id, workspace_id, name, key_prefix, scopes, status, last_used_at, created_at
		 FROM ig_api_key WHERE workspace_id = ? ORDER BY created_at DESC`, workspaceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIKeyRecord{}
	for rows.Next() {
		var r APIKeyRecord
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.Name, &r.KeyPrefix, &r.Scopes, &r.Status, &r.LastUsedAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) RevokeAPIKey(workspaceID, keyID string) error {
	_, err := s.db.Exec(`UPDATE ig_api_key SET status = 'revoked' WHERE id = ? AND workspace_id = ?`, keyID, workspaceID)
	return err
}

func (s *Store) VerifyAPIKey(rawKey string) (*APIKeyRecord, *WorkspaceRecord, error) {
	if !strings.HasPrefix(rawKey, "ig_live_") {
		return nil, nil, errors.New("invalid api key format")
	}
	var k APIKeyRecord
	err := s.db.QueryRow(
		`SELECT id, workspace_id, name, key_prefix, scopes, status, last_used_at, created_at
		 FROM ig_api_key WHERE key_hash = ? AND status = 'active'`, hashAPIKey(rawKey),
	).Scan(&k.ID, &k.WorkspaceID, &k.Name, &k.KeyPrefix, &k.Scopes, &k.Status, &k.LastUsedAt, &k.CreatedAt)
	if err != nil {
		return nil, nil, errors.New("API Key 无效或已吊销")
	}
	_, _ = s.db.Exec(`UPDATE ig_api_key SET last_used_at = ? WHERE id = ?`, nowUTC(), k.ID)
	ws, err := s.GetWorkspace(k.WorkspaceID)
	if err != nil {
		return nil, nil, err
	}
	return &k, ws, nil
}

// ---- Usage Metering ----

func currentMonthKey() string {
	return time.Now().UTC().Format("2006-01")
}

func (s *Store) GetUsageSummary(workspaceID string) (*UsageSummary, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	month := currentMonthKey()
	u := &UsageSummary{
		WorkspaceID: workspaceID,
		Month:       month,
		UpdatedAt:   nowUTC(),
	}
	_ = s.db.QueryRow(
		`SELECT render_count, pages_count, ai_calls, batch_jobs, updated_at FROM ig_usage_monthly WHERE workspace_id = ? AND month = ?`,
		workspaceID, month,
	).Scan(&u.RenderCount, &u.PagesCount, &u.AICalls, &u.BatchJobs, &u.UpdatedAt)

	_ = s.db.QueryRow(
		`SELECT COUNT(1) FROM ig_template WHERE workspace_id = ? AND is_builtin = 0`, workspaceID,
	).Scan(&u.CustomTemplates)
	_ = s.db.QueryRow(
		`SELECT COUNT(1) FROM ig_api_key WHERE workspace_id = ? AND status = 'active'`, workspaceID,
	).Scan(&u.ActiveAPIKeys)

	return u, nil
}

func (s *Store) IncrementUsage(workspaceID string, renders, pages, aiCalls, batchJobs int) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	month := currentMonthKey()
	now := nowUTC()
	if s.isMySQL() {
		_, _ = s.db.Exec(
			`INSERT INTO ig_usage_monthly (workspace_id, month, render_count, pages_count, ai_calls, batch_jobs, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)
			 ON DUPLICATE KEY UPDATE
			   render_count = render_count + VALUES(render_count),
			   pages_count = pages_count + VALUES(pages_count),
			   ai_calls = ai_calls + VALUES(ai_calls),
			   batch_jobs = batch_jobs + VALUES(batch_jobs),
			   updated_at = VALUES(updated_at)`,
			workspaceID, month, renders, pages, aiCalls, batchJobs, now,
		)
		return
	}
	_, _ = s.db.Exec(
		`INSERT INTO ig_usage_monthly (workspace_id, month, render_count, pages_count, ai_calls, batch_jobs, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(workspace_id, month) DO UPDATE SET
		   render_count = render_count + excluded.render_count,
		   pages_count = pages_count + excluded.pages_count,
		   ai_calls = ai_calls + excluded.ai_calls,
		   batch_jobs = batch_jobs + excluded.batch_jobs,
		   updated_at = excluded.updated_at`,
		workspaceID, month, renders, pages, aiCalls, batchJobs, now,
	)
}

// ---- Workspace-Scoped Core Queries ----

func (s *Store) ListTemplatesForWorkspace(workspaceID, mode string) ([]TemplateRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	q := `SELECT id, name, description, mode, paper, is_builtin, version, created_at, updated_at
	      FROM ig_template WHERE (workspace_id = ? OR is_builtin = 1)`
	args := []any{workspaceID}
	if mode != "" {
		q += ` AND mode = ?`
		args = append(args, mode)
	}
	q += ` ORDER BY is_builtin DESC, updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateRecord{}
	for rows.Next() {
		var r TemplateRecord
		var builtin int
		if err := rows.Scan(&r.ID, &r.Name, &r.Description, &r.Mode, &r.Paper, &builtin, &r.Version, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.IsBuiltin = builtin == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetTemplateForWorkspace(workspaceID, id string) (*TemplateRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	var r TemplateRecord
	var builtin int
	var defStr string
	err := s.db.QueryRow(
		`SELECT id, name, description, mode, paper, is_builtin, version, definition_json, created_at, updated_at
		 FROM ig_template WHERE id = ? AND (workspace_id = ? OR is_builtin = 1)`, id, workspaceID,
	).Scan(&r.ID, &r.Name, &r.Description, &r.Mode, &r.Paper, &builtin, &r.Version, &defStr, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, err
	}
	r.IsBuiltin = builtin == 1
	r.Definition = json.RawMessage(defStr)
	return &r, nil
}

func (s *Store) SaveTemplateForWorkspace(workspaceID, id string, tpl *schema.Template, isBuiltin bool) (*TemplateRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	raw, err := json.Marshal(tpl)
	if err != nil {
		return nil, err
	}
	now := nowUTC()
	if id == "" {
		id = NewID("tpl")
	}
	builtinInt := 0
	if isBuiltin {
		builtinInt = 1
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	lockClause := ""
	if s.isMySQL() {
		lockClause = " FOR UPDATE"
	}

	var existingWS string
	var existingBuiltin int
	var existingVer int
	qErr := tx.QueryRow(
		`SELECT workspace_id, is_builtin, version FROM ig_template WHERE id = ?`+lockClause,
		id,
	).Scan(&existingWS, &existingBuiltin, &existingVer)

	switch {
	case qErr == sql.ErrNoRows:
		if _, err := tx.Exec(
			`INSERT INTO ig_template (id, workspace_id, name, description, mode, paper, is_builtin, version, definition_json, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`,
			id, workspaceID, tpl.Name, tpl.Description, string(tpl.Mode), string(tpl.PageSetup.Paper), builtinInt, string(raw), now, now,
		); err != nil {
			if isBuiltin && isDuplicateKeyErr(err) {
				_ = tx.Rollback()
				return s.GetTemplateForWorkspace(workspaceID, id)
			}
			return nil, err
		}
		if _, err := tx.Exec(
			`INSERT INTO ig_template_version (id, template_id, version, definition_json, created_at) VALUES (?, ?, 1, ?, ?)`,
			NewID("ver"), id, string(raw), now,
		); err != nil {
			return nil, err
		}

	case qErr != nil:
		return nil, qErr

	case existingBuiltin == 1 && !isBuiltin:
		// Official samples are shared by every workspace and never change through a user's save:
		// saving one stores a private copy in the saving workspace ("我的报表"). Only seeding
		// (isBuiltin) updates a sample in place.
		id = NewID("tpl")
		if _, err := tx.Exec(
			`INSERT INTO ig_template (id, workspace_id, name, description, mode, paper, is_builtin, version, definition_json, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, 0, 1, ?, ?, ?)`,
			id, workspaceID, tpl.Name, tpl.Description, string(tpl.Mode), string(tpl.PageSetup.Paper), string(raw), now, now,
		); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(
			`INSERT INTO ig_template_version (id, template_id, version, definition_json, created_at) VALUES (?, ?, 1, ?, ?)`,
			NewID("ver"), id, string(raw), now,
		); err != nil {
			return nil, err
		}

	case existingBuiltin == 0 && existingWS != workspaceID:
		return nil, fmt.Errorf("%w: 无权修改其他工作空间的模板", ErrWorkspaceForbidden)

	default:
		nextVer := existingVer + 1
		if _, err := tx.Exec(
			`UPDATE ig_template SET name=?, description=?, mode=?, paper=?, version=?, definition_json=?, updated_at=? WHERE id=? AND workspace_id=?`,
			tpl.Name, tpl.Description, string(tpl.Mode), string(tpl.PageSetup.Paper), nextVer, string(raw), now, id, existingWS,
		); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(
			`INSERT INTO ig_template_version (id, template_id, version, definition_json, created_at) VALUES (?, ?, ?, ?, ?)`,
			NewID("ver"), id, nextVer, string(raw), now,
		); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetTemplateForWorkspace(workspaceID, id)
}

func (s *Store) RestoreTemplateVersionForWorkspace(workspaceID, templateID string, version int) (*TemplateRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	if _, err := s.GetTemplateForWorkspace(workspaceID, templateID); err != nil {
		return nil, fmt.Errorf("%w: 模板不存在或无权访问", ErrWorkspaceForbidden)
	}
	var defStr string
	err := s.db.QueryRow(
		`SELECT definition_json FROM ig_template_version WHERE template_id = ? AND version = ?`,
		templateID, version,
	).Scan(&defStr)
	if err != nil {
		return nil, err
	}
	tpl, err := schema.Parse([]byte(defStr))
	if err != nil {
		return nil, err
	}
	return s.SaveTemplateForWorkspace(workspaceID, templateID, tpl, false)
}

func (s *Store) DeleteTemplateForWorkspace(workspaceID, id string) error {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	res, err := s.db.Exec(`DELETE FROM ig_template WHERE id = ? AND workspace_id = ?`, id, workspaceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	_, err = s.db.Exec(`DELETE FROM ig_template_version WHERE template_id = ?`, id)
	return err
}

func (s *Store) ListDatasourcesForWorkspace(workspaceID string, maskSecrets bool) ([]DatasourceRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	rows, err := s.db.Query(
		`SELECT id, name, type, settings_enc, created_at, updated_at
		 FROM ig_datasource WHERE (workspace_id = ? OR id = ?) ORDER BY updated_at DESC`, workspaceID, DemoDatasourceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DatasourceRecord{}
	for rows.Next() {
		var r DatasourceRecord
		var enc string
		if err := rows.Scan(&r.ID, &r.Name, &r.Type, &enc, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		if plain, err := s.decrypt(enc); err == nil {
			_ = json.Unmarshal(plain, &r.Settings)
		}
		if maskSecrets {
			r.maskSecrets()
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetDatasourceForWorkspace(workspaceID, id string, maskSecrets bool) (*DatasourceRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	var r DatasourceRecord
	var enc string
	err := s.db.QueryRow(
		`SELECT id, name, type, settings_enc, created_at, updated_at
		 FROM ig_datasource WHERE id = ? AND (workspace_id = ? OR id = ?)`, id, workspaceID, DemoDatasourceID,
	).Scan(&r.ID, &r.Name, &r.Type, &enc, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, err
	}
	plain, err := s.decrypt(enc)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(plain, &r.Settings)
	if maskSecrets {
		r.maskSecrets()
	}
	return &r, nil
}

func (s *Store) SaveDatasourceForWorkspace(workspaceID, id, name, dsType string, settings map[string]any) (*DatasourceRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	if id == DemoDatasourceID && workspaceID != DefaultWorkspaceID {
		return nil, errors.New("内置演示数据源不可修改")
	}
	if id == "" {
		id = NewID("ds")
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	enc, err := s.encrypt(raw)
	if err != nil {
		return nil, err
	}
	now := nowUTC()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	lockClause := ""
	if s.isMySQL() {
		lockClause = " FOR UPDATE"
	}
	var existingWS string
	qErr := tx.QueryRow(`SELECT workspace_id FROM ig_datasource WHERE id = ?`+lockClause, id).Scan(&existingWS)
	switch {
	case qErr == sql.ErrNoRows:
		if _, err := tx.Exec(
			`INSERT INTO ig_datasource (id, workspace_id, name, type, settings_enc, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, workspaceID, name, dsType, enc, now, now,
		); err != nil {
			return nil, err
		}
	case qErr != nil:
		return nil, qErr
	case existingWS != workspaceID:
		return nil, fmt.Errorf("%w: 无权修改其他工作空间的数据源", ErrWorkspaceForbidden)
	default:
		if _, err := tx.Exec(
			`UPDATE ig_datasource SET name=?, type=?, settings_enc=?, updated_at=? WHERE id=? AND workspace_id=?`,
			name, dsType, enc, now, id, workspaceID,
		); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetDatasourceForWorkspace(workspaceID, id, true)
}

func (s *Store) DeleteDatasourceForWorkspace(workspaceID, id string) error {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	res, err := s.db.Exec(`DELETE FROM ig_datasource WHERE id = ? AND workspace_id = ?`, id, workspaceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) PutAssetForWorkspace(workspaceID, id, name, contentType string, data []byte) (*AssetRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	if id == "" {
		id = NewID("ast")
	}
	if strings.Contains(id, "/") || strings.Contains(id, "\\") || strings.Contains(id, "..") {
		return nil, fmt.Errorf("invalid asset id")
	}
	now := nowUTC()

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	lockClause := ""
	if s.isMySQL() {
		lockClause = " FOR UPDATE"
	}
	var existingWS string
	qErr := tx.QueryRow(`SELECT workspace_id FROM ig_asset WHERE id = ?`+lockClause, id).Scan(&existingWS)
	switch {
	case qErr == sql.ErrNoRows:
		if s.isMySQL() {
			if _, err := tx.Exec(
				`INSERT INTO ig_asset (id, workspace_id, name, content_type, size_bytes, data_blob, created_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				id, workspaceID, name, contentType, int64(len(data)), data, now,
			); err != nil {
				return nil, err
			}
		} else {
			if err := os.WriteFile(filepath.Join(s.assetDir, id), data, 0644); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(
				`INSERT INTO ig_asset (id, workspace_id, name, content_type, size_bytes, created_at)
				 VALUES (?, ?, ?, ?, ?, ?)`,
				id, workspaceID, name, contentType, int64(len(data)), now,
			); err != nil {
				return nil, err
			}
		}
	case qErr != nil:
		return nil, qErr
	case existingWS != workspaceID:
		return nil, fmt.Errorf("%w: 无权覆盖其他工作空间的资产", ErrWorkspaceForbidden)
	default:
		if s.isMySQL() {
			if _, err := tx.Exec(
				`UPDATE ig_asset SET name=?, content_type=?, size_bytes=?, data_blob=?, created_at=? WHERE id=? AND workspace_id=?`,
				name, contentType, int64(len(data)), data, now, id, workspaceID,
			); err != nil {
				return nil, err
			}
		} else {
			if err := os.WriteFile(filepath.Join(s.assetDir, id), data, 0644); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(
				`UPDATE ig_asset SET name=?, content_type=?, size_bytes=?, created_at=? WHERE id=? AND workspace_id=?`,
				name, contentType, int64(len(data)), now, id, workspaceID,
			); err != nil {
				return nil, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &AssetRecord{ID: id, Name: name, ContentType: contentType, SizeBytes: int64(len(data)), CreatedAt: now}, nil
}

func (s *Store) GetAssetForWorkspace(workspaceID, id string) ([]byte, string, error) {
	if strings.Contains(id, "/") || strings.Contains(id, "\\") || strings.Contains(id, "..") {
		return nil, "", fmt.Errorf("invalid asset id")
	}
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	if s.isMySQL() {
		var ct string
		var blob []byte
		if err := s.db.QueryRow(
			`SELECT content_type, data_blob FROM ig_asset WHERE id = ? AND workspace_id = ?`,
			id, workspaceID,
		).Scan(&ct, &blob); err != nil {
			return nil, "", err
		}
		if len(blob) > 0 {
			return blob, ct, nil
		}
		data, err := os.ReadFile(filepath.Join(s.assetDir, id))
		return data, ct, err
	}
	var ct string
	if err := s.db.QueryRow(
		`SELECT content_type FROM ig_asset WHERE id = ? AND workspace_id = ?`,
		id, workspaceID,
	).Scan(&ct); err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(filepath.Join(s.assetDir, id))
	return data, ct, err
}

func (s *Store) ListAssetsForWorkspace(workspaceID string) ([]AssetRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	rows, err := s.db.Query(
		`SELECT id, name, content_type, size_bytes, created_at FROM ig_asset WHERE workspace_id = ? ORDER BY created_at DESC`,
		workspaceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AssetRecord{}
	for rows.Next() {
		var r AssetRecord
		if err := rows.Scan(&r.ID, &r.Name, &r.ContentType, &r.SizeBytes, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) RecordAuditForWorkspace(workspaceID, templateID, format string, pages int, durationMs int64, err error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	status := "ok"
	errMsg := ""
	if err != nil {
		status = "error"
		errMsg = err.Error()
	}
	_, _ = s.db.Exec(
		`INSERT INTO ig_render_audit (id, workspace_id, template_id, format, pages, duration_ms, status, error_msg, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		NewID("aud"), workspaceID, templateID, format, pages, durationMs, status, errMsg, nowUTC(),
	)
}

func (s *Store) ListRenderAudits(workspaceID string, limit int) ([]RenderAuditRecord, error) {
	if workspaceID == "" {
		workspaceID = DefaultWorkspaceID
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.db.Query(
		`SELECT id, template_id, format, pages, duration_ms, status, error_msg, created_at
		 FROM ig_render_audit WHERE workspace_id = ? ORDER BY created_at DESC LIMIT ?`,
		workspaceID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RenderAuditRecord{}
	for rows.Next() {
		var r RenderAuditRecord
		if err := rows.Scan(&r.ID, &r.TemplateID, &r.Format, &r.Pages, &r.DurationMs, &r.Status, &r.ErrorMsg, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
