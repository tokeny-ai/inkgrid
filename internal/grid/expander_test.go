package grid

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func TestCrossTabAndSubtotals(t *testing.T) {
	tpl := &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeGrid,
		Name:          "大区季度交叉销售表",
		PageSetup:     schema.PageSetup{Paper: schema.PaperA4, Margins: schema.Margins{Top: 10, Right: 10, Bottom: 10, Left: 10}},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 25}, {WidthMm: 25}, {WidthMm: 25}, {WidthMm: 28}},
			Rows: []schema.RowDef{
				{HeightMm: 10, Band: schema.BandReportHeader},
				{HeightMm: 8, Band: schema.BandPageHeader},
				{HeightMm: 8, Band: schema.BandDetail},
				{HeightMm: 8, Band: schema.BandReportFooter},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, ColSpan: 4, Kind: schema.CellText, Value: "2026 年度大区×季度销售交叉汇总表"},
				{Row: 1, Col: 0, ColSpan: 2, Kind: schema.CellDiagonal, Diagonal: &schema.DiagonalDef{Titles: []string{"大区/城市", "季度"}}},
				{Row: 1, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "sales", Field: "quarter", Mode: "group"}, Expand: schema.ExpandRight},
				{Row: 1, Col: 3, Kind: schema.CellText, Value: "大区小计"},
				{Row: 2, Col: 0, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "sales", Field: "region", Mode: "group"}, Expand: schema.ExpandDown},
				{Row: 2, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "sales", Field: "city", Mode: "group"}, Expand: schema.ExpandDown, LeftParent: "A3"},
				{Row: 2, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "sales", Field: "amount", Mode: "summary", SummaryOp: "sum"}, LeftParent: "B3", TopParent: "C2", Style: &schema.Style{Format: "#,##0.00"}},
				{Row: 2, Col: 3, Kind: schema.CellFormula, Formula: "=SUM(C3)", LeftParent: "B3", TopParent: "none", Style: &schema.Style{Format: "#,##0.00"}},
				{Row: 3, Col: 0, ColSpan: 2, Kind: schema.CellText, Value: "季度合计"},
				{Row: 3, Col: 2, Kind: schema.CellFormula, Formula: "=SUM(C3)", LeftParent: "none", TopParent: "C2", Style: &schema.Style{Format: "#,##0.00"}},
				{Row: 3, Col: 3, Kind: schema.CellFormula, Formula: "=SUM(D3)", LeftParent: "none", TopParent: "none", Style: &schema.Style{Format: "#,##0.00"}},
			},
		},
	}
	tpl.Normalize()
	if err := schema.Validate(tpl); err != nil {
		t.Fatalf("validate failed: %v", err)
	}

	dc := NewDataContext(nil, map[string][]map[string]any{
		"sales": {
			{"region": "华东", "city": "上海", "quarter": "Q1", "amount": 100.5},
			{"region": "华东", "city": "上海", "quarter": "Q2", "amount": 200.25},
			{"region": "华东", "city": "杭州", "quarter": "Q1", "amount": 150.0},
			{"region": "华北", "city": "北京", "quarter": "Q1", "amount": 300.0},
			{"region": "华北", "city": "北京", "quarter": "Q2", "amount": 400.0},
		},
	})

	sheet, err := Expand(tpl, dc)
	if err != nil {
		t.Fatalf("expand failed: %v", err)
	}

	// Expected rows: 1 title + 1 header + 3 city rows (上海, 杭州, 北京) + 1 footer = 6 rows
	if sheet.RowCount != 6 {
		t.Fatalf("RowCount = %d, want 6", sheet.RowCount)
	}
	// Expected cols: region + city + Q1 + Q2 + subtotal = 5 cols
	if sheet.ColCount != 5 {
		t.Fatalf("ColCount = %d, want 5", sheet.ColCount)
	}

	cellAt := func(r, c int) *ExpandedCell {
		for i := range sheet.Cells {
			if sheet.Cells[i].Row == r && sheet.Cells[i].Col == c {
				return &sheet.Cells[i]
			}
		}
		return nil
	}

	// Title row should auto-stretch across all 5 columns!
	if title := cellAt(0, 0); title == nil || title.ColSpan != 5 {
		t.Fatalf("expected title ColSpan=5, got %+v", title)
	}
	// 华东 should span 2 rows (上海 + 杭州)
	if hd := cellAt(2, 0); hd == nil || hd.DisplayText != "华东" || hd.RowSpan != 2 {
		t.Fatalf("expected 华东 RowSpan=2, got %+v", hd)
	}
	// 上海 Q1 = 100.50, Q2 = 200.25, row subtotal = 300.75
	if v := cellAt(2, 4); v == nil || v.DisplayText != "300.75" {
		t.Fatalf("expected 上海 subtotal 300.75, got %+v", v)
	}
	// Q1 column total = 100.5 + 150 + 300 = 550.50
	if v := cellAt(5, 2); v == nil || v.DisplayText != "550.50" {
		t.Fatalf("expected Q1 total 550.50, got %+v", v)
	}
	// Grand total = 1150.75
	if v := cellAt(5, 4); v == nil || v.DisplayText != "1,150.75" {
		t.Fatalf("expected grand total 1,150.75, got %+v", v)
	}
}

