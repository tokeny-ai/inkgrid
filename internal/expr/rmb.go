package expr

import (
	"strings"

	"github.com/shopspring/decimal"
)

var (
	rmbDigits = []string{"零", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"}
	rmbSmall  = []string{"", "拾", "佰", "仟"}
)

// ToRMB converts a financial decimal amount into official Chinese uppercase currency (人民币大写)
// compliant with《支付结算办法》.
func ToRMB(d decimal.Decimal) string {
	rounded := d.Round(2)
	if rounded.IsZero() {
		return "零元整"
	}
	neg := rounded.IsNegative()
	if neg {
		rounded = rounded.Abs()
	}

	// String-based exact parsing avoids int64 overflow for arbitrarily large amounts
	fixed := rounded.StringFixed(2) // e.g. "1234.50"
	parts := strings.SplitN(fixed, ".", 2)
	intStr := parts[0]
	jiao := int(parts[1][0] - '0')
	fen := int(parts[1][1] - '0')

	var sb strings.Builder
	if neg {
		sb.WriteString("负")
	}

	if intStr != "0" {
		sb.WriteString(convertIntString(intStr))
		sb.WriteString("元")
	}

	if jiao == 0 && fen == 0 {
		sb.WriteString("整")
	} else {
		if jiao == 0 {
			if intStr != "0" {
				sb.WriteString("零")
			}
			sb.WriteString(rmbDigits[fen])
			sb.WriteString("分")
		} else if fen == 0 {
			sb.WriteString(rmbDigits[jiao])
			sb.WriteString("角整")
		} else {
			sb.WriteString(rmbDigits[jiao])
			sb.WriteString("角")
			sb.WriteString(rmbDigits[fen])
			sb.WriteString("分")
		}
	}
	return sb.String()
}

// convertIntString converts a positive integer digit string (no leading zeros) into uppercase
// Chinese numerals using the 万/亿 ladder; amounts above 亿 recurse so any length stays exact
// (1 0000 0000 0000 -> 壹万亿, 1 0000 0000 0000 0000 -> 壹亿亿).
func convertIntString(s string) string {
	if len(s) > 8 {
		return joinRMBUnit(s[:len(s)-8], s[len(s)-8:], "亿")
	}
	if len(s) > 4 {
		return joinRMBUnit(s[:len(s)-4], s[len(s)-4:], "万")
	}
	sec := 0
	for i := range len(s) {
		sec = sec*10 + int(s[i]-'0')
	}
	return convertSection(sec)
}

// joinRMBUnit renders high+unit followed by the low part, inserting 零 when the low part has a
// leading zero digit (e.g. 1 0005 -> 壹万零伍).
func joinRMBUnit(high, low, unit string) string {
	out := convertIntString(high) + unit
	trimmed := strings.TrimLeft(low, "0")
	if trimmed == "" {
		return out
	}
	if low[0] == '0' {
		out += "零"
	}
	return out + convertIntString(trimmed)
}

func convertSection(sec int) string {
	var sb strings.Builder
	d3 := (sec / 1000) % 10
	d2 := (sec / 100) % 10
	d1 := (sec / 10) % 10
	d0 := sec % 10
	digits := [4]int{d3, d2, d1, d0}

	hasNonZero := false
	zeroPending := false
	for idx, dig := range digits {
		pos := 3 - idx
		if dig == 0 {
			if hasNonZero {
				zeroPending = true
			}
		} else {
			if zeroPending {
				sb.WriteString("零")
				zeroPending = false
			}
			sb.WriteString(rmbDigits[dig])
			sb.WriteString(rmbSmall[pos])
			hasNonZero = true
		}
	}
	return sb.String()
}
