package aitpl

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

type opFunc func(e *editor, raw json.RawMessage) error

var opTable map[string]opFunc

func init() {
	opTable = map[string]opFunc{
		"setMeta":        (*editor).setMeta,
		"setPage":        (*editor).setPage,
		"setParams":      (*editor).setParams,
		"removeParams":   (*editor).removeParams,
		"setDatasets":    (*editor).setDatasets,
		"removeDatasets": (*editor).removeDatasets,
		"setStyles":      (*editor).setStyles,
		"insertRows":     (*editor).insertRows,
		"deleteRows":     (*editor).deleteRows,
		"insertCols":     (*editor).insertCols,
		"deleteCols":     (*editor).deleteCols,
		"setCols":        (*editor).setCols,
		"setRows":        (*editor).setRows,
		"setCells":       (*editor).setCells,
		"clearCells":     (*editor).clearCells,
		"merge":          (*editor).merge,
		"unmerge":        (*editor).unmerge,
		"setPagination":  (*editor).setPagination,
		"setElements":    (*editor).setElements,
		"removeElements": (*editor).removeElements,
		"moveElements":   (*editor).moveElements,
		"setBackground":  (*editor).setBackground,
	}
}

func applyOps(t *schema.Template, ops []json.RawMessage) (*schema.Template, *EditResult, error) {
	if t == nil {
		return nil, nil, errors.New("aitpl: 模板为空")
	}
	nt := cloneTemplate(t)
	nt.Normalize()
	e := &editor{t: nt, res: &EditResult{}, seen: map[string]bool{}}
	for i, raw := range ops {
		var head struct {
			Op string `json:"op"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			return nil, nil, fmt.Errorf("ops[%d]: 不是合法的 JSON 对象：%v", i, err)
		}
		fn, ok := opTable[head.Op]
		if !ok {
			return nil, nil, fmt.Errorf("ops[%d]: 未知操作 %q，可用：%s", i, head.Op, strings.Join(OpNames(), ", "))
		}
		if err := fn(e, raw); err != nil {
			return nil, nil, fmt.Errorf("ops[%d] %s: %w", i, head.Op, err)
		}
		e.res.Applied++
	}
	nt.Normalize()
	return nt, e.res, nil
}

type editor struct {
	t    *schema.Template
	res  *EditResult
	seen map[string]bool
}

func (e *editor) changed(keys ...string) {
	for _, k := range keys {
		if !e.seen[k] {
			e.seen[k] = true
			e.res.Changed = append(e.res.Changed, k)
		}
	}
}

func (e *editor) warn(format string, args ...any) {
	e.res.Warnings = append(e.res.Warnings, fmt.Sprintf(format, args...))
}

// opArgs decodes the op's fields strictly (the "op" key itself is allowed).
func opArgs[T any](raw json.RawMessage) (T, error) {
	var m map[string]json.RawMessage
	var zero T
	if err := json.Unmarshal(raw, &m); err != nil {
		return zero, err
	}
	delete(m, "op")
	b, _ := json.Marshal(m)
	var out T
	if err := decodeStrict(b, &out); err != nil {
		return zero, err
	}
	return out, nil
}

// opPatch returns the op's merge patch: the object under key when present (nil when that value is
// null), otherwise every field except "op".
func opPatch(raw json.RawMessage, key string) (patch map[string]any, isNull bool, err error) {
	var m map[string]any
	if err := decodeJSON(raw, &m); err != nil {
		return nil, false, err
	}
	delete(m, "op")
	if v, ok := m[key]; ok && len(m) == 1 {
		if v == nil {
			return nil, true, nil
		}
		obj, ok := v.(map[string]any)
		if !ok {
			return nil, false, fmt.Errorf("%s 必须是对象或 null", key)
		}
		return obj, false, nil
	}
	return m, false, nil
}

// ---- meta, page, params, datasets, styles ----

func (e *editor) setMeta(raw json.RawMessage) error {
	a, err := opArgs[setMetaArgs](raw)
	if err != nil {
		return err
	}
	if a.Name != nil {
		e.t.Name = *a.Name
	}
	if a.Description != nil {
		e.t.Description = *a.Description
	}
	e.changed("meta")
	return nil
}

func (e *editor) setPage(raw json.RawMessage) error {
	patch, isNull, err := opPatch(raw, "pageSetup")
	if err != nil {
		return err
	}
	if isNull {
		return errors.New("pageSetup 不能为 null")
	}
	ps, err := mergeInto(e.t.PageSetup, patch)
	if err != nil {
		return err
	}
	_, hasPaper := patch["paper"]
	_, hasW := patch["widthMm"]
	_, hasH := patch["heightMm"]
	_, hasOrient := patch["orientation"]
	if hasPaper && ps.Paper != schema.PaperCustom {
		if _, _, _, ok := schema.PaperDimensions(ps.Paper); !ok {
			return fmt.Errorf("未知纸张 %q，可用：A4, A5, A3, DOT_241_2, DOT_241_3, THERMAL_80, THERMAL_58, LABEL_100_150, INVOICE_VAT, CUSTOM", ps.Paper)
		}
	}
	switch ps.Orientation {
	case "", "portrait", "landscape":
	default:
		return fmt.Errorf("orientation 必须为 portrait 或 landscape，收到 %q", ps.Orientation)
	}
	if (hasPaper || hasOrient) && !hasW && !hasH {
		if w, h, cont, ok := schema.PaperDimensions(ps.Paper); ok && ps.Paper != schema.PaperCustom {
			// Preset size in its native orientation, rotated only for landscape — exactly as
			// schema.Normalize does, so wide presets (DOT_241_2, INVOICE_VAT) stay wide in portrait.
			ps.WidthMm, ps.HeightMm = w, h
			if hasPaper {
				ps.Continuous = cont
			}
			if ps.Orientation == "landscape" && w < h {
				ps.WidthMm, ps.HeightMm = h, w
			}
		} else if hasOrient && ps.Orientation != e.t.PageSetup.Orientation {
			// Custom paper: an explicit orientation change rotates the current size.
			if ps.Orientation == "landscape" && ps.WidthMm < ps.HeightMm || ps.Orientation == "portrait" && ps.WidthMm > ps.HeightMm {
				ps.WidthMm, ps.HeightMm = ps.HeightMm, ps.WidthMm
			}
		}
	}
	e.t.PageSetup = ps
	e.changed("page")
	return nil
}

func (e *editor) setParams(raw json.RawMessage) error {
	a, err := opArgs[setParamsArgs](raw)
	if err != nil {
		return err
	}
	for _, p := range a.Params {
		if strings.TrimSpace(p.Name) == "" {
			return errors.New("参数 name 不能为空")
		}
		if p.Type == "" {
			p.Type = "string"
		}
		switch p.Type {
		case "string", "number", "date", "boolean", "enum":
		default:
			return fmt.Errorf("参数 %s 的 type 必须为 string/number/date/boolean/enum，收到 %q", p.Name, p.Type)
		}
		if i := slices.IndexFunc(e.t.Parameters, func(x schema.Parameter) bool { return x.Name == p.Name }); i >= 0 {
			e.t.Parameters[i] = p
		} else {
			e.t.Parameters = append(e.t.Parameters, p)
		}
		e.changed("param:" + p.Name)
	}
	return nil
}

func (e *editor) removeParams(raw json.RawMessage) error {
	a, err := opArgs[namesArgs](raw)
	if err != nil {
		return err
	}
	for _, n := range a.Names {
		i := slices.IndexFunc(e.t.Parameters, func(x schema.Parameter) bool { return x.Name == n })
		if i < 0 {
			return fmt.Errorf("没有名为 %q 的参数，现有：%s", n, strings.Join(e.paramNames(), ", "))
		}
		e.t.Parameters = slices.Delete(e.t.Parameters, i, i+1)
		e.changed("param:" + n)
	}
	return nil
}

func (e *editor) paramNames() []string {
	out := make([]string, len(e.t.Parameters))
	for i, p := range e.t.Parameters {
		out[i] = p.Name
	}
	return out
}

func (e *editor) datasetNames() []string {
	out := make([]string, len(e.t.Datasets))
	for i, d := range e.t.Datasets {
		out[i] = d.Name
	}
	return out
}

func (e *editor) setDatasets(raw json.RawMessage) error {
	a, err := opArgs[setDatasetsArgs](raw)
	if err != nil {
		return err
	}
	for _, d := range a.Datasets {
		if strings.TrimSpace(d.Name) == "" {
			return errors.New("数据集 name 不能为空")
		}
		if d.Type == "" {
			d.Type = "push"
		}
		switch d.Type {
		case "push", "sql", "http", "csv":
		default:
			return fmt.Errorf("数据集 %s 的 type 必须为 push/sql/http/csv，收到 %q", d.Name, d.Type)
		}
		if i := slices.IndexFunc(e.t.Datasets, func(x schema.DatasetDef) bool { return x.Name == d.Name }); i >= 0 {
			e.t.Datasets[i] = d
		} else {
			e.t.Datasets = append(e.t.Datasets, d)
		}
		e.changed("dataset:" + d.Name)
	}
	return nil
}

func (e *editor) removeDatasets(raw json.RawMessage) error {
	a, err := opArgs[namesArgs](raw)
	if err != nil {
		return err
	}
	for _, n := range a.Names {
		i := slices.IndexFunc(e.t.Datasets, func(x schema.DatasetDef) bool { return x.Name == n })
		if i < 0 {
			return fmt.Errorf("没有名为 %q 的数据集，现有：%s", n, strings.Join(e.datasetNames(), ", "))
		}
		e.t.Datasets = slices.Delete(e.t.Datasets, i, i+1)
		e.changed("dataset:" + n)
		if users := datasetUsers(e.t, n); len(users) > 0 {
			e.warn("数据集 %s 已删除，但仍被 %s 引用", n, strings.Join(users, ", "))
		}
	}
	return nil
}

// datasetUsers lists the cells and elements that read dataset name.
func datasetUsers(t *schema.Template, name string) []string {
	var out []string
	if t.Grid != nil {
		for _, c := range t.Grid.Cells {
			if c.Binding != nil && c.Binding.Dataset == name || c.Chart != nil && c.Chart.Dataset == name {
				out = append(out, schema.CoordToA1(c.Row, c.Col))
			}
		}
	}
	if t.Form != nil {
		for _, el := range t.Form.Elements {
			if el.Kind == "table" && el.Dataset == name {
				out = append(out, el.ID)
			}
		}
	}
	return out
}

func (e *editor) setStyles(raw json.RawMessage) error {
	a, err := opArgs[setStylesArgs](raw)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(a.Styles))
	for n := range a.Styles {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		v := a.Styles[n]
		if strings.TrimSpace(n) == "" {
			return errors.New("样式名不能为空")
		}
		if string(v) == "null" {
			if _, ok := e.t.Styles[n]; !ok {
				return fmt.Errorf("没有名为 %q 的样式", n)
			}
			delete(e.t.Styles, n)
			e.changed("style:" + n)
			if users := styleUsers(e.t, n); len(users) > 0 {
				e.warn("样式 %s 已删除，但仍被 %s 引用", n, strings.Join(users, ", "))
			}
			continue
		}
		var patch map[string]any
		if err := decodeJSON(v, &patch); err != nil || patch == nil {
			return fmt.Errorf("样式 %s 必须是样式对象或 null（删除），收到 %s；例：{\"styles\":{%q:{\"fontSize\":12,\"bold\":true}}}。Style 可用字段: %s",
				n, v, n, strings.Join(allowedFields(styleType), ", "))
		}
		st, err := mergeInto(e.t.Styles[n], patch)
		if err != nil {
			return fmt.Errorf("样式 %s：%w", n, err)
		}
		if st.Extends == n {
			return fmt.Errorf("样式 %s 不能继承自身", n)
		}
		if e.t.Styles == nil {
			e.t.Styles = map[string]schema.Style{}
		}
		e.t.Styles[n] = st
		e.changed("style:" + n)
	}
	return nil
}

func styleUsers(t *schema.Template, name string) []string {
	var out []string
	for sn, s := range t.Styles {
		if s.Extends == name {
			out = append(out, "style:"+sn)
		}
	}
	sort.Strings(out)
	if t.Grid != nil {
		for _, c := range t.Grid.Cells {
			if c.StyleRef == name {
				out = append(out, schema.CoordToA1(c.Row, c.Col))
			}
		}
	}
	if t.Form != nil {
		for _, el := range t.Form.Elements {
			if el.StyleRef == name {
				out = append(out, el.ID)
			}
		}
	}
	return out
}

// ---- grid ----

func (e *editor) grid() (*schema.GridDef, error) {
	switch e.t.Mode {
	case schema.ModeForm:
		return nil, errors.New("当前模板是 form（套打）模式，网格操作不可用；如需换成网格报表，请用 template_write 重写模板")
	case "":
		e.t.Mode = schema.ModeGrid
	}
	if e.t.Grid == nil {
		e.t.Grid = &schema.GridDef{}
	}
	return e.t.Grid, nil
}

func (e *editor) gridRange(g *schema.GridDef) string {
	if len(g.Rows) == 0 || len(g.Columns) == 0 {
		return "空网格（先 insertRows / insertCols）"
	}
	return area{0, 0, len(g.Rows) - 1, len(g.Columns) - 1}.String()
}

// cellAt returns the index of the cell anchored at (r, c), or -1.
func cellAt(g *schema.GridDef, r, c int) int {
	for i := range g.Cells {
		if g.Cells[i].Row == r && g.Cells[i].Col == c {
			return i
		}
	}
	return -1
}

// coveringCell returns the index of the cell whose area contains (r, c), or -1.
func coveringCell(g *schema.GridDef, r, c int) int {
	for i := range g.Cells {
		if cellArea(&g.Cells[i]).contains(r, c) {
			return i
		}
	}
	return -1
}

func (e *editor) checkArea(g *schema.GridDef, a area, what string) error {
	if a.r1 >= len(g.Rows) || a.c1 >= len(g.Columns) {
		return fmt.Errorf("%s %s 超出网格范围 %s（可先 insertRows / insertCols 扩展）", what, a, e.gridRange(g))
	}
	return nil
}

func countOf(n *int) (int, error) {
	if n == nil {
		return 1, nil
	}
	if *n < 1 || *n > 1000 {
		return 0, fmt.Errorf("count 必须在 1-1000 之间，收到 %d", *n)
	}
	return *n, nil
}

func validBand(b schema.BandType) error {
	switch b {
	case schema.BandReportHeader, schema.BandPageHeader, schema.BandDetail, schema.BandPageFooter, schema.BandReportFooter:
		return nil
	}
	return fmt.Errorf("band 必须为 reportHeader/pageHeader/detail/pageFooter/reportFooter，收到 %q", b)
}

func (e *editor) rowIndex(g *schema.GridDef, ref lineRef, allowAppend bool) (int, error) {
	r, ok := parseRowName(string(ref))
	limit := len(g.Rows)
	if allowAppend {
		limit++
	}
	if !ok || r >= limit {
		if limit == 0 {
			return 0, fmt.Errorf("行号 %q 无效：网格没有行", ref)
		}
		return 0, fmt.Errorf("行号 %q 无效，有效范围 1-%d", ref, limit)
	}
	return r, nil
}

func (e *editor) colIndex(g *schema.GridDef, ref lineRef, allowAppend bool) (int, error) {
	c, ok := parseColName(string(ref))
	limit := len(g.Columns)
	if allowAppend {
		limit++
	}
	if !ok || c >= limit {
		if limit == 0 {
			return 0, fmt.Errorf("列 %q 无效：网格没有列", ref)
		}
		return 0, fmt.Errorf("列 %q 无效，有效范围 A-%s", ref, colName(limit-1))
	}
	return c, nil
}

// Insert/delete semantics match the designer (web/src/lib/gridOps.ts) so the AI and manual edits
// behave identically: spans crossing the edited line grow/shrink, every A1 reference follows its
// cell, and a reference to a deleted cell becomes #REF! (parents fall back to auto, the page-break
// anchor is cleared).

// refError is written into expressions whose referenced cell was deleted (Excel convention).
const refError = "#REF!"

// Designer defaults for inserted lines.
const (
	defaultInsertRowMm = 8
	defaultInsertColMm = 26
)

func (e *editor) insertRows(raw json.RawMessage) error {
	a, err := opArgs[insertRowsArgs](raw)
	if err != nil {
		return err
	}
	g, err := e.grid()
	if err != nil {
		return err
	}
	at, err := e.rowIndex(g, a.At, true)
	if err != nil {
		return err
	}
	n, err := countOf(a.Count)
	if err != nil {
		return err
	}
	row := schema.RowDef{HeightMm: defaultInsertRowMm, Band: schema.BandDetail}
	if len(g.Rows) > 0 {
		row.Band = g.Rows[min(at, len(g.Rows)-1)].Band
	}
	if a.Band != "" {
		if err := validBand(a.Band); err != nil {
			return err
		}
		row.Band = a.Band
	}
	if a.HeightMm < 0 || a.HeightMm > 2000 {
		return fmt.Errorf("heightMm 必须在 0-2000mm 之间，收到 %g", a.HeightMm)
	}
	if a.HeightMm > 0 {
		row.HeightMm = a.HeightMm
	}
	g.Rows = slices.Insert(g.Rows, at, slices.Repeat([]schema.RowDef{row}, n)...)
	e.shiftInsert(g, true, at, n)
	if g.Pagination.BlankRowTemplateRow >= at {
		g.Pagination.BlankRowTemplateRow += n
	}
	for i := range n {
		e.changed(fmt.Sprintf("row:%d", at+i+1))
	}
	return nil
}

func (e *editor) insertCols(raw json.RawMessage) error {
	a, err := opArgs[insertColsArgs](raw)
	if err != nil {
		return err
	}
	g, err := e.grid()
	if err != nil {
		return err
	}
	at, err := e.colIndex(g, a.At, true)
	if err != nil {
		return err
	}
	n, err := countOf(a.Count)
	if err != nil {
		return err
	}
	if a.WidthMm < 0 || a.WidthMm > 2000 {
		return fmt.Errorf("widthMm 必须在 0-2000mm 之间，收到 %g", a.WidthMm)
	}
	col := schema.ColumnDef{WidthMm: defaultInsertColMm}
	if a.WidthMm > 0 {
		col.WidthMm = a.WidthMm
	}
	g.Columns = slices.Insert(g.Columns, at, slices.Repeat([]schema.ColumnDef{col}, n)...)
	e.shiftInsert(g, false, at, n)
	if rc := g.Pagination.RepeatHorizontalHeaderCols; at < rc {
		g.Pagination.RepeatHorizontalHeaderCols = rc + n
	}
	for i := range n {
		e.changed("col:" + colName(at+i))
	}
	return nil
}

// shiftInsert moves cells at or after line `at` by n, extends spans crossing it, and rewrites every
// A1 reference accordingly.
func (e *editor) shiftInsert(g *schema.GridDef, rows bool, at, n int) {
	for i := range g.Cells {
		c := &g.Cells[i]
		pos, span := &c.Col, &c.ColSpan
		if rows {
			pos, span = &c.Row, &c.RowSpan
		}
		switch {
		case *pos >= at:
			*pos += n
		case *pos+max(*span, 1) > at:
			*span = max(*span, 1) + n
			e.warn("%s 的合并区域跨越插入位置，已扩展为 %s", schema.CoordToA1(c.Row, c.Col), cellArea(c))
		}
	}
	e.rewriteRefs(g, func(r, c int) (int, int, bool) {
		if rows && r >= at {
			r += n
		} else if !rows && c >= at {
			c += n
		}
		return r, c, true
	})
}

func (e *editor) deleteRows(raw json.RawMessage) error {
	return e.deleteLines(raw, true)
}

func (e *editor) deleteCols(raw json.RawMessage) error {
	return e.deleteLines(raw, false)
}

func (e *editor) deleteLines(raw json.RawMessage, rows bool) error {
	var a deleteRowsArgs
	var err error
	if rows {
		a, err = opArgs[deleteRowsArgs](raw)
	} else {
		var c deleteColsArgs
		c, err = opArgs[deleteColsArgs](raw)
		a = deleteRowsArgs(c)
	}
	if err != nil {
		return err
	}
	g, err := e.grid()
	if err != nil {
		return err
	}
	var at, total int
	if rows {
		at, err = e.rowIndex(g, a.At, false)
		total = len(g.Rows)
	} else {
		at, err = e.colIndex(g, a.At, false)
		total = len(g.Columns)
	}
	if err != nil {
		return err
	}
	n, err := countOf(a.Count)
	if err != nil {
		return err
	}
	end := at + n
	if end > total {
		if rows {
			return fmt.Errorf("删除第 %d-%d 行超出范围，共 %d 行", at+1, end, total)
		}
		return fmt.Errorf("删除 %s-%s 列超出范围，最后一列为 %s", colName(at), colName(end-1), colName(total-1))
	}
	if n >= total {
		if rows {
			return errors.New("不能删除全部行，网格至少保留 1 行")
		}
		return errors.New("不能删除全部列，网格至少保留 1 列")
	}

	kept := g.Cells[:0]
	var removed []string
	for _, c := range g.Cells {
		pos, span := c.Col, max(c.ColSpan, 1)
		if rows {
			pos, span = c.Row, max(c.RowSpan, 1)
		}
		last := pos + span
		remaining := span - max(0, min(last, end)-max(pos, at))
		old := schema.CoordToA1(c.Row, c.Col)
		if remaining <= 0 {
			removed = append(removed, old)
			continue
		}
		newPos := pos
		switch {
		case pos >= end:
			newPos = pos - n
		case pos >= at: // anchored inside the deleted lines, extends past them
			newPos = at
		}
		if rows {
			c.Row, c.RowSpan = newPos, remaining
		} else {
			c.Col, c.ColSpan = newPos, remaining
		}
		if remaining < span {
			if pos >= at {
				e.warn("%s 的合并区域起点被删除，单元格移至 %s，区域缩小为 %s", old, schema.CoordToA1(c.Row, c.Col), cellArea(&c))
			} else {
				e.warn("%s 的合并区域缩小为 %s", old, cellArea(&c))
			}
		}
		kept = append(kept, c)
	}
	g.Cells = kept
	if rows {
		g.Rows = slices.Delete(g.Rows, at, end)
	} else {
		g.Columns = slices.Delete(g.Columns, at, end)
	}
	if len(removed) > 0 {
		e.warn("已删除单元格 %s", strings.Join(removed, ", "))
	}

	shift := func(i int) (int, bool) {
		switch {
		case i < at:
			return i, true
		case i >= end:
			return i - n, true
		}
		return 0, false
	}
	e.rewriteRefs(g, func(r, c int) (int, int, bool) {
		if rows {
			nr, ok := shift(r)
			return nr, c, ok
		}
		nc, ok := shift(c)
		return r, nc, ok
	})
	if rows {
		if nb, ok := shift(g.Pagination.BlankRowTemplateRow); ok {
			g.Pagination.BlankRowTemplateRow = nb
		} else {
			g.Pagination.BlankRowTemplateRow = 0
			e.warn("pagination.blankRowTemplateRow 指向的行已删除，已恢复为自动")
			e.changed("pagination")
		}
	} else if rc := g.Pagination.RepeatHorizontalHeaderCols; at < rc {
		g.Pagination.RepeatHorizontalHeaderCols = rc - (min(end, rc) - at)
	}
	for i := range n {
		if rows {
			e.changed(fmt.Sprintf("row:%d", at+i+1))
		} else {
			e.changed("col:" + colName(at+i))
		}
	}
	return nil
}

// rewriteRefs maps every A1 reference of the grid through mapRef: leftParent/topParent,
// pagination.pageBreakAfterGroupCell and cell references inside expressions (formula, ${...} in
// value / barcode / qrcode, conditional style conditions). A reference whose cell was removed
// (mapRef not ok) becomes #REF! in expressions, "auto" for parents, and clears the page-break anchor.
// Identifiers naming a parameter or dataset are not cell references (the engine resolves them first).
func (e *editor) rewriteRefs(g *schema.GridDef, mapRef func(r, c int) (int, int, bool)) {
	reserved := map[string]bool{}
	for _, p := range e.t.Parameters {
		reserved[p.Name] = true
	}
	for _, d := range e.t.Datasets {
		reserved[d.Name] = true
	}
	for i := range g.Cells {
		c := &g.Cells[i]
		self := schema.CoordToA1(c.Row, c.Col)
		for _, p := range []*string{&c.LeftParent, &c.TopParent} {
			r, col, ok := schema.ParseA1(*p)
			if !ok || *p == "auto" || *p == "none" {
				continue
			}
			nr, nc, ok := mapRef(r, col)
			if !ok {
				e.warn("%s 的父格 %s 已删除，已改为 auto", self, *p)
				*p = "auto"
				continue
			}
			if ref := schema.CoordToA1(nr, nc); ref != *p {
				*p = ref
			}
		}
		cellExprFields(c, func(field string, s *string, template bool) {
			if *s == "" {
				return
			}
			fn := func(id string) (string, bool) {
				if reserved[id] {
					return "", false
				}
				r, col, ok := schema.ParseA1(id)
				if !ok {
					return "", false
				}
				nr, nc, ok := mapRef(r, col)
				if !ok {
					return refError, true
				}
				ref := schema.CoordToA1(nr, nc)
				return ref, ref != id
			}
			var out string
			if template {
				out = rewriteTemplate(*s, fn)
			} else {
				out = rewriteExpr(*s, fn)
			}
			if out != *s {
				if strings.Contains(out, refError) && !strings.Contains(*s, refError) {
					e.warn("%s.%s 引用的单元格已删除，已改为 #REF!：%s → %s；请修正该表达式", self, field, *s, out)
				} else {
					e.warn("%s.%s 引用已更新：%s → %s", self, field, *s, out)
				}
				*s = out
			}
		})
	}
	if ref := g.Pagination.PageBreakAfterGroupCell; ref != "" {
		if r, c, ok := schema.ParseA1(ref); ok {
			if nr, nc, ok := mapRef(r, c); ok {
				g.Pagination.PageBreakAfterGroupCell = schema.CoordToA1(nr, nc)
			} else {
				g.Pagination.PageBreakAfterGroupCell = ""
				e.warn("pagination.pageBreakAfterGroupCell 指向的 %s 已删除，已清除分组分页", ref)
			}
		}
	}
}
func (e *editor) setCols(raw json.RawMessage) error {
	a, err := opArgs[setColsArgs](raw)
	if err != nil {
		return err
	}
	g, err := e.grid()
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(a.Widths))
	for k := range a.Widths {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c, err := e.colIndex(g, lineRef(k), false)
		if err != nil {
			return err
		}
		w := a.Widths[k]
		if w <= 0 || w > 2000 || math.IsNaN(w) {
			return fmt.Errorf("列 %s 宽度必须在 0-2000mm 之间，收到 %g", k, w)
		}
		g.Columns[c].WidthMm = w
		e.changed("col:" + colName(c))
	}
	return nil
}

func (e *editor) setRows(raw json.RawMessage) error {
	a, err := opArgs[setRowsArgs](raw)
	if err != nil {
		return err
	}
	g, err := e.grid()
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(a.Rows))
	for k := range a.Rows {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r, err := e.rowIndex(g, lineRef(k), false)
		if err != nil {
			return err
		}
		rd, err := mergeInto(g.Rows[r], a.Rows[k])
		if err != nil {
			return fmt.Errorf("第 %s 行：%w", k, err)
		}
		if rd.Band == "" {
			rd.Band = schema.BandDetail
		}
		if err := validBand(rd.Band); err != nil {
			return fmt.Errorf("第 %s 行：%w", k, err)
		}
		if rd.HeightMm <= 0 || rd.HeightMm > 2000 {
			return fmt.Errorf("第 %s 行 heightMm 必须在 0-2000mm 之间，收到 %g", k, rd.HeightMm)
		}
		g.Rows[r] = rd
		e.changed(fmt.Sprintf("row:%d", r+1))
	}
	return nil
}

// contentKinds maps the content field of each cell kind.
var contentKinds = []struct {
	key  string
	kind schema.CellKind
}{
	{"formula", schema.CellFormula},
	{"binding", schema.CellField},
	{"diagonal", schema.CellDiagonal},
	{"image", schema.CellImage},
	{"barcode", schema.CellBarcode},
	{"qrcode", schema.CellQRCode},
	{"chart", schema.CellChart},
}

func hasContent(c *schema.GridCellDef, k schema.CellKind) bool {
	switch k {
	case schema.CellFormula:
		return c.Formula != ""
	case schema.CellField:
		return c.Binding != nil
	case schema.CellDiagonal:
		return c.Diagonal != nil
	case schema.CellImage:
		return c.Image != nil
	case schema.CellBarcode:
		return c.Barcode != nil
	case schema.CellQRCode:
		return c.QRCode != nil
	case schema.CellChart:
		return c.Chart != nil
	}
	return true
}

// clearOtherContent drops the content fields that do not belong to kind k.
func clearOtherContent(c *schema.GridCellDef, k schema.CellKind) {
	if k != schema.CellFormula {
		c.Formula = ""
	}
	if k != schema.CellField {
		c.Binding = nil
	}
	if k != schema.CellDiagonal {
		c.Diagonal = nil
	}
	if k != schema.CellImage {
		c.Image = nil
	}
	if k != schema.CellBarcode {
		c.Barcode = nil
	}
	if k != schema.CellQRCode {
		c.QRCode = nil
	}
	if k != schema.CellChart {
		c.Chart = nil
	}
	if k != schema.CellText {
		c.Value = ""
	}
}

func normalizeCell(c *schema.GridCellDef) {
	c.RowSpan = max(c.RowSpan, 1)
	c.ColSpan = max(c.ColSpan, 1)
	if c.Kind == "" {
		switch {
		case c.Formula != "":
			c.Kind = schema.CellFormula
		case c.Binding != nil:
			c.Kind = schema.CellField
		default:
			c.Kind = schema.CellText
		}
	}
	if c.Expand == "" {
		c.Expand = schema.ExpandNone
	}
	for _, p := range []*string{&c.LeftParent, &c.TopParent} {
		v := strings.TrimSpace(*p)
		switch {
		case v == "" || strings.EqualFold(v, "auto"):
			*p = "auto"
		case strings.EqualFold(v, "none"):
			*p = "none"
		default:
			*p = strings.ToUpper(v)
		}
	}
}

func (e *editor) setCells(raw json.RawMessage) error {
	a, err := opArgs[setCellsArgs](raw)
	if err != nil {
		return err
	}
	g, err := e.grid()
	if err != nil {
		return err
	}
	for i, patch := range a.Cells {
		ref, _ := patch["ref"].(string)
		r, c, ok := schema.ParseA1(ref)
		if !ok {
			return fmt.Errorf("cells[%d] 缺少有效的 ref（如 \"B3\"），收到 %v", i, patch["ref"])
		}
		ref = schema.CoordToA1(r, c)
		if err := e.checkArea(g, area{r, c, r, c}, "单元格"); err != nil {
			return err
		}
		if cov := coveringCell(g, r, c); cov >= 0 && (g.Cells[cov].Row != r || g.Cells[cov].Col != c) {
			owner := &g.Cells[cov]
			return fmt.Errorf("%s 位于 %s 的合并区域 %s 内，请改用 %s 或先 unmerge", ref, schema.CoordToA1(owner.Row, owner.Col), cellArea(owner), schema.CoordToA1(owner.Row, owner.Col))
		}
		delete(patch, "ref")
		delete(patch, "row")
		delete(patch, "col")
		idx := cellAt(g, r, c)
		cur := schema.GridCellDef{Row: r, Col: c}
		if idx >= 0 {
			cur = g.Cells[idx]
		}
		next, err := mergeInto(cur, patch)
		if err != nil {
			return fmt.Errorf("%s：%w", ref, err)
		}
		next.Row, next.Col = r, c
		if _, explicit := patch["kind"]; !explicit {
			inferred := schema.CellKind("")
			for _, ck := range contentKinds {
				if v, ok := patch[ck.key]; ok && v != nil {
					if inferred != "" {
						return fmt.Errorf("%s 同时设置了 %s 和 %s，一个单元格只能有一种内容；请同时指定 kind", ref, inferred, ck.kind)
					}
					inferred = ck.kind
				}
			}
			if inferred == "" {
				if v, ok := patch["value"]; ok && v != nil && next.Kind != schema.CellText && next.Kind != "" && next.Kind != schema.CellDiagonal {
					inferred = schema.CellText
				} else if next.Kind != "" && !hasContent(&next, next.Kind) {
					next.Kind = ""
				}
			}
			if inferred != "" && inferred != next.Kind {
				if next.Kind != "" {
					e.warn("%s 类型 %s → %s", ref, next.Kind, inferred)
				}
				next.Kind = inferred
				clearOtherContent(&next, inferred)
			}
		}
		normalizeCell(&next)
		na := cellArea(&next)
		if err := e.checkArea(g, na, "合并区域"); err != nil {
			return fmt.Errorf("%s：%w", ref, err)
		}
		if idx >= 0 {
			g.Cells[idx] = next
		} else {
			g.Cells = append(g.Cells, next)
		}
		if na.r1 > na.r0 || na.c1 > na.c0 {
			if err := e.claimArea(g, r, c, na); err != nil {
				return err
			}
		}
		e.changed(ref)
	}
	return nil
}

// claimArea makes the cell anchored at (r, c) the only cell in a: cells anchored inside a are
// removed, cells partially overlapping a are an error.
func (e *editor) claimArea(g *schema.GridDef, r, c int, a area) error {
	kept := g.Cells[:0]
	var removed []string
	for _, x := range g.Cells {
		if x.Row == r && x.Col == c {
			kept = append(kept, x)
			continue
		}
		xa := cellArea(&x)
		if !xa.intersects(a) {
			kept = append(kept, x)
			continue
		}
		if !a.contains(xa.r0, xa.c0) || !a.contains(xa.r1, xa.c1) {
			return fmt.Errorf("%s 与 %s 的合并区域 %s 部分重叠，请先 unmerge %s", a, schema.CoordToA1(x.Row, x.Col), xa, schema.CoordToA1(x.Row, x.Col))
		}
		removed = append(removed, schema.CoordToA1(x.Row, x.Col))
	}
	g.Cells = kept
	if len(removed) > 0 {
		e.warn("合并 %s 清除了被覆盖的单元格 %s", a, strings.Join(removed, ", "))
		e.changed(removed...)
	}
	return nil
}

func (e *editor) clearCells(raw json.RawMessage) error {
	a, err := opArgs[clearCellsArgs](raw)
	if err != nil {
		return err
	}
	g, err := e.grid()
	if err != nil {
		return err
	}
	for _, ref := range a.Refs {
		ar, ok := parseArea(ref)
		if !ok {
			return fmt.Errorf("无效引用 %q，应为 \"B3\" 或 \"A1:D3\"", ref)
		}
		if err := e.checkArea(g, ar, "范围"); err != nil {
			return err
		}
		kept := g.Cells[:0]
		for _, c := range g.Cells {
			if ar.contains(c.Row, c.Col) {
				e.changed(schema.CoordToA1(c.Row, c.Col))
				continue
			}
			if cellArea(&c).intersects(ar) {
				e.warn("%s 的合并区域 %s 与 %s 相交，但起点不在范围内，未清除", schema.CoordToA1(c.Row, c.Col), cellArea(&c), ar)
			}
			kept = append(kept, c)
		}
		g.Cells = kept
	}
	return nil
}

func (e *editor) merge(raw json.RawMessage) error {
	a, err := opArgs[mergeArgs](raw)
	if err != nil {
		return err
	}
	g, err := e.grid()
	if err != nil {
		return err
	}
	req, ok := parseArea(a.Range)
	if !ok || !strings.Contains(a.Range, ":") {
		return fmt.Errorf("range 应为 \"A1:D1\" 形式，收到 %q", a.Range)
	}
	if err := e.checkArea(g, req, "合并范围"); err != nil {
		return err
	}
	// Like the designer, the range grows until every merged cell it touches lies inside it.
	ar := expandToMerges(g, req)
	if ar.r0 == ar.r1 && ar.c0 == ar.c1 {
		return fmt.Errorf("range %s 只有一个单元格，无需合并", ar)
	}
	if ar != req {
		e.warn("合并范围 %s 与已有合并区域部分重叠，已扩大为 %s", req, ar)
	}
	idx := cellAt(g, ar.r0, ar.c0)
	if idx < 0 {
		g.Cells = append(g.Cells, schema.GridCellDef{Row: ar.r0, Col: ar.c0, Kind: schema.CellText, Expand: schema.ExpandNone, LeftParent: "auto", TopParent: "auto"})
		idx = len(g.Cells) - 1
	}
	g.Cells[idx].RowSpan = ar.r1 - ar.r0 + 1
	g.Cells[idx].ColSpan = ar.c1 - ar.c0 + 1
	if err := e.claimArea(g, ar.r0, ar.c0, ar); err != nil {
		return err
	}
	e.changed(schema.CoordToA1(ar.r0, ar.c0))
	return nil
}

// expandToMerges grows a until every merged cell intersecting it lies entirely inside it.
func expandToMerges(g *schema.GridDef, a area) area {
	for changed := true; changed; {
		changed = false
		for i := range g.Cells {
			ca := cellArea(&g.Cells[i])
			if !ca.intersects(a) {
				continue
			}
			if ca.r0 < a.r0 || ca.c0 < a.c0 || ca.r1 > a.r1 || ca.c1 > a.c1 {
				a = area{min(a.r0, ca.r0), min(a.c0, ca.c0), max(a.r1, ca.r1), max(a.c1, ca.c1)}
				changed = true
			}
		}
	}
	return a
}

func (e *editor) unmerge(raw json.RawMessage) error {
	a, err := opArgs[unmergeArgs](raw)
	if err != nil {
		return err
	}
	g, err := e.grid()
	if err != nil {
		return err
	}
	ar, ok := parseArea(a.Ref)
	if !ok {
		return fmt.Errorf("无效引用 %q", a.Ref)
	}
	idx := coveringCell(g, ar.r0, ar.c0)
	if idx < 0 || g.Cells[idx].RowSpan <= 1 && g.Cells[idx].ColSpan <= 1 {
		return fmt.Errorf("%s 不在任何合并区域内", ar)
	}
	c := &g.Cells[idx]
	c.RowSpan, c.ColSpan = 1, 1
	e.changed(schema.CoordToA1(c.Row, c.Col))
	return nil
}

func (e *editor) setPagination(raw json.RawMessage) error {
	patch, isNull, err := opPatch(raw, "pagination")
	if err != nil {
		return err
	}
	g, err := e.grid()
	if err != nil {
		return err
	}
	if isNull {
		g.Pagination = schema.PaginationDef{}
		e.changed("pagination")
		return nil
	}
	if v, ok := patch["blankRowTemplateRow"]; ok && v != nil {
		r, ok := parseRowName(fmt.Sprint(v))
		if !ok || r >= len(g.Rows) {
			return fmt.Errorf("blankRowTemplateRow 应为 1-%d 的行号，收到 %v", len(g.Rows), v)
		}
		patch["blankRowTemplateRow"] = r
	}
	if v, ok := patch["pageBreakAfterGroupCell"]; ok && v != nil {
		s, _ := v.(string)
		s = strings.ToUpper(strings.TrimSpace(s))
		if s != "" {
			r, c, ok := schema.ParseA1(s)
			if !ok {
				return fmt.Errorf("pageBreakAfterGroupCell 应为单元格引用（如 \"A3\"），收到 %v", v)
			}
			if err := e.checkArea(g, area{r, c, r, c}, "单元格"); err != nil {
				return err
			}
		}
		patch["pageBreakAfterGroupCell"] = s
	}
	p, err := mergeInto(g.Pagination, patch)
	if err != nil {
		return err
	}
	if p.FixedDetailRowsPerPage < 0 || p.RepeatHorizontalHeaderCols < 0 {
		return errors.New("fixedDetailRowsPerPage / repeatHorizontalHeaderCols 不能为负数")
	}
	g.Pagination = p
	e.changed("pagination")
	return nil
}

// ---- form ----

func (e *editor) form() (*schema.FormDef, error) {
	switch e.t.Mode {
	case schema.ModeGrid:
		return nil, errors.New("当前模板是 grid（网格报表）模式，套打元素操作不可用；如需换成套打，请用 template_write 重写模板")
	case "":
		e.t.Mode = schema.ModeForm
	}
	if e.t.Form == nil {
		e.t.Form = &schema.FormDef{}
	}
	return e.t.Form, nil
}

func elementIndex(f *schema.FormDef, id string) int {
	return slices.IndexFunc(f.Elements, func(x schema.FormElement) bool { return x.ID == id })
}

func elementIDs(f *schema.FormDef) string {
	ids := make([]string, len(f.Elements))
	for i, el := range f.Elements {
		ids[i] = el.ID
	}
	if len(ids) == 0 {
		return "（无元素）"
	}
	return strings.Join(ids, ", ")
}

var elementKinds = []string{"text", "line", "rect", "barcode", "qrcode", "image", "table"}

func (e *editor) setElements(raw json.RawMessage) error {
	a, err := opArgs[setElementsArgs](raw)
	if err != nil {
		return err
	}
	f, err := e.form()
	if err != nil {
		return err
	}
	for i, patch := range a.Elements {
		id, _ := patch["id"].(string)
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("elements[%d] 缺少 id", i)
		}
		idx := elementIndex(f, id)
		cur := schema.FormElement{ID: id}
		if idx >= 0 {
			cur = f.Elements[idx]
		} else if patch["kind"] == nil {
			return fmt.Errorf("新元素 %s 必须指定 kind（%s）", id, strings.Join(elementKinds, "/"))
		}
		next, err := mergeInto(cur, patch)
		if err != nil {
			return fmt.Errorf("%s：%w", id, err)
		}
		next.ID = id
		if !slices.Contains(elementKinds, next.Kind) {
			return fmt.Errorf("%s 的 kind 必须为 %s，收到 %q", id, strings.Join(elementKinds, "/"), next.Kind)
		}
		if idx >= 0 {
			f.Elements[idx] = next
		} else {
			f.Elements = append(f.Elements, next)
		}
		e.changed(id)
	}
	return nil
}

func (e *editor) removeElements(raw json.RawMessage) error {
	a, err := opArgs[idsArgs](raw)
	if err != nil {
		return err
	}
	f, err := e.form()
	if err != nil {
		return err
	}
	for _, id := range a.IDs {
		idx := elementIndex(f, id)
		if idx < 0 {
			return fmt.Errorf("没有 id 为 %q 的元素，现有：%s", id, elementIDs(f))
		}
		f.Elements = slices.Delete(f.Elements, idx, idx+1)
		e.changed(id)
	}
	return nil
}

func (e *editor) moveElements(raw json.RawMessage) error {
	a, err := opArgs[moveElementsArgs](raw)
	if err != nil {
		return err
	}
	f, err := e.form()
	if err != nil {
		return err
	}
	if len(a.IDs) == 0 {
		return errors.New("ids 不能为空")
	}
	for _, id := range a.IDs {
		idx := elementIndex(f, id)
		if idx < 0 {
			return fmt.Errorf("没有 id 为 %q 的元素，现有：%s", id, elementIDs(f))
		}
		f.Elements[idx].XMm = round2(f.Elements[idx].XMm + a.DxMm)
		f.Elements[idx].YMm = round2(f.Elements[idx].YMm + a.DyMm)
		e.changed(id)
	}
	return nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func (e *editor) setBackground(raw json.RawMessage) error {
	patch, isNull, err := opPatch(raw, "background")
	if err != nil {
		return err
	}
	f, err := e.form()
	if err != nil {
		return err
	}
	if isNull {
		f.Background = nil
		e.changed("background")
		return nil
	}
	cur := schema.FormBackground{}
	if f.Background != nil {
		cur = *f.Background
	}
	bg, err := mergeInto(cur, patch)
	if err != nil {
		return err
	}
	if bg.Opacity < 0 || bg.Opacity > 1 {
		return fmt.Errorf("opacity 必须在 0-1 之间，收到 %g", bg.Opacity)
	}
	f.Background = &bg
	e.changed("background")
	return nil
}
