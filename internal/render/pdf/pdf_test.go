package pdf

import (
	"bytes"
	"testing"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/form"
	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/internal/paginator"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func TestPOC2_VectorPDFAndCJKSubset(t *testing.T) {
	// 1. Test Chinese Grid Report with Fixed-Row Blank Padding, Diagonal Header, RMB, PageSum
	tpl := &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeGrid,
		Name:          "三联采购送货单",
		PageSetup: schema.PageSetup{
			Paper:   schema.PaperDot241_2,
			Margins: schema.Margins{Top: 8, Right: 10, Bottom: 8, Left: 10},
		},
		Styles: map[string]schema.Style{
			"title": {FontSize: 15, Bold: boolPtr(true), Align: "center", Valign: "middle"},
			"th":    {FontSize: 9.5, Bold: boolPtr(true), Align: "center", Valign: "middle", BgColor: "#F1F5F9", Border: &schema.BorderSet{All: &schema.BorderSide{Width: 0.25, Color: "#334155"}}},
			"td":    {FontSize: 9, Align: "left", Valign: "middle", Border: &schema.BorderSet{All: &schema.BorderSide{Width: 0.2, Color: "#475569"}}},
			"money": {Extends: "td", Align: "right", Format: "#,##0.00"},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 14}, {WidthMm: 78}, {WidthMm: 26}, {WidthMm: 30}, {WidthMm: 35}, {WidthMm: 38}},
			Rows: []schema.RowDef{
				{HeightMm: 12, Band: schema.BandReportHeader},
				{HeightMm: 9, Band: schema.BandPageHeader},
				{HeightMm: 8, Band: schema.BandDetail},
				{HeightMm: 8, Band: schema.BandPageFooter},
				{HeightMm: 9, Band: schema.BandReportFooter},
			},
			Pagination: schema.PaginationDef{
				FixedDetailRowsPerPage: 6,
				PadBlankRows:           true,
				BlankRowTemplateRow:    2,
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, ColSpan: 6, Kind: schema.CellText, Value: "星辰精密制造 · 三联采购送货单", StyleRef: "title"},
				{Row: 1, Col: 0, Kind: schema.CellDiagonal, Diagonal: &schema.DiagonalDef{Titles: []string{"行", "项"}}, StyleRef: "th"},
				{Row: 1, Col: 1, Kind: schema.CellText, Value: "物料名称与规格", StyleRef: "th"},
				{Row: 1, Col: 2, Kind: schema.CellText, Value: "数量", StyleRef: "th"},
				{Row: 1, Col: 3, Kind: schema.CellText, Value: "单价(元)", StyleRef: "th"},
				{Row: 1, Col: 4, Kind: schema.CellText, Value: "金额(元)", StyleRef: "th"},
				{Row: 1, Col: 5, Kind: schema.CellText, Value: "物料条码", StyleRef: "th"},
				{Row: 2, Col: 0, Kind: schema.CellFormula, Formula: "=ROW_NUM()", LeftParent: "B3", StyleRef: "td"},
				{Row: 2, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "name", Mode: "list"}, Expand: schema.ExpandDown, StyleRef: "td"},
				{Row: 2, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "qty", Mode: "list"}, LeftParent: "B3", StyleRef: "money"},
				{Row: 2, Col: 3, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "price", Mode: "list"}, LeftParent: "B3", StyleRef: "money"},
				{Row: 2, Col: 4, Kind: schema.CellFormula, Formula: "=C3 * D3", LeftParent: "B3", StyleRef: "money"},
				{Row: 2, Col: 5, Kind: schema.CellBarcode, Barcode: &schema.BarcodeSpec{Format: "code128", Value: "${items[0].sku}", ShowText: false}, LeftParent: "B3", StyleRef: "td"},
				{Row: 3, Col: 0, ColSpan: 4, Kind: schema.CellText, Value: "第 ${PAGE_NUM()} 页 / 共 ${TOTAL_PAGES()} 页（本页小计）", StyleRef: "td"},
				{Row: 3, Col: 4, ColSpan: 2, Kind: schema.CellFormula, Formula: "=PAGE_SUM(E3)", StyleRef: "money"},
				{Row: 4, Col: 0, ColSpan: 4, Kind: schema.CellFormula, Formula: "=\"合计人民币（大写）：\" + RMB(SUM(E3))", StyleRef: "td"},
				{Row: 4, Col: 4, ColSpan: 2, Kind: schema.CellFormula, Formula: "=SUM(E3)", StyleRef: "money"},
			},
		},
	}
	tpl.Normalize()
	dc := grid.NewDataContext(nil, map[string][]map[string]any{
		"items": {
			{"sku": "IG-2026-001", "name": "精密伺服电机 SGM7G-13AFC61", "qty": 2, "price": "2480.00"},
			{"sku": "IG-2026-002", "name": "行星减速机 PXW90-10", "qty": 4, "price": "650.50"},
			{"sku": "IG-2026-003", "name": "工业编码器电缆 5m", "qty": 10, "price": "45.00"},
		},
	})

	start := time.Now()
	sheet, err := grid.Expand(tpl, dc)
	if err != nil {
		t.Fatalf("expand failed: %v", err)
	}
	doc, err := paginator.PaginateGrid(sheet, paginator.Options{})
	if err != nil {
		t.Fatalf("paginate failed: %v", err)
	}
	pdfBytes, err := Render(doc, Options{})
	dur := time.Since(start)
	if err != nil {
		t.Fatalf("pdf render failed: %v", err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("invalid PDF header")
	}
	t.Logf("POC-2 Grid+BlankPad+Diagonal+Barcode PDF: %d bytes (%.1f KB) in %v, pages=%d",
		len(pdfBytes), float64(len(pdfBytes))/1024.0, dur, len(doc.Pages))

	// 2. Test Form Precision Pre-printed Waybill with QRCode + Barcode + Offset Calibration
	formTpl := &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeForm,
		Name:          "WMS电子面单",
		PageSetup:     schema.PageSetup{Paper: schema.PaperLabel100150, Margins: schema.Margins{Top: 3, Right: 3, Bottom: 3, Left: 3}},
		Form: &schema.FormDef{
			Elements: []schema.FormElement{
				{ID: "box", Kind: "rect", XMm: 3, YMm: 3, WidthMm: 94, HeightMm: 144, LineWidthMm: 0.4, StrokeColor: "#0F172A"},
				{ID: "title", Kind: "text", XMm: 6, YMm: 6, WidthMm: 60, HeightMm: 8, Value: "墨格极速达 · 电子面单", Style: &schema.Style{FontSize: 12, Bold: boolPtr(true)}},
				{ID: "bc", Kind: "barcode", XMm: 8, YMm: 18, WidthMm: 84, HeightMm: 18, BarcodeFormat: "code128", Value: "IG9876543210CN", ShowText: true},
				{ID: "qr", Kind: "qrcode", XMm: 68, YMm: 112, WidthMm: 24, HeightMm: 24, Value: "https://inkgrid.dev/track/IG9876543210CN"},
			},
		},
	}
	formTpl.Normalize()
	t2 := time.Now()
	fdoc, err := form.RenderForm(formTpl, nil, form.Options{PrintOffset: schema.OffsetMm{X: 0.5, Y: -0.3}})
	if err != nil {
		t.Fatalf("form render failed: %v", err)
	}
	fpdf, err := Render(fdoc, Options{})
	fdur := time.Since(t2)
	if err != nil {
		t.Fatalf("form pdf failed: %v", err)
	}
	t.Logf("POC-2 Form Waybill PDF (Barcode+QR+Offset): %d bytes (%.1f KB) in %v",
		len(fpdf), float64(len(fpdf))/1024.0, fdur)
}

func boolPtr(b bool) *bool { return &b }