func TestCyclicParentDetection(t *testing.T) {
	tpl := &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeGrid,
		Name:          "cycle",
		PageSetup:     schema.PageSetup{Paper: schema.PaperA4, Margins: schema.Margins{Top: 10, Right: 10, Bottom: 10, Left: 10}},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 20}, {WidthMm: 20}},
			Rows:    []schema.RowDef{{HeightMm: 8}},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, Kind: schema.CellText, Value: "A", LeftParent: "B1"},
				{Row: 0, Col: 1, Kind: schema.CellText, Value: "B", LeftParent: "A1"},
			},
		},
	}
	tpl.Normalize()
	_, err := Expand(tpl, nil)
	if err == nil || !strings.Contains(err.Error(), "inkgrid.grid.cyclic_parent") {
		t.Fatalf("expected cyclic_parent error, got %v", err)
	}
}

func TestPOC1_10KRowsPerformance(t *testing.T) {
	tpl := &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeGrid,
		Name:          "10K明细压力测试",
		PageSetup:     schema.PageSetup{Paper: schema.PaperA4, Margins: schema.Margins{Top: 10, Right: 10, Bottom: 10, Left: 10}},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 15}, {WidthMm: 50}, {WidthMm: 25}, {WidthMm: 30}, {WidthMm: 35}},
			Rows: []schema.RowDef{
				{HeightMm: 8, Band: schema.BandPageHeader},
				{HeightMm: 7, Band: schema.BandDetail},
				{HeightMm: 8, Band: schema.BandReportFooter},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, Kind: schema.CellText, Value: "序号"},
				{Row: 0, Col: 1, Kind: schema.CellText, Value: "物料名称"},
				{Row: 0, Col: 2, Kind: schema.CellText, Value: "数量"},
				{Row: 0, Col: 3, Kind: schema.CellText, Value: "单价"},
				{Row: 0, Col: 4, Kind: schema.CellText, Value: "金额"},
				{Row: 1, Col: 0, Kind: schema.CellFormula, Formula: "=ROW_NUM()", LeftParent: "B2"},
				{Row: 1, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "name", Mode: "list"}, Expand: schema.ExpandDown},
				{Row: 1, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "qty", Mode: "list"}, LeftParent: "B2"},
				{Row: 1, Col: 3, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "price", Mode: "list"}, LeftParent: "B2"},
				{Row: 1, Col: 4, Kind: schema.CellFormula, Formula: "=C2 * D2", LeftParent: "B2", Style: &schema.Style{Format: "#,##0.00"}},
				{Row: 2, Col: 0, ColSpan: 4, Kind: schema.CellFormula, Formula: "=\"合计：\" + RMB(SUM(E2))", LeftParent: "none"},
				{Row: 2, Col: 4, Kind: schema.CellFormula, Formula: "=SUM(E2)", LeftParent: "none", Style: &schema.Style{Format: "#,##0.00"}},
			},
		},
	}
	tpl.Normalize()

	rows := make([]map[string]any, 10000)
	for i := 0; i < 10000; i++ {
		rows[i] = map[string]any{
			"name":  fmt.Sprintf("高精度伺服组件-%05d", i+1),
			"qty":   (i % 10) + 1,
			"price": "12.50",
		}
	}
	dc := NewDataContext(nil, map[string][]map[string]any{"items": rows})

	start := time.Now()
	sheet, err := Expand(tpl, dc)
	dur := time.Since(start)
	if err != nil {
		t.Fatalf("10k expand failed: %v", err)
	}
	if sheet.RowCount != 10002 {
		t.Fatalf("expected 10002 rows, got %d", sheet.RowCount)
	}
	t.Logf("POC-1 10,000 rows expanded (with ROW_NUM + C2*D2 + SUM + RMB) in %v", dur)
}

