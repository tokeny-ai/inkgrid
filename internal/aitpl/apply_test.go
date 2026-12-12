package aitpl

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func TestRewriteExprLeavesNonReferencesAlone(t *testing.T) {
	shift := func(id string) (string, bool) {
		r, c, ok := schema.ParseA1(id)
		if !ok {
			return "", false
		}
		return schema.CoordToA1(r+1, c), true
	}
	cases := []struct{ in, want string }{
		{"=C3*2", "=C4*2"},
		{"SUM(C3) + c3", "SUM(C4) + C4"},
		{`CONCAT("C3", 'B2', items.C3, C3)`, `CONCAT("C3", 'B2', items.C3, C4)`},
		{`"a\"C3" + C3`, `"a\"C3" + C4`},
		{"LOG10(1) + ATAN2 (B1, 2)", "LOG10(1) + ATAN2 (B2, 2)"},
		{"1.5 + 3 * A1", "1.5 + 3 * A2"},
		{"$A1 + 合计B3 + _B3", "$A1 + 合计B3 + _B3"},
		{"order . B3 + x[B3]", "order . B3 + x[B4]"},
	}
	for _, c := range cases {
		if got := rewriteExpr(c.in, shift); got != c.want {
			t.Errorf("rewriteExpr(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := rewriteTemplate(`合计 C3：${C3 + "${C3}"} 和 ${ {B1} }`, shift); got != `合计 C3：${C4 + "${C3}"} 和 ${ {B2} }` {
		t.Errorf("rewriteTemplate = %q", got)
	}
}

func TestInsertRowsShiftsCellsSpansAndReferences(t *testing.T) {
	tpl := gridFixture(t)
	before := cloneTemplate(tpl)
	nt, res := mustApply(t, tpl, `{"op":"insertRows","at":"3","count":2}`)

	if !reflect.DeepEqual(tpl, before) {
		t.Fatal("Apply mutated its input")
	}
	g := nt.Grid
	if len(g.Rows) != 6 || g.Rows[2].Band != schema.BandDetail || g.Rows[2].HeightMm != defaultInsertRowMm {
		t.Fatalf("rows = %+v", g.Rows)
	}
	if c := cellByRef(t, nt, "D5"); c == nil || c.Formula != "=C5*2" || c.ConditionalStyles[0].When != "C5 > 60" {
		t.Fatalf("D5 = %+v", c)
	}
	if c := cellByRef(t, nt, "B5"); c == nil || c.LeftParent != "A5" {
		t.Fatalf("B5 = %+v", c)
	}
	if c := cellByRef(t, nt, "C6"); c == nil || c.Formula != "=SUM(C5)" {
		t.Fatalf("C6 = %+v", c)
	}
	if c := cellByRef(t, nt, "D6"); c == nil || c.Value != "合计：${C6}" {
		t.Fatalf("D6 = %+v", c)
	}
	if c := cellByRef(t, nt, "A1"); c == nil || c.ColSpan != 4 || c.Value != "销售报表" {
		t.Fatalf("title moved: %+v", c)
	}
	if g.Pagination.PageBreakAfterGroupCell != "A5" {
		t.Fatalf("pageBreakAfterGroupCell = %q", g.Pagination.PageBreakAfterGroupCell)
	}
	if res.Applied != 1 || !reflect.DeepEqual(res.Changed, []string{"row:3", "row:4"}) || len(res.Warnings) == 0 {
		t.Fatalf("result = %+v", res)
	}
	if rep := check(t, nt); !rep.Valid {
		t.Fatalf("shifted template invalid:%s", describe(rep))
	}
}

func TestInsertExtendsCrossingSpans(t *testing.T) {
	tpl := gridFixture(t)
	nt, _ := mustApply(t, tpl,
		`{"op":"merge","range":"A3:A4"}`,
		`{"op":"insertRows","at":"4","band":"detail","heightMm":9}`,
		`{"op":"insertCols","at":"B","widthMm":15}`,
	)
	if c := cellByRef(t, nt, "A3"); c.RowSpan != 3 {
		t.Fatalf("vertical span crossing the insert = %d, want 3", c.RowSpan)
	}
	if c := cellByRef(t, nt, "A1"); c.ColSpan != 5 {
		t.Fatalf("title span crossing the insert = %d, want 5", c.ColSpan)
	}
	if nt.Grid.Rows[3].HeightMm != 9 || nt.Grid.Columns[1].WidthMm != 15 {
		t.Fatalf("explicit sizes not applied: %+v %+v", nt.Grid.Rows[3], nt.Grid.Columns[1])
	}
}

func TestInsertColsRewritesReferences(t *testing.T) {
	tpl := gridFixture(t)
	tpl.Grid.Pagination.RepeatHorizontalHeaderCols = 2
	nt, _ := mustApply(t, tpl, `{"op":"insertCols","at":"B","count":1}`)
	if c := cellByRef(t, nt, "E3"); c == nil || c.Formula != "=D3*2" {
		t.Fatalf("E3 = %+v", c)
	}
	if c := cellByRef(t, nt, "C3"); c == nil || c.LeftParent != "A3" {
		t.Fatalf("C3 = %+v (parent A3 must stay)", c)
	}
	if c := cellByRef(t, nt, "E4"); c.Value != "合计：${D4}" {
		t.Fatalf("E4 value = %q", c.Value)
	}
	if nt.Grid.Pagination.RepeatHorizontalHeaderCols != 3 {
		t.Fatalf("repeatHorizontalHeaderCols = %d", nt.Grid.Pagination.RepeatHorizontalHeaderCols)
	}
	if len(nt.Grid.Columns) != 5 || nt.Grid.Columns[1].WidthMm != defaultInsertColMm {
		t.Fatalf("columns = %+v", nt.Grid.Columns)
	}
}

func TestParamNamedLikeCellIsNotRewritten(t *testing.T) {
	tpl := gridFixture(t)
	tpl.Parameters = append(tpl.Parameters, schema.Parameter{Name: "Q1", Type: "number"})
	tpl.Grid.Cells[8].Formula = "=C3*Q1"
	nt, _ := mustApply(t, tpl, `{"op":"insertRows","at":1}`)
	if c := cellByRef(t, nt, "D4"); c.Formula != "=C4*Q1" {
		t.Fatalf("formula = %q", c.Formula)
	}
}

func TestDeleteRowsMarksBrokenReferences(t *testing.T) {
	tpl := gridFixture(t)
	nt, res := mustApply(t, tpl, `{"op":"deleteRows","at":"3"}`)
	if len(nt.Grid.Rows) != 3 {
		t.Fatalf("rows = %d", len(nt.Grid.Rows))
	}
	if c := cellByRef(t, nt, "C3"); c == nil || c.Formula != "=SUM(#REF!)" {
		t.Fatalf("C3 = %+v", c)
	}
	if c := cellByRef(t, nt, "D3"); c == nil || c.Value != "合计：${C3}" {
		t.Fatalf("D3 = %+v", c)
	}
	if nt.Grid.Pagination.PageBreakAfterGroupCell != "" {
		t.Fatalf("page break anchor kept: %q", nt.Grid.Pagination.PageBreakAfterGroupCell)
	}
	joined := strings.Join(res.Warnings, "\n")
	for _, want := range []string{"#REF!", "pageBreakAfterGroupCell", "已删除单元格 A3, B3, C3, D3"} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings miss %q:\n%s", want, joined)
		}
	}
	rep := check(t, nt)
	if f := findingsWith(rep, CodeExprBrokenRef); len(f) != 1 || f[0].Refs[0] != "C3" {
		t.Fatalf("broken ref not reported:%s", describe(rep))
	}
}

