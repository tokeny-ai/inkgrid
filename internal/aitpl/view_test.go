package aitpl

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// viewJSON returns the view as marshalled JSON and decoded generically.
func viewJSON(t *testing.T, tpl *schema.Template, opts ViewOptions) (string, map[string]any) {
	t.Helper()
	v, err := View(tpl, opts)
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal view: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return string(b), m
}

func path(m map[string]any, keys ...string) any {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = mm[k]
	}
	return cur
}

func TestViewGrid(t *testing.T) {
	tpl := gridFixture(t)
	tpl.Grid.Pagination.BlankRowTemplateRow = 2
	raw, v := viewJSON(t, tpl, ViewOptions{})

	if got := path(v, "page", "printableWidthMm"); got != 190.0 {
		t.Errorf("printableWidthMm = %v", got)
	}
	if got := path(v, "grid", "contentWidthMm"); got != 130.0 {
		t.Errorf("contentWidthMm = %v", got)
	}
	if got := path(v, "grid", "size"); got != "A1:D4" {
		t.Errorf("size = %v", got)
	}
	if got := path(v, "grid", "rows", "1"); got != "reportHeader 12mm" {
		t.Errorf("row 1 = %v", got)
	}
	title := path(v, "grid", "cells", "1", "A1").(map[string]any)
	if title["merge"] != "A1:D1" || title["value"] != "销售报表" || title["styleRef"] != "head" {
		t.Errorf("A1 = %v", title)
	}
	for _, k := range []string{"kind", "expand", "leftParent", "topParent", "rowSpan", "colSpan", "row", "col"} {
		if _, ok := title[k]; ok {
			t.Errorf("A1 shows default/positional field %q: %v", k, title)
		}
	}
	b3 := path(v, "grid", "cells", "3", "B3").(map[string]any)
	if b3["kind"] != "field" || b3["expand"] != "down" || b3["leftParent"] != "A3" {
		t.Errorf("B3 = %v", b3)
	}
	if got := path(v, "grid", "pagination", "blankRowTemplateRow"); got != "3" {
		t.Errorf("blankRowTemplateRow shown as %v, want 1-based \"3\"", got)
	}
	ds := v["datasets"].([]any)[0].(map[string]any)
	if !reflect.DeepEqual(ds["fields"], []any{"amount", "product", "region"}) || ds["sampleRows"] != 3.0 {
		t.Errorf("dataset = %v", ds)
	}
	if !reflect.DeepEqual(ds["fieldsUsed"], []any{"amount", "product", "region"}) {
		t.Errorf("fieldsUsed = %v", ds["fieldsUsed"])
	}
	if got := path(v, "styles", "head"); got != "11pt 粗体 居中" {
		t.Errorf("style summary = %v", got)
	}
	if path(v, "meta", "mode") != "grid" || v["form"] != nil {
		t.Errorf("meta/form = %v / %v", v["meta"], v["form"])
	}
	// Columns and cells keep sheet order in the JSON text.
	if strings.Index(raw, `"A":30`) > strings.Index(raw, `"D":30`) || strings.Index(raw, `"C3"`) > strings.Index(raw, `"D3"`) {
		t.Errorf("order lost: %s", raw)
	}
}

func TestViewColumnOrderPastZ(t *testing.T) {
	tpl := gridFixture(t)
	for range 24 {
		tpl.Grid.Columns = append(tpl.Grid.Columns, schema.ColumnDef{WidthMm: 5})
	}
	raw, _ := viewJSON(t, tpl, ViewOptions{Sections: []string{"grid"}})
	if z, aa := strings.Index(raw, `"Z":5`), strings.Index(raw, `"AB":5`); z < 0 || aa < 0 || z > aa {
		t.Fatalf("columns not in sheet order: %s", raw)
	}
}

func TestViewLandscapePrintableWidth(t *testing.T) {
	tpl := gridFixture(t)
	tpl.PageSetup.Orientation = "landscape"
	tpl.PageSetup.Margins.Left = 15
	_, v := viewJSON(t, tpl, ViewOptions{Sections: []string{"page"}})
	if path(v, "page", "widthMm") != 297.0 || path(v, "page", "printableWidthMm") != 272.0 || path(v, "page", "printableHeightMm") != 190.0 {
		t.Fatalf("page = %v", v["page"])
	}
}

