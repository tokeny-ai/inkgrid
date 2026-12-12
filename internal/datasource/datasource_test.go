package datasource

import (
	"context"
	"database/sql"
	"net"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/pkg/plugin"
)

func TestReadOnlySQLRejectsDialectLexingBypasses(t *testing.T) {
	cases := []struct {
		dialect, query string
	}{
		// MySQL only treats "-- " as a comment: "--1" is minus minus one, so INTO OUTFILE runs.
		{DialectMySQL, "SELECT 1--1 INTO OUTFILE '/tmp/x'"},
		// MySQL backslash escape keeps the literal open, the scanner closed it early.
		{DialectMySQL, `SELECT 'x\'' INTO OUTFILE '/tmp/p' -- '`},
		// MySQL executes the body of /*! ... */ comments.
		{DialectMySQL, "SELECT 1 /*!50000 INTO OUTFILE '/tmp/x' */"},
		// MySQL '#' comments hide a quote that the scanner took as a string opener.
		{DialectMySQL, "SELECT 1 # '\nINTO OUTFILE '/tmp/x' -- '"},
		// MySQL double-quoted strings hide a single quote.
		{DialectMySQL, `SELECT "'" INTO OUTFILE '/x' -- '"`},
		// PostgreSQL block comments nest.
		{DialectPostgres, "WITH a AS (SELECT 1 /* /* */ ' */ ), b AS (DELETE FROM t RETURNING 1) SELECT 1 -- '"},
		// PostgreSQL dollar-quoted strings hide a single quote.
		{DialectPostgres, "WITH a AS (SELECT $$'$$), b AS (DELETE FROM t RETURNING 1) SELECT 1 -- '"},
		// SELECT ... INTO creates a table on PostgreSQL.
		{DialectPostgres, "SELECT * INTO backup_orders FROM orders"},
		{DialectPostgres, "SELECT pg_read_file('/etc/passwd')"},
		{DialectMySQL, "SELECT LOAD_FILE('/etc/passwd')"},
	}
	for _, c := range cases {
		if err := ValidateReadOnlySQLFor(c.dialect, c.query); err == nil {
			t.Errorf("%s: expected readonly_violation for %q", c.dialect, c.query)
		}
		if err := ValidateReadOnlySQL(c.query); err == nil {
			t.Errorf("dialect-agnostic: expected readonly_violation for %q", c.query)
		}
	}
}

func TestReadOnlySQLAcceptsOrdinaryReports(t *testing.T) {
	ok := []string{
		"SELECT REPLACE(name, '-', '') AS code FROM products",
		"SELECT region, SUM(amount) AS total FROM regional_sales GROUP BY region -- DELETE in comment",
		"WITH t AS (SELECT 'it''s DROP' AS label) SELECT * FROM t WHERE id = :id;",
		"(SELECT 1)",
	}
	for _, q := range ok {
		if err := ValidateReadOnlySQL(q); err != nil {
			t.Errorf("expected %q to pass, got %v", q, err)
		}
	}
}

func TestSQLiteDSNCannotDisableQueryOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "biz.db")
	seed, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Exec(`CREATE TABLE orders (id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	seed.Close()

	m := NewManager()
	db, err := m.openSQL(Config{Type: "sqlite", Settings: map[string]any{"dsn": path + "?_pragma=query_only(0)"}})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO orders (id) VALUES (1)`); err == nil {
		t.Fatal("datasource DSN must not be able to turn off query_only")
	}
}

func TestBlockedIPCoversCloudMetadataAndSpecialRanges(t *testing.T) {
	m := &Manager{}
	for _, raw := range []string{"100.100.100.200", "::ffff:100.100.100.200", "0.1.2.3", "198.18.0.1", "127.0.0.1", "169.254.169.254", "10.0.0.8", "64:ff9b::a00:1"} {
		if !m.isBlockedIP(net.ParseIP(raw)) {
			t.Errorf("expected %s to be blocked", raw)
		}
	}
	for _, raw := range []string{"8.8.8.8", "2400:3200::1"} {
		if m.isBlockedIP(net.ParseIP(raw)) {
			t.Errorf("expected public %s to be allowed", raw)
		}
	}
}