func TestDeleteParentResetsToAuto(t *testing.T) {
	nt, res := mustApply(t, gridFixture(t), `{"op":"deleteCols","at":"A"}`)
	if c := cellByRef(t, nt, "A3"); c == nil || c.LeftParent != "auto" {
		t.Fatalf("A3 = %+v", c)
	}
	if c := cellByRef(t, nt, "A1"); c.ColSpan != 3 {
		t.Fatalf("title span = %d, want 3", c.ColSpan)
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "已改为 auto") {
		t.Fatalf("warnings = %v", res.Warnings)
	}
}

func TestDeleteShrinksAndMovesSpans(t *testing.T) {
	tpl := gridFixture(t)
	tpl.Grid.Rows = append(tpl.Grid.Rows, schema.RowDef{HeightMm: 8, Band: schema.BandReportFooter})
	tpl.Grid.Cells = append(tpl.Grid.Cells, schema.GridCellDef{Row: 3, Col: 1, RowSpan: 2, Kind: schema.CellText, Value: "备注"})

	// B4:B5 holds "备注"; A1:D1 is the title.
	cases := []struct {
		name     string
		op       string
		ref      string
		rowSpan  int
		colSpan  int
		noteKept bool
	}{
		{"tail of the span deleted", `{"op":"deleteRows","at":"5"}`, "B4", 1, 1, true},
		{"anchor deleted: cell moves to the first kept row", `{"op":"deleteRows","at":"4"}`, "B4", 1, 1, true},
		{"title shrinks, note fully deleted", `{"op":"deleteCols","at":"B","count":2}`, "A1", 1, 2, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			nt, _ := mustApply(t, tpl, c.op)
			cell := cellByRef(t, nt, c.ref)
			if cell == nil || cell.RowSpan != c.rowSpan || cell.ColSpan != c.colSpan {
				t.Fatalf("%s = %+v", c.ref, cell)
			}
			kept := false
			for _, x := range nt.Grid.Cells {
				kept = kept || x.Value == "备注"
			}
			if kept != c.noteKept {
				t.Fatalf("note kept = %v, want %v", kept, c.noteKept)
			}
		})
	}
}

