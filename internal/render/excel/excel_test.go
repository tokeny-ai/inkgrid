package excel

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func TestPOC3_Excel10KRowsExport(t *testing.T) {
	tpl := &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeGrid,
		Name:          "10K明细导出",
		PageSetup:     schema.PageSetup{Paper: schema.PaperA4, Margins: schema.Margins{Top: 10, Right: 10, Bottom: 10, Left: 10}},
		Styles: map[string]schema.Style{
			"th":    {FontSize: 10, Bold: ptrBool(true), Align: "center", BgColor: "#E2E8F0", Border: &schema.BorderSet{All: &schema.BorderSide{Width: 0.25, Color: "#334155"}}},
			"td":    {FontSize: 9.5, Border: &schema.BorderSet{All: &schema.BorderSide{Width: 0.2, Color: "#94A3B8"}}},
			"money": {Extends: "td", Align: "right", Format: "#,##0.00"},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 14}, {WidthMm: 48}, {WidthMm: 22}, {WidthMm: 26}, {WidthMm: 30}},
			Rows: []schema.RowDef{
				{HeightMm: 9, Band: schema.BandPageHeader},
				{HeightMm: 7, Band: schema.BandDetail},
				{HeightMm: 9, Band: schema.BandReportFooter},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, Kind: schema.CellText, Value: "序号", StyleRef: "th"},
				{Row: 0, Col: 1, Kind: schema.CellText, Value: "商品名称", StyleRef: "th"},
				{Row: 0, Col: 2, Kind: schema.CellText, Value: "数量", StyleRef: "th"},
				{Row: 0, Col: 3, Kind: schema.CellText, Value: "单价", StyleRef: "th"},
				{Row: 0, Col: 4, Kind: schema.CellText, Value: "金额", StyleRef: "th"},
				{Row: 1, Col: 0, Kind: schema.CellFormula, Formula: "=ROW_NUM()", LeftParent: "B2", StyleRef: "td"},
				{Row: 1, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "name", Mode: "list"}, Expand: schema.ExpandDown, StyleRef: "td"},
				{Row: 1, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "qty", Mode: "list"}, LeftParent: "B2", StyleRef: "td"},
				{Row: 1, Col: 3, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "price", Mode: "list"}, LeftParent: "B2", StyleRef: "money"},
				{Row: 1, Col: 4, Kind: schema.CellFormula, Formula: "=C2 * D2", LeftParent: "B2", StyleRef: "money"},
				{Row: 2, Col: 0, ColSpan: 4, Kind: schema.CellFormula, Formula: "=\"合计：\" + RMB(SUM(E2))", StyleRef: "th"},
				{Row: 2, Col: 4, Kind: schema.CellFormula, Formula: "=SUM(E2)", StyleRef: "money"},
			},
		},
	}
	tpl.Normalize()

	rows := make([]map[string]any, 10000)
	for i := 0; i < 10000; i++ {
		rows[i] = map[string]any{"name": fmt.Sprintf("精密轴承-B%05d", i+1), "qty": 5, "price": "19.80"}
	}
	dc := grid.NewDataContext(nil, map[string][]map[string]any{"items": rows})

	sheet, err := grid.Expand(tpl, dc)
	if err != nil {
		t.Fatalf("expand failed: %v", err)
	}
	start := time.Now()
	xlsxBytes, err := Render(sheet)
	dur := time.Since(start)
	if err != nil {
		t.Fatalf("excel render failed: %v", err)
	}

	// Open with excelize to guarantee valid workbook
	wb, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		t.Fatalf("re-open xlsx failed: %v", err)
	}
	defer wb.Close()
	val, _ := wb.GetCellValue("10K明细导出", "E10002")
	if val != "990,000.00" && val != "990000" {
		t.Fatalf("unexpected grand total cell E10002: %q", val)
	}
	t.Logf("POC-3 Excel 10,000 rows (.xlsx): %d bytes (%.1f KB) in %v, E10002=%s",
		len(xlsxBytes), float64(len(xlsxBytes))/1024.0, dur, val)
}

func ptrBool(b bool) *bool { return &b }
