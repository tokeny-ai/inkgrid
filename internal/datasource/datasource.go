package datasource

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"github.com/tokeny-ai/inkgrid/pkg/plugin"
)

const (
	DefaultQueryTimeout = 15 * time.Second
	DefaultMaxRows      = 100000
)

type Config struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Type     string         `json:"type"` // sqlite | mysql | postgres | http | csv
	Settings map[string]any `json:"settings"`
	// AllowPrivateNetwork lifts the loopback/private network guard for this datasource
	// (plans with AllowPrivateSQL, i.e. enterprise private deployments).
	AllowPrivateNetwork bool `json:"-"`
}

type Manager struct {
	customDrivers map[string]plugin.DataSourceDriver
	allowCIDRs    []*net.IPNet
	// Sandbox (cloud SaaS mode) extends the network guard that HTTP datasources always have to
	// MySQL/PostgreSQL connections, so tenants cannot reach loopback, VPC or metadata addresses.
	Sandbox bool
}

func NewManager() *Manager {
	m := &Manager{customDrivers: make(map[string]plugin.DataSourceDriver)}
	if raw := os.Getenv("INKGRID_HTTP_ALLOW_CIDRS"); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if _, ipnet, err := net.ParseCIDR(strings.TrimSpace(part)); err == nil {
				m.allowCIDRs = append(m.allowCIDRs, ipnet)
			}
		}
	}
	return m
}

func (m *Manager) RegisterDriver(d plugin.DataSourceDriver) {
	m.customDrivers[strings.ToLower(d.Type())] = d
}

var namedParamRe = regexp.MustCompile(`:([a-zA-Z_][a-zA-Z0-9_]*)`)

// BindNamedParams rewrites :paramName into driver placeholders (? or $1) safely skipping string literals.
func BindNamedParams(query string, driver string, params map[string]any) (string, []any) {
	var args []any
	var sb strings.Builder
	argIdx := 0
	i := 0
	for i < len(query) {
		if query[i] == '\'' {
			sb.WriteByte(query[i])
			i++
			for i < len(query) {
				sb.WriteByte(query[i])
				if query[i] == '\'' {
					i++
					break
				}
				i++
			}
			continue
		}
		// Avoid PostgreSQL ::cast syntax
		if query[i] == ':' && i+1 < len(query) && query[i+1] == ':' {
			sb.WriteString("::")
			i += 2
			continue
		}
		if query[i] == ':' {
			loc := namedParamRe.FindStringSubmatchIndex(query[i:])
			if len(loc) >= 4 && loc[0] == 0 {
				name := query[i+loc[2] : i+loc[3]]
				argIdx++
				if driver == "postgres" || driver == "pgx" {
					fmt.Fprintf(&sb, "$%d", argIdx)
				} else {
					sb.WriteByte('?')
				}
				args = append(args, params[name])
				i += loc[1]
				continue
			}
		}
		sb.WriteByte(query[i])
		i++
	}
	return sb.String(), args
}

