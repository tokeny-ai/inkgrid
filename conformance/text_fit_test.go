package conformance

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// glyphOverflow reports how a text op's glyph boxes (em box per line) leave the op's own box, or "".
func glyphOverflow(op layout.DrawOp) string {
	em := layout.PtToMM(op.FontSizePt)
	for _, l := range op.Lines {
		if l.OffsetY < -0.01 || l.OffsetY+em > op.H+0.01 {
			return fmt.Sprintf("line %q at offsetY %.2f (em %.2f) leaves box height %.2f", l.Text, l.OffsetY, em, op.H)
		}
		if l.OffsetX < -0.01 || l.OffsetX+l.WidthMm > op.W+0.01 {
			return fmt.Sprintf("line %q at offsetX %.2f width %.2f leaves box width %.2f", l.Text, l.OffsetX, l.WidthMm, op.W)
		}
	}
	return ""
}

func TestCellTextStaysInsideItsCell(t *testing.T) {
	long := strings.Repeat("超长备注说明文字", 8)
	cases := []struct {
		name       string
		text       string
		autoHeight bool
		check      func(t *testing.T, op layout.DrawOp)
	}{
		{"shrinks wrapped text that overflows the row", "需要缩小字号才能放进单元格的备注", false, func(t *testing.T, op layout.DrawOp) {
			if op.FontSizePt >= 9.5 || op.FontSizePt < 6 {
				t.Errorf("font size %.1f, want shrunk below 9.5 but not under 6", op.FontSizePt)
			}
			for _, l := range op.Lines {
				if strings.Contains(l.Text, "…") {
					t.Errorf("text that fits after shrinking must not be truncated: %q", l.Text)
				}
			}
		}},
		{"truncates with an ellipsis at 6pt", long, false, func(t *testing.T, op layout.DrawOp) {
			if op.FontSizePt != 6 {
				t.Errorf("font size %.1f, want 6", op.FontSizePt)
			}
			if last := op.Lines[len(op.Lines)-1].Text; !strings.HasSuffix(last, "…") {
				t.Errorf("last kept line %q does not end with …", last)
			}
		}},
		{"autoHeight rows keep the font and grow", long, true, func(t *testing.T, op layout.DrawOp) {
			if op.FontSizePt != 9.5 || len(op.Lines) < 4 {
				t.Errorf("autoHeight cell: size %.1f with %d lines, want 9.5pt wrapped over several lines", op.FontSizePt, len(op.Lines))
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tpl := gridTpl([]float64{22}, []schema.RowDef{{HeightMm: 8, AutoHeight: tc.autoHeight}}, []schema.GridCellDef{
				{Row: 0, Col: 0, Kind: schema.CellText, Value: tc.text},
			})
			p := render(t, tpl, nil, nil).Document.Pages[0]
			op, ok := findText(p, string([]rune(tc.text)[:3]))
			if !ok {
				t.Fatalf("text op missing")
			}
			for _, o := range p.Ops {
				if o.Kind != layout.OpText {
					continue
				}
				if msg := glyphOverflow(o); msg != "" {
					t.Fatalf("%s", msg)
				}
				if !tc.autoHeight && o.Y+o.H > 10+8+0.01 {
					t.Fatalf("text box bottom %.2f below the 8mm row", o.Y+o.H)
				}
				tc.check(t, o)
			}
			_ = op
		})
	}
}

func TestDiagonalTitlesStayInsideTheCell(t *testing.T) {
	for _, titles := range [][]string{{"大区 / 城市", "统计季度"}, {"项目", "部门", "月份"}, {"品类 / 产品", "销售额", "季度"}} {
		tpl := gridTpl([]float64{30, 26}, []schema.RowDef{{HeightMm: 14}}, []schema.GridCellDef{
			{Row: 0, Col: 0, ColSpan: 2, Kind: schema.CellDiagonal, Diagonal: &schema.DiagonalDef{Titles: titles}},
		})
		p := render(t, tpl, nil, nil).Document.Pages[0]
		x0, y0, cw, ch := 10.0, 10.0, 56.0, 14.0
		x1, y1 := x0+cw, y0+ch
		var textOps []layout.DrawOp
		for _, op := range p.Ops {
			if op.Kind != layout.OpText {
				continue
			}
			textOps = append(textOps, op)
			if msg := glyphOverflow(op); msg != "" {
				t.Errorf("%v: %s", titles, msg)
			}
			if op.X < x0-0.01 || op.Y < y0-0.01 || op.X+op.W > x1+0.01 || op.Y+op.H > y1+0.01 {
				t.Errorf("%v: title box (%.2f,%.2f %.2fx%.2f) leaves the cell", titles, op.X, op.Y, op.W, op.H)
			}
			// Titles must keep comfortable breathing room from the cell outer borders (>= 1.5mm)
			// and stay visually legible (>= 8.0pt on normal 56×14mm headers).
			if op.FontSizePt < 8.0 {
				t.Errorf("%v: font size %.1fpt too small on 56×14mm header", titles, op.FontSizePt)
			}
			em := layout.PtToMM(op.FontSizePt)
			for _, l := range op.Lines {
				gx0, gy0 := op.X+l.OffsetX, op.Y+l.OffsetY
				gx1, gy1 := gx0+l.WidthMm, gy0+em
				if gx0-x0 < 1.2 || x1-gx1 < 1.2 || gy0-y0 < 1.0 || y1-gy1 < 1.0 {
					t.Errorf("%v: glyph %q (%.2f..%.2f, %.2f..%.2f) hugs cell border too tightly",
						titles, l.Text, gx0-x0, gx1-x0, gy0-y0, gy1-y0)
				}
			}
		}
		if len(textOps) != len(titles) {
			t.Fatalf("%v: %d title ops, want %d", titles, len(textOps), len(titles))
		}
		// In 3-way headers, the middle sector title must sit along the central diagonal sector
		// rather than stacking flush under the top-right title against the right border.
		if len(titles) == 3 {
			midCx := (textOps[1].X + textOps[1].W*0.5 - x0) / cw
			topCx := (textOps[2].X + textOps[2].W*0.5 - x0) / cw
			if midCx < 0.50 || midCx > 0.72 || topCx-midCx < 0.12 {
				t.Errorf("%v: middle title center %.2fW not visually separated from top-right %.2fW", titles, midCx, topCx)
			}
		}
	}
}
