package aitpl

import (
	"slices"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func TestCheckCleanFixturesPass(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
	}{{"grid", gridJSON}, {"form", formJSON}} {
		t.Run(tc.name, func(t *testing.T) {
			rep := check(t, mustParse(t, tc.src))
			if !rep.Valid || !rep.Passed || rep.Score != 100 || rep.Doc == nil || rep.Pages < 1 || len(rep.Findings) != 0 {
				t.Fatalf("valid=%v passed=%v score=%d pages=%d findings:%s", rep.Valid, rep.Passed, rep.Score, rep.Pages, describe(rep))
			}
		})
	}
}

func TestCheckReportGeometry(t *testing.T) {
	rep := check(t, gridFixture(t))
	if rep.PageWidthMm != 210 || rep.PageHeightMm != 297 || rep.PrintableWidthMm != 190 || rep.ContentWidthMm != 130 {
		t.Fatalf("geometry = %+v", rep)
	}
	if rep.ExpandedRows != 6 || rep.ExpandedCols != 4 {
		t.Fatalf("expanded = %d×%d, want 6×4 (title, header, 3 detail rows, footer)", rep.ExpandedRows, rep.ExpandedCols)
	}
}

func cell(tpl *schema.Template, ref string) *schema.GridCellDef {
	r, c, _ := schema.ParseA1(ref)
	return &tpl.Grid.Cells[cellAt(tpl.Grid, r, c)]
}

// crossTab returns a template whose expand-right header grows past the page only after expansion.
func crossTab(t *testing.T, colMm float64) *schema.Template {
	tpl := gridFixture(t)
	tpl.Grid.Columns = []schema.ColumnDef{{WidthMm: 40}, {WidthMm: colMm}}
	tpl.Grid.Rows = []schema.RowDef{{HeightMm: 8, Band: schema.BandDetail}}
	tpl.Grid.Pagination = schema.PaginationDef{}
	tpl.Grid.Cells = []schema.GridCellDef{
		{Row: 0, Col: 0, Kind: schema.CellText, Value: "区域"},
		{Row: 0, Col: 1, Kind: schema.CellField, Expand: schema.ExpandRight, Binding: &schema.FieldBinding{Dataset: "orders", Field: "region", Mode: "group"}},
	}
	return tpl
}

