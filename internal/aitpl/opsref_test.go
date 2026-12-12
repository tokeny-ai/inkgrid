package aitpl

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func TestOpsReferenceCoversEveryOp(t *testing.T) {
	ref := OpsReference()
	lines := strings.Split(ref, "\n")
	names := OpNames()
	if len(names) != len(opTable) {
		t.Fatalf("OpNames has %d ops, Apply accepts %d", len(names), len(opTable))
	}
	for name := range opTable {
		if !slices.Contains(names, name) {
			t.Errorf("op %s missing from OpNames", name)
		}
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, name+" {") }) {
			t.Errorf("op %s has no reference line", name)
		}
	}
}

// The object field lists are generated from the schema's json tags: every field the decoder
// accepts is listed, and positional fields an op sets itself are not.
func TestOpsReferenceListsSchemaFields(t *testing.T) {
	ref := OpsReference()
	line := func(prefix string) string {
		for _, l := range strings.Split(ref, "\n") {
			if strings.HasPrefix(l, prefix+": ") {
				return l
			}
		}
		t.Fatalf("no %s line in:\n%s", prefix, ref)
		return ""
	}
	for prefix, typ := range map[string]reflect.Type{
		"Style":       reflect.TypeFor[schema.Style](),
		"GridCellDef": reflect.TypeFor[schema.GridCellDef](),
		"FormElement": reflect.TypeFor[schema.FormElement](),
		"PageSetup":   reflect.TypeFor[schema.PageSetup](),
	} {
		l := line(prefix)
		for _, f := range allowedFields(typ) {
			if !strings.Contains(l, " "+f) && !strings.Contains(l, ": "+f) {
				t.Errorf("%s line misses field %s: %s", prefix, f, l)
			}
		}
	}
	style := line("Style")
	for _, want := range []string{"fontSize(pt)", "padding{top, right, bottom, left}", "border{all|top|right|bottom|left:{width(mm), color, style(solid|dashed|double)}}"} {
		if !strings.Contains(style, want) {
			t.Errorf("Style line misses %q: %s", want, style)
		}
	}
	if cell := line("GridCellDef"); !strings.HasPrefix(cell, "GridCellDef: ref, ") || strings.Contains(cell, " row,") || strings.Contains(cell, " col,") {
		t.Errorf("GridCellDef line = %s", cell)
	}
	if !strings.Contains(ref, `insertRows {at:"5"|5, count?:1-1000=1, band?:`) {
		t.Errorf("insertRows signature wrong:\n%s", ref)
	}
}

func TestFieldErrorsNameValidFields(t *testing.T) {
	cases := []struct {
		name string
		form bool
		op   string
		want []string
	}{
		{"row instead of at", false, `{"op":"insertRows","row":5}`,
			[]string{`ops[0] insertRows: 未知字段 "row"，可用字段: at, count, band, heightMm`, "位置用 at"}},
		{"fontSizePt in a style", false, `{"op":"setStyles","styles":{"note":{"fontSizePt":9}}}`,
			[]string{`样式 note：未知字段 "fontSizePt"，可用字段: extends, fontFamily, fontSize,`, "字号用 fontSize，单位 pt"}},
		{"fontSizePt in an inline cell style", false, `{"op":"setCells","cells":[{"ref":"A2","style":{"fontSizePt":9}}]}`,
			[]string{`A2：style 的未知字段 "fontSizePt"，可用字段: extends, fontFamily, fontSize,`, "字号用 fontSize"}},
		{"style not an object", false, `{"op":"setStyles","styles":{"note":"bold"}}`,
			[]string{`样式 note 必须是样式对象或 null`, `{"styles":{"note":{"fontSize":12,"bold":true}}}`, "Style 可用字段: extends, fontFamily"}},
		{"styles not an object", false, `{"op":"setStyles","styles":"note"}`,
			[]string{"字段 styles 类型错误：应为对象", "styles: {name: Style|null}"}},
		{"merge inside setCells", false, `{"op":"setCells","cells":[{"ref":"A1","merge":"A1:D1"}]}`,
			[]string{`未知字段 "merge"，可用字段: ref, rowSpan, colSpan, kind,`, `单独的 merge 操作：{"op":"merge","range":"A1:D1"}`}},
		{"nested binding typo", false, `{"op":"setCells","cells":[{"ref":"C3","binding":{"feild":"amount"}}]}`,
			[]string{`binding 的未知字段 "feild"，可用字段: dataset, field, mode, summaryOp, sort, filter`}},
		{"wrong value type", false, `{"op":"setCells","cells":[{"ref":"A2","style":{"fontSize":"big"}}]}`,
			[]string{"字段 style.fontSize 类型错误：应为数字，收到 string", "可用字段: extends, fontFamily, fontSize"}},
		{"wrong arg type", false, `{"op":"insertRows","at":"3","count":"2"}`,
			[]string{"字段 count 类型错误：应为数字", "可用字段: at, count, band, heightMm"}},
		{"row field typo", false, `{"op":"setRows","rows":{"2":{"height":9}}}`,
			[]string{`未知字段 "height"，可用字段: heightMm, band, autoHeight`, "widthMm / heightMm"}},
		{"page field typo", false, `{"op":"setPage","paperSize":"A4"}`,
			[]string{`未知字段 "paperSize"，可用字段: paper, widthMm, heightMm, orientation`}},
		{"element geometry without unit", true, `{"op":"setElements","elements":[{"id":"title","x":12}]}`,
			[]string{`title：未知字段 "x"，可用字段: id, kind, xMm, yMm`, "xMm, yMm, widthMm, heightMm"}},
		{"parameter typo", false, `{"op":"setParams","params":[{"name":"x","default":1}]}`,
			[]string{`params[0] 的未知字段 "default"，可用字段: name, label, type, required, defaultValue, options`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tpl := gridFixture(t)
			if c.form {
				tpl = formFixture(t)
			}
			_, _, err := Apply(tpl, []json.RawMessage{json.RawMessage(c.op)})
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q misses %q", err, w)
				}
			}
		})
	}
}

// Field names match case-insensitively, as encoding/json decodes them.
func TestFieldNamesCaseInsensitive(t *testing.T) {
	nt, _ := mustApply(t, gridFixture(t), `{"op":"setStyles","styles":{"note":{"FontSize":12}}}`)
	if nt.Styles["note"].FontSize != 12 {
		t.Fatalf("style = %+v", nt.Styles["note"])
	}
}
