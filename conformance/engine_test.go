package conformance

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

type data = map[string][]map[string]any

func gridTpl(cols []float64, rows []schema.RowDef, cells []schema.GridCellDef) *schema.Template {
	cd := make([]schema.ColumnDef, len(cols))
	for i, w := range cols {
		cd[i] = schema.ColumnDef{WidthMm: w}
	}
	return &schema.Template{
		Mode:      schema.ModeGrid,
		Name:      "conformance",
		PageSetup: schema.PageSetup{Paper: schema.PaperA4, Margins: schema.Margins{Top: 10, Right: 10, Bottom: 10, Left: 10}},
		Grid:      &schema.GridDef{Columns: cd, Rows: rows, Cells: cells},
	}
}

func render(t *testing.T, tpl *schema.Template, params map[string]any, ds data) *engine.RenderOutput {
	t.Helper()
	out, err := engine.RenderLayout(engine.RenderInput{Template: tpl, Params: params, Datasets: ds})
	if err != nil {
		t.Fatalf("RenderLayout: %v", err)
	}
	return out
}

// instances returns every expanded instance of a template cell, in sheet order.
func instances(s *grid.ExpandedSheet, coord string) []grid.ExpandedCell {
	var out []grid.ExpandedCell
	for _, c := range s.Cells {
		if c.OriginCoord == coord {
			out = append(out, c)
		}
	}
	return out
}

type placedText struct {
	text string
	y    float64
}

func pageTexts(p layout.LayoutPage) []placedText {
	var out []placedText
	for _, op := range p.Ops {
		if op.Kind != layout.OpText {
			continue
		}
		var sb strings.Builder
		for _, l := range op.Lines {
			sb.WriteString(l.Text)
		}
		out = append(out, placedText{text: sb.String(), y: op.Y})
	}
	return out
}

func findText(p layout.LayoutPage, sub string) (placedText, bool) {
	for _, pt := range pageTexts(p) {
		if strings.Contains(pt.text, sub) {
			return pt, true
		}
	}
	return placedText{}, false
}

func field(ds, f, mode string) *schema.FieldBinding {
	return &schema.FieldBinding{Dataset: ds, Field: f, Mode: mode}
}

var thin = &schema.BorderSet{All: &schema.BorderSide{Width: 0.2}}

func TestHeaderAboveRightExpansionIsStretched(t *testing.T) {
	tpl := gridTpl([]float64{20, 20, 20}, []schema.RowDef{
		{Band: schema.BandPageHeader}, {Band: schema.BandPageHeader}, {Band: schema.BandDetail},
	}, []schema.GridCellDef{
		{Row: 0, Col: 0, RowSpan: 2, Kind: schema.CellText, Value: "地区"},
		{Row: 0, Col: 1, Kind: schema.CellText, Value: "季度销售额"},
		{Row: 0, Col: 2, RowSpan: 2, Kind: schema.CellText, Value: "合计"},
		{Row: 1, Col: 1, Kind: schema.CellField, Binding: field("s", "q", "group"), Expand: schema.ExpandRight},
		{Row: 2, Col: 0, Kind: schema.CellField, Binding: field("s", "region", "group"), Expand: schema.ExpandDown},
		{Row: 2, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "s", Field: "amt", Mode: "summary"}, LeftParent: "A3", TopParent: "B2"},
		{Row: 2, Col: 2, Kind: schema.CellFormula, Formula: "=SUM(B3)", LeftParent: "A3", TopParent: "none"},
	})
	out := render(t, tpl, nil, data{"s": {
		{"region": "华东", "q": "Q1", "amt": 10}, {"region": "华东", "q": "Q2", "amt": 20},
		{"region": "华北", "q": "Q1", "amt": 5}, {"region": "华北", "q": "Q3", "amt": 7},
	}})
	hdr := instances(out.Sheet, "B1")
	if len(hdr) != 1 || hdr[0].ColSpan != 3 || hdr[0].Col != 1 {
		t.Fatalf("header above 3 expanded quarters: got %d instance(s) %+v, want one cell spanning 3 columns", len(hdr), hdr)
	}
	totals := instances(out.Sheet, "C3")
	if len(totals) != 2 || totals[0].DisplayText != "30" || totals[1].DisplayText != "12" {
		t.Fatalf("region totals = %+v", totals)
	}
}

