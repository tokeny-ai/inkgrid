package expr

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokNumber
	tokString
	tokIdent
	tokLParen
	tokRParen
	tokLBracket
	tokRBracket
	tokComma
	tokDot
	tokQuestion
	tokColon
	tokPlus
	tokMinus
	tokStar
	tokSlash
	tokPercent
	tokEq
	tokNeq
	tokLt
	tokLte
	tokGt
	tokGte
	tokAnd
	tokOr
	tokNot
)

type token struct {
	kind tokenKind
	lit  string
	pos  int
}

type lexer struct {
	src string
	pos int
}

func lex(src string) ([]token, error) {
	l := &lexer{src: src}
	var toks []token
	for l.pos < len(l.src) {
		ch, size := utf8.DecodeRuneInString(l.src[l.pos:])
		if unicode.IsSpace(ch) {
			l.pos += size
			continue
		}
		start := l.pos
		switch {
		case ch == '(' :
			l.pos++; toks = append(toks, token{tokLParen, "(", start})
		case ch == ')':
			l.pos++; toks = append(toks, token{tokRParen, ")", start})
		case ch == '[':
			l.pos++; toks = append(toks, token{tokLBracket, "[", start})
		case ch == ']':
			l.pos++; toks = append(toks, token{tokRBracket, "]", start})
		case ch == ',':
			l.pos++; toks = append(toks, token{tokComma, ",", start})
		case ch == '.':
			l.pos++; toks = append(toks, token{tokDot, ".", start})
		case ch == '?':
			l.pos++; toks = append(toks, token{tokQuestion, "?", start})
		case ch == ':':
			l.pos++; toks = append(toks, token{tokColon, ":", start})
		case ch == '+':
			l.pos++; toks = append(toks, token{tokPlus, "+", start})
		case ch == '-':
			l.pos++; toks = append(toks, token{tokMinus, "-", start})
		case ch == '*':
			l.pos++; toks = append(toks, token{tokStar, "*", start})
		case ch == '/':
			l.pos++; toks = append(toks, token{tokSlash, "/", start})
		case ch == '%':
			l.pos++; toks = append(toks, token{tokPercent, "%", start})
		case ch == '=':
			if l.peekStr("==") {
				l.pos += 2; toks = append(toks, token{tokEq, "==", start})
			} else {
				l.pos++; toks = append(toks, token{tokEq, "=", start})
			}
		case ch == '!':
			if l.peekStr("!=") {
				l.pos += 2; toks = append(toks, token{tokNeq, "!=", start})
			} else {
				l.pos++; toks = append(toks, token{tokNot, "!", start})
			}
		case ch == '<':
			if l.peekStr("<=") {
				l.pos += 2; toks = append(toks, token{tokLte, "<=", start})
			} else if l.peekStr("<>") {
				l.pos += 2; toks = append(toks, token{tokNeq, "<>", start})
			} else {
				l.pos++; toks = append(toks, token{tokLt, "<", start})
			}
		case ch == '>':
			if l.peekStr(">=") {
				l.pos += 2; toks = append(toks, token{tokGte, ">=", start})
			} else {
				l.pos++; toks = append(toks, token{tokGt, ">", start})
			}
		case ch == '&' && l.peekStr("&&"):
			l.pos += 2; toks = append(toks, token{tokAnd, "&&", start})
		case ch == '|' && l.peekStr("||"):
			l.pos += 2; toks = append(toks, token{tokOr, "||", start})
		case ch == '"' || ch == '\'':
			s, err := l.readString(ch)
			if err != nil {
				return nil, err
			}
			toks = append(toks, token{tokString, s, start})
		case ch >= '0' && ch <= '9':
			num := l.readNumber()
			toks = append(toks, token{tokNumber, num, start})
		case isIdentStart(ch):
			id := l.readIdent()
			toks = append(toks, token{tokIdent, id, start})
		default:
			return nil, fmt.Errorf("inkgrid.expr.syntax_error: 位置 %d 遇到非法字符 %q", start, ch)
		}
	}
	toks = append(toks, token{tokEOF, "", l.pos})
	return toks, nil
}

func (l *lexer) peekStr(s string) bool {
	return strings.HasPrefix(l.src[l.pos:], s)
}

func (l *lexer) readString(quote rune) (string, error) {
	l.pos++ // skip opening quote
	var sb strings.Builder
	for l.pos < len(l.src) {
		ch, size := utf8.DecodeRuneInString(l.src[l.pos:])
		l.pos += size
		if ch == quote {
			return sb.String(), nil
		}
		if ch == '\\' && l.pos < len(l.src) {
			next, nsize := utf8.DecodeRuneInString(l.src[l.pos:])
			l.pos += nsize
			switch next {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			case 'r':
				sb.WriteByte('\r')
			case '\\', '"', '\'':
				sb.WriteRune(next)
			default:
				sb.WriteRune(next)
			}
			continue
		}
		sb.WriteRune(ch)
	}
	return "", fmt.Errorf("inkgrid.expr.syntax_error: 字符串字面量未闭合")
}

