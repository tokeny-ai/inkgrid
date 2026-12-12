package aitpl

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/tokeny-ai/inkgrid/internal/expr"
	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/internal/paginator"
	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// Lint codes reported by Check.
const (
	CodeSchemaInvalid        = "schema.invalid"
	CodeRenderFailed         = "render.failed"
	CodeTemplateEmpty        = "template.empty"
	CodeGridWidthOverflow    = "grid.width_overflow"
	CodeTextOverflow         = "text.overflow"
	CodeTextShrunk           = "text.shrunk"
	CodeBindingUnknownDS     = "binding.unknown_dataset"
	CodeBindingUnknownField  = "binding.unknown_field"
	CodeDataEmpty            = "data.empty"
	CodeExprSyntax           = "expr.syntax_error"
	CodeExprBrokenRef        = "expr.broken_ref"
	CodeExprUnknownRef       = "expr.unknown_ref"
	CodeExprUnknownName      = "expr.unknown_name"
	CodeExprEvalError        = "expr.eval_error"
	CodeExprUnknownFunc      = "expr.unknown_function"
	CodeExprErrorOutput      = "expr.error_output"
	CodeFormOutOfPage        = "form.out_of_page"
	CodeFormOverlap          = "form.overlap"
	CodeFontTooSmall         = "font.too_small"
	CodeStyleUnknown         = "style.unknown"
	minReadableFontPt        = 6.0
	overflowToleranceMm      = 0.05
	widthOverflowToleranceMm = 0.5 // the paginator's own tolerance before slicing columns
)

const (
	sevError   = "error"
	sevWarning = "warning"
	sevInfo    = "info"
)

type checker struct {
	t        *schema.Template
	in       CheckInput
	rep      *Report
	dsDefs   map[string]bool
	data     map[string][]map[string]any
	fields   map[string]map[string]bool // only for datasets with rows
	params   map[string]bool
	smallSet map[string]bool
}

func (k *checker) add(sev, code, msg string, refs ...string) {
	k.rep.Findings = append(k.rep.Findings, Finding{Severity: sev, Code: code, Message: msg, Refs: refs})
}

func runCheck(t *schema.Template, in CheckInput) *Report {
	rep := &Report{Findings: []Finding{}}
	k := &checker{in: in, rep: rep, dsDefs: map[string]bool{}, data: map[string][]map[string]any{},
		fields: map[string]map[string]bool{}, params: map[string]bool{}, smallSet: map[string]bool{}}
	if t == nil {
		k.add(sevError, CodeTemplateEmpty, "模板为空：请先用 template_write 写入完整模板。")
		finishReport(rep)
		return rep
	}
	tc := cloneTemplate(t)
	tc.Normalize()
	k.t = tc
	ps := tc.PageSetup
	rep.PageWidthMm, rep.PageHeightMm = ps.WidthMm, ps.HeightMm
	rep.PrintableWidthMm = printableWidth(ps)
	if tc.Grid != nil && tc.Mode == schema.ModeGrid {
		w := 0.0
		for _, c := range tc.Grid.Columns {
			w += c.WidthMm
		}
		rep.ContentWidthMm = round2(w)
	}
	for _, p := range tc.Parameters {
		k.params[p.Name] = true
	}
	// Parameters without a value render with their default, as a user previewing the report sees it.
	params := make(map[string]any, len(in.Params)+len(tc.Parameters))
	for _, p := range tc.Parameters {
		if p.DefaultValue != nil {
			params[p.Name] = p.DefaultValue
		}
	}
	for n, v := range in.Params {
		params[n] = v
	}
	k.in.Params = params
	for _, d := range tc.Datasets {
		k.dsDefs[d.Name] = true
		rows := d.SampleData
		if r, ok := in.Datasets[d.Name]; ok {
			rows = r
		}
		k.data[d.Name] = rows
		if len(rows) > 0 {
			fs := map[string]bool{}
			for _, f := range datasetFields(rows) {
				fs[f] = true
			}
			k.fields[d.Name] = fs
		}
	}

	rep.Valid = true
	var out *engine.RenderOutput
	if err := schema.Validate(cloneTemplate(tc)); err != nil {
		rep.Valid = false
		k.schemaFindings(err)
	} else {
		var rerr error
		out, rerr = engine.RenderLayout(engine.RenderInput{Template: cloneTemplate(tc), Params: params, Datasets: in.Datasets, Fonts: in.Fonts})
		if rerr != nil {
			rep.Valid = false
			out = nil
			k.add(sevError, CodeRenderFailed, "渲染失败："+rerr.Error(), refsInMessage(rerr.Error())...)
		}
	}

	k.lintEmpty()
	k.lintData()
	switch tc.Mode {
	case schema.ModeGrid:
		if tc.Grid != nil {
			k.lintGridWidth(out)
			k.lintGridCells()
		}
	case schema.ModeForm:
		if tc.Form != nil {
			k.lintForm()
		}
	}
	if out != nil {
		rep.Doc = out.Document
		rep.Pages = len(out.Document.Pages)
		if out.Sheet != nil {
			rep.ExpandedRows, rep.ExpandedCols = out.Sheet.RowCount, out.Sheet.ColCount
		}
		k.lintRendered(out)
	}
	finishReport(rep)
	return rep
}