func TestStaticCellFollowsGroupParentScope(t *testing.T) {
	cases := []struct {
		name  string
		tpl   *schema.Template
		ds    data
		coord string
		want  []string // DisplayText per instance
		spans []int    // RowSpan or ColSpan per instance
		horiz bool
	}{
		{
			name: "group total next to list child spans and sums the group",
			tpl: gridTpl([]float64{20, 20, 20, 20}, []schema.RowDef{{Band: schema.BandDetail}}, []schema.GridCellDef{
				{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("s", "region", "group"), Expand: schema.ExpandDown},
				{Row: 0, Col: 1, Kind: schema.CellFormula, Formula: "=SUM(D1)", LeftParent: "A1"},
				{Row: 0, Col: 2, Kind: schema.CellField, Binding: field("s", "item", "list"), Expand: schema.ExpandDown, LeftParent: "A1"},
				{Row: 0, Col: 3, Kind: schema.CellField, Binding: field("s", "amt", "list"), LeftParent: "C1"},
			}),
			ds: data{"s": {
				{"region": "华东", "item": "a", "amt": 1}, {"region": "华东", "item": "b", "amt": 2},
				{"region": "华北", "item": "c", "amt": 5},
			}},
			coord: "B1", want: []string{"3", "5"}, spans: []int{2, 1},
		},
		{
			name: "year total under year/quarter header spans and sums the year",
			tpl: gridTpl([]float64{20, 20}, []schema.RowDef{{Band: schema.BandPageHeader}, {Band: schema.BandPageHeader}, {Band: schema.BandDetail}, {Band: schema.BandDetail}}, []schema.GridCellDef{
				{Row: 0, Col: 1, Kind: schema.CellField, Binding: field("s", "year", "group"), Expand: schema.ExpandRight},
				{Row: 1, Col: 1, Kind: schema.CellField, Binding: field("s", "q", "group"), Expand: schema.ExpandRight},
				{Row: 2, Col: 0, Kind: schema.CellText, Value: "金额"},
				{Row: 2, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "s", Field: "amt", Mode: "summary"}, LeftParent: "none"},
				{Row: 3, Col: 0, Kind: schema.CellText, Value: "年度合计"},
				{Row: 3, Col: 1, Kind: schema.CellFormula, Formula: "=SUM(B3)", TopParent: "B1"},
			}),
			ds: data{"s": {
				{"year": "2025", "q": "Q1", "amt": 1}, {"year": "2025", "q": "Q2", "amt": 2},
				{"year": "2026", "q": "Q1", "amt": 10}, {"year": "2026", "q": "Q2", "amt": 20}, {"year": "2026", "q": "Q3", "amt": 30},
			}},
			coord: "B4", want: []string{"3", "60"}, spans: []int{2, 3}, horiz: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := instances(render(t, tc.tpl, nil, tc.ds).Sheet, tc.coord)
			if len(got) != len(tc.want) {
				t.Fatalf("%s: %d instances %+v, want %d", tc.coord, len(got), got, len(tc.want))
			}
			for i, c := range got {
				span := c.RowSpan
				if tc.horiz {
					span = c.ColSpan
				}
				if c.DisplayText != tc.want[i] || span != tc.spans[i] {
					t.Errorf("instance %d: text %q span %d, want %q span %d", i, c.DisplayText, span, tc.want[i], tc.spans[i])
				}
			}
		})
	}
}

