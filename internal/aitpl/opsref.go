package aitpl

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// Op arguments. Field tags drive decoding, the unknown-field errors and OpsReference:
// req:"y" marks a required field, ref describes its value.

type setMetaArgs struct {
	Name        *string `json:"name" ref:"string"`
	Description *string `json:"description" ref:"string"`
}

type setParamsArgs struct {
	Params []schema.Parameter `json:"params" req:"y" ref:"[Parameter]"`
}

type namesArgs struct {
	Names []string `json:"names" req:"y" ref:"[name]"`
}

type setDatasetsArgs struct {
	Datasets []schema.DatasetDef `json:"datasets" req:"y" ref:"[DatasetDef]"`
}

type setStylesArgs struct {
	Styles map[string]json.RawMessage `json:"styles" req:"y" ref:"{name: Style|null}"`
}

type insertRowsArgs struct {
	At       lineRef         `json:"at" req:"y" ref:"\"5\"|5"`
	Count    *int            `json:"count" ref:"1-1000=1"`
	Band     schema.BandType `json:"band" ref:"reportHeader|pageHeader|detail|pageFooter|reportFooter"`
	HeightMm float64         `json:"heightMm" ref:"mm=8"`
}

type deleteRowsArgs struct {
	At    lineRef `json:"at" req:"y" ref:"\"5\"|5"`
	Count *int    `json:"count" ref:"1-1000=1"`
}

type insertColsArgs struct {
	At      lineRef `json:"at" req:"y" ref:"\"C\""`
	Count   *int    `json:"count" ref:"1-1000=1"`
	WidthMm float64 `json:"widthMm" ref:"mm=26"`
}

type deleteColsArgs struct {
	At    lineRef `json:"at" req:"y" ref:"\"C\""`
	Count *int    `json:"count" ref:"1-1000=1"`
}

type setColsArgs struct {
	Widths map[string]float64 `json:"widths" req:"y" ref:"{\"A\": mm}"`
}

type setRowsArgs struct {
	Rows map[string]map[string]any `json:"rows" req:"y" ref:"{\"3\": RowDef}"`
}

type setCellsArgs struct {
	Cells []map[string]any `json:"cells" req:"y" ref:"[{ref:\"B3\", ...GridCellDef}]"`
}

type clearCellsArgs struct {
	Refs []string `json:"refs" req:"y" ref:"[\"B3\"|\"A1:D3\"]"`
}

type mergeArgs struct {
	Range string `json:"range" req:"y" ref:"\"A1:D1\""`
}

type unmergeArgs struct {
	Ref string `json:"ref" req:"y" ref:"\"B2\""`
}

type setElementsArgs struct {
	Elements []map[string]any `json:"elements" req:"y" ref:"[{id, ...FormElement}]"`
}

type idsArgs struct {
	IDs []string `json:"ids" req:"y" ref:"[id]"`
}

type moveElementsArgs struct {
	IDs  []string `json:"ids" req:"y" ref:"[id]"`
	DxMm float64  `json:"dxMm" ref:"mm"`
	DyMm float64  `json:"dyMm" ref:"mm"`
}

type opSpec struct {
	name string
	args reflect.Type // nil for merge-patch ops, described by sig
	sig  string
	note string
}

func typeOf[T any]() reflect.Type { return reflect.TypeFor[T]() }

// opSpecs lists every op in reference order.
var opSpecs = []opSpec{
	{"setMeta", typeOf[setMetaArgs](), "", ""},
	{"setPage", nil, "{...PageSetup}", "部分合并；只给 paper 时自动带出该纸张尺寸，orientation 只在显式给出时旋转；也可写 {pageSetup:{...}}"},
	{"setParams", typeOf[setParamsArgs](), "", "按 name 新增或整体替换"},
	{"removeParams", typeOf[namesArgs](), "", ""},
	{"setDatasets", typeOf[setDatasetsArgs](), "", "按 name 新增或整体替换"},
	{"removeDatasets", typeOf[namesArgs](), "", ""},
	{"setStyles", typeOf[setStylesArgs](), "", "每个样式做 JSON 合并，null 删除"},
	{"insertRows", typeOf[insertRowsArgs](), "", "在第 at 行前插入（行数+1 = 追加）；单元格、合并区域和所有 A1 引用随之移动"},
	{"deleteRows", typeOf[deleteRowsArgs](), "", "引用被删单元格的公式变为 #REF!"},
	{"insertCols", typeOf[insertColsArgs](), "", "在 at 列前插入"},
	{"deleteCols", typeOf[deleteColsArgs](), "", ""},
	{"setCols", typeOf[setColsArgs](), "", "列宽"},
	{"setRows", typeOf[setRowsArgs](), "", "RowDef 合并"},
	{"setCells", typeOf[setCellsArgs](), "", "每格 JSON 合并（null 删除字段，新 ref 新建）；不写 kind 时按 formula/binding/... 自动推断"},
	{"clearCells", typeOf[clearCellsArgs](), "", "删除起点在范围内的单元格"},
	{"merge", typeOf[mergeArgs](), "", "合并为左上角单元格，覆盖的单元格被清除"},
	{"unmerge", typeOf[unmergeArgs](), "", "ref 可以是合并区域内任一格"},
	{"setPagination", nil, "{...PaginationDef}", "部分合并；blankRowTemplateRow 用 1 起的行号"},
	{"setElements", typeOf[setElementsArgs](), "", "按 id JSON 合并，新 id 新建（须给 kind）"},
	{"removeElements", typeOf[idsArgs](), "", ""},
	{"moveElements", typeOf[moveElementsArgs](), "", "平移，单位 mm"},
	{"setBackground", nil, "{...FormBackground} | {background:null}", "部分合并；background:null 删除底图"},
}