func TestSandboxBlocksPrivateSQLHosts(t *testing.T) {
	m := NewManager()
	m.Sandbox = true
	ctx := context.Background()
	cases := []Config{
		{Type: "mysql", Settings: map[string]any{"dsn": "root:pw@tcp(127.0.0.1:1)/app"}},
		{Type: "postgres", Settings: map[string]any{"dsn": "postgres://u:p@127.0.0.1:1/app?sslmode=disable"}},
	}
	for _, cfg := range cases {
		err := m.Test(ctx, cfg)
		if err == nil || !strings.Contains(err.Error(), "ssrf_blocked") {
			t.Errorf("%s: expected ssrf_blocked, got %v", cfg.Type, err)
		}
	}

	// Connection-string keys that make pgx read server files are rejected in the sandbox.
	err := m.Test(ctx, Config{Type: "postgres", Settings: map[string]any{"dsn": "host=db.example.com servicefile=/app/data/.master_key service=x"}})
	if err == nil || !strings.Contains(err.Error(), "connection_failed") {
		t.Errorf("expected servicefile to be rejected, got %v", err)
	}

	// Plans with private SQL access (enterprise) may still reach internal hosts.
	allowed := Config{Type: "mysql", AllowPrivateNetwork: true, Settings: map[string]any{"dsn": "root:pw@tcp(127.0.0.1:1)/app"}}
	if err := m.Test(ctx, allowed); err != nil && strings.Contains(err.Error(), "ssrf_blocked") {
		t.Errorf("AllowPrivateNetwork must lift the guard, got %v", err)
	}
}

type fakeDriver struct{ rows int }

func (fakeDriver) Type() string                               { return "fake" }
func (fakeDriver) Test(context.Context, map[string]any) error { return nil }
func (fakeDriver) Introspect(context.Context, map[string]any) (*plugin.SchemaInfo, error) {
	return &plugin.SchemaInfo{}, nil
}
func (f fakeDriver) Query(context.Context, map[string]any, string, map[string]any) ([]map[string]any, error) {
	out := make([]map[string]any, f.rows)
	for i := range out {
		out[i] = map[string]any{"i": i}
	}
	return out, nil
}

func TestQueryRowLimitAppliesToEverySourceType(t *testing.T) {
	m := NewManager()
	m.RegisterDriver(fakeDriver{rows: 50})
	ctx := context.Background()

	csv := "id\n" + strings.Repeat("1\n", 50)
	rows, err := m.Query(ctx, Config{Type: "csv", Settings: map[string]any{"csvData": csv}}, "", "", nil, 7)
	if err != nil || len(rows) != 7 {
		t.Fatalf("csv: expected 7 rows, got %d (%v)", len(rows), err)
	}
	rows, err = m.Query(ctx, Config{Type: "fake"}, "", "", nil, 7)
	if err != nil || len(rows) != 7 {
		t.Fatalf("plugin driver: expected 7 rows, got %d (%v)", len(rows), err)
	}

	path := filepath.Join(t.TempDir(), "n.db")
	rows, err = m.Query(ctx, Config{Type: "sqlite", Settings: map[string]any{"path": path}},
		"WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n) SELECT x FROM n", "", nil, 7)
	if err != nil || len(rows) != 7 {
		t.Fatalf("sqlite: expected 7 rows, got %d (%v)", len(rows), err)
	}
}

func TestLimitSQLStripsTrailingCommentsAndSemicolons(t *testing.T) {
	cases := map[string]string{
		"SELECT * FROM orders ORDER BY id -- newest last\n;  ": "SELECT * FROM orders ORDER BY id",
		"SELECT 1; -- note":  "SELECT 1",
		"SELECT 1 /* x */ ;": "SELECT 1",
		"SELECT 1 /* outer /* nested; */ still */;\n-- end": "SELECT 1",
		"SELECT ';' AS semi, $$ -- not a comment $$ AS d;":  "SELECT ';' AS semi, $$ -- not a comment $$ AS d",
		"SELECT \"a;\" FROM t WHERE id = $1 ;":              "SELECT \"a;\" FROM t WHERE id = $1",
	}
	for in, body := range cases {
		got, err := limitSQL(in, 200)
		want := "SELECT * FROM (\n" + body + "\n) AS ig_limited LIMIT 200"
		if err != nil || got != want {
			t.Errorf("limitSQL(%q):\n got %q (%v)\nwant %q", in, got, err, want)
			continue
		}
		if err := ValidateReadOnlySQLFor(DialectPostgres, got); err != nil {
			t.Errorf("wrapped %q must stay a single read-only statement: %v", in, err)
		}
	}
}
