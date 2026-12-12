package datasource

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// SQL dialects understood by the read-only validator. Each dialect lexes comments and quoted text
// the way its server does, so keywords cannot be hidden from the scanner inside text that the
// database executes.
const (
	DialectMySQL    = "mysql"
	DialectPostgres = "postgres"
	DialectSQLite   = "sqlite"
)

// forbiddenSQLWords are statement keywords that write or escape the sandbox, plus server functions
// that read/write server files or reconfigure the session.
var forbiddenSQLWords = map[string]bool{
	"INSERT": true, "UPDATE": true, "DELETE": true, "MERGE": true, "DROP": true, "ALTER": true,
	"TRUNCATE": true, "GRANT": true, "REVOKE": true, "CREATE": true, "EXEC": true, "EXECUTE": true,
	"CALL": true, "INTO": true, "OUTFILE": true, "DUMPFILE": true, "ATTACH": true, "DETACH": true,
	"PRAGMA":    true,
	"LOAD_FILE": true, "LOAD_EXTENSION": true, "READFILE": true, "WRITEFILE": true, "FTS3_TOKENIZER": true,
	"PG_READ_FILE": true, "PG_READ_BINARY_FILE": true, "PG_LS_DIR": true, "PG_STAT_FILE": true,
	"LO_IMPORT": true, "LO_EXPORT": true, "DBLINK": true, "DBLINK_EXEC": true, "SET_CONFIG": true,
	"PG_TERMINATE_BACKEND": true, "PG_CANCEL_BACKEND": true, "PG_RELOAD_CONF": true,
}

var (
	sqlWordRe     = regexp.MustCompile(`[A-Z_]+`)
	dollarQuoteRe = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z0-9_]*)?\$`)
)

func readonlyViolation(msg string) error {
	return fmt.Errorf("inkgrid.datasource.readonly_violation: %s", msg)
}

// ValidateReadOnlySQL enforces the D04 §2 read-only SELECT/WITH sandbox for a query whose target
// dialect is unknown: it must pass under every supported dialect.
func ValidateReadOnlySQL(query string) error {
	for _, d := range []string{DialectMySQL, DialectPostgres, DialectSQLite} {
		if err := ValidateReadOnlySQLFor(d, query); err != nil {
			return err
		}
	}
	return nil
}

// ValidateReadOnlySQLFor enforces the read-only sandbox for one dialect. It is defense in depth:
// queries additionally run inside a read-only transaction.
func ValidateReadOnlySQLFor(dialect, query string) error {
	code, err := sqlCodeOnly(dialect, query)
	if err != nil {
		return readonlyViolation(err.Error())
	}
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return readonlyViolation("SQL 查询不能为空")
	}
	upper := strings.ToUpper(trimmed)
	words := sqlWordRe.FindAllString(upper, -1)
	if len(words) == 0 || (words[0] != "SELECT" && words[0] != "WITH") {
		return readonlyViolation("只允许执行 SELECT 或 WITH 只读查询")
	}
	// Block stacked statements (semicolon followed by anything but whitespace)
	if semi := strings.IndexByte(trimmed, ';'); semi >= 0 && strings.TrimSpace(trimmed[semi+1:]) != "" {
		return readonlyViolation("禁止执行多条 SQL 语句")
	}
	for _, w := range words {
		if forbiddenSQLWords[w] {
			return readonlyViolation("检测到禁止的关键字 " + w)
		}
	}
	return nil
}

func isSQLIdentByte(c byte) bool {
	return c == '_' || c == '$' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}

// sqlSpan classifies a lexed region of a query.
type sqlSpan int

const (
	spanCode    sqlSpan = iota // one byte of executable SQL
	spanQuoted                 // a string literal or quoted identifier
	spanComment                // a line or block comment
)

// scanSQL lexes q per dialect and reports each region in order. Constructs whose meaning depends
// on server settings (backslash escapes, MySQL executable comments) and unterminated
// quotes/comments are rejected instead of guessed.
func scanSQL(dialect, q string, visit func(kind sqlSpan, start, end int)) error {
	i := 0
	for i < len(q) {
		c := q[i]
		start := i
		switch {
		case c == '-' && i+1 < len(q) && q[i+1] == '-' &&
			(dialect != DialectMySQL || i+2 >= len(q) || q[i+2] <= ' '):
			// Line comment. MySQL only treats "-- " (dash dash + whitespace/control) as a comment.
			for i < len(q) && q[i] != '\n' {
				i++
			}
			visit(spanComment, start, i)

		case c == '#' && dialect == DialectMySQL:
			for i < len(q) && q[i] != '\n' {
				i++
			}
			visit(spanComment, start, i)

		case c == '/' && i+1 < len(q) && q[i+1] == '*':
			if dialect == DialectMySQL && (strings.HasPrefix(q[i+2:], "!") || strings.HasPrefix(q[i+2:], "M!")) {
				return errors.New("禁止使用 MySQL 可执行注释 /*! ... */")
			}
			end, err := skipBlockComment(q, i, dialect == DialectPostgres)
			if err != nil {
				return err
			}
			i = end
			visit(spanComment, start, i)

		case c == '\'' || c == '"' || (c == '`' && dialect != DialectPostgres):
			end, err := skipQuoted(q, i, dialect)
			if err != nil {
				return err
			}
			i = end
			visit(spanQuoted, start, i)

		case c == '[' && dialect == DialectSQLite:
			end := strings.IndexByte(q[i+1:], ']')
			if end < 0 {
				return errors.New("SQL 中存在未闭合的 [标识符]")
			}
			i += end + 2
			visit(spanQuoted, start, i)

		case c == '$' && dialect == DialectPostgres && (i == 0 || !isSQLIdentByte(q[i-1])) && dollarQuoteRe.MatchString(q[i:]):
			tag := dollarQuoteRe.FindString(q[i:])
			end := strings.Index(q[i+len(tag):], tag)
			if end < 0 {
				return errors.New("SQL 中存在未闭合的 $$ 字符串")
			}
			i += len(tag) + end + len(tag)
			visit(spanQuoted, start, i)

		default:
			i++
			visit(spanCode, start, i)
		}
	}
	return nil
}

