package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/dop251/goja"

	"github.com/tokeny-ai/inkgrid/internal/aitpl"
	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// Built-in skills are content the model acts on: every skill must load, every file a skill points to
// must exist, every example template must render cleanly, and every script must run against the
// script API as the contract defines it.

func TestSkillFrontmatterAndLoader(t *testing.T) {
	skills, err := loadBuiltinSkills()
	if err != nil {
		t.Fatalf("loadBuiltinSkills: %v", err)
	}
	want := []string{"chinese-report-features", "charts-and-codes", "cross-tab", "datasource-sql", "form-printing",
		"formulas", "grid-report", "image-to-template", "marketplace-templates", "template-review"}
	got := map[string]agentSkill{}
	for _, sk := range skills {
		got[sk.Name] = sk
	}
	for _, name := range want {
		sk, ok := got[name]
		if !ok {
			t.Errorf("skill %s is missing", name)
			continue
		}
		if len([]rune(sk.Description)) < 60 {
			t.Errorf("skill %s: description too short to say when to load it: %q", name, sk.Description)
		}
	}

	// Every references/… or scripts/… path a SKILL.md mentions must be a file of some skill.
	all := map[string]bool{}
	for _, sk := range skills {
		for _, f := range sk.Files {
			all[f] = true
		}
	}
	pathRe := regexp.MustCompile("(?:references|scripts)/[A-Za-z0-9_./-]+\\.(?:json|md|js)\\b")
	for _, sk := range skills {
		doc, _, err := readAgentSkillFile(sk.Name, "SKILL.md")
		if err != nil {
			t.Fatalf("%s: %v", sk.Name, err)
		}
		for _, p := range pathRe.FindAllString(doc, -1) {
			if !all[p] {
				t.Errorf("skill %s mentions %s, which no skill ships", sk.Name, p)
			}
		}
	}
}

func skillExampleFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	err := fs.WalkDir(builtinSkillFS, skillRoot, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".ig.json") {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 6 {
		t.Fatalf("expected at least 6 example templates, found %d", len(files))
	}
	return files
}

func loadSkillExample(t *testing.T, name string) *schema.Template {
	t.Helper()
	for _, p := range skillExampleFiles(t) {
		if path.Base(p) == name {
			raw, err := fs.ReadFile(builtinSkillFS, p)
			if err != nil {
				t.Fatal(err)
			}
			tpl, err := schema.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			return tpl
		}
	}
	t.Fatalf("example %s not found", name)
	return nil
}

func TestSkillExamplesValidateRenderAndCheck(t *testing.T) {
	for _, p := range skillExampleFiles(t) {
		t.Run(path.Base(p), func(t *testing.T) {
			raw, err := fs.ReadFile(builtinSkillFS, p)
			if err != nil {
				t.Fatal(err)
			}
			tpl, err := schema.Parse(raw)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if err := schema.Validate(tpl); err != nil {
				t.Fatalf("validate: %v", err)
			}
			pdf, doc, err := engine.RenderPDF(engine.RenderInput{Template: tpl})
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if len(pdf) == 0 || len(doc.Pages) == 0 {
				t.Fatal("render produced no pages")
			}
			rep := aitpl.Check(tpl, aitpl.CheckInput{})
			for _, f := range rep.Findings {
				if f.Code == "aitpl.unimplemented" {
					t.Skip("aitpl.Check is not implemented yet")
				}
			}
			for _, f := range rep.Findings {
				switch f.Severity {
				case "error":
					t.Errorf("check error %s %v: %s", f.Code, f.Refs, f.Message)
				default:
					t.Logf("check %s %s %v: %s", f.Severity, f.Code, f.Refs, f.Message)
				}
			}
			if !rep.Valid {
				t.Errorf("check reports the example as invalid")
			}
			// The skills describe what each example prints; hold them to it.
			var texts []string
			for _, p := range doc.Pages {
				for _, op := range p.Ops {
					var sb strings.Builder
					for _, l := range op.Lines {
						sb.WriteString(l.Text)
					}
					texts = append(texts, sb.String())
				}
			}
			for _, want := range skillExamplePrints[path.Base(p)] {
				if !containsText(texts, want) {
					t.Errorf("example does not print %q", want)
				}
			}
		})
	}
}