// OpNames returns the names of every op Apply accepts, in reference order.
func OpNames() []string {
	out := make([]string, len(opSpecs))
	for i, s := range opSpecs {
		out[i] = s.name
	}
	return out
}

// referenceTypes are the object types the ops take, in reference order.
var referenceTypes = []struct {
	name, note string
	t          reflect.Type
}{
	{"PageSetup", "", typeOf[schema.PageSetup]()},
	{"PaginationDef", "", typeOf[schema.PaginationDef]()},
	{"Parameter", "", typeOf[schema.Parameter]()},
	{"DatasetDef", "", typeOf[schema.DatasetDef]()},
	{"Style", "", typeOf[schema.Style]()},
	{"RowDef", "", typeOf[schema.RowDef]()},
	{"GridCellDef", "setCells 用 ref 定位；合并用 merge 操作", typeOf[schema.GridCellDef]()},
	{"FormElement", "坐标尺寸单位 mm", typeOf[schema.FormElement]()},
	{"FormBackground", "", typeOf[schema.FormBackground]()},
}

// fieldNotes annotate fields in the reference ("Type.field" → suffix).
var fieldNotes = map[string]string{
	"PageSetup.paper":              "(A4|A5|A3|DOT_241_2|DOT_241_3|THERMAL_80|THERMAL_58|LABEL_100_150|INVOICE_VAT|CUSTOM)",
	"PageSetup.orientation":        "(portrait|landscape)",
	"Parameter.type":               "(string|number|date|boolean|enum)",
	"DatasetDef.type":              "(push|sql|http|csv)",
	"Style.fontSize":               "(pt)",
	"Style.align":                  "(left|center|right)",
	"Style.valign":                 "(top|middle|bottom)",
	"Style.lineHeight":             "(倍数)",
	"BorderSide.width":             "(mm)",
	"BorderSide.style":             "(solid|dashed|double)",
	"RowDef.band":                  "(reportHeader|pageHeader|detail|pageFooter|reportFooter)",
	"GridCellDef.kind":             "(text|field|formula|diagonal|image|barcode|qrcode|chart)",
	"GridCellDef.expand":           "(none|down|right)",
	"GridCellDef.leftParent":       "(auto|none|A1)",
	"GridCellDef.topParent":        "(auto|none|A1)",
	"FieldBinding.mode":            "(list|group|summary)",
	"FieldBinding.summaryOp":       "(sum|avg|count|min|max|first)",
	"SortSpec.dir":                 "(asc|desc)",
	"FormElement.kind":             "(text|line|rect|barcode|qrcode|image|table)",
	"FormElement.overflowBehavior": "(paginate|grow)",
	"ChartSpec.type":               "(bar|line)",
	"BarcodeSpec.format":           "(code128|ean13|code39)",
}

// hiddenFields are struct fields an op sets itself.
var hiddenFields = map[reflect.Type][]string{
	typeOf[schema.GridCellDef](): {"row", "col"},
}

// extraFields are accepted keys that are not struct fields.
var extraFields = map[reflect.Type][]string{
	typeOf[schema.GridCellDef](): {"ref"},
}

var styleType = typeOf[schema.Style]()

func jsonName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if name == "" {
		name = f.Name
	}
	return name
}