func (m *Manager) Test(ctx context.Context, cfg Config) error {
	if drv, ok := m.customDrivers[strings.ToLower(cfg.Type)]; ok {
		return drv.Test(ctx, cfg.Settings)
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	switch strings.ToLower(cfg.Type) {
	case "sqlite", "mysql", "postgres":
		db, err := m.openSQL(cfg)
		if err != nil {
			return err
		}
		defer db.Close()
		return db.PingContext(ctx)
	case "http":
		rawURL, _ := cfg.Settings["url"].(string)
		if rawURL == "" {
			return fmt.Errorf("inkgrid.datasource.connection_failed: 缺少 url 配置")
		}
		_, err := m.queryHTTP(ctx, cfg, "", nil)
		return err
	case "csv":
		return nil
	default:
		return fmt.Errorf("inkgrid.datasource.unsupported_type: 不支持的数据源类型 %s", cfg.Type)
	}
}

func (m *Manager) Introspect(ctx context.Context, cfg Config) (*plugin.SchemaInfo, error) {
	if drv, ok := m.customDrivers[strings.ToLower(cfg.Type)]; ok {
		return drv.Introspect(ctx, cfg.Settings)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	switch strings.ToLower(cfg.Type) {
	case "sqlite":
		db, err := m.openSQL(cfg)
		if err != nil {
			return nil, err
		}
		defer db.Close()
		rows, err := db.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' ORDER BY name")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		info := &plugin.SchemaInfo{}
		for rows.Next() {
			var tbl string
			if err := rows.Scan(&tbl); err != nil {
				continue
			}
			ti := plugin.TableInfo{Name: tbl}
			crows, err := db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%q)", tbl))
			if err == nil {
				for crows.Next() {
					var cid int
					var name, ctype string
					var notnull, pk int
					var dflt any
					if crows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk) == nil {
						ti.Columns = append(ti.Columns, plugin.ColumnInfo{Name: name, Type: ctype})
					}
				}
				crows.Close()
			}
			info.Tables = append(info.Tables, ti)
		}
		return info, nil
	case "mysql", "postgres":
		db, err := m.openSQL(cfg)
		if err != nil {
			return nil, err
		}
		defer db.Close()
		q := "SELECT table_name, column_name, data_type FROM information_schema.columns WHERE table_schema = 'public' ORDER BY table_name, ordinal_position"
		if strings.ToLower(cfg.Type) == "mysql" {
			q = "SELECT table_name, column_name, data_type FROM information_schema.columns WHERE table_schema = DATABASE() ORDER BY table_name, ordinal_position"
		}
		rows, err := db.QueryContext(ctx, q)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		byTable := map[string]*plugin.TableInfo{}
		var order []string
		for rows.Next() {
			var tbl, col, typ string
			if rows.Scan(&tbl, &col, &typ) == nil {
				ti, ok := byTable[tbl]
				if !ok {
					ti = &plugin.TableInfo{Name: tbl}
					byTable[tbl] = ti
					order = append(order, tbl)
				}
				ti.Columns = append(ti.Columns, plugin.ColumnInfo{Name: col, Type: typ})
			}
		}
		info := &plugin.SchemaInfo{}
		for _, k := range order {
			info.Tables = append(info.Tables, *byTable[k])
		}
		return info, nil
	default:
		return &plugin.SchemaInfo{}, nil
	}
}

// Query runs a read-only dataset query and returns at most limit rows (0 or anything above
// DefaultMaxRows means DefaultMaxRows). SQL sources get the cap pushed to the database so it never
// produces more rows than needed; HTTP, CSV and plugin sources are truncated.
func (m *Manager) Query(ctx context.Context, cfg Config, query string, jsonPath string, params map[string]any, limit int) ([]map[string]any, error) {
	if limit <= 0 || limit > DefaultMaxRows {
		limit = DefaultMaxRows
	}
	if drv, ok := m.customDrivers[strings.ToLower(cfg.Type)]; ok {
		rows, err := drv.Query(ctx, cfg.Settings, query, params)
		return capRows(rows, limit), err
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultQueryTimeout)
	defer cancel()

	switch dialect := strings.ToLower(cfg.Type); dialect {
	case "sqlite", "mysql", "postgres":
		if err := ValidateReadOnlySQLFor(dialect, query); err != nil {
			return nil, err
		}
		db, err := m.openSQL(cfg)
		if err != nil {
			return nil, err
		}
		defer db.Close()

		// The keyword sandbox is backed by the database itself: a read-only transaction rejects
		// writes the validator might not recognise (e.g. side-effecting functions).
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, fmt.Errorf("inkgrid.datasource.connection_failed: %w", err)
		}
		defer func() { _ = tx.Rollback() }()

		rewritten, args := BindNamedParams(query, dialect, params)
		switch dialect {
		case "mysql":
			// Caps top-level SELECTs server-side without rewriting the query (ORDER BY preserved).
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("SET SESSION sql_select_limit = %d", limit)); err != nil {
				return nil, fmt.Errorf("inkgrid.datasource.query_failed: %w", err)
			}
		case "postgres":
			if rewritten, err = limitSQL(rewritten, limit); err != nil {
				return nil, readonlyViolation(err.Error())
			}
		}
		// SQLite runs in-process and stops producing rows as soon as iteration below stops.
		rows, err := tx.QueryContext(ctx, rewritten, args...)
		if err != nil {
			return nil, fmt.Errorf("inkgrid.datasource.query_failed: %w", err)
		}
		defer rows.Close()

		cols, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		var result []map[string]any
		for rows.Next() {
			if len(result) >= limit {
				break
			}
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return nil, err
			}
			rowMap := make(map[string]any, len(cols))
			for i, col := range cols {
				if b, ok := vals[i].([]byte); ok {
					rowMap[col] = string(b)
				} else {
					rowMap[col] = vals[i]
				}
			}
			result = append(result, rowMap)
		}
		return result, rows.Err()

	case "http":
		rows, err := m.queryHTTP(ctx, cfg, jsonPath, params)
		return capRows(rows, limit), err

	case "csv":
		raw, _ := cfg.Settings["csvData"].(string)
		rows, err := ParseCSV(strings.NewReader(raw))
		return capRows(rows, limit), err

	default:
		return nil, fmt.Errorf("inkgrid.datasource.unsupported_type: 不支持的数据源类型 %s", cfg.Type)
	}
}