func TestSideBySideListsShorterChildHasNoPhantomRows(t *testing.T) {
	tpl := gridTpl([]float64{20, 20, 20, 20}, []schema.RowDef{{Band: schema.BandDetail}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("a", "name", "list"), Expand: schema.ExpandDown},
		{Row: 0, Col: 1, Kind: schema.CellField, Binding: field("a", "qty", "list"), LeftParent: "A1"},
		{Row: 0, Col: 2, Kind: schema.CellField, Binding: field("b", "name", "list"), Expand: schema.ExpandDown, LeftParent: "none"},
		{Row: 0, Col: 3, Kind: schema.CellField, Binding: field("b", "qty", "list"), LeftParent: "C1"},
	})
	out := render(t, tpl, nil, data{
		"a": {{"name": "x", "qty": 7}},
		"b": {{"name": "p", "qty": 1}, {"name": "q", "qty": 2}, {"name": "r", "qty": 3}},
	})
	if got := instances(out.Sheet, "B1"); len(got) != 1 || got[0].DisplayText != "7" {
		t.Fatalf("B1 instances = %+v, want only the single row of dataset a", got)
	}
	if got := instances(out.Sheet, "D1"); len(got) != 3 {
		t.Fatalf("D1 instances = %d, want 3", len(got))
	}
}

func TestRightExpansionAppliesBindingFilter(t *testing.T) {
	tpl := gridTpl([]float64{20, 20}, []schema.RowDef{{Band: schema.BandPageHeader}, {Band: schema.BandDetail}}, []schema.GridCellDef{
		{Row: 0, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "s", Field: "q", Mode: "group", Filter: `q != "Q2"`}, Expand: schema.ExpandRight},
		{Row: 1, Col: 0, Kind: schema.CellText, Value: "金额"},
		{Row: 1, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "s", Field: "amt", Mode: "summary"}},
	})
	out := render(t, tpl, nil, data{"s": {{"q": "Q1", "amt": 1}, {"q": "Q2", "amt": 2}, {"q": "Q3", "amt": 3}}})
	if out.Sheet.ColCount != 3 {
		t.Fatalf("ColCount = %d, want 3 (label + Q1 + Q3)", out.Sheet.ColCount)
	}
	for _, c := range instances(out.Sheet, "B1") {
		if c.DisplayText == "Q2" {
			t.Fatalf("filtered-out quarter Q2 was expanded")
		}
	}
}

func TestBindingFilterSyntaxErrorFailsRender(t *testing.T) {
	tpl := gridTpl([]float64{20}, []schema.RowDef{{Band: schema.BandDetail}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "s", Field: "q", Mode: "list", Filter: `q ==`}, Expand: schema.ExpandDown},
	})
	if _, err := engine.RenderLayout(engine.RenderInput{Template: tpl, Datasets: data{"s": {{"q": "a"}}}}); err == nil {
		t.Fatalf("a broken filter silently emptied the report instead of failing")
	}
}

func TestExpressionsSeeCellsEvaluatedLater(t *testing.T) {
	tpl := gridTpl([]float64{40, 30, 30}, []schema.RowDef{
		{Band: schema.BandReportHeader}, {Band: schema.BandReportHeader}, {Band: schema.BandDetail}, {Band: schema.BandReportFooter},
	}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellFormula, Formula: "=RMB(B1)"},
		{Row: 0, Col: 1, Kind: schema.CellFormula, Formula: "=C4 * 2"},
		{Row: 1, Col: 0, ColSpan: 3, Kind: schema.CellText, Value: "合计：${C4}"},
		{Row: 2, Col: 0, Kind: schema.CellField, Binding: field("s", "name", "list"), Expand: schema.ExpandDown},
		{Row: 2, Col: 2, Kind: schema.CellField, Binding: field("s", "amt", "list"), LeftParent: "A3"},
		{Row: 3, Col: 2, Kind: schema.CellFormula, Formula: "=SUM(C3)"},
	})
	out := render(t, tpl, nil, data{"s": {{"name": "a", "amt": "1.25"}, {"name": "b", "amt": "2.5"}}})
	for coord, want := range map[string]string{"A1": "柒元伍角整", "B1": "7.5", "A2": "合计：3.75", "C4": "3.75"} {
		if got := instances(out.Sheet, coord); len(got) != 1 || got[0].DisplayText != want {
			t.Errorf("%s = %+v, want %q", coord, got, want)
		}
	}
}