func TestCheckLints(t *testing.T) {
	long := strings.Repeat("很长的说明", 4)
	cases := []struct {
		name string
		code string
		sev  string
		refs []string // expected refs of the first matching finding (nil: not checked)
		form bool
		pos  func(*schema.Template, *CheckInput)
		neg  func(*schema.Template, *CheckInput) // near miss that must not report code; nil = fixture
		raw  func(*testing.T) *schema.Template   // replaces the fixture for both cases
	}{
		{name: "schema", code: CodeSchemaInvalid, sev: sevError, refs: []string{"C4"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "C4").Kind = "bogus" }},
		{name: "render", code: CodeRenderFailed, sev: sevError,
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "A3").LeftParent = "B3" }},
		{name: "empty grid", code: CodeTemplateEmpty, sev: sevError,
			pos: func(tp *schema.Template, _ *CheckInput) {
				tp.Grid.Cells = nil
				tp.Grid.Pagination = schema.PaginationDef{}
			}},
		{name: "empty form", code: CodeTemplateEmpty, sev: sevError, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) { tp.Form.Elements = nil }},
		{name: "grid too wide", code: CodeGridWidthOverflow, sev: sevWarning,
			pos: func(tp *schema.Template, _ *CheckInput) { tp.Grid.Columns[0].WidthMm = 100 },
			neg: func(tp *schema.Template, _ *CheckInput) { tp.Grid.Columns[0].WidthMm = 90 }},
		{name: "grid too wide with repeated header cols", code: CodeGridWidthOverflow, sev: sevInfo,
			pos: func(tp *schema.Template, _ *CheckInput) {
				tp.Grid.Columns[0].WidthMm = 100
				tp.Grid.Pagination.RepeatHorizontalHeaderCols = 1
			}},
		{name: "cross tab too wide after expansion", code: CodeGridWidthOverflow, sev: sevWarning, refs: []string{"B1"},
			raw: func(t *testing.T) *schema.Template { return crossTab(t, 80) },
			pos: func(*schema.Template, *CheckInput) {},
			neg: func(tp *schema.Template, _ *CheckInput) { tp.Grid.Columns[1].WidthMm = 70 }},
		{name: "text cut off on one line", code: CodeTextOverflow, sev: sevWarning, refs: []string{"A2"},
			pos: func(tp *schema.Template, _ *CheckInput) {
				no := false
				c := cell(tp, "A2")
				c.Value, c.StyleRef, c.Style = long, "", &schema.Style{Wrap: &no}
			},
			neg: func(tp *schema.Template, _ *CheckInput) {
				cell(tp, "A2").Value, cell(tp, "A2").StyleRef = long, ""
				tp.Grid.Rows[1].AutoHeight = true
			}},
		{name: "wrapped text cut off", code: CodeTextOverflow, sev: sevWarning, refs: []string{"A2"},
			pos: func(tp *schema.Template, _ *CheckInput) {
				cell(tp, "A2").Value, cell(tp, "A2").StyleRef = strings.Repeat(long, 3), ""
			},
			neg: func(tp *schema.Template, _ *CheckInput) {
				cell(tp, "A2").Value, cell(tp, "A2").StyleRef = strings.Repeat(long, 3), ""
				tp.Grid.Rows[1].AutoHeight = true
			}},
		{name: "text shrunk to fit", code: CodeTextShrunk, sev: sevWarning, refs: []string{"A2"},
			pos: func(tp *schema.Template, _ *CheckInput) {
				no := false
				c := cell(tp, "A2")
				c.Value, c.StyleRef, c.Style = "很长很长的区域名称说明", "", &schema.Style{Wrap: &no}
			},
			neg: func(tp *schema.Template, _ *CheckInput) {
				no, yes := false, true
				c := cell(tp, "A2")
				c.Value, c.StyleRef, c.Style = "很长很长的区域名称说明", "", &schema.Style{Wrap: &no, ShrinkToFit: &yes}
			}},
		{name: "text slightly shrunk", code: CodeTextShrunk, sev: sevInfo, refs: []string{"A2"},
			pos: func(tp *schema.Template, _ *CheckInput) {
				no := false
				c := cell(tp, "A2")
				c.Value, c.StyleRef, c.Style = "很长很长的区域名称", "", &schema.Style{Wrap: &no}
			}},
		{name: "form text cut off", code: CodeTextOverflow, sev: sevWarning, refs: []string{"title"}, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) {
				no := false
				el := element(tp, "title")
				el.WidthMm, el.Style = 8, &schema.Style{Wrap: &no}
			}},
		{name: "form text shrunk", code: CodeTextShrunk, sev: sevWarning, refs: []string{"title"}, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) {
				no := false
				el := element(tp, "title")
				el.WidthMm, el.Style = 15, &schema.Style{Wrap: &no}
			},
			neg: func(tp *schema.Template, _ *CheckInput) {
				no := false
				el := element(tp, "title")
				el.WidthMm, el.Style = 25, &schema.Style{Wrap: &no}
			}},
		{name: "unknown function", code: CodeExprUnknownFunc, sev: sevError, refs: []string{"D3"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "D3").Formula = "=NOPE(C3)" },
			neg: func(tp *schema.Template, _ *CheckInput) {
				cell(tp, "D3").Formula = "=ROUND(C3, 1) + RATIO(C3, C3) + PAGE_NUM()"
			}},
		{name: "form unknown function", code: CodeExprUnknownFunc, sev: sevError, refs: []string{"title"}, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) { element(tp, "title").Value = "${NOPE(sender)}" }},
		{name: "unknown dataset", code: CodeBindingUnknownDS, sev: sevError, refs: []string{"B3"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "B3").Binding.Dataset = "sales" }},
		{name: "form table unknown dataset", code: CodeBindingUnknownDS, sev: sevError, refs: []string{"list"}, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) { element(tp, "list").Dataset = "goods" }},
		{name: "unknown field", code: CodeBindingUnknownField, sev: sevError, refs: []string{"C3"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "C3").Binding.Field = "amt" }},
		{name: "unknown field per check data", code: CodeBindingUnknownField, sev: sevError, refs: []string{"C3"},
			pos: func(_ *schema.Template, in *CheckInput) {
				in.Datasets = map[string][]map[string]any{"orders": {{"region": "华东", "product": "甲", "amt": 1}}}
			},
			neg: func(_ *schema.Template, in *CheckInput) {
				in.Datasets = map[string][]map[string]any{"orders": {{"region": "华东", "product": "甲", "amount": 1}}}
			}},
		{name: "unknown sort field", code: CodeBindingUnknownField, sev: sevError, refs: []string{"B3"},
			pos: func(tp *schema.Template, _ *CheckInput) {
				cell(tp, "B3").Binding.Sort = []schema.SortSpec{{Field: "price"}}
			},
			neg: func(tp *schema.Template, _ *CheckInput) {
				cell(tp, "B3").Binding.Sort = []schema.SortSpec{{Field: "amount", Dir: "desc"}}
			}},
		{name: "form table unknown column field", code: CodeBindingUnknownField, sev: sevError, refs: []string{"list"}, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) { element(tp, "list").Columns[1].Value = "${price}" },
			neg: func(tp *schema.Template, _ *CheckInput) {
				element(tp, "list").Columns[1].Value = "${__row_num}. ${qty}"
			}},
		{name: "used dataset without data", code: CodeDataEmpty, sev: sevWarning, refs: []string{"A3", "B3", "C3"},
			pos: func(_ *schema.Template, in *CheckInput) { in.Datasets = map[string][]map[string]any{"orders": {}} }},
		{name: "unused dataset without data", code: CodeDataEmpty, sev: sevInfo,
			pos: func(tp *schema.Template, _ *CheckInput) {
				tp.Datasets = append(tp.Datasets, schema.DatasetDef{Name: "spare", Type: "sql"})
			}},
		{name: "formula syntax", code: CodeExprSyntax, sev: sevError, refs: []string{"D3"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "D3").Formula = "=C3*" }},
		{name: "placeholder syntax", code: CodeExprSyntax, sev: sevError, refs: []string{"D4"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "D4").Value = "合计：${C4 +}" },
			neg: func(tp *schema.Template, _ *CheckInput) { cell(tp, "D4").Value = "合计：${C4 + 1}" }},
		{name: "filter syntax", code: CodeExprSyntax, sev: sevError, refs: []string{"A3"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "A3").Binding.Filter = "amount >" },
			neg: func(tp *schema.Template, _ *CheckInput) { cell(tp, "A3").Binding.Filter = "amount > 60" }},
		{name: "broken ref", code: CodeExprBrokenRef, sev: sevError, refs: []string{"D3"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "D3").Formula = "=#REF!*2" }},
		{name: "reference to a missing cell", code: CodeExprUnknownRef, sev: sevWarning, refs: []string{"D3"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "D3").Formula = "=B4*2" },
			neg: func(tp *schema.Template, _ *CheckInput) { cell(tp, "D3").Formula = "=b3 + C3*2" }},
		{name: "unknown name in formula", code: CodeExprUnknownName, sev: sevWarning, refs: []string{"D3"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "D3").Formula = "=amount*2" },
			neg: func(tp *schema.Template, _ *CheckInput) {
				cell(tp, "D3").Formula = "=C3*year + COUNT(orders.amount) + __row_num"
			}},
		{name: "unknown name in filter", code: CodeExprUnknownName, sev: sevWarning, refs: []string{"A3"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "A3").Binding.Filter = "amout > 60" },
			neg: func(tp *schema.Template, _ *CheckInput) { cell(tp, "A3").Binding.Filter = "amount > year" }},
		{name: "unknown name in form text", code: CodeExprUnknownName, sev: sevWarning, refs: []string{"title"}, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) { element(tp, "title").Value = "${receiver}" },
			neg: func(tp *schema.Template, _ *CheckInput) {
				element(tp, "title").Value = "${sender} ${items[0].name} ${__page_num}"
			}},
		{name: "form eval error", code: CodeExprEvalError, sev: sevError, refs: []string{"title"}, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) { element(tp, "title").Value = "${IF(sender)}" },
			neg: func(tp *schema.Template, _ *CheckInput) { element(tp, "title").Value = "${UPPER(sender)}" }},
		{name: "deferred formula prints #ERR", code: CodeExprErrorOutput, sev: sevError, refs: []string{"C4"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "C4").Formula = "=PAGE_SUM(C3) + NOPE(1)" },
			neg: func(tp *schema.Template, _ *CheckInput) { cell(tp, "C4").Formula = "=PAGE_SUM(C3)" }},
		{name: "deferred placeholder prints its source", code: CodeExprErrorOutput, sev: sevError, refs: []string{"D4"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "D4").Value = "第${PAGE_NUM()}页 ${NOPE(1)}" },
			neg: func(tp *schema.Template, _ *CheckInput) { cell(tp, "D4").Value = "第${PAGE_NUM()}页" }},
		{name: "element outside the paper", code: CodeFormOutOfPage, sev: sevError, refs: []string{"code"}, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) { element(tp, "code").XMm = 150 },
			neg: func(tp *schema.Template, _ *CheckInput) { element(tp, "code").XMm = 140 }},
		{name: "overlapping elements", code: CodeFormOverlap, sev: sevWarning, refs: []string{"title", "code"}, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) { element(tp, "code").XMm = 80 },
			neg: func(tp *schema.Template, _ *CheckInput) {
				element(tp, "code").XMm = 80
				element(tp, "code").VisibleWhen = "sender == ''"
			}},
		{name: "tiny font", code: CodeFontTooSmall, sev: sevWarning, refs: []string{"A1"},
			pos: func(tp *schema.Template, _ *CheckInput) { tp.Styles["head"] = schema.Style{FontSize: 5} },
			neg: func(tp *schema.Template, _ *CheckInput) { tp.Styles["head"] = schema.Style{FontSize: 6} }},
		{name: "text shrunk below readable size", code: CodeFontTooSmall, sev: sevWarning, refs: []string{"A2"},
			pos: func(tp *schema.Template, _ *CheckInput) {
				no, yes := false, true
				c := cell(tp, "A2")
				c.Value, c.StyleRef, c.Style = long, "", &schema.Style{Wrap: &no, ShrinkToFit: &yes}
			},
			neg: func(tp *schema.Template, _ *CheckInput) {
				no, yes := false, true
				c := cell(tp, "A2")
				c.Value, c.StyleRef, c.Style = "区域名称", "", &schema.Style{Wrap: &no, ShrinkToFit: &yes}
			}},
		{name: "form tiny font", code: CodeFontTooSmall, sev: sevWarning, refs: []string{"title"}, form: true,
			pos: func(tp *schema.Template, _ *CheckInput) { element(tp, "title").Style = &schema.Style{FontSize: 4} }},
		{name: "unknown style", code: CodeStyleUnknown, sev: sevWarning, refs: []string{"A2"},
			pos: func(tp *schema.Template, _ *CheckInput) { cell(tp, "A2").StyleRef = "heading" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base := func() *schema.Template {
				switch {
				case c.raw != nil:
					return c.raw(t)
				case c.form:
					return formFixture(t)
				}
				return gridFixture(t)
			}
			tpl, in := base(), CheckInput{Fonts: testFonts()}
			c.pos(tpl, &in)
			rep := Check(tpl, in)
			found := findingsWith(rep, c.code)
			if len(found) == 0 {
				t.Fatalf("positive case: no %s finding:%s", c.code, describe(rep))
			}
			f := found[0]
			if f.Severity != c.sev || f.Message == "" {
				t.Fatalf("finding = %+v, want severity %s", f, c.sev)
			}
			if c.refs != nil && !slices.Equal(f.Refs, c.refs) {
				t.Fatalf("refs = %v, want %v (%s)", f.Refs, c.refs, f.Message)
			}
			if c.sev != sevInfo && (rep.Passed || rep.Score >= 100) {
				t.Fatalf("passed=%v score=%d with a %s finding", rep.Passed, rep.Score, c.sev)
			}

			tpl, in = base(), CheckInput{Fonts: testFonts()}
			if c.neg != nil {
				c.neg(tpl, &in)
			}
			if rep := Check(tpl, in); len(findingsWith(rep, c.code)) > 0 {
				t.Fatalf("negative case reported %s:%s", c.code, describe(rep))
			}
		})
	}
}

