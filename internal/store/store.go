package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

type Store struct {
	db        *sql.DB
	driver    string
	dataDir   string
	assetDir  string
	secret    []byte // 32-byte AES-256 key (datasources & session HMAC)
	masterKey []byte // 32-byte AES-256-GCM master key (SSO gateway credentials at rest)
	auditMu   sync.Mutex
}

type TemplateRecord struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Mode        schema.Mode     `json:"mode"`
	Paper       string          `json:"paper"`
	IsBuiltin   bool            `json:"isBuiltin"`
	Version     int             `json:"version"`
	Definition  json.RawMessage `json:"definition,omitempty"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
}

type DatasourceRecord struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Type      string         `json:"type"`
	Settings  map[string]any `json:"settings"`
	HasSecret bool           `json:"hasSecret"`
	CreatedAt string         `json:"createdAt"`
	UpdatedAt string         `json:"updatedAt"`
}

type AssetRecord struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
	CreatedAt   string `json:"createdAt"`
}

type RenderAuditRecord struct {
	ID         string `json:"id"`
	TemplateID string `json:"templateId"`
	Format     string `json:"format"`
	Pages      int    `json:"pages"`
	DurationMs int64  `json:"durationMs"`
	Status     string `json:"status"`
	ErrorMsg   string `json:"errorMsg,omitempty"`
	CreatedAt  string `json:"createdAt"`
}

func Open(dataDir string) (*Store, error) {
	return OpenWithOptions(Options{
		Driver:  DriverSQLite,
		DataDir: dataDir,
	})
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) SecretKey() []byte {
	return s.secret
}

func (s *Store) DataDir() string {
	return s.dataDir
}

func parse32ByteKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(raw); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if len(raw) == 32 {
		return []byte(raw), nil
	}
	return nil, fmt.Errorf("invalid 32-byte key format (expected 64-char hex or 32-byte base64)")
}

func loadOrCreateMasterKey(dataDir string) ([]byte, error) {
	if env := strings.TrimSpace(os.Getenv("INKGRID_MASTER_KEY")); env != "" {
		return parse32ByteKey(env)
	}
	keyPath := filepath.Join(dataDir, ".master_key")
	if raw, err := os.ReadFile(keyPath); err == nil {
		if b, err := parse32ByteKey(string(raw)); err == nil {
			return b, nil
		}
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, []byte(hex.EncodeToString(key)), 0600); err != nil {
		return nil, err
	}
	return key, nil
}

func loadOrCreateSecret(dataDir string) ([]byte, error) {
	if env := strings.TrimSpace(os.Getenv("INKGRID_SECRET_KEY")); env != "" {
		if b, err := hex.DecodeString(env); err == nil && len(b) == 32 {
			return b, nil
		}
		key := make([]byte, 32)
		copy(key, []byte(env))
		return key, nil
	}
	keyPath := filepath.Join(dataDir, ".secret.key")
	if raw, err := os.ReadFile(keyPath); err == nil {
		if b, err := hex.DecodeString(strings.TrimSpace(string(raw))); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	_ = os.WriteFile(keyPath, []byte(hex.EncodeToString(key)), 0600)
	return key, nil
}

func (s *Store) migrate() error {
	if s.isMySQL() {
		return s.migrateMySQL()
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS ig_template (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			mode TEXT NOT NULL,
			paper TEXT NOT NULL DEFAULT 'A4',
			is_builtin INTEGER NOT NULL DEFAULT 0,
			version INTEGER NOT NULL DEFAULT 1,
			definition_json TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_template_version (
			id TEXT PRIMARY KEY,
			template_id TEXT NOT NULL,
			version INTEGER NOT NULL,
			definition_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_datasource (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			type TEXT NOT NULL,
			settings_enc TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_asset (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			content_type TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_render_audit (
			id TEXT PRIMARY KEY,
			template_id TEXT NOT NULL,
			format TEXT NOT NULL,
			pages INTEGER NOT NULL,
			duration_ms INTEGER NOT NULL,
			status TEXT NOT NULL,
			error_msg TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_oauth_clients (
			client_id VARCHAR(96) PRIMARY KEY,
			client_secret_hash VARCHAR(128) NOT NULL DEFAULT '',
			client_name VARCHAR(255) NOT NULL,
			redirect_uris TEXT NOT NULL,
			grant_types VARCHAR(255) NOT NULL,
			token_endpoint_auth_method VARCHAR(64) NOT NULL DEFAULT 'none',
			scope VARCHAR(512) NOT NULL DEFAULT '',
			created_at_ms BIGINT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_oauth_codes (
			code_hash VARCHAR(64) PRIMARY KEY,
			client_id VARCHAR(96) NOT NULL,
			tenant_id VARCHAR(96) NOT NULL,
			user_id VARCHAR(96) NOT NULL,
			workspace_id VARCHAR(96) NOT NULL,
			redirect_uri VARCHAR(1024) NOT NULL,
			scopes VARCHAR(512) NOT NULL,
			code_challenge VARCHAR(255) NOT NULL,
			code_challenge_method VARCHAR(16) NOT NULL DEFAULT 'S256',
			resource VARCHAR(512) NOT NULL DEFAULT '',
			expires_at_ms BIGINT NOT NULL,
			used_at_ms BIGINT NULL,
			created_at_ms BIGINT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ig_oauth_tokens (
			id VARCHAR(96) PRIMARY KEY,
			family_id VARCHAR(96) NOT NULL,
			client_id VARCHAR(96) NOT NULL,
			tenant_id VARCHAR(96) NOT NULL,
			user_id VARCHAR(96) NOT NULL,
			workspace_id VARCHAR(96) NOT NULL,
			scopes VARCHAR(512) NOT NULL,
			resource VARCHAR(512) NOT NULL DEFAULT '',
			access_token_hash VARCHAR(64) NOT NULL UNIQUE,
			refresh_token_hash VARCHAR(64) NOT NULL UNIQUE,
			access_expires_at_ms BIGINT NOT NULL,
			refresh_expires_at_ms BIGINT NOT NULL,
			revoked_at_ms BIGINT NULL,
			created_at_ms BIGINT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_ig_oauth_tokens_family ON ig_oauth_tokens (family_id);`,
		`CREATE INDEX IF NOT EXISTS idx_ig_oauth_tokens_user ON ig_oauth_tokens (user_id, revoked_at_ms);`,
	}
	for _, st := range stmts {
		if _, err := s.db.Exec(st); err != nil {
			return err
		}
	}
	return s.migrateSaaS()
}