func TestConditionalStyleFormatAppliesToText(t *testing.T) {
	tpl := gridTpl([]float64{20}, []schema.RowDef{{}}, []schema.GridCellDef{{
		Row: 0, Col: 0, Kind: schema.CellFormula, Formula: "=0.256", Style: &schema.Style{Format: "0.00"},
		ConditionalStyles: []schema.ConditionalStyle{{When: "value > 0.2", Style: schema.Style{Format: "0.0%"}}},
	}})
	if got := instances(render(t, tpl, nil, nil).Sheet, "A1"); got[0].DisplayText != "25.6%" {
		t.Fatalf("DisplayText = %q, want 25.6%% from the conditional format", got[0].DisplayText)
	}
}

func TestMergeSameValueStopsAtParentBoundary(t *testing.T) {
	tpl := gridTpl([]float64{20, 20}, []schema.RowDef{{}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("s", "region", "group"), Expand: schema.ExpandDown},
		{Row: 0, Col: 1, Kind: schema.CellField, Binding: field("s", "city", "list"), Expand: schema.ExpandDown, LeftParent: "A1", MergeSameValue: true},
	})
	out := render(t, tpl, nil, data{"s": {
		{"region": "华东", "city": "上海"}, {"region": "华北", "city": "上海"}, {"region": "华北", "city": "上海"},
	}})
	got := instances(out.Sheet, "B1")
	if len(got) != 2 || got[0].RowSpan != 1 || got[1].Row != 1 || got[1].RowSpan != 2 {
		t.Fatalf("B1 = %+v, want 上海 kept separate across regions and merged within 华北", got)
	}
}

func TestRankFunction(t *testing.T) {
	tpl := gridTpl([]float64{20, 20, 20}, []schema.RowDef{{}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("s", "name", "list"), Expand: schema.ExpandDown},
		{Row: 0, Col: 1, Kind: schema.CellField, Binding: field("s", "score", "list"), LeftParent: "A1"},
		{Row: 0, Col: 2, Kind: schema.CellFormula, Formula: "=RANK(B1, B1)", LeftParent: "A1"},
	})
	out := render(t, tpl, nil, data{"s": {{"name": "a", "score": 80}, {"name": "b", "score": 95}, {"name": "c", "score": 80}}})
	var ranks []string
	for _, c := range instances(out.Sheet, "C1") {
		ranks = append(ranks, c.DisplayText)
	}
	if strings.Join(ranks, ",") != "2,1,2" {
		t.Fatalf("ranks = %v, want 2,1,2", ranks)
	}
}

func TestDeferredTextKeepsParametersAndCells(t *testing.T) {
	tpl := gridTpl([]float64{60, 30}, []schema.RowDef{{Band: schema.BandPageHeader}, {}, {Band: schema.BandPageFooter}}, []schema.GridCellDef{
		{Row: 0, Col: 0, ColSpan: 2, Kind: schema.CellText, Value: "${company} 第${PAGE_NUM()}/${TOTAL_PAGES()}页"},
		{Row: 1, Col: 0, Kind: schema.CellField, Binding: field("s", "name", "list"), Expand: schema.ExpandDown},
		{Row: 1, Col: 1, Kind: schema.CellField, Binding: field("s", "amt", "list"), LeftParent: "A2"},
		{Row: 2, Col: 0, ColSpan: 2, Kind: schema.CellFormula, Formula: `=company + "本页 " + PAGE_SUM(B2)`},
	})
	out := render(t, tpl, map[string]any{"company": "墨格科技"}, data{"s": {{"name": "a", "amt": 3}, {"name": "b", "amt": 4}}})
	p := out.Document.Pages[0]
	for _, want := range []string{"墨格科技 第1/1页", "墨格科技本页 7"} {
		if _, ok := findText(p, want); !ok {
			t.Errorf("page text %q missing; got %+v", want, pageTexts(p))
		}
	}
}