var sevRank = map[string]int{sevError: 0, sevWarning: 1, sevInfo: 2}

func finishReport(rep *Report) {
	sort.SliceStable(rep.Findings, func(i, j int) bool {
		return sevRank[rep.Findings[i].Severity] < sevRank[rep.Findings[j].Severity]
	})
	score := 100
	blocking := false
	for _, f := range rep.Findings {
		switch f.Severity {
		case sevError:
			score -= 30
			blocking = true
		case sevWarning:
			score -= 8
			blocking = true
		}
	}
	rep.Score = max(0, min(100, score))
	rep.Passed = rep.Valid && !blocking
}

var (
	cellPathRe = regexp.MustCompile(`^\$\.grid\.cells\[(\d+)\]`)
	elemPathRe = regexp.MustCompile(`^\$\.form\.elements\[(\d+)\]`)
	msgRefRe   = regexp.MustCompile(`(?:单元格|pageBreakAfterGroupCell|左父格|上父格) ([A-Z]{1,3}[0-9]{1,7})`)
)

func (k *checker) schemaFindings(err error) {
	var ve *schema.ValidationError
	if !errors.As(err, &ve) || len(ve.Issues) == 0 {
		k.add(sevError, CodeSchemaInvalid, "模板结构无效："+err.Error())
		return
	}
	for _, is := range ve.Issues {
		var refs []string
		if m := cellPathRe.FindStringSubmatch(is.Path); m != nil && k.t.Grid != nil {
			if i, _ := strconv.Atoi(m[1]); i < len(k.t.Grid.Cells) {
				c := k.t.Grid.Cells[i]
				if c.Row >= 0 && c.Col >= 0 {
					refs = append(refs, schema.CoordToA1(c.Row, c.Col))
				}
			}
		} else if m := elemPathRe.FindStringSubmatch(is.Path); m != nil && k.t.Form != nil {
			if i, _ := strconv.Atoi(m[1]); i < len(k.t.Form.Elements) && k.t.Form.Elements[i].ID != "" {
				refs = append(refs, k.t.Form.Elements[i].ID)
			}
		}
		k.add(sevError, CodeSchemaInvalid, fmt.Sprintf("%s（%s）", is.Message, is.Path), refs...)
	}
}

