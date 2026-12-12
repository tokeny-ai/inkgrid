package expr

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestToRMBEdgeAmounts(t *testing.T) {
	cases := []struct{ in, want string }{
		{"0", "零元整"},
		{"0.05", "伍分"},
		{"0.5", "伍角整"},
		{"10.00", "壹拾元整"},
		{"100000000", "壹亿元整"},
		{"-0.004", "零元整"},
		{"0.005", "壹分"},
		{"1.005", "壹元零壹分"},
		{"-100.05", "负壹佰元零伍分"},
		{"1000000000000", "壹万亿元整"},
		{"10000000000001", "壹拾万亿零壹元整"},
		{"100010000000000", "壹佰万零壹佰亿元整"},
		// Beyond 4 sections the old table silently dropped the unit: 10^16 printed as 壹元整.
		{"10000000000000000", "壹亿亿元整"},
		{"12345678901234567.89", "壹亿贰仟叁佰肆拾伍万陆仟柒佰捌拾玖亿零壹佰贰拾叁万肆仟伍佰陆拾柒元捌角玖分"},
	}
	for _, tc := range cases {
		if got := ToRMB(decimal.RequireFromString(tc.in)); got != tc.want {
			t.Errorf("ToRMB(%s) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatDecimalPatterns(t *testing.T) {
	cases := []struct{ in, pattern, want string }{
		{"-0.001", "0.00", "0.00"},
		{"-0.004", "#,##0.00", "0.00"},
		{"-1234.5", "¥#,##0.00", "-¥1,234.50"},
		{"1234.5", "0.00元", "1234.50元"},
		{"1234.567", "#,##0.00 元", "1,234.57 元"},
		{"0.1234", "0.0%", "12.3%"},
		{"-0.0001", "0.0%", "0.0%"},
		{"1234567", "#,##0", "1,234,567"},
	}
	for _, tc := range cases {
		if got := FormatDecimal(decimal.RequireFromString(tc.in), tc.pattern); got != tc.want {
			t.Errorf("FormatDecimal(%s, %q) = %q, want %q", tc.in, tc.pattern, got, tc.want)
		}
	}
}

func TestFormatDateChinesePatterns(t *testing.T) {
	tm := time.Date(2026, 3, 5, 14, 7, 9, 0, time.UTC)
	cases := []struct{ pattern, want string }{
		{"YYYY-MM-DD", "2026-03-05"},
		{"YYYY年MM月DD日", "2026年03月05日"},
		{"YYYY年M月D日", "2026年3月5日"},
		{"YYYY年第1期", "2026年第1期"},
		{"yyyy/MM/dd HH:mm:ss", "2026/03/05 14:07:09"},
		{"YY.M.D h:mm", "26.3.5 2:07"},
		{"'Day' D", "Day 5"},
	}
	for _, tc := range cases {
		if got := FormatDate(tm, tc.pattern); got != tc.want {
			t.Errorf("FormatDate(%q) = %q, want %q", tc.pattern, got, tc.want)
		}
	}
	if got := FormatValue(StrVal("2026-03-05"), "YYYY年M月D日"); got != "2026年3月5日" {
		t.Errorf("FormatValue(date string) = %q", got)
	}
	if got := FormatValue(StrVal("N/A"), "YYYY-MM-DD"); got != "N/A" {
		t.Errorf("FormatValue(non-date, date pattern) = %q, want N/A", got)
	}
}

func TestStringAndDateFunctions(t *testing.T) {
	env := &Env{Vars: map[string]Value{
		"d":  StrVal("2026-01-31"),
		"d2": StrVal("2026-03-01"),
	}}
	cases := []struct{ src, want string }{
		{`=LPAD("5", 3, "ab")`, "ab5"},
		{`=LPAD("7", 4)`, "0007"},
		{`=LPAD("单号", 4, "〇")`, "〇〇单号"},
		{`=FORMAT_DATE(DATE_ADD(d, 1, "month"), "YYYY-MM-DD")`, "2026-02-28"},
		{`=FORMAT_DATE(DATE_ADD(d, 10, "day"), "YYYY-MM-DD")`, "2026-02-10"},
		{`=FORMAT_DATE(DATE_ADD(d, -1, "年"), "YYYY-MM-DD")`, "2025-01-31"},
		{`=DATE_DIFF(d, d2, "day")`, "29"},
		{`=DATE_DIFF(d2, d, "day")`, "-29"},
		{`=DATE_DIFF(d, d2, "month")`, "1"},
		{`=DATE_DIFF("2025-02-01", d, "year")`, "0"},
		{`=SWITCH("b", "a", 1, "b", 2, 9)`, "2"},
		{`=SWITCH("z", "a", 1, "b", 2, 9)`, "9"},
		{`=COALESCE(null, "", "x")`, "x"},
		{`=SUBSTR("墨格报表引擎", 2, 2)`, "报表"},
		{`=LEN("墨格")`, "2"},
		{`=1 + 2 * 3 - 4 / 2`, "5"},
		{`=10 / 0`, "0"},
	}
	for _, tc := range cases {
		v, err := Eval(tc.src, env)
		if err != nil {
			t.Errorf("%s: unexpected error %v", tc.src, err)
			continue
		}
		if got := v.AsString(); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.src, got, tc.want)
		}
	}
	if _, err := Eval(`=DATE_ADD(d, 1, "fortnight")`, env); err == nil {
		t.Errorf("DATE_ADD with unknown unit should fail")
	}
}

func TestPlusAddsNumericStringsAndAggregatesColumns(t *testing.T) {
	env := &Env{Vars: map[string]Value{
		"e":     StrVal("1234.50"),
		"f":     StrVal("650.00"),
		"items": ListVal([]Value{MapVal(map[string]Value{"amount": StrVal("10.5")}), MapVal(map[string]Value{"amount": IntVal(4)}), MapVal(map[string]Value{"other": IntVal(1)})}),
	}}
	cases := []struct{ src, want string }{
		{`=e + f`, "1884.5"},
		{`=e + 1`, "1235.5"},
		{`="合计：" + e`, "合计：1234.50"},
		{`=e + "元"`, "1234.50元"},
		{`="12" + "abc"`, "12abc"},
		{`=SUM(items.amount)`, "14.5"},
		{`=COUNT(items.amount)`, "2"},
		{`=MAX(items.amount)`, "10.5"},
		{`=AVG(items.amount)`, "7.25"},
		{`=JOIN(items.amount, "/")`, "10.5/4"},
		{`=items.amount`, "10.5"},
	}
	for _, tc := range cases {
		v, err := Eval(tc.src, env)
		if err != nil {
			t.Errorf("%s: %v", tc.src, err)
			continue
		}
		if got := v.AsString(); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.src, got, tc.want)
		}
	}
}