func groupedTpl(pag schema.PaginationDef) *schema.Template {
	tpl := gridTpl([]float64{30, 30}, []schema.RowDef{{Band: schema.BandPageHeader, HeightMm: 12}, {Band: schema.BandDetail, HeightMm: 8}}, []schema.GridCellDef{
		{Row: 0, Col: 0, ColSpan: 2, Kind: schema.CellText, Value: "表头"},
		{Row: 1, Col: 0, Kind: schema.CellField, Binding: field("s", "region", "group"), Expand: schema.ExpandDown, Style: &schema.Style{Border: thin}},
		{Row: 1, Col: 1, Kind: schema.CellField, Binding: field("s", "item", "list"), Expand: schema.ExpandDown, LeftParent: "A2", Style: &schema.Style{Border: thin}},
	})
	tpl.Grid.Pagination = pag
	return tpl
}

var groupedData = data{"s": {
	{"region": "华东", "item": "a"}, {"region": "华东", "item": "b"}, {"region": "华北", "item": "c"},
}}

func TestPageBreakAfterGroupCell(t *testing.T) {
	out := render(t, groupedTpl(schema.PaginationDef{PageBreakAfterGroupCell: "a2"}), nil, groupedData)
	pages := out.Document.Pages
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want one page per region", len(pages))
	}
	if _, ok := findText(pages[1], "c"); !ok {
		t.Fatalf("page 2 should hold the 华北 group")
	}
	if _, ok := findText(pages[1], "华东"); ok {
		t.Fatalf("page 2 must not repeat the 华东 group")
	}
}

func TestFixedRowsPadEveryGroupPageWithDetailStyle(t *testing.T) {
	// blankRowTemplateRow is omitted (0 = the page header row): blank rows must still clone the detail row.
	out := render(t, groupedTpl(schema.PaginationDef{FixedDetailRowsPerPage: 3, PadBlankRows: true, PageBreakAfterGroupCell: "A2"}), nil, groupedData)
	if out.Sheet.Pagination.BlankRowTemplateRow != 1 {
		t.Fatalf("blank row template = %d, want the detail row 1", out.Sheet.Pagination.BlankRowTemplateRow)
	}
	for _, bc := range out.Sheet.BlankRowCells {
		if bc.Style.BorderBottom == nil {
			t.Fatalf("blank cell lost the detail border: %+v", bc.Style)
		}
	}
	if len(out.Document.Pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(out.Document.Pages))
	}
	// Every page shows header + 3 grid rows: page footer Y is identical, so the last bordered line ends at the same Y.
	bottom := func(p layout.LayoutPage) float64 {
		m := 0.0
		for _, op := range p.Ops {
			if op.Kind == layout.OpLine {
				m = math.Max(m, math.Max(op.Y, op.Y2))
			}
		}
		return m
	}
	if b1, b2 := bottom(out.Document.Pages[0]), bottom(out.Document.Pages[1]); math.Abs(b1-b2) > 0.01 || math.Abs(b1-(10+12+3*8)) > 0.01 {
		t.Fatalf("grid bottoms = %.2f / %.2f, want both %.2f", b1, b2, 10+12+3*8.0)
	}
}

