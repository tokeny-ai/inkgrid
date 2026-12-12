package expr

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestDecimalPrecisionR3(t *testing.T) {
	v, err := Eval("=0.1 + 0.2 == 0.3", nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !v.AsBool() {
		t.Fatalf("expected 0.1 + 0.2 == 0.3 to be true under Decimal arithmetic")
	}

	v2, err := Eval("=ROUND(123456789012.345 * 1.13, 2)", nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	want := "139506171583.95"
	if v2.AsString() != want {
		t.Fatalf("got %s, want %s", v2.AsString(), want)
	}
}

func TestToRMB(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"0", "零元整"},
		{"100", "壹佰元整"},
		{"1234.50", "壹仟贰佰叁拾肆元伍角整"},
		{"10005.08", "壹万零伍元零捌分"},
		{"100000000", "壹亿元整"},
		{"100100010.05", "壹亿零壹拾万零壹拾元零伍分"},
		{"-88.25", "负捌拾捌元贰角伍分"},
		{"0.09", "玖分"},
	}
	for _, tc := range cases {
		d := decimal.RequireFromString(tc.in)
		got := ToRMB(d)
		if got != tc.want {
			t.Errorf("ToRMB(%s) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBuiltinsAndInterpolation(t *testing.T) {
	env := &Env{
		Vars: map[string]Value{
			"order": MapVal(map[string]Value{
				"no":     StrVal("PO-2026-001"),
				"amount": DecVal(decimal.RequireFromString("12800.50")),
				"phone":  StrVal("13812345678"),
			}),
		},
	}
	s, err := Interpolate("订单 ${order.no} 金额 ${RMB(order.amount)} 电话 ${MASK_PHONE(order.phone)}", env)
	if err != nil {
		t.Fatalf("interpolate err: %v", err)
	}
	want := "订单 PO-2026-001 金额 壹万贰仟捌佰元伍角整 电话 138****5678"
	if s != want {
		t.Fatalf("got %q, want %q", s, want)
	}
}