func (s *Store) DB() *sql.DB { return s.db }

func NewID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(b))
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func encryptWithKey(key, plain []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, plain, nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

func decryptWithKey(key []byte, enc string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, fmt.Errorf("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ct, nil)
}

func (s *Store) encrypt(plain []byte) (string, error) {
	return encryptWithKey(s.secret, plain)
}

func (s *Store) decrypt(enc string) ([]byte, error) {
	return decryptWithKey(s.secret, enc)
}

func (s *Store) encryptMaster(plain []byte) (string, error) {
	return encryptWithKey(s.masterKey, plain)
}

func (s *Store) decryptMaster(enc string) ([]byte, error) {
	return decryptWithKey(s.masterKey, enc)
}

// Templates CRUD
func (s *Store) ListTemplates(mode string) ([]TemplateRecord, error) {
	q := `SELECT id, name, description, mode, paper, is_builtin, version, created_at, updated_at FROM ig_template`
	var args []any
	if mode != "" {
		q += ` WHERE mode = ?`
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

func (s *Store) GetTemplate(id string) (*TemplateRecord, error) {
	var r TemplateRecord
	var builtin int
	var defStr string
	err := s.db.QueryRow(
		`SELECT id, name, description, mode, paper, is_builtin, version, definition_json, created_at, updated_at FROM ig_template WHERE id = ?`, id,
	).Scan(&r.ID, &r.Name, &r.Description, &r.Mode, &r.Paper, &builtin, &r.Version, &defStr, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, err
	}
	r.IsBuiltin = builtin == 1
	r.Definition = json.RawMessage(defStr)
	return &r, nil
}

func (s *Store) SaveTemplate(id string, tpl *schema.Template, isBuiltin bool) (*TemplateRecord, error) {
	raw, err := json.Marshal(tpl)
	if err != nil {
		return nil, err
	}
	now := nowUTC()
	if id == "" {
		id = NewID("tpl")
	}
	existing, err := s.GetTemplate(id)
	builtinInt := 0
	if isBuiltin {
		builtinInt = 1
	}
	if err != nil {
		_, err = s.db.Exec(
			`INSERT INTO ig_template (id, name, description, mode, paper, is_builtin, version, definition_json, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`,
			id, tpl.Name, tpl.Description, string(tpl.Mode), string(tpl.PageSetup.Paper), builtinInt, string(raw), now, now,
		)
		if err != nil {
			if isBuiltin && isDuplicateKeyErr(err) {
				return s.GetTemplate(id)
			}
			return nil, err
		}
		_, _ = s.db.Exec(
			`INSERT INTO ig_template_version (id, template_id, version, definition_json, created_at) VALUES (?, ?, 1, ?, ?)`,
			NewID("ver"), id, string(raw), now,
		)
		return s.GetTemplate(id)
	}

	nextVer := existing.Version + 1
	_, err = s.db.Exec(
		`UPDATE ig_template SET name=?, description=?, mode=?, paper=?, version=?, definition_json=?, updated_at=? WHERE id=?`,
		tpl.Name, tpl.Description, string(tpl.Mode), string(tpl.PageSetup.Paper), nextVer, string(raw), now, id,
	)
	if err != nil {
		return nil, err
	}
	_, _ = s.db.Exec(
		`INSERT INTO ig_template_version (id, template_id, version, definition_json, created_at) VALUES (?, ?, ?, ?, ?)`,
		NewID("ver"), id, nextVer, string(raw), now,
	)
	return s.GetTemplate(id)
}

func (s *Store) DeleteTemplate(id string) error {
	_, err := s.db.Exec(`DELETE FROM ig_template WHERE id = ?`, id)
	return err
}

type TemplateVersionRecord struct {
	ID         string `json:"id"`
	TemplateID string `json:"templateId"`
	Version    int    `json:"version"`
	CreatedAt  string `json:"createdAt"`
}

func (s *Store) HasTemplate(id string) bool {
	var cnt int
	_ = s.db.QueryRow(`SELECT COUNT(1) FROM ig_template WHERE id = ?`, id).Scan(&cnt)
	return cnt > 0
}

// SyncBuiltinMetadata refreshes unmodified (version=1) built-in template title & description on startup.
func (s *Store) SyncBuiltinMetadata(id, name, description string) {
	_, _ = s.db.Exec(
		`UPDATE ig_template SET name = ?, description = ? WHERE id = ? AND is_builtin = 1 AND version = 1`,
		name, description, id,
	)
}

// SyncBuiltinTemplate refreshes read-only official sample templates (is_builtin = 1) with the latest
// schema definition, name, and description on startup.
func (s *Store) SyncBuiltinTemplate(id string, tpl *schema.Template) {
	if tpl == nil {
		return
	}
	tpl.Normalize()
	raw, err := json.Marshal(tpl)
	if err != nil {
		return
	}
	_, _ = s.db.Exec(
		`UPDATE ig_template SET name = ?, description = ?, paper = ?, definition_json = ? WHERE id = ? AND is_builtin = 1`,
		tpl.Name, tpl.Description, string(tpl.PageSetup.Paper), string(raw), id,
	)
	_, _ = s.db.Exec(
		`UPDATE ig_template_version SET definition_json = ? WHERE template_id = ? AND version = 1 AND EXISTS (SELECT 1 FROM ig_template t WHERE t.id = ? AND t.is_builtin = 1)`,
		string(raw), id, id,
	)
}

// SanitizeLegacyTemplateJargon cleans up old developer-oriented showcase labels in previously cloned
// templates and the built-in demo datasource so existing workspaces stay free of internal jargon.
func (s *Store) SanitizeLegacyTemplateJargon() {
	replacements := [][2]string{
		{"各部门满勤率对比（纯 Go 矢量柱状图 · 同步导出 PDF）", "各部门月度满勤率对比 (%)"},
		{"各部门满勤率对比（统计柱状图 · 同步导出 PDF）", "各部门月度满勤率对比 (%)"},
		{"部门考勤与矢量柱状图仪表报表（三斜线表头）", "部门月度考勤统计与满勤率月报"},
		{"部门考勤与矢量柱状图仪表报表", "部门月度考勤统计与满勤率月报"},
		{"由墨格 InkGrid 矢量排版引擎生成", "电子签约存证副本"},
		{"核验本合同文件哈希与签署方", "查验本合同电子存证编号与签署方"},
		{"本期损益核心指标分布（矢量柱状图）", "本期损益核心指标对比"},
		{"月度利润表（含矢量趋势图）", "月度利润表（会企02表）"},
		{"SaaS/产品线月度营收与矢量折线图", "产品线月度营收与增长趋势月报"},
		{"学校期末成绩单（含学科矢量柱状图）", "学校期末学业成绩报告单"},
	}
	for _, pair := range replacements {
		oldTxt, newTxt := pair[0], pair[1]
		likePat := "%" + oldTxt + "%"
		_, _ = s.db.Exec(
			`UPDATE ig_template SET name = REPLACE(name, ?, ?), description = REPLACE(description, ?, ?), definition_json = REPLACE(definition_json, ?, ?) WHERE name LIKE ? OR description LIKE ? OR definition_json LIKE ?`,
			oldTxt, newTxt, oldTxt, newTxt, oldTxt, newTxt, likePat, likePat, likePat,
		)
	}
	_, _ = s.db.Exec(
		`UPDATE ig_datasource SET name = ? WHERE id = ? AND name LIKE '%SQLite%'`,
		"内置演示业务数据（采购与销售）", DemoDatasourceID,
	)

	// Upgrade untouched legacy asymmetric column widths / row heights in previously cloned workspace copies
	// so existing user copies fill the printable page width cleanly without leaving a wide right blank.
	layoutUpgrades := [][2]string{
		{
			`"columns":[{"widthMm":52},{"widthMm":34},{"widthMm":34},{"widthMm":34},{"widthMm":34},{"widthMm":42}]`,
			`"columns":[{"widthMm":62},{"widthMm":40},{"widthMm":40},{"widthMm":40},{"widthMm":40},{"widthMm":51}]`,
		},
		{
			`"rows":[{"heightMm":12,"band":"reportHeader"},{"heightMm":16,"band":"pageHeader"},{"heightMm":9,"band":"detail"},{"heightMm":10,"band":"reportFooter"},{"heightMm":62,"band":"reportFooter"}]`,
			`"rows":[{"heightMm":14,"band":"reportHeader"},{"heightMm":16,"band":"pageHeader"},{"heightMm":10,"band":"detail"},{"heightMm":11,"band":"reportFooter"},{"heightMm":75,"band":"reportFooter"}]`,
		},
		{
			`"columns":[{"widthMm":30},{"widthMm":26},{"widthMm":34},{"widthMm":38},{"widthMm":24}]`,
			`"columns":[{"widthMm":33},{"widthMm":28},{"widthMm":37},{"widthMm":40},{"widthMm":24}]`,
		},
		{
			`"columns":[{"widthMm":52},{"widthMm":42},{"widthMm":42},{"widthMm":52},{"widthMm":42},{"widthMm":42}]`,
			`"columns":[{"widthMm":52.5},{"widthMm":42},{"widthMm":42},{"widthMm":52.5},{"widthMm":42},{"widthMm":42}]`,
		},
		{
			`"columns":[{"widthMm":20},{"widthMm":24},{"widthMm":36},{"widthMm":44},{"widthMm":28},{"widthMm":28},{"widthMm":28},{"widthMm":28},{"widthMm":34}]`,
			`"columns":[{"widthMm":21},{"widthMm":25},{"widthMm":37},{"widthMm":44},{"widthMm":28},{"widthMm":28},{"widthMm":28},{"widthMm":28},{"widthMm":34}]`,
		},
		{
			`"columns":[{"widthMm":12},{"widthMm":28},{"widthMm":74},{"widthMm":30},{"widthMm":24},{"widthMm":24},{"widthMm":18}]`,
			`"columns":[{"widthMm":12},{"widthMm":30},{"widthMm":81},{"widthMm":32},{"widthMm":24},{"widthMm":24},{"widthMm":18}]`,
		},
		{
			`"columns":[{"widthMm":78},{"widthMm":36},{"widthMm":36},{"widthMm":36},{"widthMm":40},{"widthMm":46}]`,
			`"columns":[{"widthMm":81},{"widthMm":36},{"widthMm":36},{"widthMm":36},{"widthMm":41},{"widthMm":47}]`,
		},
	}
	for _, pair := range layoutUpgrades {
		oldJSON, newJSON := pair[0], pair[1]
		likePat := "%" + oldJSON + "%"
		_, _ = s.db.Exec(
			`UPDATE ig_template SET definition_json = REPLACE(definition_json, ?, ?) WHERE definition_json LIKE ?`,
			oldJSON, newJSON, likePat,
		)
		_, _ = s.db.Exec(
			`UPDATE ig_template_version SET definition_json = REPLACE(definition_json, ?, ?) WHERE definition_json LIKE ?`,
			oldJSON, newJSON, likePat,
		)
	}
}

func (s *Store) ListTemplateVersions(templateID string) ([]TemplateVersionRecord, error) {
	rows, err := s.db.Query(`SELECT id, template_id, version, created_at FROM ig_template_version WHERE template_id = ? ORDER BY version DESC LIMIT 30`, templateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateVersionRecord{}
	for rows.Next() {
		var r TemplateVersionRecord
		if err := rows.Scan(&r.ID, &r.TemplateID, &r.Version, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) RestoreTemplateVersion(templateID string, version int) (*TemplateRecord, error) {
	var defStr string
	err := s.db.QueryRow(`SELECT definition_json FROM ig_template_version WHERE template_id = ? AND version = ?`, templateID, version).Scan(&defStr)
	if err != nil {
		return nil, err
	}
	tpl, err := schema.Parse([]byte(defStr))
	if err != nil {
		return nil, err
	}
	return s.SaveTemplate(templateID, tpl, false)
}

func (s *Store) HasAnyTemplates() bool {
	var cnt int
	_ = s.db.QueryRow(`SELECT COUNT(1) FROM ig_template`).Scan(&cnt)
	return cnt > 0
}

// Datasources CRUD (encrypted at rest via AES-256-GCM)
func (s *Store) ListDatasources(maskSecrets bool) ([]DatasourceRecord, error) {
	rows, err := s.db.Query(`SELECT id, name, type, settings_enc, created_at, updated_at FROM ig_datasource ORDER BY updated_at DESC`)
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

func (s *Store) GetDatasource(id string, maskSecrets bool) (*DatasourceRecord, error) {
	var r DatasourceRecord
	var enc string
	err := s.db.QueryRow(`SELECT id, name, type, settings_enc, created_at, updated_at FROM ig_datasource WHERE id = ?`, id).
		Scan(&r.ID, &r.Name, &r.Type, &enc, &r.CreatedAt, &r.UpdatedAt)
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

func (s *Store) SaveDatasource(id, name, dsType string, settings map[string]any) (*DatasourceRecord, error) {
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
	if s.isMySQL() {
		_, err = s.db.Exec(
			`INSERT INTO ig_datasource (id, name, type, settings_enc, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?)
			 ON DUPLICATE KEY UPDATE name=VALUES(name), type=VALUES(type), settings_enc=VALUES(settings_enc), updated_at=VALUES(updated_at)`,
			id, name, dsType, enc, now, now,
		)
	} else {
		_, err = s.db.Exec(
			`INSERT INTO ig_datasource (id, name, type, settings_enc, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET name=excluded.name, type=excluded.type, settings_enc=excluded.settings_enc, updated_at=excluded.updated_at`,
			id, name, dsType, enc, now, now,
		)
	}
	if err != nil {
		return nil, err
	}
	return s.GetDatasource(id, true)
}

func (s *Store) DeleteDatasource(id string) error {
	_, err := s.db.Exec(`DELETE FROM ig_datasource WHERE id = ?`, id)
	return err
}

// SecretMask replaces secret datasource settings in API responses.
const SecretMask = "******"

// DemoDatasourceID is the built-in read-only demo ERP SQLite source, shared with every workspace so
// Pull SQL, introspection and the AI agent work out of the box.
const DemoDatasourceID = "ds_demo_erp"

// maskSecrets prepares a record for clients: credentials are masked, and the built-in demo source
// does not reveal where the server keeps its data directory.
func (r *DatasourceRecord) maskSecrets() {
	r.Settings, r.HasSecret = maskDatasourceSettings(r.Settings)
	if r.ID == DemoDatasourceID {
		for _, k := range []string{"path", "dsn"} {
			if _, ok := r.Settings[k]; ok {
				r.Settings[k] = SecretMask
			}
		}
	}
}

var secretKeyFragments = []string{"pass", "secret", "token", "key", "auth", "credential", "cookie", "signature"}

func isSecretSettingKey(k string) bool {
	low := strings.ToLower(k)
	if low == "dsn" {
		return true
	}
	for _, frag := range secretKeyFragments {
		if strings.Contains(low, frag) {
			return true
		}
	}
	return false
}

// urlCarriesSecret reports URLs with embedded credentials (user:pass@ or secret-named query params).
func urlCarriesSecret(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if _, ok := u.User.Password(); ok {
		return true
	}
	for k := range u.Query() {
		if isSecretSettingKey(k) {
			return true
		}
	}
	return false
}

// maskDatasourceSettings hides credentials before settings leave the server: secret-named keys
// (at any depth, e.g. HTTP "headers": {"Authorization": ...}) and URLs that embed credentials.
func maskDatasourceSettings(in map[string]any) (map[string]any, bool) {
	if in == nil {
		return nil, false
	}
	out := make(map[string]any, len(in))
	hasSecret := false
	for k, v := range in {
		switch x := v.(type) {
		case map[string]any:
			if isSecretSettingKey(k) {
				out[k], hasSecret = SecretMask, true
				continue
			}
			nested, nestedSecret := maskDatasourceSettings(x)
			out[k] = nested
			hasSecret = hasSecret || nestedSecret
		case string:
			if isSecretSettingKey(k) || urlCarriesSecret(x) {
				out[k], hasSecret = SecretMask, true
			} else {
				out[k] = x
			}
		default:
			if isSecretSettingKey(k) {
				out[k], hasSecret = SecretMask, true
			} else {
				out[k] = v
			}
		}
	}
	return out, hasSecret
}

// RestoreMaskedSecrets puts stored values back wherever an update echoes SecretMask, so editing a
// datasource through the API does not overwrite its credentials with the mask.
func RestoreMaskedSecrets(incoming, stored map[string]any) map[string]any {
	if incoming == nil || stored == nil {
		return incoming
	}
	out := make(map[string]any, len(incoming))
	for k, v := range incoming {
		switch x := v.(type) {
		case string:
			if prev, ok := stored[k]; ok && x == SecretMask {
				out[k] = prev
				continue
			}
		case map[string]any:
			if prev, ok := stored[k].(map[string]any); ok {
				out[k] = RestoreMaskedSecrets(x, prev)
				continue
			}
		}
		out[k] = v
	}
	return out
}

// Assets (local disk on SQLite; stateless LONGBLOB in MySQL so multi-Pod K8s needs no shared volume)
func (s *Store) PutAsset(id, name, contentType string, data []byte) (*AssetRecord, error) {
	return s.PutAssetForWorkspace(DefaultWorkspaceID, id, name, contentType, data)
}

func (s *Store) GetAsset(id string) ([]byte, string, error) {
	return s.GetAssetForWorkspace(DefaultWorkspaceID, id)
}

func (s *Store) ListAssets() ([]AssetRecord, error) {
	return s.ListAssetsForWorkspace(DefaultWorkspaceID)
}

// Render Audit
func (s *Store) RecordAudit(templateID, format string, pages int, durationMs int64, err error) {
	status := "ok"
	errMsg := ""
	if err != nil {
		status = "error"
		errMsg = err.Error()
	}
	_, _ = s.db.Exec(
		`INSERT INTO ig_render_audit (id, template_id, format, pages, duration_ms, status, error_msg, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		NewID("aud"), templateID, format, pages, durationMs, status, errMsg, nowUTC(),
	)
}