func TestBlankRowsKeepTemplateColSpan(t *testing.T) {
	tpl := gridTpl([]float64{25, 15, 20}, []schema.RowDef{{Band: schema.BandDetail}}, []schema.GridCellDef{
		{Row: 0, Col: 0, ColSpan: 2, Kind: schema.CellField, Binding: field("s", "name", "list"), Expand: schema.ExpandDown, Style: &schema.Style{Border: thin}},
		{Row: 0, Col: 2, Kind: schema.CellField, Binding: field("s", "qty", "list"), LeftParent: "A1", Style: &schema.Style{Border: thin}},
	})
	tpl.Grid.Pagination = schema.PaginationDef{FixedDetailRowsPerPage: 3, PadBlankRows: true}
	out := render(t, tpl, nil, data{"s": {{"name": "a", "qty": 1}}})
	if bc := out.Sheet.BlankRowCells; len(bc) != 2 || bc[0].ColSpan != 2 {
		t.Fatalf("blank cells = %+v, want the merged A:B cell to keep ColSpan 2", bc)
	}
	wide := 0
	for _, op := range out.Document.Pages[0].Ops {
		if op.Kind == layout.OpLine && op.Y == op.Y2 && math.Abs(op.X2-op.X-40) < 0.01 {
			wide++
		}
	}
	if wide != 6 { // top + bottom border for 1 detail row and 2 blank rows
		t.Fatalf("horizontal 40mm borders = %d, want 6", wide)
	}
}

func TestFootersKeepTemplateOrderOnLastPage(t *testing.T) {
	tpl := gridTpl([]float64{40}, []schema.RowDef{
		{Band: schema.BandPageHeader}, {Band: schema.BandDetail}, {Band: schema.BandPageFooter}, {Band: schema.BandReportFooter}, {Band: schema.BandPageFooter},
	}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellText, Value: "HEAD"},
		{Row: 1, Col: 0, Kind: schema.CellField, Binding: field("s", "name", "list"), Expand: schema.ExpandDown},
		{Row: 2, Col: 0, Kind: schema.CellText, Value: "PF1"},
		{Row: 3, Col: 0, Kind: schema.CellText, Value: "RF"},
		{Row: 4, Col: 0, Kind: schema.CellText, Value: "PF2"},
	})
	p := render(t, tpl, nil, data{"s": {{"name": "row"}}}).Document.Pages[0]
	pf1, _ := findText(p, "PF1")
	rf, _ := findText(p, "RF")
	pf2, _ := findText(p, "PF2")
	if !(pf1.y < rf.y && rf.y < pf2.y) {
		t.Fatalf("footer Y order PF1=%.1f RF=%.1f PF2=%.1f, want template order", pf1.y, rf.y, pf2.y)
	}
}

func TestMergedHeaderRepeatsOnHorizontalContinuation(t *testing.T) {
	tpl := gridTpl([]float64{30, 50}, []schema.RowDef{{Band: schema.BandPageHeader}, {Band: schema.BandPageHeader}, {}}, []schema.GridCellDef{
		{Row: 0, Col: 1, Kind: schema.CellField, Binding: field("s", "year", "group"), Expand: schema.ExpandRight},
		{Row: 1, Col: 1, Kind: schema.CellField, Binding: field("s", "q", "group"), Expand: schema.ExpandRight},
		{Row: 2, Col: 0, Kind: schema.CellText, Value: "金额"},
		{Row: 2, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "s", Field: "amt", Mode: "summary"}},
	})
	tpl.Grid.Pagination.RepeatHorizontalHeaderCols = 1
	var rows []map[string]any
	for _, y := range []string{"2025", "2026"} {
		for _, q := range []string{"Q1", "Q2", "Q3", "Q4"} {
			rows = append(rows, map[string]any{"year": y, "q": q, "amt": 1})
		}
	}
	pages := render(t, tpl, nil, data{"s": rows}).Document.Pages
	if len(pages) < 2 {
		t.Fatalf("pages = %d, want horizontal tiling", len(pages))
	}
	// Slice 1 holds 2025 Q1-Q3; 2025 Q4 lands on slice 2 and needs its year header there too.
	if _, ok := findText(pages[1], "2025"); !ok {
		t.Fatalf("2025 header missing above its Q4 column on the continuation page: %+v", pageTexts(pages[1]))
	}
}