func TestBlankRowTemplateRowFollowsRows(t *testing.T) {
	tpl := gridFixture(t)
	tpl.Grid.Pagination.BlankRowTemplateRow = 2
	nt, _ := mustApply(t, tpl, `{"op":"insertRows","at":"1"}`)
	if nt.Grid.Pagination.BlankRowTemplateRow != 3 {
		t.Fatalf("after insert = %d", nt.Grid.Pagination.BlankRowTemplateRow)
	}
	nt, res := mustApply(t, tpl, `{"op":"deleteRows","at":"3"}`)
	if nt.Grid.Pagination.BlankRowTemplateRow != 0 || !strings.Contains(strings.Join(res.Warnings, ""), "blankRowTemplateRow") {
		t.Fatalf("after delete = %d, %v", nt.Grid.Pagination.BlankRowTemplateRow, res.Warnings)
	}
}

func TestApplyErrors(t *testing.T) {
	cases := []struct {
		name string
		form bool
		op   string
		want string
	}{
		{"unknown op", false, `{"op":"explode"}`, "未知操作"},
		{"unknown field", false, `{"op":"insertRows","at":"2","cnt":2}`, "未知字段"},
		{"row out of range", false, `{"op":"deleteRows","at":"9"}`, "有效范围 1-4"},
		{"insert row out of range", false, `{"op":"insertRows","at":"9"}`, "有效范围 1-5"},
		{"col out of range", false, `{"op":"setCols","widths":{"F":20}}`, "有效范围 A-D"},
		{"delete all rows", false, `{"op":"deleteRows","at":"1","count":4}`, "至少保留 1 行"},
		{"delete past end", false, `{"op":"deleteCols","at":"C","count":3}`, "超出范围"},
		{"cell out of range", false, `{"op":"setCells","cells":[{"ref":"E9","value":"x"}]}`, "A1:D4"},
		{"cell missing ref", false, `{"op":"setCells","cells":[{"value":"x"}]}`, "ref"},
		{"covered cell", false, `{"op":"setCells","cells":[{"ref":"B1","value":"x"}]}`, "A1 的合并区域 A1:D1"},
		{"bad cell field", false, `{"op":"setCells","cells":[{"ref":"B2","valu":"x"}]}`, "未知字段"},
		{"two contents", false, `{"op":"setCells","cells":[{"ref":"B2","formula":"=1","binding":{"dataset":"orders","field":"x"}}]}`, "只能有一种内容"},
		{"span out of range", false, `{"op":"setCells","cells":[{"ref":"D2","colSpan":2}]}`, "超出网格范围"},
		{"single cell merge", false, `{"op":"merge","range":"B2:B2"}`, "只有一个单元格"},
		{"merge without colon", false, `{"op":"merge","range":"B2"}`, "A1:D1"},
		{"unmerge plain cell", false, `{"op":"unmerge","ref":"B2"}`, "不在任何合并区域内"},
		{"bad band", false, `{"op":"setRows","rows":{"2":{"band":"middle"}}}`, "band"},
		{"bad row height", false, `{"op":"setRows","rows":{"2":{"heightMm":0}}}`, "heightMm"},
		{"bad width", false, `{"op":"setCols","widths":{"A":-3}}`, "宽度"},
		{"bad paper", false, `{"op":"setPage","paper":"B5"}`, "未知纸张"},
		{"bad orientation", false, `{"op":"setPage","orientation":"sideways"}`, "orientation"},
		{"remove missing param", false, `{"op":"removeParams","names":["nope"]}`, "现有：year"},
		{"remove missing dataset", false, `{"op":"removeDatasets","names":["nope"]}`, "现有：orders"},
		{"bad dataset type", false, `{"op":"setDatasets","datasets":[{"name":"x","type":"ftp"}]}`, "push/sql/http/csv"},
		{"delete missing style", false, `{"op":"setStyles","styles":{"nope":null}}`, "没有名为"},
		{"self extends", false, `{"op":"setStyles","styles":{"head":{"extends":"head"}}}`, "继承自身"},
		{"blank row out of range", false, `{"op":"setPagination","blankRowTemplateRow":"9"}`, "1-4"},
		{"page break not a cell ref", false, `{"op":"setPagination","pageBreakAfterGroupCell":"xyz"}`, "单元格引用"},
		{"form op on grid", false, `{"op":"setElements","elements":[{"id":"a","kind":"text"}]}`, "grid（网格报表）模式"},
		{"grid op on form", true, `{"op":"insertRows","at":"1"}`, "form（套打）模式"},
		{"new element without kind", true, `{"op":"setElements","elements":[{"id":"new","xMm":1}]}`, "必须指定 kind"},
		{"bad element kind", true, `{"op":"setElements","elements":[{"id":"title","kind":"circle"}]}`, "kind 必须为"},
		{"remove unknown element", true, `{"op":"removeElements","ids":["ghost"]}`, "现有：title, frame, code, list"},
		{"move unknown element", true, `{"op":"moveElements","ids":["ghost"],"dxMm":1}`, "ghost"},
		{"bad background opacity", true, `{"op":"setBackground","opacity":2}`, "opacity"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tpl := gridFixture(t)
			if c.form {
				tpl = formFixture(t)
			}
			_, _, err := Apply(tpl, ops(t, `{"op":"setMeta","name":"ok"}`, c.op))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.HasPrefix(err.Error(), "ops[1]") || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q: want prefix ops[1] and %q", err, c.want)
			}
		})
	}
}

