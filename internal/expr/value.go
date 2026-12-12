package expr

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

type Kind uint8

const (
	KindNull Kind = iota
	KindBool
	KindDecimal
	KindString
	KindTime
	KindList
	KindMap
)

type Value struct {
	Kind Kind
	Bool bool
	Dec  decimal.Decimal
	Str  string
	Time time.Time
	List []Value
	Map  map[string]Value
}

func NullVal() Value                  { return Value{Kind: KindNull} }
func BoolVal(b bool) Value            { return Value{Kind: KindBool, Bool: b} }
func DecVal(d decimal.Decimal) Value  { return Value{Kind: KindDecimal, Dec: d} }
func IntVal(n int64) Value            { return Value{Kind: KindDecimal, Dec: decimal.NewFromInt(n)} }
func StrVal(s string) Value           { return Value{Kind: KindString, Str: s} }
func TimeVal(t time.Time) Value       { return Value{Kind: KindTime, Time: t} }
func ListVal(l []Value) Value         { return Value{Kind: KindList, List: l} }
func MapVal(m map[string]Value) Value { return Value{Kind: KindMap, Map: m} }

// FromAny converts raw Go/JSON values into exact typed Values (preserving json.Number as Decimal!).
func FromAny(v any) Value {
	if v == nil {
		return NullVal()
	}
	switch x := v.(type) {
	case Value:
		return x
	case bool:
		return BoolVal(x)
	case decimal.Decimal:
		return DecVal(x)
	case json.Number:
		if d, err := decimal.NewFromString(x.String()); err == nil {
			return DecVal(d)
		}
		return StrVal(x.String())
	case int:
		return IntVal(int64(x))
	case int32:
		return IntVal(int64(x))
	case int64:
		return IntVal(x)
	case uint:
		return IntVal(int64(x))
	case uint64:
		return DecVal(decimal.NewFromUint64(x))
	case float32:
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return NullVal()
		}
		return DecVal(decimal.NewFromFloat32(x))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return NullVal()
		}
		return DecVal(decimal.NewFromFloat(x))
	case string:
		return StrVal(x)
	case []byte:
		return StrVal(string(x))
	case time.Time:
		return TimeVal(x)
	case []any:
		out := make([]Value, len(x))
		for i, item := range x {
			out[i] = FromAny(item)
		}
		return ListVal(out)
	case []map[string]any:
		out := make([]Value, len(x))
		for i, item := range x {
			out[i] = FromAny(item)
		}
		return ListVal(out)
	case map[string]any:
		m := make(map[string]Value, len(x))
		for k, item := range x {
			m[k] = FromAny(item)
		}
		return MapVal(m)
	case map[string]Value:
		return MapVal(x)
	default:
		return StrVal(fmt.Sprintf("%v", v))
	}
}

func (v Value) IsNull() bool { return v.Kind == KindNull }

func (v Value) AsDecimal() (decimal.Decimal, bool) {
	switch v.Kind {
	case KindDecimal:
		return v.Dec, true
	case KindString:
		s := strings.TrimSpace(strings.ReplaceAll(v.Str, ",", ""))
		if s == "" {
			return decimal.Zero, false
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return decimal.Zero, false
		}
		return d, true
	case KindBool:
		if v.Bool {
			return decimal.NewFromInt(1), true
		}
		return decimal.Zero, true
	default:
		return decimal.Zero, false
	}
}

func (v Value) AsBool() bool {
	switch v.Kind {
	case KindNull:
		return false
	case KindBool:
		return v.Bool
	case KindDecimal:
		return !v.Dec.IsZero()
	case KindString:
		s := strings.ToLower(strings.TrimSpace(v.Str))
		return s != "" && s != "false" && s != "0"
	case KindList:
		return len(v.List) > 0
	case KindMap:
		return len(v.Map) > 0
	case KindTime:
		return !v.Time.IsZero()
	default:
		return false
	}
}

func (v Value) AsString() string {
	switch v.Kind {
	case KindNull:
		return ""
	case KindBool:
		if v.Bool {
			return "true"
		}
		return "false"
	case KindDecimal:
		return v.Dec.String()
	case KindString:
		return v.Str
	case KindTime:
		return v.Time.Format("2006-01-02 15:04:05")
	case KindList:
		parts := make([]string, len(v.List))
		for i, item := range v.List {
			parts[i] = item.AsString()
		}
		return strings.Join(parts, ", ")
	default:
		return ""
	}
}