// skillExamplePrints lists text each example must print: the features its skill documents.
var skillExamplePrints = map[string][]string{
	"sales-detail-grouped.ig.json":      {"华东 小计（4 笔）", "本页小计（第 1 / 1 页）", "486,632.50", "合计人民币（大写）：肆拾捌万陆仟陆佰叁拾贰元伍角整", "其中单笔金额 ≥ 5 万的大单：4 笔"},
	"category-quarter-crosstab.ig.json": {"2026 Q1", "—", "工控电机 小计", "100.0%", "伍佰肆拾叁万零贰佰元伍角整"},
	"voucher-fixed-rows.ig.json":        {"过次页", "承前页", "74,500.00", "合计（大写）：柒万陆仟玖佰伍拾元伍角整", "第 2/2 页"},
	"three-part-delivery-note.ig.json":  {"（续下页）", "合计金额（大写）：叁万零捌佰肆拾贰元伍角整", "（小写）¥30,842.50", "第 2 / 2 页"},
	"shipping-label-100x150.ig.json":    {"021-E08-312", "林知远　139****6621", "代收货款 COD ¥1,280.00"},
	"asset-list-codes-chart.ig.json":    {"合计 6 项资产", "37,556.00", "研发部"},
}

func skillScripts(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(builtinSkillFS, skillRoot, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".js") {
			raw, rerr := fs.ReadFile(builtinSkillFS, p)
			if rerr != nil {
				return rerr
			}
			out[strings.TrimPrefix(p, skillRoot+"/")] = string(raw)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSkillScriptsCompile(t *testing.T) {
	scripts := skillScripts(t)
	if len(scripts) == 0 {
		t.Fatal("no skill scripts found")
	}
	for name, src := range scripts {
		// Scripts use top-level return: compile them the way run_script wraps them.
		if _, err := goja.Compile(name, scriptWrapHead+src+scriptWrapTail, false); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// skillHost is an in-memory implementation of the run_script `ig` API from the agent contract, over a
// working template: read/edit/write/check use aitpl, formula the agent's evaluator, measure the real
// font metrics, query/schema canned datasource answers.
type skillHost struct {
	t       *testing.T
	tpl     *schema.Template
	queries []string
	tables  []map[string]any
	rows    func(sql string) []map[string]any
}

const skillTestPNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="

func (h *skillHost) funcs() map[string]scriptHostFunc {
	attach := regexp.MustCompile(`"attachment:[0-9]+"`)
	check := func(tpl *schema.Template, params map[string]any) *aitpl.Report {
		return aitpl.Check(tpl, aitpl.CheckInput{Params: params})
	}
	return map[string]scriptHostFunc{
		"read": func(_ context.Context, raw json.RawMessage) (any, error) {
			var opts aitpl.ViewOptions
			if err := parseArgs(raw, &opts); err != nil {
				return nil, err
			}
			return aitpl.View(h.tpl, opts)
		},
		"edit": func(_ context.Context, raw json.RawMessage) (any, error) {
			raw = attach.ReplaceAll(raw, []byte(`"`+skillTestPNG+`"`))
			var args struct {
				Ops []json.RawMessage `json:"ops"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			next, edit, err := aitpl.Apply(h.tpl, args.Ops)
			if err != nil {
				return nil, err
			}
			rep := check(next, nil)
			if !rep.Valid {
				return nil, fmt.Errorf("not applied: %v", rep.Findings)
			}
			h.tpl = next
			return map[string]any{"edit": edit, "check": rep}, nil
		},
		"check": func(_ context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Params map[string]any `json:"params"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return check(h.tpl, args.Params), nil
		},
		"formula": func(_ context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Expr    string         `json:"expr"`
				Row     map[string]any `json:"row"`
				Params  map[string]any `json:"params"`
				Dataset string         `json:"dataset"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return evalFormula(h.tpl, args.Expr, args.Row, args.Params, args.Dataset)
		},
		"measure": func(_ context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				Text       string  `json:"text"`
				FontFamily string  `json:"fontFamily"`
				FontSizePt float64 `json:"fontSizePt"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if args.FontSizePt <= 0 {
				return nil, fmt.Errorf("measure needs fontSizePt > 0")
			}
			return map[string]any{"widthMm": font.Default().Get(args.FontFamily).MeasureStringMm(args.Text, args.FontSizePt)}, nil
		},
		"paper": func(_ context.Context, raw json.RawMessage) (any, error) {
			var args struct{ Preset, Orientation string }
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			w, hh, cont, ok := schema.PaperDimensions(schema.PaperPreset(strings.ToUpper(args.Preset)))
			if !ok {
				return nil, fmt.Errorf("unknown paper preset %q", args.Preset)
			}
			if args.Orientation == "landscape" && w < hh {
				w, hh = hh, w
			}
			return map[string]any{"widthMm": w, "heightMm": hh, "continuous": cont}, nil
		},
		"schema": func(_ context.Context, raw json.RawMessage) (any, error) {
			return map[string]any{"datasource": map[string]any{"id": "ds1", "name": "ERP", "type": "postgres"}, "tables": h.tables}, nil
		},
		"query": func(_ context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				SQL string `json:"sql"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			h.queries = append(h.queries, args.SQL)
			var rows []map[string]any
			if h.rows != nil {
				rows = h.rows(args.SQL)
			}
			return map[string]any{"rowCount": len(rows), "rows": rows}, nil
		},
	}
}

func (h *skillHost) run(script string, args any) map[string]any {
	h.t.Helper()
	src, ok := skillScripts(h.t)[script]
	if !ok {
		h.t.Fatalf("script %s not found", script)
	}
	rawArgs, _ := json.Marshal(args)
	res, err := runAgentScript(context.Background(), src, rawArgs, h.funcs(), scriptRunOptions{})
	if err != nil {
		h.t.Fatalf("%s: %v", script, err)
	}
	out, _ := res.Value.(map[string]any)
	if out == nil {
		h.t.Fatalf("%s returned %#v", script, res.Value)
	}
	return out
}

// requireClean fails on error findings of the working template and returns the rendered page texts.
func (h *skillHost) requireClean() []string {
	h.t.Helper()
	rep := aitpl.Check(h.tpl, aitpl.CheckInput{})
	for _, f := range rep.Findings {
		if f.Severity == "error" {
			h.t.Errorf("check error %s %v: %s", f.Code, f.Refs, f.Message)
		}
	}
	var texts []string
	if rep.Doc != nil {
		for _, p := range rep.Doc.Pages {
			for _, op := range p.Ops {
				var sb strings.Builder // a wrapped text box is one text
				for _, l := range op.Lines {
					sb.WriteString(l.Text)
				}
				if sb.Len() > 0 {
					texts = append(texts, sb.String())
				}
			}
		}
	}
	return texts
}

func containsText(texts []string, sub string) bool {
	for _, s := range texts {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func TestSkillScriptFitColumnsFillsPrintableWidth(t *testing.T) {
	h := &skillHost{t: t, tpl: loadSkillExample(t, "sales-detail-grouped.ig.json")}
	// Squeeze the customer column so its sample value no longer fits.
	h.tpl.Grid.Columns[2].WidthMm = 12
	h.tpl.Grid.Columns[6].WidthMm = 60
	out := h.run("grid-report/scripts/fit-columns.js", map[string]any{})
	if out["applied"] != true {
		t.Fatalf("fit-columns did not apply: %v", out)
	}
	total := 0.0
	for _, c := range h.tpl.Grid.Columns {
		total += c.WidthMm
	}
	printable := h.tpl.PageSetup.WidthMm - h.tpl.PageSetup.Margins.Left - h.tpl.PageSetup.Margins.Right
	if total < printable-0.6 || total > printable+0.6 {
		t.Errorf("columns sum to %.2fmm, printable is %.2fmm", total, printable)
	}
	if h.tpl.Grid.Columns[2].WidthMm < 30 {
		t.Errorf("customer column still %.1fmm wide", h.tpl.Grid.Columns[2].WidthMm)
	}
	for _, f := range aitpl.Check(h.tpl, aitpl.CheckInput{}).Findings {
		if f.Code == aitpl.CodeTextOverflow || f.Code == aitpl.CodeGridWidthOverflow {
			t.Errorf("after fitting: %s %s", f.Code, f.Message)
		}
	}
}

func TestSkillScriptListSkeletonBuildsGroupedReport(t *testing.T) {
	h := &skillHost{t: t, tpl: loadSkillExample(t, "sales-detail-grouped.ig.json")}
	out := h.run("grid-report/scripts/list-skeleton.js", map[string]any{
		"dataset": "sales", "title": "销售清单", "groupField": "region", "groupTitle": "区域",
		"columns": []map[string]any{
			{"title": "客户", "field": "customer"},
			{"title": "产品", "field": "product"},
			{"title": "数量", "field": "qty", "format": "#,##0", "total": true},
			{"title": "单价", "field": "price", "format": "#,##0.00"},
			{"title": "金额", "formula": "={qty} * {price}", "format": "#,##0.00", "total": true},
		},
	})
	texts := h.requireClean()
	for _, want := range []string{"销售清单", "华东 小计", "肆拾捌万陆仟陆佰叁拾贰元伍角整", "486,632.50"} {
		if !containsText(texts, want) {
			t.Errorf("rendered report lacks %q (script result %v) texts %q", want, out, texts)
		}
	}
}

func TestSkillScriptCrosstabSkeleton(t *testing.T) {
	h := &skillHost{t: t, tpl: loadSkillExample(t, "category-quarter-crosstab.ig.json")}
	out := h.run("cross-tab/scripts/crosstab-skeleton.js", map[string]any{
		"dataset": "sales", "rowFields": []string{"category", "product"}, "colField": "quarter",
		"valueField": "amount", "ratio": true, "rmbTotal": true,
	})
	texts := h.requireClean()
	for _, want := range []string{"2026 Q1", "2026 Q4", "工控电机 小计", "5,430,200.50", "100.0%", "伍佰肆拾叁万零贰佰元伍角整"} {
		if !containsText(texts, want) {
			t.Errorf("rendered cross-tab lacks %q (script result %v)", want, out)
		}
	}
}

func TestSkillScriptFormLayoutAndCalibration(t *testing.T) {
	h := &skillHost{t: t, tpl: loadSkillExample(t, "three-part-delivery-note.ig.json")}
	out := h.run("form-printing/scripts/layout-fields.js", map[string]any{
		"area": map[string]any{"xMm": 8, "yMm": 81, "widthMm": 227}, "columns": 2, "rowHeightMm": 5,
		"idPrefix": "extra_", "underline": true,
		"fields": []map[string]any{{"label": "车牌号", "value": "沪A·12345"}, {"label": "司机电话", "value": "${MASK_PHONE('13918886621')}"}},
	})
	if ids, _ := out["elements"].([]any); len(ids) != 6 {
		t.Errorf("layout-fields created %v, want 2 labels + 2 values + 2 lines", out["elements"])
	}
	texts := h.requireClean()
	if !containsText(texts, "司机电话：") || !containsText(texts, "139****6621") {
		t.Errorf("laid out fields missing from the page: %v", out)
	}
	for _, f := range aitpl.Check(h.tpl, aitpl.CheckInput{}).Findings {
		if f.Code == aitpl.CodeFormOverlap || f.Code == aitpl.CodeFormOutOfPage {
			t.Errorf("layout-fields produced %s: %s", f.Code, f.Message)
		}
	}

	h.run("form-printing/scripts/calibrate-offset.js", map[string]any{"dxMm": 1.5, "dyMm": -0.8})
	if off := h.tpl.PageSetup.PrintOffset; off.X != -1.5 || off.Y != 0.8 {
		t.Errorf("printOffset = %+v, want {-1.5 0.8} (printed 1.5mm right and 0.8mm high)", off)
	}
}

func TestSkillScriptBoxesToMm(t *testing.T) {
	h := &skillHost{t: t, tpl: loadSkillExample(t, "shipping-label-100x150.ig.json")}
	h.tpl.Form.Elements = []schema.FormElement{} // a fresh form: the label's elements do not fit the new paper
	out := h.run("image-to-template/scripts/boxes-to-mm.js", map[string]any{
		"paper": "DOT_241_2", "unit": "px", "image": map[string]any{"widthPx": 2610, "heightPx": 1600},
		"paperInImage": map[string]any{"left": 105, "top": 100, "right": 2515, "bottom": 1500},
		"background":   1,
		"boxes": []map[string]any{
			{"id": "customer", "x": 405, "y": 300, "w": 1200, "h": 60, "value": "${waybill.receiver}"},
			{"id": "no", "kind": "barcode", "x": 1905, "y": 200, "w": 500, "h": 150, "value": "${waybill.waybillNo}"},
		},
	})
	var customer *schema.FormElement
	for i := range h.tpl.Form.Elements {
		if h.tpl.Form.Elements[i].ID == "customer" {
			customer = &h.tpl.Form.Elements[i]
		}
	}
	if customer == nil {
		t.Fatalf("customer element not created: %v", out)
	}
	// 241mm over 2410px: (405-105)px → 30mm, (300-100)px of 1400px over 140mm → 20mm.
	if customer.XMm != 30 || customer.YMm != 20 || customer.WidthMm != 120 || customer.HeightMm != 6 {
		t.Errorf("customer box = x%.2f y%.2f %.2f×%.2f, want x30 y20 120×6", customer.XMm, customer.YMm, customer.WidthMm, customer.HeightMm)
	}
	bg := h.tpl.Form.Background
	if bg == nil || bg.WidthMm != 261 || bg.OffsetXMm != -10.5 || bg.PrintBackground || bg.DataURI != skillTestPNG {
		t.Errorf("background = %+v, want the attachment scaled to 261mm wide at x -10.5, not printed", bg)
	}
	if w, hh := h.tpl.PageSetup.WidthMm, h.tpl.PageSetup.HeightMm; w != 241 || hh != 140 {
		t.Errorf("paper = %gx%g, want DOT_241_2", w, hh)
	}
	h.requireClean()
}

func TestSkillScriptAuditBindingsFindsAliasMismatch(t *testing.T) {
	tpl := loadSkillExample(t, "sales-detail-grouped.ig.json")
	ds := &tpl.Datasets[0]
	ds.Type, ds.DatasourceID = "sql", "ds1"
	ds.Query = "SELECT region, customer AS \"Customer\", product, qty, price FROM sales WHERE d >= :startDate AND note <> ':x'"
	h := &skillHost{t: t, tpl: tpl, rows: func(string) []map[string]any {
		return []map[string]any{{"region": "华东", "Customer": "上海申江", "product": "伺服电机", "qty": "40", "price": "2480.00"}}
	}}
	out := h.run("datasource-sql/scripts/audit-bindings.js", map[string]any{})
	if out["ok"] != false {
		t.Fatalf("audit passed a binding to a missing field: %v", out)
	}
	if len(h.queries) != 1 || !strings.Contains(h.queries[0], "d >= '2026-11-01'") || !strings.Contains(h.queries[0], "':x'") {
		t.Errorf("query not bound with the parameter default (and quoted text kept): %v", h.queries)
	}
	b, _ := json.Marshal(out)
	if !strings.Contains(string(b), `"field":"customer"`) || !strings.Contains(string(b), `"suggestion":"Customer"`) {
		t.Errorf("audit did not report customer → Customer: %s", b)
	}
	if !strings.Contains(string(b), `"textNumbers":["price","qty"]`) && !strings.Contains(string(b), `"textNumbers":["qty","price"]`) {
		t.Errorf("audit did not flag numbers arriving as text: %s", b)
	}
}

func TestSkillScriptExploreAndFormulas(t *testing.T) {
	h := &skillHost{t: t, tpl: loadSkillExample(t, "sales-detail-grouped.ig.json"),
		tables: []map[string]any{
			{"name": "orders", "columns": []map[string]any{{"name": "id", "type": "INTEGER"}, {"name": "no", "type": "TEXT"}}},
			{"name": "order items", "columns": []map[string]any{{"name": "sku", "type": "TEXT"}}},
		},
		rows: func(string) []map[string]any { return []map[string]any{{"id": 1}} },
	}
	out := h.run("datasource-sql/scripts/explore.js", map[string]any{"datasourceId": "ds1", "rows": 2})
	if tables, _ := out["tables"].([]any); len(tables) != 2 {
		t.Fatalf("explore tables = %v", out["tables"])
	}
	if len(h.queries) != 2 || h.queries[0] != "SELECT * FROM orders LIMIT 2" || h.queries[1] != `SELECT * FROM "order items" LIMIT 2` {
		t.Errorf("explore queries = %q", h.queries)
	}

	res := h.run("formulas/scripts/try-formulas.js", map[string]any{
		"dataset": "sales", "exprs": []string{"ROUND(qty * price, 2)", "RMB(1234.5)", "NOPE(1)"},
	})
	b, _ := json.Marshal(res)
	for _, want := range []string{`"text":"99200"`, `"text":"壹仟贰佰叁拾肆元伍角整"`, `"ok":false`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("try-formulas result lacks %s: %s", want, b)
		}
	}
}

func TestSkillScriptTriageOrdersFindings(t *testing.T) {
	tpl := loadSkillExample(t, "sales-detail-grouped.ig.json")
	tpl.Grid.Columns[6].WidthMm = 120          // wider than the page
	tpl.Grid.Cells[0].StyleRef = "noSuchStyle" // and a cosmetic warning
	h := &skillHost{t: t, tpl: tpl}
	out := h.run("template-review/scripts/triage.js", nil)
	groups, _ := out["groups"].([]any)
	if len(groups) < 2 {
		t.Fatalf("triage groups = %v", out)
	}
	first, _ := groups[0].(map[string]any)
	if first["code"] != aitpl.CodeGridWidthOverflow {
		t.Errorf("first group = %v, want the width overflow before the unknown style", first["code"])
	}
}