func TestCheckDoesNotMutateInput(t *testing.T) {
	tpl := gridFixture(t)
	tpl.Grid.Cells[0].LeftParent = ""
	before := cloneTemplate(tpl)
	check(t, tpl)
	if b, a := before.Grid.Cells[0].LeftParent, tpl.Grid.Cells[0].LeftParent; a != b {
		t.Fatalf("Check normalized the caller's template: %q -> %q", b, a)
	}
}

func TestCheckNilTemplate(t *testing.T) {
	rep := Check(nil, CheckInput{})
	if rep.Valid || rep.Passed || len(findingsWith(rep, CodeTemplateEmpty)) != 1 || rep.Score != 70 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestCheckScoreAndOrder(t *testing.T) {
	tpl := gridFixture(t)
	cell(tpl, "C3").Binding.Field = "amt" // error
	cell(tpl, "A2").StyleRef = "heading"  // warning
	tpl.Grid.Pagination.RepeatHorizontalHeaderCols = 1
	tpl.Grid.Columns[0].WidthMm = 100 // info
	rep := check(t, tpl)
	if rep.Score != 100-30-8 || rep.Passed || !rep.Valid {
		t.Fatalf("score=%d passed=%v valid=%v:%s", rep.Score, rep.Passed, rep.Valid, describe(rep))
	}
	sev := make([]string, len(rep.Findings))
	for i, f := range rep.Findings {
		sev[i] = f.Severity
	}
	if !slices.Equal(sev, []string{sevError, sevWarning, sevInfo}) {
		t.Fatalf("severity order = %v", sev)
	}
}

// Rendered text is attributed to cells by position, not by text: identical text in another cell
// (a page sum printing the same number, a chart axis label repeating a category) must not borrow
// that cell's font size, and a shrunk cell is reported under its own ref only.
func TestCheckAttributesTextByPosition(t *testing.T) {
	tpl := gridFixture(t)
	no := false
	g := tpl.Grid
	g.Rows = append(g.Rows, schema.RowDef{HeightMm: 40, Band: schema.BandReportFooter})
	g.Cells = append(g.Cells,
		// Same text as header A2 (11pt), printed at 9pt by design.
		schema.GridCellDef{Row: 3, Col: 1, Kind: schema.CellText, Value: "区域", Style: &schema.Style{FontSize: 9}},
		// Chart whose axis labels repeat A3's regions and whose value labels repeat C3's sums.
		schema.GridCellDef{Row: 4, Col: 0, ColSpan: 4, Kind: schema.CellChart,
			Chart: &schema.ChartSpec{Type: "bar", Dataset: "orders", LabelField: "region", ValueField: "amount"}},
	)
	// A4 really overflows and is shrunk: the one finding expected.
	cell(tpl, "A4").Value, cell(tpl, "A4").Style = "很长很长的区域名称说明", &schema.Style{Wrap: &no}

	rep := check(t, tpl)
	if !rep.Valid {
		t.Fatalf("invalid:%s", describe(rep))
	}
	shrunk := findingsWith(rep, CodeTextShrunk)
	if len(shrunk) != 1 || !slices.Equal(shrunk[0].Refs, []string{"A4"}) {
		t.Fatalf("want exactly one text.shrunk for A4:%s", describe(rep))
	}
}