func refsInMessage(msg string) []string {
	var out []string
	for _, m := range msgRefRe.FindAllStringSubmatch(msg, -1) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

func (k *checker) lintEmpty() {
	switch k.t.Mode {
	case schema.ModeGrid:
		if k.t.Grid == nil || len(k.t.Grid.Cells) == 0 {
			k.add(sevError, CodeTemplateEmpty, "网格报表没有任何单元格，打印出来是空白页。请用 setCells 添加标题、表头和数据单元格。")
		}
	case schema.ModeForm:
		if k.t.Form == nil || len(k.t.Form.Elements) == 0 {
			k.add(sevError, CodeTemplateEmpty, "套打模板没有任何元素，打印出来是空白页。请用 setElements 添加文本、表格等元素。")
		}
	}
}

func (k *checker) lintData() {
	for _, d := range k.t.Datasets {
		if len(k.data[d.Name]) > 0 {
			continue
		}
		users := datasetUsers(k.t, d.Name)
		if len(users) == 0 {
			k.add(sevInfo, CodeDataEmpty, fmt.Sprintf("数据集 %s 没有数据，且没有单元格或元素使用它；不需要可用 removeDatasets 删除。", d.Name))
			continue
		}
		k.add(sevWarning, CodeDataEmpty, fmt.Sprintf("数据集 %s 没有数据（没有 sampleData，检查时也没取到行），使用它的内容会是空的，排版无法验证。请补充 3-5 行有代表性的 sampleData，或确认 SQL 能返回数据。", d.Name), users...)
	}
}

func (k *checker) lintGridWidth(out *engine.RenderOutput) {
	ps := k.t.PageSetup
	printable := printableWidth(ps)
	content := k.rep.ContentWidthMm
	repeat := k.t.Grid.Pagination.RepeatHorizontalHeaderCols > 0
	sev := sevWarning
	if repeat {
		sev = sevInfo
	}
	if content > printable+widthOverflowToleranceMm {
		k.add(sev, CodeGridWidthOverflow, fmt.Sprintf(
			"网格总宽 %.1fmm 超过可打印宽度 %.1fmm（纸宽 %.1f − 左边距 %.1f − 右边距 %.1f），超出的列会被拆到额外的横向分页。请把列宽合计减少 %.1fmm（setCols），或减小左右边距、改为横向（setPage orientation: landscape）/更大纸张。",
			content, printable, ps.WidthMm, ps.Margins.Left, ps.Margins.Right, content-printable))
		return
	}
	if out == nil || out.Sheet == nil {
		return
	}
	expanded := 0.0
	for _, w := range out.Sheet.ColWidthsMm {
		expanded += w
	}
	if expanded > printable+widthOverflowToleranceMm {
		var refs []string
		for _, c := range k.t.Grid.Cells {
			if c.Expand == schema.ExpandRight {
				refs = append(refs, schema.CoordToA1(c.Row, c.Col))
			}
		}
		k.add(sev, CodeGridWidthOverflow, fmt.Sprintf(
			"横向扩展后共 %d 列、总宽 %.1fmm，超过可打印宽度 %.1fmm，会拆成多张横向分页。请缩小横向扩展列的列宽、改为横向纸张，或设置 pagination.repeatHorizontalHeaderCols 让每页重复左侧表头列。",
			out.Sheet.ColCount, expanded, printable), refs...)
	}
}

func keysOf(m map[string]bool) string {
	ks := make([]string, 0, len(m))
	for f := range m {
		ks = append(ks, f)
	}
	sort.Strings(ks)
	if len(ks) == 0 {
		return "（无）"
	}
	return strings.Join(ks, ", ")
}

func (k *checker) datasetList() string {
	return keysOf(k.dsDefs)
}

// checkField reports a dataset/field pair that does not exist; what describes the use.
func (k *checker) checkField(ref, what, ds, field string) {
	if ds == "" {
		return
	}
	if !k.dsDefs[ds] {
		k.add(sevError, CodeBindingUnknownDS, fmt.Sprintf("%s %s 使用的数据集 %q 不存在，现有数据集：%s。请改成已有数据集，或先 setDatasets 定义它。", ref, what, ds, k.datasetList()), ref)
		return
	}
	fs := k.fields[ds]
	if fs == nil || field == "" || fs[field] {
		return
	}
	k.add(sevError, CodeBindingUnknownField, fmt.Sprintf("%s %s 使用的字段 %s.%s 在数据中不存在，打印会是空的。可用字段：%s。", ref, what, ds, field, keysOf(fs)), ref)
}

// exprIdents parses an expression (or every placeholder of a text template) and returns the
// identifiers it references, plus a finding code+message when it does not parse or calls a
// function the expression language does not have.
func exprIdents(src string, template bool) (ids []string, code, msg string) {
	if strings.Contains(src, refError) {
		return nil, CodeExprBrokenRef, "引用的单元格已被删除（#REF!）"
	}
	var nodes []expr.Node
	if !template {
		n, err := expr.Parse(src)
		if err != nil {
			return nil, CodeExprSyntax, err.Error()
		}
		nodes = append(nodes, n)
	} else {
		for _, p := range placeholders(src) {
			n, err := expr.Parse(src[p[0]:p[1]])
			if err != nil {
				return nil, CodeExprSyntax, fmt.Sprintf("${%s}：%v", src[p[0]:p[1]], err)
			}
			nodes = append(nodes, n)
		}
	}
	var unknown []string
	for _, n := range nodes {
		ids = append(ids, expr.Identifiers(n)...)
		for _, f := range unknownFuncs(n) {
			if !slices.Contains(unknown, f) {
				unknown = append(unknown, f)
			}
		}
	}
	if len(unknown) > 0 {
		return ids, CodeExprUnknownFunc, "未知函数 " + strings.Join(unknown, ", ") + "（函数列表见 formulas 技能）"
	}
	return ids, "", ""
}

// gridEnvFuncs are resolved by the grid's scoped environment rather than the expression library.
var gridEnvFuncs = map[string]bool{"RATIO": true, "RANK": true}

// unknownFuncs returns the names of functions called in n that internal/expr does not know. A
// function is known when calling it does not fail with inkgrid.expr.unknown_function (arity and
// type errors of real functions do not count).
func unknownFuncs(n expr.Node) []string {
	var out []string
	var walk func(expr.Node)
	walk = func(n expr.Node) {
		switch x := n.(type) {
		case expr.CallNode:
			if !gridEnvFuncs[x.Name] && !slices.Contains(out, x.Name) && !funcKnown(x.Name) {
				out = append(out, x.Name)
			}
			for _, a := range x.Args {
				walk(a)
			}
		case expr.BinaryNode:
			walk(x.Left)
			walk(x.Right)
		case expr.UnaryNode:
			walk(x.Expr)
		case expr.TernaryNode:
			walk(x.Cond)
			walk(x.True)
			walk(x.False)
		case expr.MemberNode:
			walk(x.Obj)
		case expr.IndexNode:
			walk(x.Obj)
			walk(x.Index)
		}
	}
	walk(n)
	return out
}

var knownFuncs sync.Map // name -> bool

// funcKnown probes internal/expr with an argument-less call. Only the library's fallthrough
// returns inkgrid.expr.unknown_function; a real function fails on arity (or, defensively, panics
// on the missing arguments), which still proves it exists.
func funcKnown(name string) (known bool) {
	if v, ok := knownFuncs.Load(name); ok {
		return v.(bool)
	}
	defer func() {
		if recover() != nil {
			known = true
		}
		knownFuncs.Store(name, known)
	}()
	_, err := expr.EvalNode(expr.CallNode{Name: name}, nil)
	return err == nil || !strings.Contains(err.Error(), "unknown_function")
}

func templateIdents(s string) []string {
	ids, _, _ := exprIdents(s, true)
	return ids
}

func (k *checker) fontCheck(ref string, st schema.ResolvedStyle) {
	if st.FontSize > 0 && st.FontSize < minReadableFontPt && !k.smallSet[ref] {
		k.smallSet[ref] = true
		k.add(sevWarning, CodeFontTooSmall, fmt.Sprintf("%s 字号 %.1fpt 小于 %.0fpt，打印后难以辨认。请把字号调到 %.0fpt 以上（必要时加宽列/元素）。", ref, st.FontSize, minReadableFontPt, minReadableFontPt), ref)
	}
}

func (k *checker) styleRefCheck(ref, styleRef string) {
	if styleRef == "" {
		return
	}
	if _, ok := k.t.Styles[styleRef]; !ok {
		k.add(sevWarning, CodeStyleUnknown, fmt.Sprintf("%s 引用的样式 %q 不存在，将按默认样式打印。现有样式：%s。", ref, styleRef, keysOf(styleNames(k.t))), ref)
	}
}

func styleNames(t *schema.Template) map[string]bool {
	m := map[string]bool{}
	for n := range t.Styles {
		m[n] = true
	}
	return m
}

func (k *checker) lintGridCells() {
	g := k.t.Grid
	anchors := map[string]bool{}
	for _, c := range g.Cells {
		anchors[schema.CoordToA1(c.Row, c.Col)] = true
	}
	for i := range g.Cells {
		c := &g.Cells[i]
		ref := schema.CoordToA1(c.Row, c.Col)
		k.styleRefCheck(ref, c.StyleRef)
		switch c.Kind {
		case schema.CellImage, schema.CellBarcode, schema.CellQRCode:
		default:
			k.fontCheck(ref, schema.ResolveStyle(k.t.Styles, c.StyleRef, c.Style))
		}
		if b := c.Binding; b != nil && c.Kind == schema.CellField {
			k.checkField(ref, "绑定", b.Dataset, b.Field)
			for _, s := range b.Sort {
				if k.dsDefs[b.Dataset] {
					k.checkField(ref, "排序", b.Dataset, s.Field)
				}
			}
			if strings.TrimSpace(b.Filter) != "" {
				ids, code, msg := exprIdents(b.Filter, false)
				if code != "" {
					k.add(sevError, code, fmt.Sprintf("%s 的过滤条件 %q 有误：%s", ref, b.Filter, msg), ref)
				} else if fs := k.fields[b.Dataset]; fs != nil {
					var unknown []string
					for _, id := range ids {
						if !fs[id] && !k.params[id] && id != "parent" && !slices.Contains(unknown, id) {
							unknown = append(unknown, id)
						}
					}
					if len(unknown) > 0 {
						k.add(sevWarning, CodeExprUnknownName, fmt.Sprintf("%s 的过滤条件使用了未知名称 %s（不是 %s 的字段或参数），求值为空，所有行都会被过滤掉。", ref, strings.Join(unknown, ", "), b.Dataset), ref)
					}
				}
			}
		}
		if ch := c.Chart; ch != nil && c.Kind == schema.CellChart {
			k.checkField(ref, "图表", ch.Dataset, ch.LabelField)
			if k.dsDefs[ch.Dataset] {
				k.checkField(ref, "图表", ch.Dataset, ch.ValueField)
			}
		}
		cellExprFields(c, func(field string, s *string, template bool) {
			if *s == "" || template && !strings.Contains(*s, "${") {
				return
			}
			if field == "formula" && c.Kind != schema.CellFormula || field == "value" && c.Kind != schema.CellText {
				return
			}
			ids, code, msg := exprIdents(*s, template)
			if code != "" {
				k.add(sevError, code, fmt.Sprintf("%s 的 %s %q 有误：%s。请修正表达式（可先用 formula_eval 试算）。", ref, field, *s, msg), ref)
				return
			}
			var badRefs, unknown []string
			for _, id := range ids {
				if k.params[id] || k.dsDefs[id] || id == "__row_num" || id == "__group_row_num" || id == "value" && strings.HasPrefix(field, "conditionalStyles") {
					continue
				}
				if _, _, ok := schema.ParseA1(id); ok {
					if up := strings.ToUpper(id); !anchors[up] && !slices.Contains(badRefs, up) {
						badRefs = append(badRefs, up)
					}
					continue
				}
				if !slices.Contains(unknown, id) {
					unknown = append(unknown, id)
				}
			}
			if len(badRefs) > 0 {
				k.add(sevWarning, CodeExprUnknownRef, fmt.Sprintf("%s 的 %s 引用了 %s，但那里没有单元格（或位于合并区域内部），求值为空。请改为引用实际存在的单元格。", ref, field, strings.Join(badRefs, ", ")), ref)
			}
			if len(unknown) > 0 {
				k.add(sevWarning, CodeExprUnknownName, fmt.Sprintf("%s 的 %s 使用了未定义的名称 %s：既不是参数、数据集，也不是单元格引用，求值为空。数据字段请用 field 单元格绑定，或写成 数据集.字段。", ref, field, strings.Join(unknown, ", ")), ref)
			}
		})
	}
}

// formEnv is the expression environment of form text on page 1 (as form.RenderForm builds it).
func (k *checker) formEnv() *expr.Env {
	dc := grid.NewDataContext(k.in.Params, k.data)
	vars := map[string]expr.Value{}
	for n, v := range dc.Params {
		vars[n] = v
	}
	for n, rows := range dc.Datasets {
		list := make([]expr.Value, len(rows))
		for i, r := range rows {
			list[i] = expr.MapVal(r)
		}
		vars[n] = expr.ListVal(list)
	}
	vars["__page_num"] = expr.IntVal(1)
	vars["__total_pages"] = expr.IntVal(1)
	return &expr.Env{Vars: vars}
}

func (k *checker) lintForm() {
	f := k.t.Form
	ps := k.t.PageSetup
	env := k.formEnv()
	known := func(id string) bool {
		return k.params[id] || k.dsDefs[id] || id == "__page_num" || id == "__total_pages"
	}
	checkText := func(id, field, src string, template bool) {
		if src == "" || template && !strings.Contains(src, "${") {
			return
		}
		ids, code, msg := exprIdents(src, template)
		if code != "" {
			k.add(sevError, code, fmt.Sprintf("%s 的 %s %q 有误：%s", id, field, src, msg), id)
			return
		}
		var err error
		if template {
			_, err = expr.Interpolate(src, env)
		} else {
			_, err = expr.Eval(src, env)
		}
		if err != nil {
			k.add(sevError, CodeExprEvalError, fmt.Sprintf("%s 的 %s %q 求值失败：%v。套打会静默打印为空，请修正表达式。", id, field, src, err), id)
			return
		}
		var unknown []string
		for _, x := range ids {
			if !known(x) && !slices.Contains(unknown, x) {
				unknown = append(unknown, x)
			}
		}
		if len(unknown) > 0 {
			k.add(sevWarning, CodeExprUnknownName, fmt.Sprintf("%s 的 %s 使用了未定义的名称 %s（不是参数或数据集），求值为空。表头字段可写成 数据集[0].字段 或 FIRST(数据集.字段)。", id, field, strings.Join(unknown, ", ")), id)
		}
	}
	for i := range f.Elements {
		el := &f.Elements[i]
		id := el.ID
		if id == "" {
			id = fmt.Sprintf("elements[%d]", i)
		}
		k.styleRefCheck(id, el.StyleRef)
		x0, x1 := math.Min(el.XMm, el.XMm+el.WidthMm), math.Max(el.XMm, el.XMm+el.WidthMm)
		y0, y1 := math.Min(el.YMm, el.YMm+el.HeightMm), math.Max(el.YMm, el.YMm+el.HeightMm)
		if x0 < -0.01 || y0 < -0.01 || x1 > ps.WidthMm+0.01 || !ps.Continuous && y1 > ps.HeightMm+0.01 {
			k.add(sevError, CodeFormOutOfPage, fmt.Sprintf("元素 %s（x=%.1f y=%.1f，%.1f×%.1fmm）超出纸张 %.1f×%.1fmm，超出部分打印不出来。请移动（moveElements）或缩小它。", id, el.XMm, el.YMm, el.WidthMm, el.HeightMm, ps.WidthMm, ps.HeightMm), id)
		}
		checkText(id, "visibleWhen", el.VisibleWhen, false)
		switch el.Kind {
		case "text":
			k.fontCheck(id, schema.ResolveStyle(k.t.Styles, el.StyleRef, el.Style))
			checkText(id, "value", el.Value, true)
		case "barcode", "qrcode":
			checkText(id, "value", el.Value, true)
		case "table":
			if el.Dataset == "" || !k.dsDefs[el.Dataset] {
				k.add(sevError, CodeBindingUnknownDS, fmt.Sprintf("明细表 %s 使用的数据集 %q 不存在，现有数据集：%s。", id, el.Dataset, k.datasetList()), id)
			}
			if el.ShowHeader {
				hst := schema.ResolveStyle(k.t.Styles, "", el.HeaderStyle)
				k.fontCheck(id, hst)
			}
			fs := k.fields[el.Dataset]
			for ci, col := range el.Columns {
				k.fontCheck(id, schema.ResolveStyle(k.t.Styles, "", col.Style))
				ids, code, msg := exprIdents(col.Value, true)
				if code != "" {
					k.add(sevError, code, fmt.Sprintf("%s 第 %d 列（%s）的 value %q 有误：%s", id, ci+1, col.Title, col.Value, msg), id)
					continue
				}
				if fs == nil {
					continue
				}
				var unknown []string
				for _, x := range ids {
					if !fs[x] && !known(x) && x != "__row_num" && !slices.Contains(unknown, x) {
						unknown = append(unknown, x)
					}
				}
				if len(unknown) > 0 {
					k.add(sevError, CodeBindingUnknownField, fmt.Sprintf("%s 第 %d 列（%s）使用的字段 %s 在数据集 %s 中不存在，打印会是空的。可用字段：%s。", id, ci+1, col.Title, strings.Join(unknown, ", "), el.Dataset, keysOf(fs)), id)
				}
			}
		}
	}
	// Overlaps between content elements (frames, lines and images are decoration and may overlap).
	content := func(el *schema.FormElement) bool {
		switch el.Kind {
		case "text", "barcode", "qrcode", "table":
			return el.VisibleWhen == ""
		}
		return false
	}
	for i := range f.Elements {
		a := &f.Elements[i]
		if !content(a) {
			continue
		}
		for j := i + 1; j < len(f.Elements); j++ {
			b := &f.Elements[j]
			if !content(b) {
				continue
			}
			ow := math.Min(a.XMm+a.WidthMm, b.XMm+b.WidthMm) - math.Max(a.XMm, b.XMm)
			oh := math.Min(a.YMm+a.HeightMm, b.YMm+b.HeightMm) - math.Max(a.YMm, b.YMm)
			if ow > 0.3 && oh > 0.3 {
				k.add(sevWarning, CodeFormOverlap, fmt.Sprintf("元素 %s 与 %s 重叠 %.1f×%.1fmm，打印时内容会叠在一起。请移动或缩小其中一个。", a.ID, b.ID, ow, oh), a.ID, b.ID)
			}
		}
	}
}

func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

func snippet(s string) string {
	r := []rune(s)
	if len(r) > 16 {
		return string(r[:16]) + "…"
	}
	return s
}

// textSource is what a rendered text op was laid out from.
type textSource struct {
	ref      string
	text     string  // squashed source text ("" when unknown)
	sizePt   float64 // designed font size
	shrinkOK bool    // the style asks for shrinkToFit (or the engine always fits it, e.g. table headers)
}

// textIssue aggregates one rendered-text problem over every op it occurs in.
type textIssue struct {
	code         string
	refs         []string
	count        int
	sample       string
	truncated    bool
	needW, boxW  float64
	needH, boxH  float64
	fromPt, toPt float64
}

// lintRendered inspects the text ops of the rendered pages. The engine fits text into its box
// (shrinking down to paginator.MinFitFontPt, then truncating with "…"), so overflow shows up as a
// smaller size than designed, as a cut ending in "…", or — for layouts that do not fit — as lines
// exceeding the box. Ops carry no cell ids, so they are attributed by position: grid ops to the
// expanded cell whose rectangle on that page contains them (chart-internal text is skipped), form
// ops to the element box containing them.
func (k *checker) lintRendered(out *engine.RenderOutput) {
	var boxes [][]cellBox
	if out.Sheet != nil {
		boxes = cellBoxes(out.Sheet, k.in.Fonts)
	}

	issues := map[string]*textIssue{}
	var order []string
	note := func(code string, refs []string, sample string) *textIssue {
		key := code + "|" + strings.Join(refs, ",")
		is := issues[key]
		if is == nil {
			is = &textIssue{code: code, refs: refs, sample: sample}
			issues[key] = is
			order = append(order, key)
		}
		is.count++
		return is
	}

	for pi := range out.Document.Pages {
		for oi := range out.Document.Pages[pi].Ops {
			op := &out.Document.Pages[pi].Ops[oi]
			if op.Kind != layout.OpText || len(op.Lines) == 0 {
				continue
			}
			parts := make([]string, len(op.Lines))
			truncated := false
			maxW := 0.0
			for i, l := range op.Lines {
				parts[i] = l.Text
				maxW = math.Max(maxW, l.WidthMm)
				truncated = truncated || strings.HasSuffix(l.Text, "…")
			}
			text := strings.Join(parts, "")

			var srcs []textSource
			if k.t.Mode == schema.ModeForm {
				if s, ok := k.formSource(op); ok {
					srcs = []textSource{s}
				}
			} else if pi < len(boxes) {
				if c := cellAtOp(boxes[pi], out.Sheet, op); c != nil {
					if c.Kind == schema.CellChart {
						continue // titles and axis labels are laid out by the chart itself
					}
					srcs = []textSource{{c.OriginCoord, squash(c.DisplayText), c.Style.FontSize, c.Style.ShrinkToFit || c.Diagonal != nil}}
				}
			}
			if len(srcs) == 1 && strings.Contains(srcs[0].text, "…") {
				truncated = false // the source itself contains the ellipsis
			}
			var refs []string
			for _, s := range srcs {
				if s.ref != "" {
					refs = append(refs, s.ref)
				}
			}

			if strings.Contains(text, "#ERR") || strings.Contains(text, refError) {
				note(CodeExprErrorOutput, refs, text)
				continue
			}

			em := layout.PtToMM(op.FontSizePt)
			bottom := op.Lines[len(op.Lines)-1].OffsetY + em
			overW := maxW > op.W+overflowToleranceMm
			overH := op.H > 0 && bottom > op.H+overflowToleranceMm
			if truncated || overW || overH {
				is := note(CodeTextOverflow, refs, text)
				is.truncated = is.truncated || truncated
				if overW && maxW-op.W > is.needW-is.boxW {
					is.needW, is.boxW = maxW, op.W
				}
				if overH && bottom-op.H > is.needH-is.boxH {
					is.needH, is.boxH = bottom, op.H
				}
			}

			if op.FontSizePt > 0 && op.FontSizePt < minReadableFontPt {
				for _, r := range refs {
					if !k.smallSet[r] {
						k.smallSet[r] = true
						k.add(sevWarning, CodeFontTooSmall, fmt.Sprintf("%s 的内容放不下，shrinkToFit 已把字号缩到 %.1fpt，打印后难以辨认（如“%s”）。请加宽列/元素或增加行高。", r, op.FontSizePt, snippet(text)), r)
					}
				}
				continue
			}
			var shrunk []string
			from := 0.0
			for _, s := range srcs {
				if !s.shrinkOK && op.FontSizePt < s.sizePt-0.01 && !slices.Contains(shrunk, s.ref) {
					shrunk = append(shrunk, s.ref)
					from = math.Max(from, s.sizePt)
				}
			}
			if len(shrunk) > 0 {
				is := note(CodeTextShrunk, shrunk, text)
				if is.toPt == 0 || op.FontSizePt < is.toPt {
					is.fromPt, is.toPt = from, op.FontSizePt
				}
			}
		}
	}

	for _, key := range order {
		is := issues[key]
		where := strings.Join(is.refs, ", ")
		fix := "请加宽列（setCols）、增加行高或设置 autoHeight（setRows），或缩短文字。"
		if k.t.Mode == schema.ModeForm {
			fix = "请加大元素宽高（setElements widthMm/heightMm），或缩短文字。"
		}
		switch is.code {
		case CodeExprErrorOutput:
			if where == "" {
				where = "输出中"
			}
			k.add(sevError, is.code, fmt.Sprintf("%s 打印出了表达式错误（“%s”，%d 处）：公式或 ${} 插值求值失败。请检查这些表达式（可用 formula_eval 试算）。", where, snippet(is.sample), is.count), is.refs...)
		case CodeTextOverflow:
			if where == "" {
				where = "有文字"
			}
			var detail []string
			if is.truncated {
				detail = append(detail, "缩到最小字号仍放不下，已被截断为“…”")
			}
			if is.boxW > 0 {
				detail = append(detail, fmt.Sprintf("单行需宽 %.1fmm，可用 %.1fmm", is.needW, is.boxW))
			}
			if is.boxH > 0 {
				detail = append(detail, fmt.Sprintf("文字块需高 %.1fmm，可用 %.1fmm", is.needH, is.boxH))
			}
			k.add(sevWarning, is.code, fmt.Sprintf("%s 的文字超出所在框（%d 处，如“%s”）：%s，内容会缺失。%s", where, is.count, snippet(is.sample), strings.Join(detail, "；"), fix), is.refs...)
		case CodeTextShrunk:
			sev := sevInfo
			if is.toPt < is.fromPt*0.75 {
				sev = sevWarning
			}
			k.add(sev, is.code, fmt.Sprintf("%s 的文字放不下，排版时自动从 %.1fpt 缩小到 %.1fpt（%d 处，如“%s”）。%s若接受缩小，可在样式里设 shrinkToFit: true。", where, is.fromPt, is.toPt, is.count, snippet(is.sample), fix), is.refs...)
		}
	}
}

// cellBox is the rectangle an expanded cell occupies on one page.
type cellBox struct {
	x, y, w, h float64
	cell       int // index into ExpandedSheet.Cells
}

const boxTagPrefix = "@aitpl-cell:"

// cellBoxes returns, per page, the rectangle of every expanded cell as the paginator places it.
// It paginates a copy of the sheet whose cells carry a tag as background colour: a fill never
// changes the layout, and the paginator emits it as a rect covering exactly the cell's box on each
// page it prints on (merged cells split across pages included).
func cellBoxes(sheet *grid.ExpandedSheet, fonts *font.Registry) [][]cellBox {
	tagged := *sheet
	tagged.Cells = slices.Clone(sheet.Cells)
	for i := range tagged.Cells {
		tagged.Cells[i].Style.BgColor = boxTagPrefix + strconv.Itoa(i)
	}
	doc, err := paginator.PaginateGrid(&tagged, paginator.Options{Fonts: fonts})
	if err != nil {
		return nil
	}
	pages := make([][]cellBox, len(doc.Pages))
	for pi, p := range doc.Pages {
		for _, op := range p.Ops {
			tag, ok := strings.CutPrefix(op.FillColor, boxTagPrefix)
			if op.Kind != layout.OpRect || !ok {
				continue
			}
			if i, err := strconv.Atoi(tag); err == nil {
				pages[pi] = append(pages[pi], cellBox{op.X, op.Y, op.W, op.H, i})
			}
		}
	}
	return pages
}

// cellAtOp returns the expanded cell whose box contains the centre of op (the smallest one).
func cellAtOp(boxes []cellBox, sheet *grid.ExpandedSheet, op *layout.DrawOp) *grid.ExpandedCell {
	cx, cy := op.X+op.W/2, op.Y+op.H/2
	best := -1
	for i, b := range boxes {
		if cx >= b.x-0.01 && cx <= b.x+b.w+0.01 && cy >= b.y-0.01 && cy <= b.y+b.h+0.01 &&
			(best < 0 || b.w*b.h < boxes[best].w*boxes[best].h) {
			best = i
		}
	}
	if best < 0 {
		return nil
	}
	return &sheet.Cells[boxes[best].cell]
}

// formSource finds the element a form text op was laid out for: the smallest text, table,
// barcode or QR code box containing the op's centre.
func (k *checker) formSource(op *layout.DrawOp) (textSource, bool) {
	off := k.t.PageSetup.PrintOffset
	cx, cy := op.X+op.W/2, op.Y+op.H/2
	var best *schema.FormElement
	for i := range k.t.Form.Elements {
		el := &k.t.Form.Elements[i]
		switch el.Kind {
		case "text", "table", "barcode", "qrcode":
		default:
			continue
		}
		x, y := el.XMm+off.X, el.YMm+off.Y
		if cx >= x-0.01 && cx <= x+el.WidthMm+0.01 && cy >= y-0.01 && cy <= y+el.HeightMm+0.01 &&
			(best == nil || el.WidthMm*el.HeightMm < best.WidthMm*best.HeightMm) {
			best = el
		}
	}
	if best == nil {
		return textSource{}, false
	}
	switch best.Kind {
	case "text":
		st := schema.ResolveStyle(k.t.Styles, best.StyleRef, best.Style)
		return textSource{best.ID, squash(best.Value), st.FontSize, st.ShrinkToFit}, true
	case "table":
		rh := best.RowHeightMm
		if rh <= 0 {
			rh = 6.5
		}
		hh := best.HeaderHeightMm
		if hh <= 0 {
			hh = rh
		}
		relX, relY := cx-(best.XMm+off.X), cy-(best.YMm+off.Y)
		x := 0.0
		for _, col := range best.Columns {
			if relX >= x && relX < x+col.WidthMm {
				if best.ShowHeader && relY < hh {
					return textSource{best.ID, squash(col.Title), 0, true}, true // headers always fit
				}
				st := schema.ResolveStyle(k.t.Styles, "", col.Style)
				return textSource{best.ID, squash(col.Value), st.FontSize, st.ShrinkToFit}, true
			}
			x += col.WidthMm
		}
	}
	return textSource{ref: best.ID, shrinkOK: true}, true // error marker of a barcode / QR code
}