func TestViewFilters(t *testing.T) {
	_, v := viewJSON(t, gridFixture(t), ViewOptions{Sections: []string{"grid", "meta"}, Range: "A3:B4"})
	if len(v) != 2 || v["page"] != nil {
		t.Fatalf("sections = %v", v)
	}
	rows := path(v, "grid", "rows").(map[string]any)
	cells := path(v, "grid", "cells").(map[string]any)
	if len(rows) != 2 || rows["3"] == nil || rows["4"] == nil {
		t.Errorf("rows = %v", rows)
	}
	if len(cells) != 2 || len(cells["3"].(map[string]any)) != 2 || len(cells["4"].(map[string]any)) != 1 {
		t.Errorf("cells = %v", cells)
	}
	if path(v, "grid", "columns", "D") == nil {
		t.Error("columns must stay complete under a range filter")
	}

	tpl := formFixture(t)
	tpl.Form.Background = &schema.FormBackground{DataURI: "data:image/png;base64," + strings.Repeat("A", 5000), Opacity: 0.4}
	tpl.Form.Elements[0].Style = &schema.Style{FontSize: 12}
	raw, fv := viewJSON(t, tpl, ViewOptions{Sections: []string{"form"}, IDs: []string{"title", "list"}})
	els := path(fv, "form", "elements").(map[string]any)
	if len(els) != 2 || els["code"] != nil {
		t.Errorf("elements = %v", els)
	}
	title := els["title"].(map[string]any)
	if title["kind"] != "text" || title["xMm"] != 10.0 || title["value"] != "寄件人：${sender}" || title["id"] != nil {
		t.Errorf("title = %v", title)
	}
	if bg := path(fv, "form", "background", "dataUri").(string); !strings.Contains(bg, "omitted") || len(bg) > 80 {
		t.Errorf("dataUri not elided: %q", bg)
	}
	if strings.Contains(raw, strings.Repeat("A", 100)) {
		t.Error("data URI leaked into the view")
	}
	if strings.Index(raw, `"kind"`) > strings.Index(raw, `"xMm"`) {
		t.Errorf("element keys not in reading order: %s", raw)
	}
}

func TestViewKeepsOperatorsReadable(t *testing.T) {
	v, err := View(gridFixture(t), ViewOptions{Sections: []string{"grid"}})
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sb.String(), `"when":"C3 > 60"`) {
		t.Fatalf("conditional style escaped: %s", sb.String())
	}
}

func TestViewErrors(t *testing.T) {
	for _, opts := range []ViewOptions{{Sections: []string{"cells"}}, {Range: "1A:B"}} {
		if _, err := View(gridFixture(t), opts); err == nil {
			t.Errorf("View(%+v) should fail", opts)
		}
	}
	if _, err := View(nil, ViewOptions{}); err == nil {
		t.Error("View(nil) should fail")
	}
}

func TestStyleSummary(t *testing.T) {
	no, yes := false, true
	cases := []struct {
		s    schema.Style
		want string
	}{
		{schema.Style{}, "（默认）"},
		{schema.Style{Extends: "base", FontFamily: "SimSun", FontSize: 9, Wrap: &no, ShrinkToFit: &yes, Valign: "top"}, "继承base SimSun 9pt 顶端 不换行 缩小填充"},
		{schema.Style{Border: &schema.BorderSet{All: &schema.BorderSide{Width: 0.2}, Bottom: &schema.BorderSide{Width: 0.5, Style: "double", Color: "#000"}}, Format: "#,##0.00", BgColor: "#EEE"}, "底色#EEE 边框0.2mm 下框0.5mm double #000 格式#,##0.00"},
	}
	for _, c := range cases {
		if got := styleSummary(c.s); got != c.want {
			t.Errorf("styleSummary(%+v) = %q, want %q", c.s, got, c.want)
		}
	}
}