func TestApplyIsAtomic(t *testing.T) {
	tpl := gridFixture(t)
	before := cloneTemplate(tpl)
	nt, res, err := Apply(tpl, ops(t, `{"op":"setMeta","name":"改名"}`, `{"op":"deleteRows","at":"99"}`))
	if err == nil || nt != nil || res != nil {
		t.Fatalf("want failure, got %v %v %v", nt, res, err)
	}
	if !reflect.DeepEqual(tpl, before) {
		t.Fatal("failed Apply changed the input template")
	}
}

func TestSetCells(t *testing.T) {
	t.Run("merge patch and null removal", func(t *testing.T) {
		nt, res := mustApply(t, gridFixture(t),
			`{"op":"setCells","cells":[{"ref":"a2","value":"大区","styleRef":null,"style":{"color":"#FF0000"}}]}`)
		c := cellByRef(t, nt, "A2")
		if c.Value != "大区" || c.StyleRef != "" || c.Style == nil || c.Style.Color != "#FF0000" || c.Kind != schema.CellText {
			t.Fatalf("A2 = %+v", c)
		}
		if !reflect.DeepEqual(res.Changed, []string{"A2"}) {
			t.Fatalf("changed = %v", res.Changed)
		}
	})
	t.Run("nested merge keeps sibling fields", func(t *testing.T) {
		nt, _ := mustApply(t, gridFixture(t), `{"op":"setCells","cells":[{"ref":"C3","binding":{"summaryOp":"max"}}]}`)
		b := cellByRef(t, nt, "C3").Binding
		if b.Dataset != "orders" || b.Field != "amount" || b.SummaryOp != "max" || cellByRef(t, nt, "C3").Kind != schema.CellField {
			t.Fatalf("binding = %+v", b)
		}
	})
	t.Run("new cell", func(t *testing.T) {
		nt, _ := mustApply(t, gridFixture(t), `{"op":"setCells","cells":[{"ref":"B4","formula":"=COUNT(B3)"}]}`)
		c := cellByRef(t, nt, "B4")
		if c == nil || c.Kind != schema.CellFormula || c.Expand != schema.ExpandNone || c.LeftParent != "auto" || c.RowSpan != 1 {
			t.Fatalf("B4 = %+v", c)
		}
	})
	t.Run("kind inferred from new content", func(t *testing.T) {
		nt, res := mustApply(t, gridFixture(t), `{"op":"setCells","cells":[{"ref":"A4","formula":"=COUNT(A3)"}]}`)
		c := cellByRef(t, nt, "A4")
		if c.Kind != schema.CellFormula || c.Value != "" {
			t.Fatalf("A4 = %+v", c)
		}
		if !strings.Contains(strings.Join(res.Warnings, ""), "text → formula") {
			t.Fatalf("warnings = %v", res.Warnings)
		}
	})
	t.Run("value turns a formula into text", func(t *testing.T) {
		nt, _ := mustApply(t, gridFixture(t), `{"op":"setCells","cells":[{"ref":"C4","value":"—"}]}`)
		if c := cellByRef(t, nt, "C4"); c.Kind != schema.CellText || c.Formula != "" || c.Value != "—" {
			t.Fatalf("C4 = %+v", c)
		}
	})
	t.Run("removing the content falls back to text", func(t *testing.T) {
		nt, _ := mustApply(t, gridFixture(t), `{"op":"setCells","cells":[{"ref":"C4","formula":null}]}`)
		if c := cellByRef(t, nt, "C4"); c.Kind != schema.CellText {
			t.Fatalf("C4 = %+v", c)
		}
	})
	t.Run("explicit kind is kept", func(t *testing.T) {
		nt, _ := mustApply(t, gridFixture(t), `{"op":"setCells","cells":[{"ref":"B2","kind":"diagonal","diagonal":{"titles":["产品","区域"]}}]}`)
		if c := cellByRef(t, nt, "B2"); c.Kind != schema.CellDiagonal || len(c.Diagonal.Titles) != 2 {
			t.Fatalf("B2 = %+v", c)
		}
	})
	t.Run("span claims covered cells", func(t *testing.T) {
		nt, res := mustApply(t, gridFixture(t), `{"op":"setCells","cells":[{"ref":"A4","colSpan":2}]}`)
		if c := cellByRef(t, nt, "A4"); c.ColSpan != 2 {
			t.Fatalf("A4 = %+v", c)
		}
		if strings.Contains(strings.Join(res.Warnings, ""), "B4") {
			t.Fatalf("B4 had no cell, nothing to clear: %v", res.Warnings)
		}
		nt, res = mustApply(t, gridFixture(t), `{"op":"setCells","cells":[{"ref":"B4","colSpan":2}]}`)
		if cellByRef(t, nt, "C4") != nil || !strings.Contains(strings.Join(res.Warnings, ""), "C4") {
			t.Fatalf("C4 must be cleared by the span: %v", res.Warnings)
		}
	})
	t.Run("parents normalized", func(t *testing.T) {
		nt, _ := mustApply(t, gridFixture(t), `{"op":"setCells","cells":[{"ref":"C3","leftParent":" b3 ","topParent":"NONE"}]}`)
		if c := cellByRef(t, nt, "C3"); c.LeftParent != "B3" || c.TopParent != "none" {
			t.Fatalf("C3 = %+v", c)
		}
	})
}

