package expr

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"
)

const (
	MaxEvalSteps = 10000
	MaxEvalDepth = 32
)

// Env supplies variable resolution, cell-reference resolution, and optional page-level hooks.
type Env struct {
	Vars        map[string]Value
	ResolveCell func(ref string) (Value, bool)
	ResolveFunc func(name string, args []Node, eval func(Node) (Value, error)) (Value, bool, error)
}

type evaluator struct {
	env   *Env
	steps int
	depth int
}

// Eval parses and evaluates a formula expression safely within the Decimal sandbox.
func Eval(src string, env *Env) (Value, error) {
	node, err := Parse(src)
	if err != nil {
		return NullVal(), err
	}
	return EvalNode(node, env)
}

func EvalNode(node Node, env *Env) (Value, error) {
	if env == nil {
		env = &Env{}
	}
	e := &evaluator{env: env}
	return e.eval(node)
}

// Interpolate evaluates inline ${expr} placeholders inside static text templates.
func Interpolate(tmpl string, env *Env) (string, error) {
	if !strings.Contains(tmpl, "${") {
		return tmpl, nil
	}
	var sb strings.Builder
	i := 0
	for i < len(tmpl) {
		idx := strings.Index(tmpl[i:], "${")
		if idx < 0 {
			sb.WriteString(tmpl[i:])
			break
		}
		sb.WriteString(tmpl[i : i+idx])
		start := i + idx + 2
		// find matching '}' respecting strings
		end := findClosingBrace(tmpl, start)
		if end < 0 {
			sb.WriteString(tmpl[i+idx:])
			break
		}
		exprSrc := tmpl[start:end]
		val, err := Eval(exprSrc, env)
		if err != nil {
			return "", err
		}
		sb.WriteString(val.AsString())
		i = end + 1
	}
	return sb.String(), nil
}

// ContainsDeferredPageFunc checks either a formula or an interpolated text template.
func ContainsDeferredPageFunc(src string, isFormula bool) bool {
	if isFormula {
		n, err := Parse(src)
		return err == nil && HasDeferredPageFunc(n)
	}
	if !strings.Contains(src, "${") {
		return false
	}
	i := 0
	for i < len(src) {
		idx := strings.Index(src[i:], "${")
		if idx < 0 {
			return false
		}
		start := i + idx + 2
		end := findClosingBrace(src, start)
		if end < 0 {
			return false
		}
		if n, err := Parse(src[start:end]); err == nil && HasDeferredPageFunc(n) {
			return true
		}
		i = end + 1
	}
	return false
}