func TestHarmonizeOuterTableBordersAndRespectExplicitOverrides(t *testing.T) {
	thin := &schema.BorderSide{Width: 0.20, Color: "#475569", Style: "solid"}
	med := &schema.BorderSide{Width: 0.35, Color: "#1E293B", Style: "solid"}
	customThick := &schema.BorderSide{Width: 0.60, Color: "#DC2626", Style: "solid"}

	tpl := &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeGrid,
		Name:          "outer-border-harmonize",
		PageSetup:     schema.PageSetup{Paper: schema.PaperA4, Margins: schema.Margins{Top: 10, Right: 10, Bottom: 10, Left: 10}},
		Styles: map[string]schema.Style{
			"title": {FontSize: 15},
			"th":    {FontSize: 9, Border: &schema.BorderSet{All: med}},
			"td":    {FontSize: 9, Border: &schema.BorderSet{All: thin}},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 40}, {WidthMm: 40}, {WidthMm: 40}},
			Rows: []schema.RowDef{
				{HeightMm: 10, Band: schema.BandReportHeader},
				{HeightMm: 10, Band: schema.BandPageHeader},
				{HeightMm: 8, Band: schema.BandDetail},
				{HeightMm: 8, Band: schema.BandReportFooter},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, ColSpan: 3, Kind: schema.CellText, Value: "标题", StyleRef: "title"},
				{Row: 1, Col: 0, Kind: schema.CellText, Value: "H1", StyleRef: "th"},
				{Row: 1, Col: 1, Kind: schema.CellText, Value: "H2", StyleRef: "th"},
				{Row: 1, Col: 2, Kind: schema.CellText, Value: "H3", StyleRef: "th"},
				{Row: 2, Col: 0, Kind: schema.CellText, Value: "D1", StyleRef: "td"},
				{Row: 2, Col: 1, Kind: schema.CellText, Value: "D2", StyleRef: "td"},
				{Row: 2, Col: 2, Kind: schema.CellText, Value: "D3", StyleRef: "td"},
				{Row: 3, Col: 0, Kind: schema.CellText, Value: "F1", StyleRef: "td", Style: &schema.Style{Border: &schema.BorderSet{Left: customThick}}},
				{Row: 3, Col: 1, Kind: schema.CellText, Value: "F2", StyleRef: "td"},
				{Row: 3, Col: 2, Kind: schema.CellText, Value: "F3", StyleRef: "td"},
			},
		},
	}
	tpl.Normalize()
	sheet, err := Expand(tpl, nil)
	if err != nil {
		t.Fatalf("Expand failed: %v", err)
	}
	cellAt := func(r, c int) *ExpandedCell {
		for i := range sheet.Cells {
			if sheet.Cells[i].Row == r && sheet.Cells[i].Col == c {
				return &sheet.Cells[i]
			}
		}
		return nil
	}
	// Title row stays unbordered
	if c := cellAt(0, 0); c.Style.BorderLeft != nil || c.Style.BorderBottom != nil {
		t.Fatalf("title row unexpectedly bordered: %+v", c.Style)
	}
	// Detail leftmost cell gets harmonized 0.35mm outer left wall while keeping 0.20mm internal right divider
	d1 := cellAt(2, 0)
	if d1.Style.BorderLeft.Width != 0.35 || d1.Style.BorderLeft.Color != "#1E293B" {
		t.Fatalf("detail left outer border = %+v, want 0.35mm #1E293B", d1.Style.BorderLeft)
	}
	if d1.Style.BorderRight.Width != 0.20 {
		t.Fatalf("detail internal right border = %+v, want 0.20mm", d1.Style.BorderRight)
	}
	// Detail rightmost cell gets harmonized 0.35mm outer right wall
	d3 := cellAt(2, 2)
	if d3.Style.BorderRight.Width != 0.35 || d3.Style.BorderRight.Color != "#1E293B" {
		t.Fatalf("detail right outer border = %+v, want 0.35mm #1E293B", d3.Style.BorderRight)
	}
	// Explicit inline border override (0.60mm #DC2626) on F1 left is preserved verbatim, while F1 bottom gets 0.35mm outer bottom
	f1 := cellAt(3, 0)
	if f1.Style.BorderLeft.Width != 0.60 || f1.Style.BorderLeft.Color != "#DC2626" {
		t.Fatalf("explicit inline left border lost: %+v", f1.Style.BorderLeft)
	}
	if f1.Style.BorderBottom.Width != 0.35 {
		t.Fatalf("footer bottom outer border = %+v, want 0.35mm", f1.Style.BorderBottom)
	}
}