func TestClearMergeUnmerge(t *testing.T) {
	t.Run("clear range removes anchors only", func(t *testing.T) {
		nt, res := mustApply(t, gridFixture(t), `{"op":"clearCells","refs":["A3:B3","C1"]}`)
		if cellByRef(t, nt, "A3") != nil || cellByRef(t, nt, "B3") != nil || cellByRef(t, nt, "C3") == nil {
			t.Fatal("wrong cells cleared")
		}
		if cellByRef(t, nt, "A1") == nil || !strings.Contains(strings.Join(res.Warnings, ""), "未清除") {
			t.Fatalf("merged title must stay, with a warning: %v", res.Warnings)
		}
	})
	t.Run("merge clears covered cells keeps anchor content", func(t *testing.T) {
		nt, res := mustApply(t, gridFixture(t), `{"op":"merge","range":"A4:B4"}`)
		if c := cellByRef(t, nt, "A4"); c.ColSpan != 2 || c.Value != "合计" {
			t.Fatalf("A4 = %+v", c)
		}
		nt, res = mustApply(t, gridFixture(t), `{"op":"merge","range":"B2:C2"}`)
		if cellByRef(t, nt, "C2") != nil || !strings.Contains(strings.Join(res.Warnings, ""), "C2") || cellByRef(t, nt, "B2").Value != "产品" {
			t.Fatalf("merge B2:C2: %v", res.Warnings)
		}
	})
	t.Run("merge creates the anchor", func(t *testing.T) {
		tpl := gridFixture(t)
		tpl.Grid.Cells = tpl.Grid.Cells[:9] // drop the footer row
		nt, _ := mustApply(t, tpl, `{"op":"merge","range":"C4:A4"}`)
		if c := cellByRef(t, nt, "A4"); c == nil || c.ColSpan != 3 || c.Kind != schema.CellText {
			t.Fatalf("A4 = %+v", c)
		}
	})
	t.Run("partial overlap grows the range", func(t *testing.T) {
		nt, res := mustApply(t, gridFixture(t), `{"op":"merge","range":"C1:D2"}`)
		c := cellByRef(t, nt, "A1")
		if c.RowSpan != 2 || c.ColSpan != 4 || cellByRef(t, nt, "A2") != nil {
			t.Fatalf("A1 = %+v", c)
		}
		if !strings.Contains(strings.Join(res.Warnings, ""), "已扩大为 A1:D2") {
			t.Fatalf("warnings = %v", res.Warnings)
		}
	})
	t.Run("unmerge by any covered cell", func(t *testing.T) {
		nt, res := mustApply(t, gridFixture(t), `{"op":"unmerge","ref":"C1"}`)
		if c := cellByRef(t, nt, "A1"); c.ColSpan != 1 || !reflect.DeepEqual(res.Changed, []string{"A1"}) {
			t.Fatalf("A1 = %+v changed=%v", c, res.Changed)
		}
	})
}