// visibleFields returns the exported, JSON-visible fields of struct t minus hidden ones.
func visibleFields(t reflect.Type) []reflect.StructField {
	var out []reflect.StructField
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() || f.Tag.Get("json") == "-" || slices.Contains(hiddenFields[t], jsonName(f)) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// allowedFields lists the keys accepted for an object of struct type t.
func allowedFields(t reflect.Type) []string {
	out := slices.Clone(extraFields[t])
	for _, f := range visibleFields(t) {
		out = append(out, jsonName(f))
	}
	return out
}

func deref(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

// typeSig renders the fields of struct t, nesting sub-objects one level deep.
func typeSig(t reflect.Type, depth int) string {
	var parts []string
	for _, f := range visibleFields(t) {
		name := jsonName(f)
		ft := deref(f.Type)
		elem, isList := ft, false
		if ft.Kind() == reflect.Slice && deref(ft.Elem()).Kind() == reflect.Struct {
			elem, isList = deref(ft.Elem()), true
		}
		p := name + fieldNotes[t.Name()+"."+name]
		switch {
		case elem == styleType:
			p += "(Style)"
			if isList {
				p = name + "[Style]"
			}
		case elem.Kind() == reflect.Struct && depth < 2:
			sub := "{" + nestedSig(elem, depth+1) + "}"
			if isList {
				sub = "[" + sub + "]"
			}
			p += sub
		}
		parts = append(parts, p)
	}
	return strings.Join(slices.Concat(extraFields[t], parts), ", ")
}

// nestedSig collapses objects whose fields all share one struct type (border sides).
func nestedSig(t reflect.Type, depth int) string {
	fs := visibleFields(t)
	if len(fs) > 1 {
		first := deref(fs[0].Type)
		same := first.Kind() == reflect.Struct
		names := make([]string, len(fs))
		for i, f := range fs {
			names[i] = jsonName(f)
			same = same && deref(f.Type) == first
		}
		if same {
			return strings.Join(names, "|") + ":{" + typeSig(first, depth+1) + "}"
		}
	}
	return typeSig(t, depth)
}

// argsSig renders an op's argument object from its struct tags.
func argsSig(t reflect.Type) string {
	var parts []string
	for _, f := range visibleFields(t) {
		p := jsonName(f)
		if f.Tag.Get("req") == "" {
			p += "?"
		}
		if r := f.Tag.Get("ref"); r != "" {
			p += ":" + r
		}
		parts = append(parts, p)
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// OpsReference is a compact, exact reference of every template_edit op and the objects they take,
// generated from the decoding structs so it cannot drift from what Apply accepts.
func OpsReference() string {
	var sb strings.Builder
	sb.WriteString("Ops（每个 op 是 {op:\"名称\", ...字段}；? 为可选；行号 1 起，列为字母，单元格 \"B3\"，范围 \"A1:D3\"）：\n")
	for _, s := range opSpecs {
		sig := s.sig
		if s.args != nil {
			sig = argsSig(s.args)
		}
		sb.WriteString(s.name + " " + sig)
		if s.note != "" {
			sb.WriteString(" — " + s.note)
		}
		sb.WriteByte('\n')
	}
	sb.WriteString("对象字段：\n")
	for _, rt := range referenceTypes {
		sb.WriteString(rt.name + ": " + typeSig(rt.t, 0))
		if rt.note != "" {
			sb.WriteString(" — " + rt.note)
		}
		sb.WriteByte('\n')
	}
	return strings.TrimRight(sb.String(), "\n")
}

// keyHints explain the most common wrong field names (keyed by lower-case name).
var keyHints = map[string]string{
	"fontsizept": "字号用 fontSize，单位 pt", "size": "字号用 fontSize，单位 pt", "font_size": "字号用 fontSize，单位 pt",
	"row": "位置用 at：行号如 \"5\"，列字母如 \"C\"", "rows": "位置用 at：行号如 \"5\"，列字母如 \"C\"",
	"col": "位置用 at：行号如 \"5\"，列字母如 \"C\"", "column": "位置用 at：行号如 \"5\"，列字母如 \"C\"",
	"index": "位置用 at：行号如 \"5\"，列字母如 \"C\"", "before": "位置用 at：行号如 \"5\"，列字母如 \"C\"",
	"merge": "合并请用单独的 merge 操作：{\"op\":\"merge\",\"range\":\"A1:D1\"}", "mergerange": "合并请用单独的 merge 操作：{\"op\":\"merge\",\"range\":\"A1:D1\"}",
	"text": "文字用 value，公式用 formula，数据字段用 binding:{dataset,field}", "content": "文字用 value，公式用 formula，数据字段用 binding:{dataset,field}",
	"x": "坐标尺寸用 xMm, yMm, widthMm, heightMm（mm）", "y": "坐标尺寸用 xMm, yMm, widthMm, heightMm（mm）",
	"w": "坐标尺寸用 xMm, yMm, widthMm, heightMm（mm）", "h": "坐标尺寸用 xMm, yMm, widthMm, heightMm（mm）",
	"width": "宽高用 widthMm / heightMm（mm）", "height": "宽高用 widthMm / heightMm（mm）",
	"fontweight": "加粗用 bold: true", "weight": "加粗用 bold: true",
	"textalign": "水平对齐用 align: left|center|right", "halign": "水平对齐用 align: left|center|right",
	"verticalalign":   "垂直对齐用 valign: top|middle|bottom",
	"backgroundcolor": "底色用 bgColor", "background": "底色用 bgColor", "bg": "底色用 bgColor",
	"fontcolor": "字色用 color", "textcolor": "字色用 color",
	"font": "字体用 fontFamily", "fontname": "字体用 fontFamily",
}

func fieldByJSON(t reflect.Type, key string) (reflect.StructField, bool) {
	for _, f := range visibleFields(t) {
		if strings.EqualFold(jsonName(f), key) { // encoding/json matches names case-insensitively
			return f, true
		}
	}
	return reflect.StructField{}, false
}

func unknownFieldError(path, key string, t reflect.Type) error {
	where := ""
	if path != "" {
		where = path + " 的"
	}
	msg := fmt.Sprintf("%s未知字段 %q，可用字段: %s", where, key, strings.Join(allowedFields(t), ", "))
	if h, ok := keyHints[strings.ToLower(key)]; ok {
		msg += "（" + h + "）"
	}
	return errors.New(msg)
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// checkKeys rejects keys that t does not have, at any depth, naming the valid fields of the
// object concerned. Value types are left to the decoder.
func checkKeys(v any, t reflect.Type, path string) error {
	t = deref(t)
	switch t.Kind() {
	case reflect.Struct:
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if slices.ContainsFunc(extraFields[t], func(x string) bool { return strings.EqualFold(x, k) }) {
				continue
			}
			f, ok := fieldByJSON(t, k)
			if !ok {
				return unknownFieldError(path, k, t)
			}
			if m[k] != nil {
				if err := checkKeys(m[k], f.Type, joinPath(path, jsonName(f))); err != nil {
					return err
				}
			}
		}
	case reflect.Slice, reflect.Array:
		if arr, ok := v.([]any); ok {
			for i, x := range arr {
				if err := checkKeys(x, t.Elem(), fmt.Sprintf("%s[%d]", path, i)); err != nil {
					return err
				}
			}
		}
	case reflect.Map:
		if m, ok := v.(map[string]any); ok {
			for k, x := range m {
				if err := checkKeys(x, t.Elem(), joinPath(path, k)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// kindName names the JSON type expected for a Go type.
func kindName(t reflect.Type) string {
	switch deref(t).Kind() {
	case reflect.Float32, reflect.Float64, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "数字"
	case reflect.String:
		return "字符串"
	case reflect.Bool:
		return "true/false"
	case reflect.Slice, reflect.Array:
		return "数组"
	case reflect.Map, reflect.Struct:
		return "对象"
	}
	return deref(t).String()
}

// typeError explains a JSON value of the wrong type at a field path of root, naming the fields of
// the object holding it.
func typeError(root reflect.Type, ute *json.UnmarshalTypeError) error {
	field := ute.Field
	holder := deref(root)
	parts := strings.Split(field, ".")
	for _, p := range parts[:max(len(parts)-1, 0)] {
		f, ok := fieldByJSON(holder, p)
		if !ok {
			break
		}
		holder = deref(f.Type)
		for holder.Kind() == reflect.Slice || holder.Kind() == reflect.Map {
			holder = deref(holder.Elem())
		}
	}
	msg := fmt.Sprintf("字段 %s 类型错误：应为%s，收到 %s", field, kindName(ute.Type), ute.Value)
	if field == "" {
		msg = fmt.Sprintf("类型错误：应为%s，收到 %s", kindName(ute.Type), ute.Value)
	}
	if holder.Kind() == reflect.Struct {
		if f, ok := fieldByJSON(holder, parts[len(parts)-1]); ok && f.Tag.Get("ref") != "" {
			msg += "（写法：" + jsonName(f) + ": " + f.Tag.Get("ref") + "）"
		}
		msg += "；可用字段: " + strings.Join(allowedFields(holder), ", ")
	}
	return errors.New(msg)
}