func (v Value) AsTime() (time.Time, bool) {
	if v.Kind == KindTime {
		return v.Time, true
	}
	if v.Kind == KindString {
		s := strings.TrimSpace(v.Str)
		layouts := []string{
			time.RFC3339,
			"2006-01-02 15:04:05",
			"2006-01-02",
			"2006/01/02 15:04:05",
			"2006/01/02",
		}
		for _, l := range layouts {
			if t, err := time.Parse(l, s); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

// Compare compares two Values; returns -1, 0, +1.
func Compare(a, b Value) int {
	if a.Kind == KindNull && b.Kind == KindNull {
		return 0
	}
	if a.Kind == KindNull {
		return -1
	}
	if b.Kind == KindNull {
		return 1
	}
	if ad, okA := a.AsDecimal(); okA {
		if bd, okB := b.AsDecimal(); okB {
			return ad.Cmp(bd)
		}
	}
	as, bs := a.AsString(), b.AsString()
	if as < bs {
		return -1
	}
	if as > bs {
		return 1
	}
	return 0
}

// FormatValue applies Chinese accounting / percentage / date format patterns.
func FormatValue(v Value, pattern string) string {
	if v.IsNull() {
		return ""
	}
	if pattern == "" {
		return v.AsString()
	}
	if !strings.ContainsAny(pattern, "#0") {
		// Date patterns only apply to dates; anything else keeps its plain text.
		if strings.ContainsAny(pattern, "YyMDdHhms") {
			if t, ok := v.AsTime(); ok {
				return FormatDate(t, pattern)
			}
		}
		return v.AsString()
	}
	if d, ok := v.AsDecimal(); ok {
		return FormatDecimal(d, pattern)
	}
	return v.AsString()
}

// FormatDecimal applies an accounting pattern: literal prefix + numeric core (#,##0.00) + literal
// suffix, e.g. "¥#,##0.00", "0.00元", "0.0%". A '%' in the suffix scales the value by 100.
func FormatDecimal(d decimal.Decimal, pattern string) string {
	start := strings.IndexAny(pattern, "#0")
	prefix, core, suffix := pattern, "", ""
	if start >= 0 {
		end := start
		for end < len(pattern) && strings.IndexByte("#0,.", pattern[end]) >= 0 {
			end++
		}
		prefix, core, suffix = pattern[:start], pattern[start:end], pattern[end:]
	}
	val := d
	if strings.Contains(suffix, "%") {
		val = val.Mul(decimal.NewFromInt(100))
	}

	decimals := int32(0)
	if idx := strings.IndexByte(core, '.'); idx >= 0 {
		decimals = int32(len(core) - idx - 1)
	}
	rounded := val.Abs().Round(decimals)
	// A value that rounds to zero prints unsigned ("0.00", never "-0.00").
	neg := val.IsNegative() && !rounded.IsZero()
	s := rounded.StringFixed(decimals)

	if strings.Contains(core, ",") {
		parts := strings.SplitN(s, ".", 2)
		intPart := addThousandsSep(parts[0])
		if len(parts) == 2 {
			s = intPart + "." + parts[1]
		} else {
			s = intPart
		}
	}
	var out strings.Builder
	if neg {
		out.WriteByte('-')
	}
	out.WriteString(prefix)
	out.WriteString(s)
	out.WriteString(suffix)
	return out.String()
}

func addThousandsSep(s string) string {
	n := len(s)
	if n <= 3 {
		return s
	}
	var sb strings.Builder
	rem := n % 3
	if rem > 0 {
		sb.WriteString(s[:rem])
		if n > rem {
			sb.WriteByte(',')
		}
	}
	for i := rem; i < n; i += 3 {
		sb.WriteString(s[i : i+3])
		if i+3 < n {
			sb.WriteByte(',')
		}
	}
	return sb.String()
}

// dateTokens are matched longest-first at each position of a date pattern.
var dateTokens = []string{"YYYY", "yyyy", "YY", "yy", "MM", "M", "DD", "dd", "D", "d", "HH", "H", "hh", "h", "mm", "m", "ss", "s"}

// FormatDate renders t with YYYY/YY/MM/M/DD/D/HH/H/hh/h/mm/m/ss/s tokens; every other character
// (including digits and CJK such as 年月日) is literal, and '...' quotes literal letters.
func FormatDate(t time.Time, pattern string) string {
	var sb strings.Builder
	for i := 0; i < len(pattern); {
		if pattern[i] == '\'' {
			end := strings.IndexByte(pattern[i+1:], '\'')
			if end < 0 {
				sb.WriteString(pattern[i+1:])
				break
			}
			sb.WriteString(pattern[i+1 : i+1+end])
			i += end + 2
			continue
		}
		tok := ""
		for _, cand := range dateTokens {
			if strings.HasPrefix(pattern[i:], cand) {
				tok = cand
				break
			}
		}
		if tok == "" {
			sb.WriteByte(pattern[i])
			i++
			continue
		}
		switch tok {
		case "YYYY", "yyyy":
			fmt.Fprintf(&sb, "%04d", t.Year())
		case "YY", "yy":
			fmt.Fprintf(&sb, "%02d", t.Year()%100)
		case "MM":
			fmt.Fprintf(&sb, "%02d", int(t.Month()))
		case "M":
			fmt.Fprintf(&sb, "%d", int(t.Month()))
		case "DD", "dd":
			fmt.Fprintf(&sb, "%02d", t.Day())
		case "D", "d":
			fmt.Fprintf(&sb, "%d", t.Day())
		case "HH":
			fmt.Fprintf(&sb, "%02d", t.Hour())
		case "H":
			fmt.Fprintf(&sb, "%d", t.Hour())
		case "hh":
			fmt.Fprintf(&sb, "%02d", hour12(t))
		case "h":
			fmt.Fprintf(&sb, "%d", hour12(t))
		case "mm":
			fmt.Fprintf(&sb, "%02d", t.Minute())
		case "m":
			fmt.Fprintf(&sb, "%d", t.Minute())
		case "ss":
			fmt.Fprintf(&sb, "%02d", t.Second())
		case "s":
			fmt.Fprintf(&sb, "%d", t.Second())
		}
		i += len(tok)
	}
	return sb.String()
}

func hour12(t time.Time) int {
	h := t.Hour() % 12
	if h == 0 {
		return 12
	}
	return h
}
