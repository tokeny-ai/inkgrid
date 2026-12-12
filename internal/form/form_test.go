package form

import (
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func rows(n int) []map[string]any {
	out := make([]map[string]any, n)
	for i := range out {
		out[i] = map[string]any{"name": "item"}
	}
	return out
}

func render(t *testing.T, tpl *schema.Template, datasets map[string][]map[string]any) *layout.LayoutDocument {
	t.Helper()
	tpl.Normalize()
	doc, err := RenderForm(tpl, grid.NewDataContext(nil, datasets), Options{Fonts: font.NewRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func formTemplate(elems ...schema.FormElement) *schema.Template {
	return &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeForm,
		PageSetup:     schema.PageSetup{WidthMm: 210, HeightMm: 140},
		Form:          &schema.FormDef{Elements: elems},
	}
}

// texts returns the first line of every text op whose box starts inside [x0, x1).
func texts(page layout.LayoutPage, x0, x1 float64) []string {
	var out []string
	for _, op := range page.Ops {
		if op.Kind == layout.OpText && op.X >= x0 && op.X < x1 && len(op.Lines) > 0 {
			out = append(out, op.Lines[0].Text)
		}
	}
	return out
}

func linesAt(page layout.LayoutPage, pred func(op layout.DrawOp) bool) int {
	n := 0
	for _, op := range page.Ops {
		if op.Kind == layout.OpLine && pred(op) {
			n++
		}
	}
	return n
}

func TestPadBlankRowsFillsLastPage(t *testing.T) {
	border := &schema.BorderSet{Bottom: &schema.BorderSide{Width: 0.2, Color: "#000000"}}
	tpl := formTemplate(schema.FormElement{
		ID: "t", Kind: "table", XMm: 10, YMm: 20, WidthMm: 100, HeightMm: 60, Dataset: "items",
		RowHeightMm: 6, MaxRowsPerPage: 5, PadBlankRows: true,
		Columns: []schema.FormTableColumn{{WidthMm: 100, Value: "${name}", Style: &schema.Style{Border: border}}},
	})
	doc := render(t, tpl, map[string][]map[string]any{"items": rows(7)})
	if len(doc.Pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(doc.Pages))
	}
	for i, p := range doc.Pages {
		if n := linesAt(p, func(op layout.DrawOp) bool { return op.Y == op.Y2 }); n != 5 {
			t.Errorf("page %d has %d row borders, want 5 (data rows padded with blank rows)", i+1, n)
		}
	}
}

func TestEachPaginatedTableUsesItsOwnRowsPerPage(t *testing.T) {
	tpl := formTemplate(
		schema.FormElement{ID: "a", Kind: "table", XMm: 0, YMm: 10, WidthMm: 50, HeightMm: 20, Dataset: "a",
			RowHeightMm: 6, MaxRowsPerPage: 2, Columns: []schema.FormTableColumn{{WidthMm: 50, Value: "A${ROW_NUM()}"}}},
		schema.FormElement{ID: "b", Kind: "table", XMm: 100, YMm: 10, WidthMm: 50, HeightMm: 40, Dataset: "b",
			RowHeightMm: 6, MaxRowsPerPage: 5, Columns: []schema.FormTableColumn{{WidthMm: 50, Value: "B${ROW_NUM()}"}}},
	)
	doc := render(t, tpl, map[string][]map[string]any{"a": rows(4), "b": rows(3)})
	if len(doc.Pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(doc.Pages))
	}
	if got := texts(doc.Pages[0], 100, 200); len(got) != 3 || got[2] != "B3" {
		t.Fatalf("page 1 table b rows = %q, want B1..B3", got)
	}
	if got := texts(doc.Pages[1], 100, 200); len(got) != 0 {
		t.Fatalf("page 2 table b rows = %q, want none", got)
	}
	if got := texts(doc.Pages[1], 0, 100); len(got) != 2 || got[0] != "A3" {
		t.Fatalf("page 2 table a rows = %q, want A3, A4", got)
	}
}

func TestFormPagesCarryWatermark(t *testing.T) {
	tpl := formTemplate(schema.FormElement{ID: "t", Kind: "text", XMm: 10, YMm: 10, WidthMm: 50, HeightMm: 8, Value: "发票"})
	tpl.PageSetup.Watermark = &schema.Watermark{Enabled: true, Text: "仅供核对"}
	doc := render(t, tpl, nil)
	wm := doc.Pages[0].Watermark
	if wm == nil || wm.Text != "仅供核对" || wm.FontSizePt <= 0 || wm.Angle != -30 {
		t.Fatalf("watermark = %+v", wm)
	}
	// Explicitly configured horizontal (0°) watermark keeps Angle == 0 rather than forcing -30°.
	tpl.PageSetup.Watermark = &schema.Watermark{Enabled: true, Text: "水平水印", FontSize: 44, Color: "#DC2626", Opacity: 0.35, Angle: 0}
	wm0 := render(t, tpl, nil).Pages[0].Watermark
	if wm0 == nil || wm0.Angle != 0 || wm0.FontSizePt != 44 || wm0.Opacity != 0.35 {
		t.Fatalf("horizontal configured watermark = %+v", wm0)
	}
}

func TestTableCellBordersAndFillAreDrawn(t *testing.T) {
	all := &schema.BorderSide{Width: 0.2, Color: "#000000"}
	tpl := formTemplate(schema.FormElement{
		ID: "t", Kind: "table", XMm: 10, YMm: 20, WidthMm: 60, HeightMm: 30, Dataset: "items", RowHeightMm: 6,
		Columns: []schema.FormTableColumn{
			{WidthMm: 30, Value: "${name}", Style: &schema.Style{Border: &schema.BorderSet{All: all}, BgColor: "#FFF7ED"}},
			{WidthMm: 30, Value: "${name}", Style: &schema.Style{Border: &schema.BorderSet{All: all}}},
		},
	})
	doc := render(t, tpl, map[string][]map[string]any{"items": rows(1)})
	p := doc.Pages[0]
	vertical := linesAt(p, func(op layout.DrawOp) bool { return op.X == op.X2 })
	horizontal := linesAt(p, func(op layout.DrawOp) bool { return op.Y == op.Y2 })
	if vertical != 4 || horizontal != 4 {
		t.Fatalf("borders: %d vertical, %d horizontal; want 4 and 4", vertical, horizontal)
	}
	fills := 0
	for _, op := range p.Ops {
		if op.Kind == layout.OpRect && op.FillColor == "#FFF7ED" {
			fills++
		}
	}
	if fills != 1 {
		t.Fatalf("cell fills = %d, want 1", fills)
	}
}

func TestFailedExpressionsPrintErrorMarker(t *testing.T) {
	bad := "${1 +}"
	tpl := formTemplate(
		schema.FormElement{ID: "txt", Kind: "text", XMm: 10, YMm: 10, WidthMm: 60, HeightMm: 8, Value: "金额：" + bad},
		schema.FormElement{ID: "bc", Kind: "barcode", XMm: 10, YMm: 30, WidthMm: 60, HeightMm: 15, Value: bad},
		schema.FormElement{ID: "qr", Kind: "qrcode", XMm: 80, YMm: 30, WidthMm: 20, HeightMm: 20, Value: bad},
		schema.FormElement{ID: "t", Kind: "table", XMm: 10, YMm: 60, WidthMm: 60, HeightMm: 20, Dataset: "items", RowHeightMm: 6,
			Columns: []schema.FormTableColumn{{WidthMm: 60, Value: bad}}},
	)
	doc := render(t, tpl, map[string][]map[string]any{"items": rows(1)})
	var marked []layout.DrawOp
	for _, op := range doc.Pages[0].Ops {
		switch op.Kind {
		case layout.OpBarcode, layout.OpQRCode:
			// A scannable "#ERR" (or blank) symbol could be read into a business system.
			t.Fatalf("%s symbol drawn for a failed expression (content %q)", op.Kind, op.Content)
		case layout.OpText:
			if len(op.Lines) != 1 || op.Lines[0].Text != "#ERR" {
				t.Fatalf("text op at (%.0f,%.0f) shows %+v, want #ERR", op.X, op.Y, op.Lines)
			}
			marked = append(marked, op)
		}
	}
	// Text element, barcode box, QR box and table cell each show the marker inside their own box.
	want := [][2]float64{{10, 10}, {10, 30}, {80, 30}, {10.6, 60.3}}
	if len(marked) != len(want) {
		t.Fatalf("got %d #ERR markers, want %d", len(marked), len(want))
	}
	for _, w := range want {
		found := false
		for _, op := range marked {
			found = found || (op.X == w[0] && op.Y == w[1])
		}
		if !found {
			t.Errorf("no #ERR marker in the box at (%.1f, %.1f)", w[0], w[1])
		}
	}
}

func TestLongTextStaysInsideItsBox(t *testing.T) {
	long := strings.Repeat("华东一号智能仓发货", 8)
	tpl := formTemplate(
		schema.FormElement{ID: "txt", Kind: "text", XMm: 10, YMm: 10, WidthMm: 30, HeightMm: 8, Value: long},
		schema.FormElement{ID: "t", Kind: "table", XMm: 10, YMm: 40, WidthMm: 20, HeightMm: 30, Dataset: "items", RowHeightMm: 6,
			Columns: []schema.FormTableColumn{{WidthMm: 20, Value: long}}},
	)
	doc := render(t, tpl, map[string][]map[string]any{"items": rows(1)})
	n := 0
	for _, op := range doc.Pages[0].Ops {
		if op.Kind != layout.OpText {
			continue
		}
		n++
		if len(op.Lines) == 0 {
			t.Fatalf("text at (%.1f,%.1f) dropped entirely", op.X, op.Y)
		}
		em := layout.PtToMM(op.FontSizePt)
		for _, l := range op.Lines {
			if l.OffsetY+em > op.H+0.01 || l.OffsetX+l.WidthMm > op.W+0.01 {
				t.Fatalf("text at (%.1f,%.1f) leaves its %.1fx%.1f box: line %q ends at (%.2f, %.2f), %d lines at %.1fpt",
					op.X, op.Y, op.W, op.H, l.Text, l.OffsetX+l.WidthMm, l.OffsetY+em, len(op.Lines), op.FontSizePt)
			}
		}
	}
	if n != 2 {
		t.Fatalf("text ops = %d, want 2", n)
	}
}
