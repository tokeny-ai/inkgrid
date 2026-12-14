package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
)

const (
	DriverSQLite = "sqlite"
	DriverMySQL  = "mysql"
)

// Options configures the InkGrid metadata & multi-tenant store engine.
type Options struct {
	Driver      string // "sqlite" (default standalone) | "mysql" (cloud RDS multi-replica)
	DSN         string // MySQL DSN when Driver == "mysql"
	DataDir     string // Local directory for SQLite file, demo ERP cache, or fallback assets
	SecretKey   string // Optional explicit session/datasource secret (env INKGRID_SECRET_KEY)
	MasterKey   string // Optional explicit SSO gateway master key (env INKGRID_MASTER_KEY)
	RequireKeys bool   // Fail closed on MySQL SaaS/SSO if neither MasterKey nor SecretKey is configured
}

// OpenWithOptions opens either embedded SQLite (default) or MySQL 8.0+ (RDS multi-pod stateless mode).
func OpenWithOptions(opts Options) (*Store, error) {
	driver := strings.ToLower(strings.TrimSpace(opts.Driver))
	if driver == "" {
		driver = DriverSQLite
	}
	if driver != DriverSQLite && driver != DriverMySQL {
		return nil, fmt.Errorf("unsupported database driver %q (expected sqlite or mysql)", driver)
	}

	dataDir := strings.TrimSpace(opts.DataDir)
	if dataDir == "" {
		dataDir = "./data"
	}
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, err
	}
	assetDir := filepath.Join(dataDir, "assets")
	if err := os.MkdirAll(assetDir, 0755); err != nil {
		return nil, err
	}

	secret, masterKey, err := resolveStoreKeys(dataDir, driver, opts)
	if err != nil {
		return nil, err
	}

	var db *sql.DB
	switch driver {
	case DriverSQLite:
		dbPath := filepath.Join(dataDir, "inkgrid.db")
		db, err = sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1) // SQLite single-writer safety
	case DriverMySQL:
		db, err = openMySQLDB(opts.DSN)
		if err != nil {
			return nil, err
		}
	}

	s := &Store{
		db:        db,
		driver:    driver,
		dataDir:   dataDir,
		assetDir:  assetDir,
		secret:    secret,
		masterKey: masterKey,
	}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func deriveSubKey(root []byte, label string) []byte {
	mac := hmac.New(sha256.New, root)
	mac.Write([]byte(label))
	return mac.Sum(nil)
}

func resolveStoreKeys(dataDir, driver string, opts Options) (secret []byte, masterKey []byte, err error) {
	rawMaster := strings.TrimSpace(opts.MasterKey)
	if rawMaster == "" {
		rawMaster = strings.TrimSpace(os.Getenv("INKGRID_MASTER_KEY"))
	}
	rawSecret := strings.TrimSpace(opts.SecretKey)
	if rawSecret == "" {
		rawSecret = strings.TrimSpace(os.Getenv("INKGRID_SECRET_KEY"))
	}

	if driver == DriverMySQL && opts.RequireKeys && rawMaster == "" && rawSecret == "" {
		return nil, nil, errors.New("MySQL 多实例云模式下必须配置 INKGRID_MASTER_KEY（64 位 Hex 或 32 字节 Base64），以确保多副本会话与密钥加解密一致")
	}

	if rawMaster != "" {
		masterKey, err = parse32ByteKey(rawMaster)
		if err != nil {
			return nil, nil, fmt.Errorf("INKGRID_MASTER_KEY: %w", err)
		}
	}
	if rawSecret != "" {
		if parsed, perr := parse32ByteKey(rawSecret); perr == nil {
			secret = parsed
		} else {
			sum := sha256.Sum256([]byte(rawSecret))
			secret = sum[:]
		}
	}

	// Cross-derive when one explicit cluster key is provided so multi-pod deployments stay 100% consistent.
	if masterKey != nil && secret == nil {
		secret = deriveSubKey(masterKey, "inkgrid-session-and-datasource-secret-v1")
	} else if secret != nil && masterKey == nil {
		masterKey = deriveSubKey(secret, "inkgrid-sso-gateway-master-key-v1")
	}

	if secret == nil {
		secret, err = loadOrCreateSecret(dataDir)
		if err != nil {
			return nil, nil, err
		}
	}
	if masterKey == nil {
		masterKey, err = loadOrCreateMasterKey(dataDir)
		if err != nil {
			return nil, nil, err
		}
	}
	return secret, masterKey, nil
}