func (l *lexer) readNumber() string {
	start := l.pos
	hasDot := false
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c >= '0' && c <= '9' {
			l.pos++
		} else if c == '.' && !hasDot {
			hasDot = true
			l.pos++
		} else {
			break
		}
	}
	return l.src[start:l.pos]
}

func isIdentStart(r rune) bool {
	return unicode.IsLetter(r) || r == '_' || r == '$'
}

func isIdentPart(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func (l *lexer) readIdent() string {
	start := l.pos
	for l.pos < len(l.src) {
		r, size := utf8.DecodeRuneInString(l.src[l.pos:])
		if !isIdentPart(r) && !(l.pos == start && r == '$') {
			break
		}
		l.pos += size
	}
	return l.src[start:l.pos]
}

// AST Nodes
type Node interface{ nodeTag() }

type LiteralNode struct{ Val Value }
type IdentNode struct{ Name string }
type UnaryNode struct {
	Op   tokenKind
	Expr Node
}
type BinaryNode struct {
	Op    tokenKind
	Left  Node
	Right Node
}
type TernaryNode struct {
	Cond  Node
	True  Node
	False Node
}
type CallNode struct {
	Name string
	Args []Node
}
type MemberNode struct {
	Obj   Node
	Field string
}
type IndexNode struct {
	Obj   Node
	Index Node
}

func (LiteralNode) nodeTag() {}
func (IdentNode) nodeTag()   {}
func (UnaryNode) nodeTag()   {}
func (BinaryNode) nodeTag()  {}
func (TernaryNode) nodeTag() {}
func (CallNode) nodeTag()    {}
func (MemberNode) nodeTag()  {}
func (IndexNode) nodeTag()   {}

type parser struct {
	toks []token
	pos  int
}

func Parse(src string) (Node, error) {
	s := strings.TrimSpace(src)
	s = strings.TrimPrefix(s, "=")
	s = strings.TrimSpace(s)
	if s == "" {
		return LiteralNode{Val: StrVal("")}, nil
	}
	toks, err := lex(s)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	node, err := p.parseTernary()
	if err != nil {
		return nil, err
	}
	if p.cur().kind != tokEOF {
		return nil, fmt.Errorf("inkgrid.expr.syntax_error: 意外的符号 %q（位置 %d）", p.cur().lit, p.cur().pos)
	}
	return node, nil
}

func (p *parser) cur() token {
	if p.pos >= len(p.toks) {
		return token{kind: tokEOF}
	}
	return p.toks[p.pos]
}

func (p *parser) next() token {
	t := p.cur()
	if p.pos < len(p.toks) {
		p.pos++
	}
	return t
}

func (p *parser) parseTernary() (Node, error) {
	cond, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.cur().kind == tokQuestion {
		p.next()
		tExpr, err := p.parseTernary()
		if err != nil {
			return nil, err
		}
		if p.cur().kind != tokColon {
			return nil, fmt.Errorf("inkgrid.expr.syntax_error: 三元表达式缺少 ':'")
		}
		p.next()
		fExpr, err := p.parseTernary()
		if err != nil {
			return nil, err
		}
		return TernaryNode{Cond: cond, True: tExpr, False: fExpr}, nil
	}
	return cond, nil
}

func (p *parser) parseOr() (Node, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.cur().kind == tokOr {
		op := p.next().kind
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseAnd() (Node, error) {
	left, err := p.parseEquality()
	if err != nil {
		return nil, err
	}
	for p.cur().kind == tokAnd {
		op := p.next().kind
		right, err := p.parseEquality()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseEquality() (Node, error) {
	left, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	for p.cur().kind == tokEq || p.cur().kind == tokNeq {
		op := p.next().kind
		right, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseComparison() (Node, error) {
	left, err := p.parseAddSub()
	if err != nil {
		return nil, err
	}
	for p.cur().kind == tokLt || p.cur().kind == tokLte || p.cur().kind == tokGt || p.cur().kind == tokGte {
		op := p.next().kind
		right, err := p.parseAddSub()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseAddSub() (Node, error) {
	left, err := p.parseMulDiv()
	if err != nil {
		return nil, err
	}
	for p.cur().kind == tokPlus || p.cur().kind == tokMinus {
		op := p.next().kind
		right, err := p.parseMulDiv()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseMulDiv() (Node, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.cur().kind == tokStar || p.cur().kind == tokSlash || p.cur().kind == tokPercent {
		op := p.next().kind
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseUnary() (Node, error) {
	if p.cur().kind == tokMinus || p.cur().kind == tokNot || p.cur().kind == tokPlus {
		op := p.next().kind
		operand, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return UnaryNode{Op: op, Expr: operand}, nil
	}
	return p.parsePostfix()
}

func (p *parser) parsePostfix() (Node, error) {
	node, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		if p.cur().kind == tokDot {
			p.next()
			if p.cur().kind != tokIdent {
				return nil, fmt.Errorf("inkgrid.expr.syntax_error: '.' 后需要字段名")
			}
			field := p.next().lit
			node = MemberNode{Obj: node, Field: field}
		} else if p.cur().kind == tokLBracket {
			p.next()
			idx, err := p.parseTernary()
			if err != nil {
				return nil, err
			}
			if p.cur().kind != tokRBracket {
				return nil, fmt.Errorf("inkgrid.expr.syntax_error: 缺少 ']'")
			}
			p.next()
			node = IndexNode{Obj: node, Index: idx}
		} else {
			break
		}
	}
	return node, nil
}

func (p *parser) parsePrimary() (Node, error) {
	t := p.cur()
	switch t.kind {
	case tokNumber:
		p.next()
		v := FromAny(t.lit)
		if d, ok := v.AsDecimal(); ok {
			return LiteralNode{Val: DecVal(d)}, nil
		}
		return nil, fmt.Errorf("inkgrid.expr.syntax_error: 无效数字 %q", t.lit)
	case tokString:
		p.next()
		return LiteralNode{Val: StrVal(t.lit)}, nil
	case tokIdent:
		p.next()
		low := strings.ToLower(t.lit)
		if p.cur().kind == tokLParen {
			p.next()
			var args []Node
			if p.cur().kind != tokRParen {
				for {
					arg, err := p.parseTernary()
					if err != nil {
						return nil, err
					}
					args = append(args, arg)
					if p.cur().kind == tokComma {
						p.next()
						continue
					}
					break
				}
			}
			if p.cur().kind != tokRParen {
				return nil, fmt.Errorf("inkgrid.expr.syntax_error: 函数 %s 缺少 ')'", t.lit)
			}
			p.next()
			return CallNode{Name: strings.ToUpper(t.lit), Args: args}, nil
		}
		if low == "true" {
			return LiteralNode{Val: BoolVal(true)}, nil
		}
		if low == "false" {
			return LiteralNode{Val: BoolVal(false)}, nil
		}
		if low == "null" || low == "nil" {
			return LiteralNode{Val: NullVal()}, nil
		}
		return IdentNode{Name: t.lit}, nil
	case tokLParen:
		p.next()
		inner, err := p.parseTernary()
		if err != nil {
			return nil, err
		}
		if p.cur().kind != tokRParen {
			return nil, fmt.Errorf("inkgrid.expr.syntax_error: 缺少 ')'")
		}
		p.next()
		return inner, nil
	default:
		return nil, fmt.Errorf("inkgrid.expr.syntax_error: 位置 %d 意外的符号 %q", t.pos, t.lit)
	}
}

// HasDeferredPageFunc inspects an AST to check if it depends on physical pagination results.
func HasDeferredPageFunc(n Node) bool {
	switch x := n.(type) {
	case CallNode:
		switch x.Name {
		case "PAGE_NUM", "TOTAL_PAGES", "PAGE_SUM", "PAGE_COUNT", "CARRY_FORWARD", "BROUGHT_FORWARD":
			return true
		}
		for _, a := range x.Args {
			if HasDeferredPageFunc(a) {
				return true
			}
		}
	case BinaryNode:
		return HasDeferredPageFunc(x.Left) || HasDeferredPageFunc(x.Right)
	case UnaryNode:
		return HasDeferredPageFunc(x.Expr)
	case TernaryNode:
		return HasDeferredPageFunc(x.Cond) || HasDeferredPageFunc(x.True) || HasDeferredPageFunc(x.False)
	case MemberNode:
		return HasDeferredPageFunc(x.Obj)
	case IndexNode:
		return HasDeferredPageFunc(x.Obj) || HasDeferredPageFunc(x.Index)
	}
	return false
}

// Identifiers returns every bare identifier referenced by an AST (variables, A1 cell refs, and
// identifiers passed as function arguments), in source order.
func Identifiers(n Node) []string {
	var out []string
	var walk func(Node)
	walk = func(n Node) {
		switch x := n.(type) {
		case IdentNode:
			out = append(out, x.Name)
		case CallNode:
			for _, a := range x.Args {
				walk(a)
			}
		case BinaryNode:
			walk(x.Left)
			walk(x.Right)
		case UnaryNode:
			walk(x.Expr)
		case TernaryNode:
			walk(x.Cond)
			walk(x.True)
			walk(x.False)
		case MemberNode:
			walk(x.Obj)
		case IndexNode:
			walk(x.Obj)
			walk(x.Index)
		}
	}
	walk(n)
	return out
}

// TemplateIdentifiers returns the identifiers referenced by every parsable ${...} placeholder of a text template.
func TemplateIdentifiers(tmpl string) []string {
	var out []string
	for i := 0; i < len(tmpl); {
		idx := strings.Index(tmpl[i:], "${")
		if idx < 0 {
			break
		}
		start := i + idx + 2
		end := findClosingBrace(tmpl, start)
		if end < 0 {
			break
		}
		if n, err := Parse(tmpl[start:end]); err == nil {
			out = append(out, Identifiers(n)...)
		}
		i = end + 1
	}
	return out
}