// sqlCodeOnly returns query with comments and quoted text blanked out, lexed per dialect.
func sqlCodeOnly(dialect, q string) (string, error) {
	var sb strings.Builder
	err := scanSQL(dialect, q, func(kind sqlSpan, start, end int) {
		switch kind {
		case spanCode:
			sb.WriteString(q[start:end])
		case spanQuoted:
			sb.WriteString("''")
		case spanComment:
			sb.WriteByte(' ')
		}
	})
	if err != nil {
		return "", err
	}
	return sb.String(), nil
}

// trimSQLTail drops trailing whitespace, comments and statement terminators, so the statement can
// be embedded in a larger one (e.g. a LIMIT wrapper).
func trimSQLTail(dialect, q string) (string, error) {
	end := 0
	err := scanSQL(dialect, q, func(kind sqlSpan, start, stop int) {
		switch kind {
		case spanQuoted:
			end = stop
		case spanCode:
			if c := q[start]; c != ';' && c != ' ' && c != '\t' && c != '\r' && c != '\n' && c != '\f' && c != '\v' {
				end = stop
			}
		}
	})
	if err != nil {
		return "", err
	}
	return q[:end], nil
}

// skipBlockComment returns the index just past the comment opened at q[start:start+2].
// PostgreSQL block comments nest; MySQL and SQLite ones do not.
func skipBlockComment(q string, start int, nested bool) (int, error) {
	depth := 1
	i := start + 2
	for i+1 < len(q) {
		switch {
		case q[i] == '*' && q[i+1] == '/':
			depth--
			i += 2
			if depth == 0 {
				return i, nil
			}
		case nested && q[i] == '/' && q[i+1] == '*':
			depth++
			i += 2
		default:
			i++
		}
	}
	return 0, errors.New("SQL 中存在未闭合的 /* 注释")
}

// skipQuoted returns the index just past the quoted text opened at q[start]. A doubled quote
// character escapes itself in every dialect. Backslashes are rejected on MySQL (escape behaviour
// depends on sql_mode) and PostgreSQL (E-prefixed escape strings), where they could end the literal elsewhere.
func skipQuoted(q string, start int, dialect string) (int, error) {
	quote := q[start]
	for i := start + 1; i < len(q); i++ {
		switch q[i] {
		case '\\':
			if dialect != DialectSQLite {
				return 0, errors.New("引号内不允许使用反斜杠转义，请改用两个连续引号")
			}
		case quote:
			if i+1 < len(q) && q[i+1] == quote {
				i++
				continue
			}
			return i + 1, nil
		}
	}
	return 0, errors.New("SQL 中存在未闭合的引号")
}
