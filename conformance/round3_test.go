package conformance

import (
	"testing"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func TestDecimalStringFieldsAddInFormulas(t *testing.T) {
	tpl := gridTpl([]float64{20, 20, 20}, []schema.RowDef{{}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("s", "a", "list"), Expand: schema.ExpandDown},
		{Row: 0, Col: 1, Kind: schema.CellField, Binding: field("s", "b", "list"), LeftParent: "A1"},
		{Row: 0, Col: 2, Kind: schema.CellFormula, Formula: "=A1 + B1", LeftParent: "A1", Style: &schema.Style{Format: "#,##0.00"}},
	})
	// MySQL/PostgreSQL DECIMAL columns arrive as strings.
	got := instances(render(t, tpl, nil, data{"s": {{"a": "1234.50", "b": "650.00"}}}).Sheet, "C1")
	if len(got) != 1 || got[0].DisplayText != "1,884.50" {
		t.Fatalf("C1 = %+v, want 1,884.50", got)
	}
}

func TestFormAggregatesDatasetFieldOverAllRows(t *testing.T) {
	tpl := &schema.Template{
		Mode:      schema.ModeForm,
		Name:      "form-sum",
		PageSetup: schema.PageSetup{Paper: schema.PaperA5, Margins: schema.Margins{Top: 5, Right: 5, Bottom: 5, Left: 5}},
		Form: &schema.FormDef{Elements: []schema.FormElement{
			{ID: "t", Kind: "text", XMm: 10, YMm: 10, WidthMm: 100, HeightMm: 8, Value: "合计 ${SUM(items.amount)} 共 ${COUNT(items.amount)} 项"},
		}},
	}
	p := render(t, tpl, nil, data{"items": {{"amount": "10.50"}, {"amount": 4}, {"amount": "5"}}}).Document.Pages[0]
	if _, ok := findText(p, "合计 19.5 共 3 项"); !ok {
		t.Fatalf("want all rows aggregated, got %+v", pageTexts(p))
	}
}

func TestLonePlaceholderTextUsesCellNumberFormat(t *testing.T) {
	money := &schema.Style{Format: "#,##0.00"}
	tpl := gridTpl([]float64{30, 30}, []schema.RowDef{{}, {Band: schema.BandPageFooter}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("s", "n", "list"), Expand: schema.ExpandDown},
		{Row: 0, Col: 1, Kind: schema.CellField, Binding: field("s", "amt", "list"), LeftParent: "A1"},
		{Row: 1, Col: 0, Kind: schema.CellText, Value: "${SUM(B1)}", Style: money},
		{Row: 1, Col: 1, Kind: schema.CellText, Value: " ${PAGE_SUM(B1)} ", Style: money},
	})
	out := render(t, tpl, nil, data{"s": {{"n": "a", "amt": "1200.5"}, {"n": "b", "amt": 34}}})
	if got := instances(out.Sheet, "A2"); got[0].DisplayText != "1,234.50" {
		t.Errorf("A2 = %q, want 1,234.50", got[0].DisplayText)
	}
	p := out.Document.Pages[0]
	if _, ok := findText(p, "1,234.50"); !ok {
		t.Errorf("deferred ${PAGE_SUM} not formatted: %+v", pageTexts(p))
	}
}

func TestChartFollowsParentFilterAndSort(t *testing.T) {
	tpl := gridTpl([]float64{20, 60}, []schema.RowDef{{HeightMm: 30}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("s", "region", "group"), Expand: schema.ExpandDown},
		{Row: 0, Col: 1, Kind: schema.CellChart, LeftParent: "A1", Chart: &schema.ChartSpec{
			Type: "bar", Dataset: "s", LabelField: "city", ValueField: "amt",
			Filter: "amt > 1", Sort: []schema.SortSpec{{Field: "amt", Dir: "desc"}},
		}},
	})
	out := render(t, tpl, nil, data{"s": {
		{"region": "华东", "city": "上海", "amt": 2}, {"region": "华东", "city": "杭州", "amt": 5}, {"region": "华东", "city": "苏州", "amt": 1},
		{"region": "华北", "city": "北京", "amt": 7},
	}})
	charts := instances(out.Sheet, "B1")
	if len(charts) != 2 {
		t.Fatalf("chart instances = %d, want one per region", len(charts))
	}
	got := func(i int) string {
		s := ""
		for _, p := range charts[i].ChartPoints {
			s += p.Label + ","
		}
		return s
	}
	if got(0) != "杭州,上海," || got(1) != "北京," {
		t.Fatalf("points = %q / %q, want 杭州,上海, (filtered, sorted desc) and 北京,", got(0), got(1))
	}
}

func TestSummaryFieldAppliesBindingFilter(t *testing.T) {
	tpl := gridTpl([]float64{20, 20, 20}, []schema.RowDef{{}, {Band: schema.BandReportFooter}}, []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellField, Binding: field("s", "region", "group"), Expand: schema.ExpandDown},
		{Row: 0, Col: 1, Kind: schema.CellField, LeftParent: "A1",
			Binding: &schema.FieldBinding{Dataset: "s", Field: "amt", Mode: "summary", SummaryOp: "sum", Filter: `status == "已付"`}},
		{Row: 0, Col: 2, Kind: schema.CellField, LeftParent: "A1",
			Binding: &schema.FieldBinding{Dataset: "s", Field: "amt", Mode: "summary", SummaryOp: "count", Filter: `amt >= threshold`}},
		{Row: 1, Col: 1, Kind: schema.CellField, LeftParent: "none",
			Binding: &schema.FieldBinding{Dataset: "s", Field: "amt", Mode: "summary", SummaryOp: "sum", Filter: `status == "已付"`}},
	})
	out := render(t, tpl, map[string]any{"threshold": 5}, data{"s": {
		{"region": "华东", "status": "已付", "amt": 10}, {"region": "华东", "status": "未付", "amt": 3},
		{"region": "华北", "status": "已付", "amt": 7}, {"region": "华北", "status": "已付", "amt": 1},
	}})
	check := func(coord string, want ...string) {
		t.Helper()
		got := instances(out.Sheet, coord)
		if len(got) != len(want) {
			t.Fatalf("%s: %d instances, want %d", coord, len(got), len(want))
		}
		for i, c := range got {
			if c.DisplayText != want[i] {
				t.Errorf("%s[%d] = %q, want %q", coord, i, c.DisplayText, want[i])
			}
		}
	}
	check("B1", "10", "8") // SUMIF per region
	check("C1", "1", "1")  // COUNTIF with a report parameter
	check("B2", "18")      // grand total, filter without parent scope
}