func TestMetaPageParamsDatasetsStyles(t *testing.T) {
	nt, res := mustApply(t, gridFixture(t),
		`{"op":"setMeta","name":"新名","description":"说明"}`,
		`{"op":"setPage","paper":"A5","orientation":"landscape","margins":{"left":5}}`,
		`{"op":"setParams","params":[{"name":"year","type":"string"},{"name":"org","label":"机构"}]}`,
		`{"op":"removeParams","names":["year"]}`,
		`{"op":"setDatasets","datasets":[{"name":"extra","sampleData":[{"a":1}]}]}`,
		`{"op":"setStyles","styles":{"head":{"fontSize":12,"bold":null},"money":{"format":"#,##0.00","align":"right"}}}`,
	)
	if nt.Name != "新名" || nt.Description != "说明" {
		t.Fatalf("meta = %q %q", nt.Name, nt.Description)
	}
	ps := nt.PageSetup
	if ps.WidthMm != 210 || ps.HeightMm != 148 || ps.Orientation != "landscape" || ps.Margins.Left != 5 || ps.Margins.Right != 10 {
		t.Fatalf("page = %+v", ps)
	}
	if len(nt.Parameters) != 1 || nt.Parameters[0].Name != "org" || nt.Parameters[0].Type != "string" {
		t.Fatalf("params = %+v", nt.Parameters)
	}
	if len(nt.Datasets) != 2 || nt.Datasets[1].Type != "push" {
		t.Fatalf("datasets = %+v", nt.Datasets)
	}
	head := nt.Styles["head"]
	if head.FontSize != 12 || head.Bold != nil || head.Align != "center" || nt.Styles["money"].Format != "#,##0.00" {
		t.Fatalf("styles = %+v", nt.Styles)
	}
	want := []string{"meta", "page", "param:year", "param:org", "dataset:extra", "style:head", "style:money"}
	if !reflect.DeepEqual(res.Changed, want) || res.Applied != 6 {
		t.Fatalf("changed = %v applied=%d", res.Changed, res.Applied)
	}

	back, _ := mustApply(t, nt, `{"op":"setPage","orientation":"portrait"}`)
	if back.PageSetup.WidthMm != 148 || back.PageSetup.HeightMm != 210 {
		t.Fatalf("portrait = %+v", back.PageSetup)
	}
	thermal, _ := mustApply(t, nt, `{"op":"setPage","paper":"THERMAL_80","orientation":"portrait"}`)
	if !thermal.PageSetup.Continuous || thermal.PageSetup.WidthMm != 80 {
		t.Fatalf("thermal = %+v", thermal.PageSetup)
	}
}