func capRows(rows []map[string]any, limit int) []map[string]any {
	if len(rows) > limit {
		return rows[:limit]
	}
	return rows
}

// limitSQL wraps a single PostgreSQL statement so the database stops after limit rows. Trailing
// comments and semicolons are removed with the PostgreSQL lexer first, since either would break
// the wrapper ("SELECT 1; -- note" or "SELECT 1 /* x */ ;").
func limitSQL(query string, limit int) (string, error) {
	q, err := trimSQLTail(DialectPostgres, query)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("SELECT * FROM (\n%s\n) AS ig_limited LIMIT %d", q, limit), nil
}

// pgSandboxAllowedKeys are the only PostgreSQL connection-string keys a sandboxed tenant may set;
// keys such as servicefile, passfile, sslkey or sslrootcert make the driver read server files.
var pgSandboxAllowedKeys = []string{
	"host", "port", "user", "password", "dbname", "sslmode", "connect_timeout",
	"application_name", "search_path", "target_session_attrs",
}

// openSQL opens a datasource connection hardened against untrusted settings: SQLite is always
// query_only, MySQL never serves LOAD DATA LOCAL file requests nor runs stacked statements,
// PostgreSQL sessions default to read-only transactions, and in sandbox mode MySQL/PostgreSQL may
// only dial public addresses.
func (m *Manager) openSQL(cfg Config) (*sql.DB, error) {
	dsn, _ := cfg.Settings["dsn"].(string)
	guard := m.Sandbox && !cfg.AllowPrivateNetwork
	switch strings.ToLower(cfg.Type) {
	case "sqlite":
		if dsn == "" {
			dsn, _ = cfg.Settings["path"].(string)
		}
		if dsn == "" {
			return nil, fmt.Errorf("inkgrid.datasource.connection_failed: SQLite 缺少 path/dsn")
		}
		// Appended last so it overrides any query_only pragma the DSN itself carries.
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		return sql.Open("sqlite", dsn+sep+"_pragma=query_only(1)")
	case "mysql":
		mcfg, err := mysql.ParseDSN(dsn)
		if err != nil {
			return nil, fmt.Errorf("inkgrid.datasource.connection_failed: 无效的 MySQL DSN")
		}
		// allowAllFiles lets the (possibly attacker-controlled) server read any local file through
		// a LOAD DATA LOCAL INFILE request, whatever query the client sent.
		mcfg.AllowAllFiles = false
		mcfg.MultiStatements = false
		if guard {
			mcfg.DialFunc = m.guardedDialer(true).DialContext
		}
		conn, err := mysql.NewConnector(mcfg)
		if err != nil {
			return nil, fmt.Errorf("inkgrid.datasource.connection_failed: %w", err)
		}
		return sql.OpenDB(conn), nil
	case "postgres":
		var opts pgx.ParseConfigOptions
		if guard {
			opts.ConnStringAllowedKeys = pgSandboxAllowedKeys
		}
		pcfg, err := pgx.ParseConfigWithOptions(dsn, opts)
		if err != nil {
			return nil, fmt.Errorf("inkgrid.datasource.connection_failed: 无效的 PostgreSQL DSN")
		}
		if pcfg.RuntimeParams == nil {
			pcfg.RuntimeParams = map[string]string{}
		}
		pcfg.RuntimeParams["default_transaction_read_only"] = "on"
		if guard {
			pcfg.DialFunc = m.guardedDialer(true).DialContext
		}
		return stdlib.OpenDB(*pcfg), nil
	default:
		return nil, fmt.Errorf("unsupported sql driver %s", cfg.Type)
	}
}