func TestFixedRowsNeverOverflowThePage(t *testing.T) {
	tpl := gridTpl([]float64{40}, []schema.RowDef{{HeightMm: 20}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("s", "n", "list"), Expand: schema.ExpandDown},
	})
	tpl.PageSetup.Paper = schema.PaperA5
	tpl.Grid.Pagination.FixedDetailRowsPerPage = 20
	var rows []map[string]any
	for i := range 12 {
		rows = append(rows, map[string]any{"n": i})
	}
	pages := render(t, tpl, nil, data{"s": rows}).Document.Pages
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want 2 (9 rows of 20mm fit the 190mm body)", len(pages))
	}
	for _, p := range pages {
		for _, op := range p.Ops {
			if op.Y+op.H > p.HeightMm-10+0.01 {
				t.Fatalf("op %+v overflows the page body", op)
			}
		}
	}
}

func TestParentRefsAreCaseAndSpaceInsensitive(t *testing.T) {
	tpl := gridTpl([]float64{20, 20}, []schema.RowDef{{}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("s", "n", "list"), Expand: schema.ExpandDown},
		{Row: 0, Col: 1, Kind: schema.CellField, Binding: field("s", "v", "list"), LeftParent: " a1 ", TopParent: "None"},
	})
	if got := instances(render(t, tpl, nil, data{"s": {{"n": "x", "v": 1}, {"n": "y", "v": 2}}}).Sheet, "B1"); len(got) != 2 {
		t.Fatalf("B1 instances = %d, want 2", len(got))
	}
}

func TestValidateRejectsTemplatesThatCannotRender(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*schema.Template)
	}{
		{"parent points at an empty position", func(t *schema.Template) { t.Grid.Cells[1].LeftParent = "B1" }},
		{"unknown cell kind", func(t *schema.Template) { t.Grid.Cells[1].Kind = "txt" }},
		{"unknown expand direction", func(t *schema.Template) { t.Grid.Cells[0].Expand = "up" }},
		{"unknown binding mode", func(t *schema.Template) { t.Grid.Cells[0].Binding.Mode = "detail" }},
		{"page break on a static cell", func(t *schema.Template) { t.Grid.Pagination.PageBreakAfterGroupCell = "A2" }},
		{"negative margin", func(t *schema.Template) { t.PageSetup.Margins.Left = -5 }},
		{"overflowing A1 reference", func(t *schema.Template) { t.Grid.Cells[1].LeftParent = "A99999999999999999999" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tpl := gridTpl([]float64{20, 20}, []schema.RowDef{{}, {}}, []schema.GridCellDef{
				{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("s", "n", "list"), Expand: schema.ExpandDown},
				{Row: 1, Col: 0, Kind: schema.CellText, Value: "x"},
			})
			tc.mut(tpl)
			_, err := engine.RenderLayout(engine.RenderInput{Template: tpl, Datasets: data{"s": {{"n": 1}}}})
			var ve *schema.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("want a schema validation error, got %v", err)
			}
		})
	}
}

func TestParseA1(t *testing.T) {
	cases := []struct {
		in       string
		row, col int
		ok       bool
	}{
		{"A1", 0, 0, true},
		{"aa12", 11, 26, true},
		{" B3 ", 2, 1, true},
		{"XFD1048576", 1048575, 16383, true},
		{"XFE1", 0, 0, false},
		{"A1048577", 0, 0, false},
		{"A99999999999999999999", 0, 0, false},
		{"ZZZZZZZZZZZZZZZ1", 0, 0, false},
		{"A0", 0, 0, false},
		{"1A", 0, 0, false},
	}
	for _, tc := range cases {
		r, c, ok := schema.ParseA1(tc.in)
		if ok != tc.ok || (ok && (r != tc.row || c != tc.col)) {
			t.Errorf("ParseA1(%q) = (%d,%d,%v), want (%d,%d,%v)", tc.in, r, c, ok, tc.row, tc.col, tc.ok)
		}
	}
}