// setPage must size presets the way schema.Normalize does: wide presets (dot-matrix, VAT invoice)
// stay wide in portrait, and only landscape rotates a tall preset.
func TestSetPageOrientationMatchesNormalize(t *testing.T) {
	cases := []struct {
		name string
		ops  []string
		w, h float64
	}{
		{"wide preset in portrait", []string{`{"op":"setPage","paper":"DOT_241_2"}`}, 241, 140},
		{"invoice preset in portrait", []string{`{"op":"setPage","paper":"INVOICE_VAT","orientation":"portrait"}`}, 240, 140},
		{"wide preset landscape then portrait", []string{`{"op":"setPage","paper":"DOT_241_3","orientation":"landscape"}`, `{"op":"setPage","orientation":"portrait"}`}, 241, 93.1},
		{"tall preset landscape", []string{`{"op":"setPage","paper":"A4","orientation":"landscape"}`}, 297, 210},
		{"custom paper rotated by explicit change", []string{`{"op":"setPage","paper":"CUSTOM","widthMm":100,"heightMm":150}`, `{"op":"setPage","orientation":"landscape"}`}, 150, 100},
		{"custom paper without orientation change", []string{`{"op":"setPage","paper":"CUSTOM","widthMm":200,"heightMm":100}`, `{"op":"setPage","orientation":"portrait"}`}, 200, 100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			nt, _ := mustApply(t, formFixture(t), c.ops...)
			if ps := nt.PageSetup; ps.WidthMm != c.w || ps.HeightMm != c.h {
				t.Fatalf("page = %g×%g, want %g×%g", ps.WidthMm, ps.HeightMm, c.w, c.h)
			}
			normalized := mustParse(t, `{"mode":"form","pageSetup":{"paper":"`+string(nt.PageSetup.Paper)+`","orientation":"`+nt.PageSetup.Orientation+`"},"form":{"elements":[]}}`)
			if nt.PageSetup.Paper != schema.PaperCustom && (normalized.PageSetup.WidthMm != c.w || normalized.PageSetup.HeightMm != c.h) {
				t.Fatalf("Normalize gives %g×%g", normalized.PageSetup.WidthMm, normalized.PageSetup.HeightMm)
			}
		})
	}
}

func TestRemoveUsedDatasetAndStyleWarn(t *testing.T) {
	_, res := mustApply(t, gridFixture(t), `{"op":"removeDatasets","names":["orders"]}`, `{"op":"setStyles","styles":{"head":null}}`)
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "orders 已删除，但仍被 A3, B3, C3 引用") || !strings.Contains(joined, "head 已删除，但仍被 A1, A2, B2, C2, D2 引用") {
		t.Fatalf("warnings = %s", joined)
	}
}