// guardedDialer only connects over TCP to public addresses (or INKGRID_HTTP_ALLOW_CIDRS). The check
// runs on the resolved IP right before connect, so DNS rebinding cannot slip past it.
func (m *Manager) guardedDialer(enforce bool) *net.Dialer {
	d := &net.Dialer{Timeout: 5 * time.Second}
	if !enforce {
		return d
	}
	d.Control = func(network, address string, _ syscall.RawConn) error {
		if !strings.HasPrefix(network, "tcp") {
			return fmt.Errorf("inkgrid.datasource.ssrf_blocked: 不允许的网络类型 %s", network)
		}
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip := net.ParseIP(host)
		if ip == nil {
			return fmt.Errorf("inkgrid.datasource.ssrf_blocked: 无法解析目标 IP")
		}
		if m.isBlockedIP(ip) {
			return fmt.Errorf("inkgrid.datasource.ssrf_blocked: 禁止访问内网/回环地址 %s", ip.String())
		}
		return nil
	}
	return d
}

// queryHTTP fetches JSON from an HTTP endpoint with strict SSRF protection (D04 §3).
func (m *Manager) queryHTTP(ctx context.Context, cfg Config, jsonPath string, params map[string]any) ([]map[string]any, error) {
	rawURL, _ := cfg.Settings["url"].(string)
	method, _ := cfg.Settings["method"].(string)
	if method == "" {
		method = http.MethodGet
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("inkgrid.datasource.ssrf_blocked: 无效的 HTTP/HTTPS URL")
	}

	dialer := m.guardedDialer(!cfg.AllowPrivateNetwork)

	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{DialContext: dialer.DialContext},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}

	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if headers, ok := cfg.Settings["headers"].(map[string]any); ok {
		for k, v := range headers {
			req.Header.Set(k, fmt.Sprintf("%v", v))
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("inkgrid.datasource.connection_failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("inkgrid.datasource.connection_failed: HTTP %d", resp.StatusCode)
	}

	var raw any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("inkgrid.datasource.invalid_json: %w", err)
	}

	target := extractSimpleJSONPath(raw, jsonPath)
	return normalizeToRows(target), nil
}

// nonPublicNets are special-purpose ranges not covered by net.IP's classification helpers, notably
// 100.64.0.0/10 (carrier-grade NAT, where Alibaba Cloud serves instance metadata at 100.100.100.200).
var nonPublicNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, cidr := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001:db8::/32",
	} {
		_, n, _ := net.ParseCIDR(cidr)
		out = append(out, n)
	}
	return out
}()

func (m *Manager) isBlockedIP(ip net.IP) bool {
	for _, allowed := range m.allowCIDRs {
		if allowed.Contains(ip) {
			return false
		}
	}
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() || ip.IsPrivate() || ip.IsUnspecified() {
		return true
	}
	for _, n := range nonPublicNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func extractSimpleJSONPath(data any, path string) any {
	p := strings.TrimSpace(path)
	p = strings.TrimPrefix(p, "$")
	p = strings.TrimPrefix(p, ".")
	if p == "" {
		return data
	}
	cur := data
	for _, part := range strings.Split(p, ".") {
		if m, ok := cur.(map[string]any); ok {
			cur = m[part]
		} else {
			return nil
		}
	}
	return cur
}

func normalizeToRows(v any) []map[string]any {
	switch x := v.(type) {
	case []any:
		out := make([]map[string]any, 0, len(x))
		for _, item := range x {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	case map[string]any:
		return []map[string]any{x}
	default:
		return nil
	}
}

func ParseCSV(r io.Reader) ([]map[string]any, error) {
	cr := csv.NewReader(r)
	records, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) < 2 {
		return nil, nil
	}
	headers := records[0]
	out := make([]map[string]any, 0, len(records)-1)
	for _, row := range records[1:] {
		m := make(map[string]any, len(headers))
		for i, h := range headers {
			if i < len(row) {
				m[strings.TrimSpace(h)] = row[i]
			}
		}
		out = append(out, m)
	}
	return out, nil
}
