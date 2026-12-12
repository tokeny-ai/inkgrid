package aitpl

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

var viewSections = []string{"meta", "page", "params", "datasets", "styles", "grid", "form"}

func buildView(src *schema.Template, opts ViewOptions) (map[string]any, error) {
	if src == nil {
		return nil, fmt.Errorf("aitpl: 模板为空")
	}
	for _, s := range opts.Sections {
		if !slices.Contains(viewSections, s) {
			return nil, fmt.Errorf("未知 section %q，可用：%s", s, strings.Join(viewSections, ", "))
		}
	}
	want := func(s string) bool { return len(opts.Sections) == 0 || slices.Contains(opts.Sections, s) }
	var rng *area
	if opts.Range != "" {
		a, ok := parseArea(opts.Range)
		if !ok {
			return nil, fmt.Errorf("无效 range %q，应为 \"A1:F20\" 形式", opts.Range)
		}
		rng = &a
	}
	t := cloneTemplate(src)
	t.Normalize()

	out := map[string]any{}
	if want("meta") {
		m := newObject()
		m.set("mode", t.Mode)
		m.set("name", t.Name)
		if t.Description != "" {
			m.set("description", t.Description)
		}
		out["meta"] = m
	}
	if want("page") {
		out["page"] = viewPage(t)
	}
	if want("params") && len(t.Parameters) > 0 {
		out["params"] = t.Parameters
	}
	if want("datasets") && len(t.Datasets) > 0 {
		out["datasets"] = viewDatasets(t)
	}
	if want("styles") && len(t.Styles) > 0 {
		names := make([]string, 0, len(t.Styles))
		for n := range t.Styles {
			names = append(names, n)
		}
		sort.Strings(names)
		st := newObject()
		for _, n := range names {
			st.set(n, styleSummary(t.Styles[n]))
		}
		out["styles"] = st
	}
	if want("grid") && t.Grid != nil && t.Mode != schema.ModeForm {
		out["grid"] = viewGrid(t, rng)
	}
	if want("form") && t.Form != nil && t.Mode != schema.ModeGrid {
		out["form"] = viewForm(t, opts.IDs)
	}
	return out, nil
}

func printableWidth(ps schema.PageSetup) float64 {
	return round2(ps.WidthMm - ps.Margins.Left - ps.Margins.Right)
}

func viewPage(t *schema.Template) *orderedObject {
	ps := t.PageSetup
	p := newObject()
	p.set("paper", ps.Paper)
	p.set("orientation", ps.Orientation)
	p.set("widthMm", ps.WidthMm)
	p.set("heightMm", ps.HeightMm)
	p.set("margins", ps.Margins)
	p.set("printableWidthMm", printableWidth(ps))
	if ps.Continuous {
		p.set("continuous", true)
	} else {
		p.set("printableHeightMm", round2(ps.HeightMm-ps.Margins.Top-ps.Margins.Bottom))
	}
	if ps.PrintOffset != (schema.OffsetMm{}) {
		p.set("printOffset", ps.PrintOffset)
	}
	if ps.Watermark != nil {
		p.set("watermark", ps.Watermark)
	}
	return p
}

