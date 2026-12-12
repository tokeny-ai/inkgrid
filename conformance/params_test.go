package conformance

import (
	"testing"

	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func TestParameterDefaultsApplyWhenNotPassed(t *testing.T) {
	tpl := gridTpl([]float64{80}, []schema.RowDef{{}, {}, {}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellText, Value: "单号：${orderNo}"},
		{Row: 1, Col: 0, Kind: schema.CellFormula, Formula: "=rate * 2"},
		{Row: 2, Col: 0, Kind: schema.CellFormula, Formula: `=IF(showTax, "含税", "不含税")`},
	})
	tpl.Parameters = []schema.Parameter{
		{Name: "orderNo", Type: "string", DefaultValue: "SH-001"},
		{Name: "rate", Type: "number", DefaultValue: "0.13"},
		{Name: "showTax", Type: "boolean", DefaultValue: "false"},
	}
	cases := []struct {
		name   string
		params map[string]any
		want   map[string]string
	}{
		{"defaults", nil, map[string]string{"A1": "单号：SH-001", "A2": "0.26", "A3": "不含税"}},
		{"caller wins", map[string]any{"orderNo": "X-9", "rate": 1, "showTax": true}, map[string]string{"A1": "单号：X-9", "A2": "2", "A3": "含税"}},
		{"null falls back", map[string]any{"orderNo": nil}, map[string]string{"A1": "单号：SH-001"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := render(t, tpl, tc.params, nil).Sheet
			for coord, want := range tc.want {
				if got := instances(s, coord); len(got) != 1 || got[0].DisplayText != want {
					t.Errorf("%s = %+v, want %q", coord, got, want)
				}
			}
		})
	}
}

func TestFailedPageExpressionRendersErrorMarker(t *testing.T) {
	tpl := gridTpl([]float64{80}, []schema.RowDef{{Band: schema.BandPageFooter}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellText, Value: "第${PAGE_NUM()}页 ${NO_SUCH_FN()}"},
	})
	p := render(t, tpl, nil, nil).Document.Pages[0]
	if _, ok := findText(p, "NO_SUCH_FN"); ok {
		t.Fatalf("raw expression source leaked onto the page: %+v", pageTexts(p))
	}
	if _, ok := findText(p, "#ERR"); !ok {
		t.Fatalf("want #ERR marker, got %+v", pageTexts(p))
	}
}

func TestFailedBarcodeAndQRShowErrorTextNotSymbol(t *testing.T) {
	tpl := gridTpl([]float64{40, 30}, []schema.RowDef{{HeightMm: 20}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellBarcode, Barcode: &schema.BarcodeSpec{Format: "code128", Value: "${NO_SUCH_FN(no)}"}},
		{Row: 0, Col: 1, Kind: schema.CellQRCode, QRCode: &schema.QRCodeSpec{Value: "https://x/${NO_SUCH_FN(no)}"}},
	})
	p := render(t, tpl, nil, nil).Document.Pages[0]
	errTexts := 0
	for _, op := range p.Ops {
		switch op.Kind {
		case layout.OpBarcode, layout.OpQRCode:
			t.Fatalf("a symbol was drawn for a failed value: %+v", op)
		case layout.OpText:
			if len(op.Lines) == 1 && op.Lines[0].Text == "#ERR" {
				errTexts++
			}
		}
	}
	if errTexts != 2 {
		t.Fatalf("want a visible #ERR in both cells, got %d: %+v", errTexts, pageTexts(p))
	}
}

func TestApplyParamDefaultsReturnsPlainScalars(t *testing.T) {
	tpl := &schema.Template{Parameters: []schema.Parameter{
		{Name: "rate", Type: "number", DefaultValue: "0.13"},
		{Name: "on", Type: "boolean", DefaultValue: "true"},
		{Name: "day", Type: "date", DefaultValue: "2026-01-01"},
		{Name: "given", Type: "string", DefaultValue: "unused"},
	}}
	in := map[string]any{"given": "x"}
	out := engine.ApplyParamDefaults(tpl, in)
	if len(in) != 1 {
		t.Fatalf("input map was modified: %v", in)
	}
	want := map[string]any{"rate": 0.13, "on": true, "day": "2026-01-01", "given": "x"}
	for k, w := range want {
		if out[k] != w {
			t.Errorf("%s = %#v, want %#v", k, out[k], w)
		}
	}
	if got := engine.ApplyParamDefaults(nil, nil); got == nil || len(got) != 0 {
		t.Errorf("nil template/params: got %#v, want empty map", got)
	}
}