func findClosingBrace(s string, start int) int {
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
		if c == '"' || c == '\'' {
			inQuote = c
		} else if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func (e *evaluator) step() error {
	e.steps++
	if e.steps > MaxEvalSteps {
		return fmt.Errorf("inkgrid.expr.step_limit_exceeded: 表达式求值超过最大步数限制 (%d)", MaxEvalSteps)
	}
	return nil
}

func (e *evaluator) eval(n Node) (Value, error) {
	if err := e.step(); err != nil {
		return NullVal(), err
	}
	e.depth++
	if e.depth > MaxEvalDepth {
		return NullVal(), fmt.Errorf("inkgrid.expr.step_limit_exceeded: 表达式递归深度超过上限 (%d)", MaxEvalDepth)
	}
	defer func() { e.depth-- }()

	switch x := n.(type) {
	case LiteralNode:
		return x.Val, nil
	case IdentNode:
		if e.env.Vars != nil {
			if v, ok := e.env.Vars[x.Name]; ok {
				return v, nil
			}
		}
		if e.env.ResolveCell != nil {
			if v, ok := e.env.ResolveCell(x.Name); ok {
				return v, nil
			}
		}
		return NullVal(), nil
	case UnaryNode:
		v, err := e.eval(x.Expr)
		if err != nil {
			return NullVal(), err
		}
		switch x.Op {
		case tokMinus:
			if d, ok := v.AsDecimal(); ok {
				return DecVal(d.Neg()), nil
			}
			return DecVal(decimal.Zero), nil
		case tokPlus:
			if d, ok := v.AsDecimal(); ok {
				return DecVal(d), nil
			}
			return DecVal(decimal.Zero), nil
		case tokNot:
			return BoolVal(!v.AsBool()), nil
		}
	case BinaryNode:
		// Short-circuit logical ops
		if x.Op == tokAnd {
			lv, err := e.eval(x.Left)
			if err != nil {
				return NullVal(), err
			}
			if !lv.AsBool() {
				return BoolVal(false), nil
			}
			rv, err := e.eval(x.Right)
			if err != nil {
				return NullVal(), err
			}
			return BoolVal(rv.AsBool()), nil
		}
		if x.Op == tokOr {
			lv, err := e.eval(x.Left)
			if err != nil {
				return NullVal(), err
			}
			if lv.AsBool() {
				return BoolVal(true), nil
			}
			rv, err := e.eval(x.Right)
			if err != nil {
				return NullVal(), err
			}
			return BoolVal(rv.AsBool()), nil
		}
		lv, err := e.eval(x.Left)
		if err != nil {
			return NullVal(), err
		}
		rv, err := e.eval(x.Right)
		if err != nil {
			return NullVal(), err
		}
		return evalBinary(x.Op, lv, rv)
	case TernaryNode:
		cv, err := e.eval(x.Cond)
		if err != nil {
			return NullVal(), err
		}
		if cv.AsBool() {
			return e.eval(x.True)
		}
		return e.eval(x.False)
	case MemberNode:
		obj, err := e.eval(x.Obj)
		if err != nil {
			return NullVal(), err
		}
		if obj.Kind == KindMap {
			if v, ok := obj.Map[x.Field]; ok {
				return v, nil
			}
		}
		// Convenience: single-row dataset allows order.customerName directly!
		if obj.Kind == KindList && len(obj.List) > 0 && obj.List[0].Kind == KindMap {
			if v, ok := obj.List[0].Map[x.Field]; ok {
				return v, nil
			}
		}
		return NullVal(), nil
	case IndexNode:
		obj, err := e.eval(x.Obj)
		if err != nil {
			return NullVal(), err
		}
		iv, err := e.eval(x.Index)
		if err != nil {
			return NullVal(), err
		}
		if obj.Kind == KindList {
			if d, ok := iv.AsDecimal(); ok {
				idx := int(d.IntPart())
				if idx >= 0 && idx < len(obj.List) {
					return obj.List[idx], nil
				}
			}
		} else if obj.Kind == KindMap {
			if v, ok := obj.Map[iv.AsString()]; ok {
				return v, nil
			}
		}
		return NullVal(), nil
	case CallNode:
		if e.env.ResolveFunc != nil {
			if val, handled, err := e.env.ResolveFunc(x.Name, x.Args, e.eval); handled {
				return val, err
			}
		}
		return e.evalBuiltin(x.Name, x.Args)
	}
	return NullVal(), nil
}

func evalBinary(op tokenKind, l, r Value) (Value, error) {
	switch op {
	case tokPlus:
		// Numbers and numeric strings (DECIMAL columns often arrive as text) add exactly;
		// only a non-numeric text operand turns + into concatenation.
		ld, lok := l.AsDecimal()
		rd, rok := r.AsDecimal()
		if (l.Kind == KindString && !lok) || (r.Kind == KindString && !rok) {
			return StrVal(l.AsString() + r.AsString()), nil
		}
		return DecVal(ld.Add(rd)), nil
	case tokMinus:
		ld, _ := l.AsDecimal()
		rd, _ := r.AsDecimal()
		return DecVal(ld.Sub(rd)), nil
	case tokStar:
		ld, _ := l.AsDecimal()
		rd, _ := r.AsDecimal()
		return DecVal(ld.Mul(rd)), nil
	case tokSlash:
		ld, _ := l.AsDecimal()
		rd, _ := r.AsDecimal()
		if rd.IsZero() {
			return DecVal(decimal.Zero), nil
		}
		return DecVal(ld.DivRound(rd, 8)), nil
	case tokPercent:
		ld, _ := l.AsDecimal()
		rd, _ := r.AsDecimal()
		if rd.IsZero() {
			return DecVal(decimal.Zero), nil
		}
		return DecVal(ld.Mod(rd)), nil
	case tokEq:
		return BoolVal(Compare(l, r) == 0), nil
	case tokNeq:
		return BoolVal(Compare(l, r) != 0), nil
	case tokLt:
		return BoolVal(Compare(l, r) < 0), nil
	case tokLte:
		return BoolVal(Compare(l, r) <= 0), nil
	case tokGt:
		return BoolVal(Compare(l, r) > 0), nil
	case tokGte:
		return BoolVal(Compare(l, r) >= 0), nil
	}
	return NullVal(), nil
}

func flattenArgs(args []Value) []Value {
	var out []Value
	for _, a := range args {
		if a.Kind == KindList {
			out = append(out, flattenArgs(a.List)...)
		} else {
			out = append(out, a)
		}
	}
	return out
}

func (e *evaluator) evalBuiltin(name string, argNodes []Node) (Value, error) {
	// Lazy-evaluated conditionals
	if name == "IF" {
		if len(argNodes) < 2 {
			return NullVal(), fmt.Errorf("inkgrid.expr.syntax_error: IF 至少需要 2 个参数")
		}
		cond, err := e.eval(argNodes[0])
		if err != nil {
			return NullVal(), err
		}
		if cond.AsBool() {
			return e.eval(argNodes[1])
		}
		if len(argNodes) >= 3 {
			return e.eval(argNodes[2])
		}
		return NullVal(), nil
	}

	args := make([]Value, len(argNodes))
	for i, an := range argNodes {
		var v Value
		var err error
		if aggregateFuncs[name] {
			v, err = e.evalColumn(an)
		} else {
			v, err = e.eval(an)
		}
		if err != nil {
			return NullVal(), err
		}
		args[i] = v
	}

	switch name {
	case "SUM":
		sum := decimal.Zero
		for _, v := range flattenArgs(args) {
			if d, ok := v.AsDecimal(); ok {
				sum = sum.Add(d)
			}
		}
		return DecVal(sum), nil
	case "AVG":
		sum := decimal.Zero
		cnt := int64(0)
		for _, v := range flattenArgs(args) {
			if d, ok := v.AsDecimal(); ok {
				sum = sum.Add(d)
				cnt++
			}
		}
		if cnt == 0 {
			return DecVal(decimal.Zero), nil
		}
		return DecVal(sum.DivRound(decimal.NewFromInt(cnt), 6)), nil
	case "COUNT":
		cnt := int64(0)
		for _, v := range flattenArgs(args) {
			if !v.IsNull() && v.AsString() != "" {
				cnt++
			}
		}
		return IntVal(cnt), nil
	case "MIN":
		var best *decimal.Decimal
		for _, v := range flattenArgs(args) {
			if d, ok := v.AsDecimal(); ok {
				if best == nil || d.LessThan(*best) {
					cp := d
					best = &cp
				}
			}
		}
		if best == nil {
			return NullVal(), nil
		}
		return DecVal(*best), nil
	case "MAX":
		var best *decimal.Decimal
		for _, v := range flattenArgs(args) {
			if d, ok := v.AsDecimal(); ok {
				if best == nil || d.GreaterThan(*best) {
					cp := d
					best = &cp
				}
			}
		}
		if best == nil {
			return NullVal(), nil
		}
		return DecVal(*best), nil
	case "FIRST":
		flat := flattenArgs(args)
		if len(flat) == 0 {
			return NullVal(), nil
		}
		return flat[0], nil
	case "LAST":
		flat := flattenArgs(args)
		if len(flat) == 0 {
			return NullVal(), nil
		}
		return flat[len(flat)-1], nil
	case "JOIN":
		if len(args) == 0 {
			return StrVal(""), nil
		}
		sep := ","
		items := args[0]
		if len(args) >= 2 {
			sep = args[1].AsString()
		}
		flat := flattenArgs([]Value{items})
		parts := make([]string, 0, len(flat))
		for _, v := range flat {
			if !v.IsNull() {
				parts = append(parts, v.AsString())
			}
		}
		return StrVal(strings.Join(parts, sep)), nil
	case "RMB":
		if len(args) == 0 {
			return StrVal("零元整"), nil
		}
		d, _ := args[0].AsDecimal()
		return StrVal(ToRMB(d)), nil
	case "ROUND":
		if len(args) == 0 {
			return DecVal(decimal.Zero), nil
		}
		d, _ := args[0].AsDecimal()
		places := int32(0)
		if len(args) >= 2 {
			if p, ok := args[1].AsDecimal(); ok {
				places = int32(p.IntPart())
			}
		}
		return DecVal(d.Round(places)), nil
	case "CEIL":
		if len(args) == 0 {
			return DecVal(decimal.Zero), nil
		}
		d, _ := args[0].AsDecimal()
		return DecVal(d.Ceil()), nil
	case "FLOOR":
		if len(args) == 0 {
			return DecVal(decimal.Zero), nil
		}
		d, _ := args[0].AsDecimal()
		return DecVal(d.Floor()), nil
	case "ABS":
		if len(args) == 0 {
			return DecVal(decimal.Zero), nil
		}
		d, _ := args[0].AsDecimal()
		return DecVal(d.Abs()), nil
	case "SAFE_DIV":
		if len(args) < 2 {
			return DecVal(decimal.Zero), nil
		}
		a, _ := args[0].AsDecimal()
		b, _ := args[1].AsDecimal()
		if b.IsZero() {
			if len(args) >= 3 {
				return args[2], nil
			}
			return DecVal(decimal.Zero), nil
		}
		return DecVal(a.DivRound(b, 6)), nil
	case "PCT":
		if len(args) < 2 {
			return DecVal(decimal.Zero), nil
		}
		part, _ := args[0].AsDecimal()
		total, _ := args[1].AsDecimal()
		if total.IsZero() {
			return DecVal(decimal.Zero), nil
		}
		return DecVal(part.DivRound(total, 6)), nil
	case "COALESCE":
		for _, a := range args {
			if !a.IsNull() && a.AsString() != "" {
				return a, nil
			}
		}
		return NullVal(), nil
	case "IS_EMPTY":
		if len(args) == 0 {
			return BoolVal(true), nil
		}
		return BoolVal(args[0].IsNull() || strings.TrimSpace(args[0].AsString()) == ""), nil
	case "SWITCH":
		if len(args) < 3 {
			return NullVal(), nil
		}
		target := args[0]
		for i := 1; i+1 < len(args); i += 2 {
			if Compare(target, args[i]) == 0 {
				return args[i+1], nil
			}
		}
		if len(args)%2 == 0 {
			return args[len(args)-1], nil
		}
		return NullVal(), nil
	case "CONCAT":
		var sb strings.Builder
		for _, a := range args {
			sb.WriteString(a.AsString())
		}
		return StrVal(sb.String()), nil
	case "LEN":
		if len(args) == 0 {
			return IntVal(0), nil
		}
		if args[0].Kind == KindList {
			return IntVal(int64(len(args[0].List))), nil
		}
		return IntVal(int64(utf8.RuneCountInString(args[0].AsString()))), nil
	case "SUBSTR":
		if len(args) < 2 {
			return StrVal(""), nil
		}
		runes := []rune(args[0].AsString())
		startD, _ := args[1].AsDecimal()
		start := int(startD.IntPart())
		if start < 0 {
			start = 0
		}
		if start >= len(runes) {
			return StrVal(""), nil
		}
		if len(args) >= 3 {
			lenD, _ := args[2].AsDecimal()
			end := start + int(lenD.IntPart())
			if end > len(runes) {
				end = len(runes)
			}
			if end < start {
				return StrVal(""), nil
			}
			return StrVal(string(runes[start:end])), nil
		}
		return StrVal(string(runes[start:])), nil
	case "TRIM":
		if len(args) == 0 {
			return StrVal(""), nil
		}
		return StrVal(strings.TrimSpace(args[0].AsString())), nil
	case "UPPER":
		if len(args) == 0 {
			return StrVal(""), nil
		}
		return StrVal(strings.ToUpper(args[0].AsString())), nil
	case "LOWER":
		if len(args) == 0 {
			return StrVal(""), nil
		}
		return StrVal(strings.ToLower(args[0].AsString())), nil
	case "REPLACE":
		if len(args) < 3 {
			return StrVal(""), nil
		}
		return StrVal(strings.ReplaceAll(args[0].AsString(), args[1].AsString(), args[2].AsString())), nil
	case "LPAD":
		if len(args) < 2 {
			return StrVal(""), nil
		}
		s := args[0].AsString()
		nD, _ := args[1].AsDecimal()
		n := int(nD.IntPart())
		ch := "0"
		if len(args) >= 3 && args[2].AsString() != "" {
			ch = args[2].AsString()
		}
		missing := n - utf8.RuneCountInString(s)
		if missing <= 0 {
			return StrVal(s), nil
		}
		// Pad to exactly n runes even when the pad string has several characters.
		pad := []rune(strings.Repeat(ch, missing/utf8.RuneCountInString(ch)+1))[:missing]
		return StrVal(string(pad) + s), nil
	case "FORMAT_NUM":
		if len(args) < 2 {
			return StrVal(""), nil
		}
		d, _ := args[0].AsDecimal()
		return StrVal(FormatDecimal(d, args[1].AsString())), nil
	case "MASK_PHONE":
		if len(args) == 0 {
			return StrVal(""), nil
		}
		r := []rune(args[0].AsString())
		if len(r) < 7 {
			return StrVal(string(r)), nil
		}
		return StrVal(string(r[:3]) + "****" + string(r[len(r)-4:])), nil
	case "MASK_ID":
		if len(args) == 0 {
			return StrVal(""), nil
		}
		r := []rune(args[0].AsString())
		if len(r) < 10 {
			return StrVal(string(r)), nil
		}
		return StrVal(string(r[:6]) + strings.Repeat("*", len(r)-10) + string(r[len(r)-4:])), nil
	case "NOW":
		return TimeVal(time.Now()), nil
	case "TODAY":
		now := time.Now()
		return TimeVal(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())), nil
	case "FORMAT_DATE":
		if len(args) < 2 {
			return StrVal(""), nil
		}
		t, ok := args[0].AsTime()
		if !ok {
			return StrVal(args[0].AsString()), nil
		}
		return StrVal(FormatDate(t, args[1].AsString())), nil
	case "YEAR":
		if len(args) > 0 {
			if t, ok := args[0].AsTime(); ok {
				return IntVal(int64(t.Year())), nil
			}
		}
		return IntVal(0), nil
	case "MONTH":
		if len(args) > 0 {
			if t, ok := args[0].AsTime(); ok {
				return IntVal(int64(t.Month())), nil
			}
		}
		return IntVal(0), nil
	case "DAY":
		if len(args) > 0 {
			if t, ok := args[0].AsTime(); ok {
				return IntVal(int64(t.Day())), nil
			}
		}
		return IntVal(0), nil
	case "DATE_ADD":
		if len(args) < 2 {
			return NullVal(), nil
		}
		t, ok := args[0].AsTime()
		if !ok {
			return NullVal(), nil
		}
		nD, _ := args[1].AsDecimal()
		n := int(nD.IntPart())
		unit := "day"
		if len(args) >= 3 {
			unit = args[2].AsString()
		}
		switch normalizeDateUnit(unit) {
		case "year":
			return TimeVal(addMonths(t, 12*n)), nil
		case "month":
			return TimeVal(addMonths(t, n)), nil
		case "week":
			return TimeVal(t.AddDate(0, 0, 7*n)), nil
		case "day":
			return TimeVal(t.AddDate(0, 0, n)), nil
		case "hour":
			return TimeVal(t.Add(time.Duration(n) * time.Hour)), nil
		case "minute":
			return TimeVal(t.Add(time.Duration(n) * time.Minute)), nil
		case "second":
			return TimeVal(t.Add(time.Duration(n) * time.Second)), nil
		}
		return NullVal(), fmt.Errorf("inkgrid.expr.invalid_argument: DATE_ADD 不支持的单位 %q", unit)
	case "DATE_DIFF":
		// DATE_DIFF(start, end, unit) = whole units elapsed from start to end (negative when end < start).
		if len(args) < 2 {
			return NullVal(), nil
		}
		t1, ok1 := args[0].AsTime()
		t2, ok2 := args[1].AsTime()
		if !ok1 || !ok2 {
			return NullVal(), nil
		}
		unit := "day"
		if len(args) >= 3 {
			unit = args[2].AsString()
		}
		switch normalizeDateUnit(unit) {
		case "year":
			return IntVal(int64(monthsBetween(t1, t2) / 12)), nil
		case "month":
			return IntVal(int64(monthsBetween(t1, t2))), nil
		case "week":
			return IntVal(daysBetween(t1, t2) / 7), nil
		case "day":
			return IntVal(daysBetween(t1, t2)), nil
		case "hour":
			return IntVal(int64(t2.Sub(t1) / time.Hour)), nil
		case "minute":
			return IntVal(int64(t2.Sub(t1) / time.Minute)), nil
		case "second":
			return IntVal(int64(t2.Sub(t1) / time.Second)), nil
		}
		return NullVal(), fmt.Errorf("inkgrid.expr.invalid_argument: DATE_DIFF 不支持的单位 %q", unit)
	case "ROW_NUM", "GROUP_ROW_NUM":
		if e.env.Vars != nil {
			if v, ok := e.env.Vars["__"+strings.ToLower(name)]; ok {
				return v, nil
			}
		}
		return IntVal(1), nil
	case "PAGE_NUM", "TOTAL_PAGES":
		if e.env.Vars != nil {
			if v, ok := e.env.Vars["__"+strings.ToLower(name)]; ok {
				return v, nil
			}
		}
		return IntVal(1), nil
	case "PAGE_SUM", "PAGE_COUNT", "CARRY_FORWARD", "BROUGHT_FORWARD":
		// If evaluated without pagination hook, default to zero
		return DecVal(decimal.Zero), nil
	default:
		return NullVal(), fmt.Errorf("inkgrid.expr.unknown_function: 未知函数 %s", name)
	}
}