// datasetFields returns the union of the keys of rows, sorted.
func datasetFields(rows []map[string]any) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range rows {
		for k := range r {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	sort.Strings(out)
	return out
}

func viewDatasets(t *schema.Template) []*orderedObject {
	used := fieldsUsed(t)
	out := make([]*orderedObject, 0, len(t.Datasets))
	for _, d := range t.Datasets {
		o := newObject()
		o.set("name", d.Name)
		o.set("type", d.Type)
		if d.DatasourceID != "" {
			o.set("datasourceId", d.DatasourceID)
		}
		if d.Query != "" {
			o.set("query", d.Query)
		}
		if d.JSONPath != "" {
			o.set("jsonPath", d.JSONPath)
		}
		if d.AssetID != "" {
			o.set("assetId", d.AssetID)
		}
		if len(d.SampleData) > 0 {
			o.set("fields", datasetFields(d.SampleData))
			o.set("sampleRows", len(d.SampleData))
			o.set("sample", d.SampleData[0])
		}
		if f := used[d.Name]; len(f) > 0 {
			o.set("fieldsUsed", f)
		}
		out = append(out, o)
	}
	return out
}

// fieldsUsed collects, per dataset, the fields read by bindings, sorts, charts and inline tables.
func fieldsUsed(t *schema.Template) map[string][]string {
	set := map[string]map[string]bool{}
	add := func(ds, f string) {
		if ds == "" || f == "" {
			return
		}
		if set[ds] == nil {
			set[ds] = map[string]bool{}
		}
		set[ds][f] = true
	}
	if t.Grid != nil {
		for _, c := range t.Grid.Cells {
			if b := c.Binding; b != nil {
				add(b.Dataset, b.Field)
				for _, s := range b.Sort {
					add(b.Dataset, s.Field)
				}
			}
			if ch := c.Chart; ch != nil {
				add(ch.Dataset, ch.LabelField)
				add(ch.Dataset, ch.ValueField)
			}
		}
	}
	if t.Form != nil {
		for _, el := range t.Form.Elements {
			if el.Kind != "table" {
				continue
			}
			for _, col := range el.Columns {
				for _, id := range templateIdents(col.Value) {
					add(el.Dataset, id)
				}
			}
		}
	}
	out := map[string][]string{}
	for ds, m := range set {
		for f := range m {
			out[ds] = append(out[ds], f)
		}
		sort.Strings(out[ds])
	}
	return out
}

func viewGrid(t *schema.Template, rng *area) *orderedObject {
	g := t.Grid
	o := newObject()
	if len(g.Rows) > 0 && len(g.Columns) > 0 {
		o.set("size", area{0, 0, len(g.Rows) - 1, len(g.Columns) - 1}.String())
	}
	cols := newObject()
	total := 0.0
	for i, c := range g.Columns {
		cols.set(colName(i), c.WidthMm)
		total += c.WidthMm
	}
	o.set("columns", cols)
	o.set("contentWidthMm", round2(total))
	o.set("printableWidthMm", printableWidth(t.PageSetup))

	inRows := func(r int) bool { return rng == nil || r >= rng.r0 && r <= rng.r1 }
	rows := newObject()
	for i, r := range g.Rows {
		if !inRows(i) {
			continue
		}
		s := fmt.Sprintf("%s %gmm", r.Band, r.HeightMm)
		if r.AutoHeight {
			s += " autoHeight"
		}
		rows.set(fmt.Sprint(i+1), s)
	}
	o.set("rows", rows)

	cells := append([]schema.GridCellDef(nil), g.Cells...)
	sort.SliceStable(cells, func(i, j int) bool {
		if cells[i].Row != cells[j].Row {
			return cells[i].Row < cells[j].Row
		}
		return cells[i].Col < cells[j].Col
	})
	byRow := newObject()
	var cur *orderedObject
	curRow := -1
	for i := range cells {
		c := &cells[i]
		if rng != nil && !cellArea(c).intersects(*rng) {
			continue
		}
		if c.Row != curRow {
			curRow = c.Row
			cur = newObject()
			byRow.set(fmt.Sprint(c.Row+1), cur)
		}
		cur.set(schema.CoordToA1(c.Row, c.Col), viewCell(c))
	}
	o.set("cells", byRow)
	if p := viewPagination(g.Pagination); p != nil {
		o.set("pagination", p)
	}
	return o
}

func viewCell(c *schema.GridCellDef) *orderedObject {
	m := toMap(c)
	for _, k := range []string{"row", "col", "rowSpan", "colSpan"} {
		delete(m, k)
	}
	if c.Kind == schema.CellText {
		delete(m, "kind")
	}
	if c.Expand == schema.ExpandNone {
		delete(m, "expand")
	}
	if c.LeftParent == "auto" {
		delete(m, "leftParent")
	}
	if c.TopParent == "auto" {
		delete(m, "topParent")
	}
	if c.RowSpan > 1 || c.ColSpan > 1 {
		m["merge"] = cellArea(c).String()
	}
	if img, ok := m["image"].(map[string]any); ok {
		elideDataURI(img, "dataUri")
	}
	return objectFrom(m, "kind", "value", "formula", "binding", "expand", "leftParent", "topParent", "merge", "styleRef", "style")
}

func viewPagination(p schema.PaginationDef) *orderedObject {
	if p == (schema.PaginationDef{}) {
		return nil
	}
	m := toMap(p)
	if p.BlankRowTemplateRow > 0 {
		m["blankRowTemplateRow"] = fmt.Sprint(p.BlankRowTemplateRow + 1)
	}
	return objectFrom(m)
}

func viewForm(t *schema.Template, ids []string) *orderedObject {
	f := t.Form
	o := newObject()
	if f.Background != nil {
		bg := toMap(f.Background)
		elideDataURI(bg, "dataUri")
		o.set("background", objectFrom(bg))
	}
	els := newObject()
	for i := range f.Elements {
		el := &f.Elements[i]
		if len(ids) > 0 && !slices.Contains(ids, el.ID) {
			continue
		}
		m := toMap(el)
		delete(m, "id")
		elideDataURI(m, "dataUri")
		els.set(el.ID, objectFrom(m, "kind", "xMm", "yMm", "widthMm", "heightMm", "value", "styleRef", "style"))
	}
	o.set("elements", els)
	return o
}

// elideDataURI replaces an embedded data URI (often hundreds of KB) by a short marker.
func elideDataURI(m map[string]any, key string) {
	s, ok := m[key].(string)
	if !ok || len(s) <= 64 {
		return
	}
	head, _, _ := strings.Cut(s, ",")
	m[key] = fmt.Sprintf("%s,…(%d KB, omitted)", head, (len(s)+1023)/1024)
}

var alignNames = map[string]string{"left": "左对齐", "center": "居中", "right": "右对齐"}
var valignNames = map[string]string{"top": "顶端", "middle": "垂直居中", "bottom": "底端"}

func borderSummary(b *schema.BorderSide) string {
	s := fmt.Sprintf("%gmm", b.Width)
	if b.Style != "" && b.Style != "solid" {
		s += " " + b.Style
	}
	if b.Color != "" {
		s += " " + b.Color
	}
	return s
}

// styleSummary describes a style in a few words ("宋体 12pt 粗体 居中 边框0.3mm").
func styleSummary(s schema.Style) string {
	var p []string
	if s.Extends != "" {
		p = append(p, "继承"+s.Extends)
	}
	if s.FontFamily != "" {
		p = append(p, s.FontFamily)
	}
	if s.FontSize > 0 {
		p = append(p, fmt.Sprintf("%gpt", s.FontSize))
	}
	flag := func(b *bool, on, off string) {
		if b == nil {
			return
		}
		if *b {
			if on != "" {
				p = append(p, on)
			}
		} else if off != "" {
			p = append(p, off)
		}
	}
	flag(s.Bold, "粗体", "非粗体")
	flag(s.Italic, "斜体", "")
	flag(s.Underline, "下划线", "")
	flag(s.Strikethrough, "删除线", "")
	if s.Color != "" {
		p = append(p, "字色"+s.Color)
	}
	if s.BgColor != "" {
		p = append(p, "底色"+s.BgColor)
	}
	if v, ok := alignNames[s.Align]; ok {
		p = append(p, v)
	} else if s.Align != "" {
		p = append(p, "align="+s.Align)
	}
	if v, ok := valignNames[s.Valign]; ok {
		p = append(p, v)
	} else if s.Valign != "" {
		p = append(p, "valign="+s.Valign)
	}
	flag(s.Wrap, "自动换行", "不换行")
	flag(s.ShrinkToFit, "缩小填充", "")
	if s.LineHeight > 0 {
		p = append(p, fmt.Sprintf("行距%g", s.LineHeight))
	}
	if b := s.Border; b != nil {
		if b.All != nil {
			p = append(p, "边框"+borderSummary(b.All))
		}
		for _, side := range []struct {
			name string
			b    *schema.BorderSide
		}{{"上", b.Top}, {"右", b.Right}, {"下", b.Bottom}, {"左", b.Left}} {
			if side.b != nil {
				p = append(p, side.name+"框"+borderSummary(side.b))
			}
		}
	}
	if pd := s.Padding; pd != nil {
		p = append(p, fmt.Sprintf("内边距%g/%g/%g/%g", pd.Top, pd.Right, pd.Bottom, pd.Left))
	}
	if s.Format != "" {
		p = append(p, "格式"+s.Format)
	}
	if len(p) == 0 {
		return "（默认）"
	}
	return strings.Join(p, " ")
}