func TestSetColsRowsPagination(t *testing.T) {
	nt, res := mustApply(t, gridFixture(t),
		`{"op":"setCols","widths":{"A":25,"d":35}}`,
		`{"op":"setRows","rows":{"3":{"heightMm":10,"autoHeight":true},"1":{"band":"pageHeader"}}}`,
		`{"op":"setPagination","fixedDetailRowsPerPage":10,"padBlankRows":true,"blankRowTemplateRow":"3","pageBreakAfterGroupCell":null}`,
	)
	g := nt.Grid
	if g.Columns[0].WidthMm != 25 || g.Columns[3].WidthMm != 35 {
		t.Fatalf("columns = %+v", g.Columns)
	}
	if g.Rows[2].HeightMm != 10 || !g.Rows[2].AutoHeight || g.Rows[2].Band != schema.BandDetail || g.Rows[0].Band != schema.BandPageHeader {
		t.Fatalf("rows = %+v", g.Rows)
	}
	p := g.Pagination
	if p.FixedDetailRowsPerPage != 10 || !p.PadBlankRows || p.BlankRowTemplateRow != 2 || p.PageBreakAfterGroupCell != "" {
		t.Fatalf("pagination = %+v", p)
	}
	if !reflect.DeepEqual(res.Changed, []string{"col:A", "col:D", "row:1", "row:3", "pagination"}) {
		t.Fatalf("changed = %v", res.Changed)
	}
	nt, _ = mustApply(t, nt, `{"op":"setPagination","pagination":{"pageBreakAfterGroupCell":"a3"}}`)
	if nt.Grid.Pagination.PageBreakAfterGroupCell != "A3" || nt.Grid.Pagination.FixedDetailRowsPerPage != 10 {
		t.Fatalf("pagination = %+v", nt.Grid.Pagination)
	}
}

func TestFormOps(t *testing.T) {
	nt, res := mustApply(t, formFixture(t),
		`{"op":"setElements","elements":[{"id":"title","style":{"fontSize":12},"value":"发件：${sender}"},{"id":"note","kind":"text","xMm":10,"yMm":80,"widthMm":50,"heightMm":8,"value":"备注"}]}`,
		`{"op":"moveElements","ids":["code","note"],"dxMm":-5.5,"dyMm":2}`,
		`{"op":"removeElements","ids":["frame"]}`,
		`{"op":"setBackground","dataUri":"data:image/png;base64,AAAA","opacity":0.3}`,
		`{"op":"setBackground","printBackground":true}`,
	)
	if el := element(nt, "title"); el.Value != "发件：${sender}" || el.Style.FontSize != 12 || el.XMm != 10 || el.WidthMm != 80 {
		t.Fatalf("title = %+v", el)
	}
	if el := element(nt, "code"); el.XMm != 114.5 || el.YMm != 7 {
		t.Fatalf("code = %+v", el)
	}
	if el := element(nt, "note"); el == nil || el.XMm != 4.5 || el.YMm != 82 {
		t.Fatalf("note = %+v", el)
	}
	if element(nt, "frame") != nil {
		t.Fatal("frame not removed")
	}
	if bg := nt.Form.Background; bg == nil || bg.Opacity != 0.3 || !bg.PrintBackground || bg.DataURI == "" {
		t.Fatalf("background = %+v", bg)
	}
	if !reflect.DeepEqual(res.Changed, []string{"title", "note", "code", "frame", "background"}) {
		t.Fatalf("changed = %v", res.Changed)
	}
	cleared, _ := mustApply(t, nt, `{"op":"setBackground","background":null}`)
	if cleared.Form.Background != nil {
		t.Fatal("background not cleared")
	}
}

func TestApplyCreatesGridOnEmptyTemplate(t *testing.T) {
	tpl := &schema.Template{Name: "空"}
	nt, _ := mustApply(t, tpl,
		`{"op":"insertCols","at":"A","count":3,"widthMm":30}`,
		`{"op":"insertRows","at":1,"count":2,"band":"detail"}`,
		`{"op":"setCells","cells":[{"ref":"A1","value":"标题"}]}`,
		`{"op":"merge","range":"A1:C1"}`,
	)
	if nt.Mode != schema.ModeGrid || len(nt.Grid.Columns) != 3 || len(nt.Grid.Rows) != 2 || cellByRef(t, nt, "A1").ColSpan != 3 {
		b, _ := json.Marshal(nt)
		t.Fatalf("template = %s", b)
	}
	if rep := check(t, nt); !rep.Valid {
		t.Fatalf("invalid:%s", describe(rep))
	}
}
