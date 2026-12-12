package aitpl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// colName returns the column letters of a 0-based column index ("A", "AB").
func colName(c int) string {
	a1 := schema.CoordToA1(0, c)
	return a1[:len(a1)-1]
}

// parseColName parses column letters ("C", "aa") into a 0-based index.
func parseColName(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z') {
			return 0, false
		}
	}
	_, c, ok := schema.ParseA1(s + "1")
	return c, ok
}

// parseRowName parses a 1-based row number ("3") into a 0-based index.
func parseRowName(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > schema.MaxA1Row {
		return 0, false
	}
	return n - 1, true
}

// area is an inclusive rectangle of grid positions (0-based).
type area struct{ r0, c0, r1, c1 int }

func (a area) contains(r, c int) bool { return r >= a.r0 && r <= a.r1 && c >= a.c0 && c <= a.c1 }

func (a area) intersects(b area) bool {
	return a.r0 <= b.r1 && b.r0 <= a.r1 && a.c0 <= b.c1 && b.c0 <= a.c1
}

func (a area) String() string {
	if a.r0 == a.r1 && a.c0 == a.c1 {
		return schema.CoordToA1(a.r0, a.c0)
	}
	return schema.CoordToA1(a.r0, a.c0) + ":" + schema.CoordToA1(a.r1, a.c1)
}

func cellArea(c *schema.GridCellDef) area {
	return area{c.Row, c.Col, c.Row + max(c.RowSpan, 1) - 1, c.Col + max(c.ColSpan, 1) - 1}
}

// parseArea parses "B3" or "A1:D3" (corners in any order).
func parseArea(s string) (area, bool) {
	a, b, found := strings.Cut(s, ":")
	r0, c0, ok := schema.ParseA1(a)
	if !ok {
		return area{}, false
	}
	if !found {
		return area{r0, c0, r0, c0}, true
	}
	r1, c1, ok := schema.ParseA1(b)
	if !ok {
		return area{}, false
	}
	return area{min(r0, r1), min(c0, c1), max(r0, r1), max(c0, c1)}, true
}

// lineRef is a row ("3", 3) or column ("C") reference in an op; JSON strings and numbers are accepted.
type lineRef string

func (l *lineRef) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*l = lineRef(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("需要行号或列字母，收到 %s", b)
	}
	*l = lineRef(n.String())
	return nil
}

// isIdentStart and isIdentPart mirror the internal/expr lexer.
func isIdentStart(r rune) bool { return unicode.IsLetter(r) || r == '_' || r == '$' }
func isIdentPart(r rune) bool  { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

// rewriteExpr rewrites every bare identifier of an expression (not a member name after '.', not a
// function name before '(') for which fn returns ok. It tokenizes like internal/expr: string
// literals and numbers are skipped, so text inside quotes is never touched.
func rewriteExpr(src string, fn func(id string) (string, bool)) string {
	var sb strings.Builder
	last := 0
	prevSig := rune(0) // last significant (non-space) rune before the current token
	i := 0
	for i < len(src) {
		r, size := utf8.DecodeRuneInString(src[i:])
		switch {
		case unicode.IsSpace(r):
			i += size
			continue
		case r == '"' || r == '\'':
			i += size
			for i < len(src) {
				c, cs := utf8.DecodeRuneInString(src[i:])
				i += cs
				if c == '\\' && i < len(src) {
					_, ns := utf8.DecodeRuneInString(src[i:])
					i += ns
					continue
				}
				if c == r {
					break
				}
			}
			prevSig = r
			continue
		case r >= '0' && r <= '9':
			dot := false
			for i < len(src) {
				c := src[i]
				if c >= '0' && c <= '9' {
					i++
				} else if c == '.' && !dot {
					dot = true
					i++
				} else {
					break
				}
			}
			prevSig = '0'
			continue
		case isIdentStart(r):
			start := i
			for i < len(src) {
				c, cs := utf8.DecodeRuneInString(src[i:])
				if !isIdentPart(c) && !(i == start && c == '$') {
					break
				}
				i += cs
			}
			id := src[start:i]
			j := i
			for j < len(src) {
				c, cs := utf8.DecodeRuneInString(src[j:])
				if !unicode.IsSpace(c) {
					break
				}
				j += cs
			}
			isCall := j < len(src) && src[j] == '('
			if prevSig != '.' && !isCall {
				if repl, ok := fn(id); ok {
					sb.WriteString(src[last:start])
					sb.WriteString(repl)
					last = i
				}
			}
			prevSig = 'a'
			continue
		default:
			i += size
			prevSig = r
		}
	}
	if last == 0 {
		return src
	}
	sb.WriteString(src[last:])
	return sb.String()
}

// closingBrace mirrors internal/expr's placeholder scanner: the index of the '}' closing a "${".
func closingBrace(s string, start int) int {
	depth := 1
	inQuote := byte(0)
	for i := start; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// placeholders returns the source of every complete ${...} placeholder of a text template, with
// their [start,end) byte offsets of the inner expression.
func placeholders(tmpl string) [][2]int {
	var out [][2]int
	for i := 0; i < len(tmpl); {
		idx := strings.Index(tmpl[i:], "${")
		if idx < 0 {
			break
		}
		start := i + idx + 2
		end := closingBrace(tmpl, start)
		if end < 0 {
			break
		}
		out = append(out, [2]int{start, end})
		i = end + 1
	}
	return out
}

// rewriteTemplate applies rewriteExpr inside every ${...} placeholder of a text template.
func rewriteTemplate(tmpl string, fn func(id string) (string, bool)) string {
	ph := placeholders(tmpl)
	if len(ph) == 0 {
		return tmpl
	}
	var sb strings.Builder
	last := 0
	for _, p := range ph {
		sb.WriteString(tmpl[last:p[0]])
		sb.WriteString(rewriteExpr(tmpl[p[0]:p[1]], fn))
		last = p[1]
	}
	sb.WriteString(tmpl[last:])
	return sb.String()
}

// cellExprFields visits every expression-bearing field of a grid cell that may reference other cells
// by A1: the formula, ${...} placeholders of value / barcode / qrcode, and conditional style
// conditions. Binding filters are evaluated against data rows only, so they hold no cell references.
func cellExprFields(c *schema.GridCellDef, visit func(field string, s *string, template bool)) {
	visit("formula", &c.Formula, false)
	visit("value", &c.Value, true)
	if c.Barcode != nil {
		visit("barcode.value", &c.Barcode.Value, true)
	}
	if c.QRCode != nil {
		visit("qrcode.value", &c.QRCode.Value, true)
	}
	for i := range c.ConditionalStyles {
		visit(fmt.Sprintf("conditionalStyles[%d].when", i), &c.ConditionalStyles[i].When, false)
	}
}