// normalizeDateUnit maps DATE_ADD/DATE_DIFF unit spellings (English or Chinese) to a canonical unit.
func normalizeDateUnit(u string) string {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "y", "year", "years", "yyyy", "年":
		return "year"
	case "m", "month", "months", "mm", "月":
		return "month"
	case "w", "week", "weeks", "周", "星期":
		return "week"
	case "d", "day", "days", "dd", "日", "天":
		return "day"
	case "h", "hour", "hours", "hh", "时", "小时":
		return "hour"
	case "mi", "minute", "minutes", "n", "分", "分钟":
		return "minute"
	case "s", "second", "seconds", "ss", "秒":
		return "second"
	}
	return ""
}

// addMonths adds n calendar months, clamping to the last day of the target month
// (2026-01-31 + 1 month = 2026-02-28) instead of overflowing like time.AddDate.
func addMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	last := first.AddDate(0, 1, -1).Day()
	if d > last {
		d = last
	}
	return first.AddDate(0, 0, d-1)
}

// daysBetween counts calendar days from a to b, ignoring the time of day.
func daysBetween(a, b time.Time) int64 {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	da := time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC)
	db := time.Date(by, bm, bd, 0, 0, 0, 0, time.UTC)
	return int64(db.Sub(da).Hours() / 24)
}