func openMySQLDB(dsn string) (*sql.DB, error) {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return nil, errors.New("INKGRID_DB_DSN is required when INKGRID_DB_DRIVER=mysql")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid MySQL DSN: %w", err)
	}
	if strings.TrimSpace(cfg.DBName) == "" {
		return nil, errors.New("MySQL DSN must specify a database name (e.g. /inkgrid)")
	}
	cfg.ParseTime = true
	if cfg.Collation == "" {
		cfg.Collation = "utf8mb4_unicode_ci"
	}
	if cfg.Params == nil {
		cfg.Params = make(map[string]string)
	}
	if _, ok := cfg.Params["time_zone"]; !ok {
		cfg.Params["time_zone"] = "'+00:00'"
	}
	if _, ok := cfg.Params["transaction_isolation"]; !ok {
		cfg.Params["transaction_isolation"] = "'READ-COMMITTED'"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.ReadTimeout == 0 {
		cfg.ReadTimeout = 30 * time.Second
	}
	if cfg.WriteTimeout == 0 {
		cfg.WriteTimeout = 30 * time.Second
	}

	connector, err := mysqldriver.NewConnector(cfg)
	if err != nil {
		return nil, fmt.Errorf("build MySQL connector: %w", err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect MySQL failed: %w", err)
	}
	return db, nil
}

func (s *Store) isMySQL() bool {
	return s.driver == DriverMySQL
}

func (s *Store) Driver() string {
	if s.driver == "" {
		return DriverSQLite
	}
	return s.driver
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func isDuplicateKeyErr(err error) bool {
	if err == nil {
		return false
	}
	var merr *mysqldriver.MySQLError
	if errors.As(err, &merr) && merr.Number == 1062 {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "unique") || strings.Contains(low, "duplicate")
}

func (s *Store) insertIgnorePrefix() string {
	if s.isMySQL() {
		return "INSERT IGNORE INTO"
	}
	return "INSERT OR IGNORE INTO"
}

func (s *Store) migrateMySQL() error {
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS ig_workspace (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			slug VARCHAR(128) NOT NULL,
			plan VARCHAR(32) NOT NULL DEFAULT 'free',
			monthly_render_limit INT NOT NULL DEFAULT 500,
			max_custom_templates INT NOT NULL DEFAULT 10,
			max_batch_size INT NOT NULL DEFAULT 20,
			max_api_keys INT NOT NULL DEFAULT 2,
			rpm_limit INT NOT NULL DEFAULT 30,
			ai_monthly_limit INT NOT NULL DEFAULT 20,
			watermark_enabled TINYINT NOT NULL DEFAULT 1,
			created_at VARCHAR(40) NOT NULL,
			updated_at VARCHAR(40) NOT NULL,
			UNIQUE KEY uk_ig_workspace_slug (slug)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_user (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			email VARCHAR(255) NOT NULL,
			display_name VARCHAR(255) NOT NULL,
			password_hash VARCHAR(512) NOT NULL,
			avatar_url VARCHAR(1024) NOT NULL DEFAULT '',
			mobile_masked VARCHAR(64) NOT NULL DEFAULT '',
			external_provider VARCHAR(64) NOT NULL DEFAULT '',
			external_subject VARCHAR(128) NOT NULL DEFAULT '',
			gateway_key_enc TEXT NOT NULL,
			gateway_key_last4 VARCHAR(16) NOT NULL DEFAULT '',
			gateway_base_url VARCHAR(512) NOT NULL DEFAULT '',
			recharge_url VARCHAR(512) NOT NULL DEFAULT '',
			created_at VARCHAR(40) NOT NULL,
			updated_at VARCHAR(40) NOT NULL DEFAULT '',
			ext_identity_slot VARCHAR(196) GENERATED ALWAYS AS (
				IF(external_provider <> '' AND external_subject <> '', CONCAT(external_provider, ':', external_subject), NULL)
			) STORED,
			UNIQUE KEY uk_ig_user_email (email),
			UNIQUE KEY idx_ig_user_ext_identity (ext_identity_slot)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_workspace_member (
			workspace_id VARCHAR(64) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			role VARCHAR(32) NOT NULL DEFAULT 'owner',
			created_at VARCHAR(40) NOT NULL,
			PRIMARY KEY (workspace_id, user_id),
			KEY idx_ig_wm_user (user_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_api_key (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			workspace_id VARCHAR(64) NOT NULL,
			name VARCHAR(255) NOT NULL,
			key_prefix VARCHAR(64) NOT NULL,
			key_hash CHAR(64) NOT NULL,
			scopes VARCHAR(255) NOT NULL DEFAULT 'render,template,ai',
			status VARCHAR(32) NOT NULL DEFAULT 'active',
			last_used_at VARCHAR(40) NOT NULL DEFAULT '',
			created_at VARCHAR(40) NOT NULL,
			UNIQUE KEY uk_ig_api_key_hash (key_hash),
			KEY idx_ig_api_key_ws (workspace_id, status)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_usage_monthly (
			workspace_id VARCHAR(64) NOT NULL,
			month VARCHAR(16) NOT NULL,
			render_count INT NOT NULL DEFAULT 0,
			pages_count INT NOT NULL DEFAULT 0,
			ai_calls INT NOT NULL DEFAULT 0,
			batch_jobs INT NOT NULL DEFAULT 0,
			updated_at VARCHAR(40) NOT NULL,
			PRIMARY KEY (workspace_id, month)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_session_revoked (
			token_hash CHAR(64) NOT NULL PRIMARY KEY,
			expires_at BIGINT NOT NULL,
			KEY idx_ig_session_revoked_exp (expires_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_workspace_invite_link (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			workspace_id VARCHAR(64) NOT NULL,
			token_hash CHAR(64) NOT NULL,
			role VARCHAR(32) NOT NULL DEFAULT 'editor',
			created_by VARCHAR(64) NOT NULL DEFAULT '',
			created_by_name VARCHAR(255) NOT NULL DEFAULT '',
			expires_at BIGINT NOT NULL DEFAULT 0,
			max_uses INT NOT NULL DEFAULT 0,
			use_count INT NOT NULL DEFAULT 0,
			revoked_at BIGINT NOT NULL DEFAULT 0,
			created_at VARCHAR(40) NOT NULL,
			UNIQUE KEY uk_ig_invite_token_hash (token_hash),
			KEY idx_ig_invite_ws (workspace_id, revoked_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_template (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			workspace_id VARCHAR(64) NOT NULL DEFAULT 'ws_default',
			name VARCHAR(255) NOT NULL,
			description TEXT NOT NULL,
			mode VARCHAR(32) NOT NULL,
			paper VARCHAR(64) NOT NULL DEFAULT 'A4',
			is_builtin TINYINT NOT NULL DEFAULT 0,
			version INT NOT NULL DEFAULT 1,
			definition_json LONGTEXT NOT NULL,
			created_at VARCHAR(40) NOT NULL,
			updated_at VARCHAR(40) NOT NULL,
			KEY idx_ig_tpl_ws (workspace_id, is_builtin, updated_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_template_version (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			template_id VARCHAR(64) NOT NULL,
			version INT NOT NULL,
			definition_json LONGTEXT NOT NULL,
			created_at VARCHAR(40) NOT NULL,
			KEY idx_ig_tpl_ver (template_id, version)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_datasource (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			workspace_id VARCHAR(64) NOT NULL DEFAULT 'ws_default',
			name VARCHAR(255) NOT NULL,
			type VARCHAR(32) NOT NULL,
			settings_enc LONGTEXT NOT NULL,
			created_at VARCHAR(40) NOT NULL,
			updated_at VARCHAR(40) NOT NULL,
			KEY idx_ig_ds_ws (workspace_id, updated_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_asset (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			workspace_id VARCHAR(64) NOT NULL DEFAULT 'ws_default',
			name VARCHAR(255) NOT NULL,
			content_type VARCHAR(128) NOT NULL,
			size_bytes BIGINT NOT NULL,
			data_blob LONGBLOB NULL,
			created_at VARCHAR(40) NOT NULL,
			KEY idx_ig_asset_ws (workspace_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_render_audit (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			workspace_id VARCHAR(64) NOT NULL DEFAULT 'ws_default',
			template_id VARCHAR(64) NOT NULL,
			format VARCHAR(32) NOT NULL,
			pages INT NOT NULL,
			duration_ms BIGINT NOT NULL,
			status VARCHAR(32) NOT NULL,
			error_msg TEXT NOT NULL,
			created_at VARCHAR(40) NOT NULL,
			KEY idx_ig_audit_ws (workspace_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,

		`CREATE TABLE IF NOT EXISTS ig_audit_log (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			workspace_id VARCHAR(64) NOT NULL,
			chain_seq BIGINT NOT NULL DEFAULT 0,
			event_type VARCHAR(128) NOT NULL,
			risk_level VARCHAR(16) NOT NULL DEFAULT 'L1',
			actor_id VARCHAR(128) NOT NULL DEFAULT '',
			actor_name VARCHAR(255) NOT NULL DEFAULT '',
			actor_kind VARCHAR(32) NOT NULL DEFAULT 'user',
			target_type VARCHAR(64) NOT NULL DEFAULT '',
			target_id VARCHAR(128) NOT NULL DEFAULT '',
			result VARCHAR(32) NOT NULL DEFAULT 'ok',
			detail TEXT NOT NULL,
			prev_hash CHAR(64) NOT NULL DEFAULT '',
			entry_hash CHAR(64) NOT NULL DEFAULT '',
			created_at VARCHAR(40) NOT NULL,
			KEY idx_ig_audit_log_ws_seq (workspace_id, chain_seq),
			KEY idx_ig_audit_log_ws_evt (workspace_id, event_type)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,
		`CREATE TABLE IF NOT EXISTS ig_oauth_clients (
			client_id VARCHAR(96) NOT NULL PRIMARY KEY,
			client_secret_hash VARCHAR(128) NOT NULL DEFAULT '',
			client_name VARCHAR(255) NOT NULL,
			redirect_uris TEXT NOT NULL,
			grant_types VARCHAR(255) NOT NULL,
			token_endpoint_auth_method VARCHAR(64) NOT NULL DEFAULT 'none',
			scope VARCHAR(512) NOT NULL DEFAULT '',
			created_at_ms BIGINT NOT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,
		`CREATE TABLE IF NOT EXISTS ig_oauth_codes (
			code_hash CHAR(64) NOT NULL PRIMARY KEY,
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
			used_at_ms BIGINT NULL DEFAULT NULL,
			created_at_ms BIGINT NOT NULL,
			KEY idx_ig_oauth_codes_client (client_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,
		`CREATE TABLE IF NOT EXISTS ig_oauth_tokens (
			id VARCHAR(96) NOT NULL PRIMARY KEY,
			family_id VARCHAR(96) NOT NULL,
			client_id VARCHAR(96) NOT NULL,
			tenant_id VARCHAR(96) NOT NULL,
			user_id VARCHAR(96) NOT NULL,
			workspace_id VARCHAR(96) NOT NULL,
			scopes VARCHAR(512) NOT NULL,
			resource VARCHAR(512) NOT NULL DEFAULT '',
			access_token_hash CHAR(64) NOT NULL,
			refresh_token_hash CHAR(64) NOT NULL,
			access_expires_at_ms BIGINT NOT NULL,
			refresh_expires_at_ms BIGINT NOT NULL,
			revoked_at_ms BIGINT NULL DEFAULT NULL,
			created_at_ms BIGINT NOT NULL,
			UNIQUE KEY uk_ig_oauth_access (access_token_hash),
			UNIQUE KEY uk_ig_oauth_refresh (refresh_token_hash),
			KEY idx_ig_oauth_tokens_family (family_id),
			KEY idx_ig_oauth_tokens_user (user_id, revoked_at_ms)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`,
	}

	for _, stmt := range ddl {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("mysql migrate: %w", err)
		}
	}

	// Idempotent forward column checks for pre-existing tables
	if err := s.ensureColumnMySQL("ig_workspace", "kind", "VARCHAR(32) NOT NULL DEFAULT 'personal'"); err != nil {
		return err
	}
	if err := s.ensureColumnMySQL("ig_workspace", "watermark_text", "VARCHAR(255) NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumnMySQL("ig_workspace", "watermark_opacity", "DOUBLE NOT NULL DEFAULT 0.14"); err != nil {
		return err
	}
	if err := s.ensureColumnMySQL("ig_workspace", "watermark_angle", "INT NOT NULL DEFAULT -24"); err != nil {
		return err
	}
	if err := s.ensureColumnMySQL("ig_asset", "data_blob", "LONGBLOB NULL"); err != nil {
		return err
	}

	// Idempotently seed default workspace (race-safe across multiple K8s pods via INSERT IGNORE)
	spec := PlanSpecFor(PlanPro)
	now := nowUTC()
	wm := 0
	if spec.WatermarkEnabled {
		wm = 1
	}
	_, err := s.db.Exec(
		`INSERT IGNORE INTO ig_workspace (id, name, slug, plan, monthly_render_limit, max_custom_templates, max_batch_size, max_api_keys, rpm_limit, ai_monthly_limit, watermark_enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		DefaultWorkspaceID, "默认工作空间（墨格云）", "default", string(spec.Tier),
		spec.MonthlyRenderLimit, spec.MaxCustomTemplates, spec.MaxBatchSize, spec.MaxAPIKeys,
		spec.RPMLimit, spec.AIMonthlyLimit, wm, now, now,
	)
	return err
}

func (s *Store) ensureColumnMySQL(table, column, def string) error {
	var cnt int
	err := s.db.QueryRow(
		`SELECT COUNT(1) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`,
		table, column,
	).Scan(&cnt)
	if err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	_, err = s.db.Exec(fmt.Sprintf("ALTER TABLE `%s` ADD COLUMN `%s` %s", table, column, def))
	if isDuplicateKeyErr(err) || (err != nil && strings.Contains(strings.ToLower(err.Error()), "duplicate column")) {
		return nil
	}
	return err
}