// monthsBetween counts whole calendar months elapsed from a to b.
func monthsBetween(a, b time.Time) int {
	sign := 1
	if b.Before(a) {
		a, b = b, a
		sign = -1
	}
	months := (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
	if months > 0 && addMonths(a, months).After(b) {
		months--
	}
	return sign * months
}

// aggregateFuncs take whole columns: inside them `dataset.field` means the field of every row.
var aggregateFuncs = map[string]bool{
	"SUM": true, "AVG": true, "COUNT": true, "MIN": true, "MAX": true, "FIRST": true, "LAST": true, "JOIN": true,
}

// evalColumn evaluates an aggregate argument. A member access on a list of rows (`items.amount`)
// yields that field from every row instead of the single-row convenience of plain member access.
func (e *evaluator) evalColumn(n Node) (Value, error) {
	m, ok := n.(MemberNode)
	if !ok {
		return e.eval(n)
	}
	if err := e.step(); err != nil {
		return NullVal(), err
	}
	obj, err := e.eval(m.Obj)
	if err != nil {
		return NullVal(), err
	}
	if obj.Kind != KindList {
		return e.eval(n)
	}
	col := make([]Value, 0, len(obj.List))
	for _, row := range obj.List {
		if row.Kind == KindMap {
			if v, ok := row.Map[m.Field]; ok {
				col = append(col, v)
				continue
			}
		}
		col = append(col, NullVal())
	}
	return ListVal(col), nil
}

// WholePlaceholder reports whether tmpl (ignoring surrounding spaces) is exactly one ${expr}
// placeholder and returns the expression source. Such text takes the expression's typed value,
// so a cell number format applies to it.
func WholePlaceholder(tmpl string) (string, bool) {
	s := strings.TrimSpace(tmpl)
	if !strings.HasPrefix(s, "${") {
		return "", false
	}
	if end := findClosingBrace(s, 2); end == len(s)-1 {
		return s[2:end], true
	}
	return "", false
}
