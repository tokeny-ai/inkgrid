package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/reactagent"

	"github.com/tokeny-ai/inkgrid/internal/aitpl"
	"github.com/tokeny-ai/inkgrid/internal/datasource"
	"github.com/tokeny-ai/inkgrid/internal/expr"
	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/internal/marketplace"
	"github.com/tokeny-ai/inkgrid/internal/render/raster"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// Agent tools: template view/edit/check over internal/aitpl, page previews, workspace data,
// formulas, the template marketplace, skills and scripts. Tools report facts; deciding what to do
// with them is up to the agent and its skills.

const (
	checkRowLimit        = 200 // rows per pull dataset used by checks
	queryDefaultLimit    = 20
	queryMaxLimit        = 50
	pageTextMaxItems     = 300
	marketplaceMaxResult = 40
)

// templateOp is one operation shared by the tools and the script API. args are the model's JSON
// arguments; the result is JSON-ready.
type templateOp func(ctx context.Context, callID, tool string, args json.RawMessage) (any, error)

type toolDef struct {
	name, script, description string
	params                    map[string]any
	op                        templateOp
}

// ops are the operations exposed as tools (name) and/or script functions (script).
func (r *agentRun) ops() []toolDef {
	str := map[string]any{"type": "string"}
	obj := map[string]any{"type": "object"}
	defs := []toolDef{
		{"template_read", "read", "Read the working template compactly: page and printable area in mm, params, datasets with fields, styles, grid columns/rows and cells keyed by A1 reference, form elements by id. Narrow big templates with sections / range / ids.",
			objectSchema(map[string]any{
				"sections": stringArraySchema("Any of meta, page, params, datasets, styles, grid, form; empty = all"),
				"range":    map[string]any{"type": "string", "description": "A1 range of grid cells, e.g. A1:F20"},
				"ids":      stringArraySchema("Form element ids"),
			}), r.opRead},
		{"template_write", "write", "Replace the working template with a complete .ig.json template (new report, mode switch, rebuild from an image, adapted marketplace template). It is validated and rendered with data; the check report is returned. A template that does not render is not applied.",
			objectSchema(map[string]any{
				"template":  map[string]any{"type": "object", "description": "The complete .ig.json template"},
				"stepLabel": map[string]any{"type": "string", "description": "Short Chinese label of this change, shown to the user"},
			}, "template"), r.opWrite},
		{"template_edit", "edit", "Change the working template with ops applied in order. Rows are 1-based numbers, columns letters, cells A1. All ops apply or none. Returns {edit, check}; an edit that leaves a renderable template unrenderable is not applied. Use exactly these op and field names:\n" + aitpl.OpsReference(),
			objectSchema(map[string]any{
				"ops":       map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"op": enumString(aitpl.OpNames()...)}, "required": []string{"op"}}},
				"stepLabel": map[string]any{"type": "string", "description": "Short Chinese label of this change, shown to the user"},
			}, "ops"), r.opEdit},
		{"template_check", "check", "Validate and render the working template with data (the template's SQL datasets are queried, otherwise sample data) and lint it: score, pages, findings with refs. page (1-based) also lists the text rendered on that page with its position in mm.",
			objectSchema(map[string]any{
				"params": map[string]any{"type": "object", "description": "Report parameter values"},
				"page":   map[string]any{"type": "integer", "minimum": 1},
			}), r.opCheck},
		{"formula_eval", "formula", "Evaluate an expression of the InkGrid formula language (with or without leading =, or text with ${...} placeholders) to check it before using it. Variables: params, row fields (bare names), datasets of the working template as lists by name. Cell references such as E3 only exist inside a rendered report (use template_check for those).",
			objectSchema(map[string]any{
				"expr":    str,
				"row":     obj,
				"params":  obj,
				"dataset": map[string]any{"type": "string", "description": "Dataset of the working template whose first sample row is the row when row is omitted"},
			}, "expr"), r.opFormula},
		{"marketplace_search", "", "Search the template marketplace (industry templates for invoices, delivery notes, labels, financial statements, HR, hospital, retail, ...) as starting points.",
			objectSchema(map[string]any{
				"query":    str,
				"mode":     enumString("grid", "form"),
				"industry": map[string]any{"type": "string", "description": "Category, e.g. 财务票据, 进销存供应链, 物流标签, 制造MES, 经营分析, 人力行政, 医疗HIS, 零售电商, 合同公文, 教育教务"},
			}), r.opMarketSearch},
		{"marketplace_get", "", "Get a marketplace template in full, to adapt it with template_write.",
			objectSchema(map[string]any{"id": str}, "id"), r.opMarketGet},
	}
	if r.deps.Datasources != nil {
		defs = append(defs,
			toolDef{"datasource_list", "", "List the datasources of the workspace (id, name, type).", objectSchema(nil), r.opDatasourceList},
			toolDef{"datasource_schema", "schema", "Tables and columns (with types) of a datasource; tables narrows the result.",
				objectSchema(map[string]any{"datasourceId": str, "tables": stringArraySchema("Table names")}, "datasourceId"), r.opDatasourceSchema},
			toolDef{"datasource_query", "query", "Run a read-only SQL query (SELECT / WITH only) on a datasource and return up to limit rows (default 20, max 50).",
				objectSchema(map[string]any{"datasourceId": str, "sql": str, "limit": map[string]any{"type": "integer", "minimum": 1, "maximum": queryMaxLimit}}, "datasourceId", "sql"), r.opDatasourceQuery},
		)
	}
	defs = append(defs,
		toolDef{"", "measure", "", nil, r.opMeasure},
		toolDef{"", "paper", "", nil, r.opPaper},
	)
	return defs
}

func (r *agentRun) buildTools() []reactagent.ToolSpec {
	var tools []reactagent.ToolSpec
	defs := r.ops()
	for _, def := range defs {
		if def.name == "" {
			continue
		}
		op, name := def.op, def.name
		tools = append(tools, reactagent.ToolSpec{
			Name:          name,
			Description:   def.description,
			Parameters:    def.params,
			ExecutionMode: reactagent.ModeSequential,
			Execute: func(ctx context.Context, call reactagent.ToolCall, _ reactagent.ToolUpdateEmitter) (reactagent.ToolResult, error) {
				out, err := op(ctx, call.ID, name, call.Arguments)
				if err == nil {
					out, err = r.elide(out)
				}
				return toolResult(out, err), nil
			},
		})
	}
	if r.vision {
		tools = append(tools, reactagent.ToolSpec{
			Name:          "template_preview",
			Description:   "Look at a rendered page of the working template as it will print (PNG image, with the scanned background of forms).",
			Parameters:    objectSchema(map[string]any{"page": map[string]any{"type": "integer", "minimum": 1}, "params": map[string]any{"type": "object"}}),
			ExecutionMode: reactagent.ModeSequential,
			Execute:       r.previewTool,
		})
	}
	tools = append(tools, reactagent.ToolSpec{
		Name:        "read_skill",
		Description: "Load a skill's instructions (SKILL.md) or one of its files (references/..., scripts/...). Load the skills that match the task before working on it.",
		Parameters: objectSchema(map[string]any{
			"name": map[string]any{"type": "string", "description": "Skill name from <available_skills>"},
			"file": map[string]any{"type": "string", "description": "File relative to the skill directory; default SKILL.md"},
		}, "name"),
		ExecutionMode: reactagent.ModeSequential,
		Execute:       readSkillTool,
	})
	tools = append(tools, reactagent.ToolSpec{
		Name: "run_script",
		Description: "Run JavaScript against the template: a skill script (skill + script) or inline code. " +
			"Globals: ig.read(viewOptions), ig.edit({ops}), ig.write({template}), ig.check({params}), ig.query({datasourceId, sql, limit}), ig.schema({datasourceId, tables}), " +
			"ig.formula({expr, row, params}), ig.measure({text, fontFamily, fontSizePt}) -> {widthMm} (real font metrics), ig.paper({preset, orientation}) -> {widthMm, heightMm} " +
			"(synchronous, same arguments and results as the tools, as objects), args, console.log. " +
			"Top-level `return value` hands the value back. No async/await, require, timers, network or files; 5 s and 60 ig calls max.",
		Parameters: objectSchema(map[string]any{
			"skill":  map[string]any{"type": "string", "description": "Skill that ships the script"},
			"script": map[string]any{"type": "string", "description": "Script path inside the skill, e.g. scripts/fit-columns.js"},
			"code":   map[string]any{"type": "string", "description": "Inline JavaScript (instead of skill + script)"},
			"args":   map[string]any{"type": "object", "description": "Value exposed to the script as `args`"},
		}),
		ExecutionMode: reactagent.ModeSequential,
		Execute: func(ctx context.Context, call reactagent.ToolCall, _ reactagent.ToolUpdateEmitter) (reactagent.ToolResult, error) {
			var args struct {
				Skill, Script, Code string
				Args                json.RawMessage
			}
			if err := reactagent.ParseToolArgs(call.Arguments, &args); err != nil {
				return toolError(err), nil
			}
			src := args.Code
			if strings.TrimSpace(args.Script) != "" {
				if !strings.HasPrefix(strings.TrimPrefix(args.Script, "./"), "scripts/") {
					return toolError(errors.New("script must be a file under the skill's scripts/ directory")), nil
				}
				body, _, err := readAgentSkillFile(args.Skill, args.Script)
				if err != nil {
					return toolError(err), nil
				}
				src = body
			}
			if strings.TrimSpace(src) == "" {
				return toolError(errors.New("run_script needs skill + script or code")), nil
			}
			host := make(map[string]scriptHostFunc, len(defs))
			for _, def := range defs {
				if def.script == "" {
					continue
				}
				op := def.op
				host[def.script] = func(hctx context.Context, raw json.RawMessage) (any, error) {
					out, err := op(hctx, call.ID, "run_script", raw)
					if err != nil {
						return nil, err
					}
					return r.elide(out)
				}
			}
			res, err := runAgentScript(ctx, src, args.Args, host, scriptRunOptions{})
			if err != nil {
				return toolError(fmt.Errorf("script failed: %w", err)), nil
			}
			elided, err := r.elide(res)
			return toolResult(elided, err), nil
		},
	})
	return tools
}

func readSkillTool(_ context.Context, call reactagent.ToolCall, _ reactagent.ToolUpdateEmitter) (reactagent.ToolResult, error) {
	var args struct{ Name, File string }
	if err := reactagent.ParseToolArgs(call.Arguments, &args); err != nil {
		return toolError(err), nil
	}
	body, sk, err := readAgentSkillFile(args.Name, args.File)
	if err != nil {
		return toolError(err), nil
	}
	if len(sk.Files) > 1 {
		body += "\n\n---\nFiles of skill " + sk.Name + ": " + strings.Join(sk.Files, ", ")
	}
	return reactagent.ToolResult{Content: body}, nil
}

// toolResult turns an op result into the tool observation; errors go back to the model.
func toolResult(v any, err error) reactagent.ToolResult {
	if err != nil {
		return toolError(err)
	}
	out, err := marshalJSON(v)
	if err != nil {
		return toolError(err)
	}
	return reactagent.ToolResult{Content: out}
}

func toolError(err error) reactagent.ToolResult {
	return reactagent.ToolResult{Content: err.Error(), IsError: true}
}

// marshalJSON encodes without HTML escaping, so expressions such as `C3 > 60` reach the model verbatim.
func marshalJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

// ---------------------------------------------------------------------------------------------
// Template operations
// ---------------------------------------------------------------------------------------------

var errNoTemplate = errors.New("no template is open; create one with template_write (or start from marketplace_get)")

func (r *agentRun) current() *schema.Template {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.tpl
}

func (r *agentRun) opRead(_ context.Context, _, _ string, raw json.RawMessage) (any, error) {
	tpl := r.current()
	if tpl == nil {
		return nil, errNoTemplate
	}
	var opts aitpl.ViewOptions
	if err := parseArgs(raw, &opts); err != nil {
		return nil, err
	}
	elided, err := r.elideTemplate(tpl)
	if err != nil {
		return nil, err
	}
	view, err := aitpl.View(elided, opts)
	if err != nil {
		return nil, err
	}
	if r.selection != nil && len(r.selection.Cells)+len(r.selection.Elements) > 0 {
		view["selection"] = r.selection
	}
	return view, nil
}

func (r *agentRun) opWrite(ctx context.Context, callID, tool string, raw json.RawMessage) (any, error) {
	var args struct {
		Template  json.RawMessage `json:"template"`
		StepLabel string          `json:"stepLabel"`
	}
	if err := parseArgs(raw, &args); err != nil {
		return nil, err
	}
	body := bytes.TrimSpace(args.Template)
	if len(body) > 0 && body[0] == '"' { // a template sent as a JSON string
		var s string
		if err := json.Unmarshal(body, &s); err != nil {
			return nil, fmt.Errorf("template: %w", err)
		}
		body = []byte(s)
	}
	if len(body) == 0 || bytes.Equal(body, []byte("null")) {
		return nil, errors.New("template_write needs the complete template object in `template`")
	}
	body, err := r.substituteImageRefs(body)
	if err != nil {
		return nil, err
	}
	tpl, err := schema.Parse(body)
	if err != nil {
		return nil, err
	}
	rep, note := r.runCheck(ctx, tpl, nil)
	label := args.StepLabel
	if label == "" {
		label = fmt.Sprintf("写入模板「%s」", tpl.Name)
	}
	step, err := r.commit(callID, tool, label, tpl, rep)
	if err != nil {
		return nil, err
	}
	return withNote(map[string]any{"templateStep": step, "stepLabel": label, "check": rep}, note), nil
}

func (r *agentRun) opEdit(ctx context.Context, callID, tool string, raw json.RawMessage) (any, error) {
	var args struct {
		Ops       []json.RawMessage `json:"ops"`
		StepLabel string            `json:"stepLabel"`
	}
	if err := parseArgs(raw, &args); err != nil {
		return nil, err
	}
	if len(args.Ops) == 0 {
		return nil, errors.New("template_edit needs a non-empty ops array")
	}
	tpl := r.current()
	if tpl == nil {
		return nil, errNoTemplate
	}
	for i, op := range args.Ops {
		sub, err := r.substituteImageRefs(op)
		if err != nil {
			return nil, err
		}
		args.Ops[i] = sub
	}
	next, edit, err := aitpl.Apply(tpl, args.Ops)
	if err != nil {
		return nil, err
	}
	rep, note := r.runCheck(ctx, next, nil)
	label := args.StepLabel
	if label == "" {
		label = fmt.Sprintf("修改模板（%d 项操作）", len(args.Ops))
	}
	step, err := r.commit(callID, tool, label, next, rep)
	if err != nil {
		return nil, err
	}
	return withNote(map[string]any{"templateStep": step, "stepLabel": label, "edit": edit, "check": rep}, note), nil
}

// commit makes tpl the working template and shows it in the user's editor. A change that breaks a
// renderable template is refused, so the editor never receives a template it cannot render.
func (r *agentRun) commit(callID, tool, label string, tpl *schema.Template, rep *aitpl.Report) (int, error) {
	r.mu.Lock()
	if !rep.Valid && (r.tpl == nil || r.valid) {
		r.mu.Unlock()
		msg := "not applied: the result does not render, the working template is unchanged. Check report: "
		if out, err := marshalJSON(rep); err == nil {
			msg += out
		}
		return 0, errors.New(msg)
	}
	r.tpl, r.report, r.valid = tpl, rep, rep.Valid
	r.changed, r.checked = true, false
	r.stepSeq++
	step := r.stepSeq
	r.mu.Unlock()

	r.emit("ai.template_step", map[string]any{
		"stepIndex":  step,
		"turn":       r.turn.current(),
		"toolCallId": callID,
		"tool":       tool,
		"stageLabel": truncateRunes(label, 80),
		"template":   tpl,
		"check":      summarizeCheck(rep),
	})
	return step, nil
}

func (r *agentRun) opCheck(ctx context.Context, callID, tool string, raw json.RawMessage) (any, error) {
	var args struct {
		Params map[string]any `json:"params"`
		Page   int            `json:"page"`
	}
	if err := parseArgs(raw, &args); err != nil {
		return nil, err
	}
	tpl := r.current()
	if tpl == nil {
		return nil, errNoTemplate
	}
	rep, note := r.runCheck(ctx, tpl, args.Params)
	r.mu.Lock()
	if r.tpl == tpl {
		r.checked = true
		if args.Params == nil {
			r.report = rep
		}
	}
	r.mu.Unlock()
	r.emitVerify(callID, tool, rep)

	out := map[string]any{}
	raw2, _ := json.Marshal(rep)
	_ = json.Unmarshal(raw2, &out)
	if args.Page > 0 {
		if rep.Doc == nil || args.Page > len(rep.Doc.Pages) {
			return nil, fmt.Errorf("page %d does not exist (the template renders %d page(s))", args.Page, rep.Pages)
		}
		out["page"] = args.Page
		out["pageText"] = pageText(&rep.Doc.Pages[args.Page-1])
	}
	return withNote(out, note), nil
}

// runCheck checks tpl with the rows of its pull datasets (at most checkRowLimit each) or, when they
// cannot be fetched, with sample data; note explains a fallback.
func (r *agentRun) runCheck(ctx context.Context, tpl *schema.Template, params map[string]any) (*aitpl.Report, string) {
	in := aitpl.CheckInput{Params: params, Fonts: r.fonts}
	var note string
	if r.deps.ResolveDatasets != nil && hasPullDatasets(tpl) {
		data, err := r.deps.ResolveDatasets(ctx, tpl, params)
		if err != nil {
			note = "datasets could not be queried, checked with sample data instead: " + err.Error()
		} else {
			for name, rows := range data {
				if len(rows) > checkRowLimit {
					data[name] = rows[:checkRowLimit]
				}
			}
			in.Datasets = data
		}
	}
	return aitpl.Check(tpl, in), note
}

func hasPullDatasets(tpl *schema.Template) bool {
	for _, ds := range tpl.Datasets {
		if ds.Type != "push" && ds.DatasourceID != "" {
			return true
		}
	}
	return false
}

func withNote(out map[string]any, note string) map[string]any {
	if note != "" {
		out["datasetNote"] = note
	}
	return out
}

// pageText lists the text of a rendered page with its box in mm (reading order).
func pageText(p *layout.LayoutPage) []map[string]any {
	var out []map[string]any
	for _, op := range p.Ops {
		if op.Kind != layout.OpText || len(op.Lines) == 0 {
			continue
		}
		lines := make([]string, len(op.Lines))
		for i, l := range op.Lines {
			lines[i] = l.Text
		}
		text := strings.TrimSpace(strings.Join(lines, "\n"))
		if text == "" {
			continue
		}
		if len(out) == pageTextMaxItems {
			out = append(out, map[string]any{"text": "…(more text omitted)"})
			break
		}
		out = append(out, map[string]any{"xMm": round2(op.X), "yMm": round2(op.Y), "wMm": round2(op.W), "hMm": round2(op.H), "text": text})
	}
	return out
}

func (r *agentRun) previewTool(ctx context.Context, call reactagent.ToolCall, _ reactagent.ToolUpdateEmitter) (reactagent.ToolResult, error) {
	var args struct {
		Page   int            `json:"page"`
		Params map[string]any `json:"params"`
	}
	if err := parseArgs(call.Arguments, &args); err != nil {
		return toolError(err), nil
	}
	tpl := r.current()
	if tpl == nil {
		return toolError(errNoTemplate), nil
	}
	rep, _ := r.runCheck(ctx, tpl, args.Params)
	if rep.Doc == nil || len(rep.Doc.Pages) == 0 {
		return toolError(errors.New("the template does not render; run template_check to see why")), nil
	}
	page := max(args.Page, 1)
	if page > len(rep.Doc.Pages) {
		return toolError(fmt.Errorf("page %d does not exist (the template renders %d page(s))", page, len(rep.Doc.Pages))), nil
	}
	p := &rep.Doc.Pages[page-1]
	png, err := raster.RenderPagePNG(p, raster.Options{Fonts: r.fonts, ResolveAsset: r.deps.ResolveAsset, PrintBackground: true})
	if err != nil {
		return toolError(fmt.Errorf("could not render the page: %w", err)), nil
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	r.emit("ai.preview", map[string]any{"toolCallId": call.ID, "page": page, "dataUrl": dataURL})
	res := toolResult(map[string]any{
		"image": "attached: the rendered page", "page": page, "pages": len(rep.Doc.Pages),
		"widthMm": p.WidthMm, "heightMm": p.HeightMm,
	}, nil)
	res.ImageURLs = []string{dataURL}
	return res, nil
}

// References the model writes instead of image bytes: "attachment:N" is the user's N-th attached
// image, "embedded:N" an image data URI the run's tool output replaced by that token.
var imageRefRe = regexp.MustCompile(`^(attachment|embedded):([0-9]+)$`)

// minEmbeddedLen: shorter data URIs stay inline (they cost no more than a token).
const minEmbeddedLen = 64

// substituteImageRefs replaces "attachment:N" and "embedded:N" string values by their images.
func (r *agentRun) substituteImageRefs(raw json.RawMessage) (json.RawMessage, error) {
	if !bytes.Contains(raw, []byte(`"attachment:`)) && !bytes.Contains(raw, []byte(`"embedded:`)) {
		return raw, nil
	}
	v, err := mapJSONStrings(raw, r.resolveImageRef)
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

func (r *agentRun) resolveImageRef(s string) (string, error) {
	m := imageRefRe.FindStringSubmatch(s)
	if m == nil {
		return s, nil
	}
	n, _ := strconv.Atoi(m[2])
	if m[1] == "attachment" {
		if n < 1 || n > len(r.images) {
			return "", fmt.Errorf("%s does not exist: the user attached %d image(s)", s, len(r.images))
		}
		return r.images[n-1], nil
	}
	r.embedMu.Lock()
	defer r.embedMu.Unlock()
	if n < 1 || n > len(r.embedded) {
		return "", fmt.Errorf("%s is unknown: copy embedded:N tokens exactly as the tools returned them", s)
	}
	return r.embedded[n-1], nil
}

// embedToken replaces an embedded image data URI by its stable "embedded:N" token.
func (r *agentRun) embedToken(s string) (string, error) {
	if len(s) <= minEmbeddedLen || !strings.EqualFold(s[:5], "data:") {
		return s, nil
	}
	r.embedMu.Lock()
	defer r.embedMu.Unlock()
	n, ok := r.embeddedIdx[s]
	if !ok {
		if r.embeddedIdx == nil {
			r.embeddedIdx = map[string]int{}
		}
		r.embedded = append(r.embedded, s)
		n = len(r.embedded)
		r.embeddedIdx[s] = n
	}
	return "embedded:" + strconv.Itoa(n), nil
}

// hasDataURI cheaply rules out JSON without embedded data URIs.
func hasDataURI(raw []byte) bool {
	return bytes.Contains(raw, []byte(`"data:`)) || bytes.Contains(raw, []byte(`"DATA:`)) || bytes.Contains(raw, []byte(`"Data:`))
}

// elide replaces embedded data URIs in a tool result by tokens the model can pass back.
func (r *agentRun) elide(v any) (any, error) {
	raw, err := marshalJSON(v)
	if err != nil || !hasDataURI([]byte(raw)) {
		return v, err
	}
	return mapJSONStrings([]byte(raw), r.embedToken)
}

// elideTemplate is tpl with its embedded data URIs replaced by tokens.
func (r *agentRun) elideTemplate(tpl *schema.Template) (*schema.Template, error) {
	raw, err := json.Marshal(tpl)
	if err != nil || !hasDataURI(raw) {
		return tpl, err
	}
	v, err := mapJSONStrings(raw, r.embedToken)
	if err != nil {
		return nil, err
	}
	raw, err = json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return schema.Parse(raw)
}

// mapJSONStrings decodes raw and replaces every string value s by fn(s).
func mapJSONStrings(raw []byte, fn func(string) (string, error)) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var walk func(any) (any, error)
	walk = func(x any) (any, error) {
		switch t := x.(type) {
		case map[string]any:
			for k, val := range t {
				nv, err := walk(val)
				if err != nil {
					return nil, err
				}
				t[k] = nv
			}
		case []any:
			for i, val := range t {
				nv, err := walk(val)
				if err != nil {
					return nil, err
				}
				t[i] = nv
			}
		case string:
			return fn(t)
		}
		return x, nil
	}
	return walk(v)
}

// ---------------------------------------------------------------------------------------------
// Formulas, fonts, paper
// ---------------------------------------------------------------------------------------------

func (r *agentRun) opFormula(_ context.Context, _, _ string, raw json.RawMessage) (any, error) {
	var args struct {
		Expr    string         `json:"expr"`
		Row     map[string]any `json:"row"`
		Params  map[string]any `json:"params"`
		Dataset string         `json:"dataset"`
	}
	if err := parseArgs(raw, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.Expr) == "" {
		return nil, errors.New("formula_eval needs expr")
	}
	return evalFormula(r.current(), args.Expr, args.Row, args.Params, args.Dataset)
}

// evalFormula evaluates src with the template's params and sample datasets.
func evalFormula(tpl *schema.Template, src string, row, params map[string]any, dataset string) (map[string]any, error) {
	allParams := map[string]any{}
	datasets := map[string][]map[string]any{}
	if tpl != nil {
		for _, p := range tpl.Parameters {
			if p.DefaultValue != nil {
				allParams[p.Name] = p.DefaultValue
			}
		}
		for _, ds := range tpl.Datasets {
			datasets[ds.Name] = ds.SampleData
		}
	}
	for k, v := range params {
		allParams[k] = v
	}
	if dataset != "" {
		rows, ok := datasets[dataset]
		if !ok {
			return nil, fmt.Errorf("the working template has no dataset %q", dataset)
		}
		if row == nil && len(rows) > 0 {
			row = rows[0]
		}
	}
	dc := grid.NewDataContext(allParams, datasets)
	vars := map[string]expr.Value{"__page_num": expr.IntVal(1), "__total_pages": expr.IntVal(1), "__row_num": expr.IntVal(1)}
	for n, v := range dc.Params {
		vars[n] = v
	}
	for n, rows := range dc.Datasets {
		list := make([]expr.Value, len(rows))
		for i, rw := range rows {
			list[i] = expr.MapVal(rw)
		}
		vars[n] = expr.ListVal(list)
	}
	for k, v := range row {
		vars[k] = expr.FromAny(v)
	}
	env := &expr.Env{Vars: vars}
	trimmed := strings.TrimSpace(src)
	if !strings.HasPrefix(trimmed, "=") && strings.Contains(trimmed, "${") {
		text, err := expr.Interpolate(trimmed, env)
		if err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		return map[string]any{"ok": true, "kind": "text", "text": text}, nil
	}
	node, err := expr.Parse(trimmed)
	if err != nil {
		return map[string]any{"ok": false, "stage": "parse", "error": err.Error()}, nil
	}
	v, err := expr.EvalNode(node, env)
	if err != nil {
		return map[string]any{"ok": false, "stage": "eval", "error": err.Error()}, nil
	}
	return map[string]any{"ok": true, "kind": valueKind(v), "value": valueJSON(v), "text": v.AsString()}, nil
}

func valueKind(v expr.Value) string {
	switch v.Kind {
	case expr.KindBool:
		return "bool"
	case expr.KindDecimal:
		return "number"
	case expr.KindString:
		return "string"
	case expr.KindTime:
		return "time"
	case expr.KindList:
		return "list"
	case expr.KindMap:
		return "map"
	}
	return "null"
}

func valueJSON(v expr.Value) any {
	switch v.Kind {
	case expr.KindBool:
		return v.Bool
	case expr.KindDecimal:
		return json.Number(v.Dec.String())
	case expr.KindString:
		return v.Str
	case expr.KindTime:
		return v.Time.Format(time.RFC3339)
	case expr.KindList:
		out := make([]any, len(v.List))
		for i, e := range v.List {
			out[i] = valueJSON(e)
		}
		return out
	case expr.KindMap:
		out := make(map[string]any, len(v.Map))
		for k, e := range v.Map {
			out[k] = valueJSON(e)
		}
		return out
	}
	return nil
}

func (r *agentRun) opMeasure(_ context.Context, _, _ string, raw json.RawMessage) (any, error) {
	var args struct {
		Text       string  `json:"text"`
		FontFamily string  `json:"fontFamily"`
		FontSizePt float64 `json:"fontSizePt"`
	}
	if err := parseArgs(raw, &args); err != nil {
		return nil, err
	}
	if args.FontSizePt <= 0 {
		return nil, errors.New("measure needs fontSizePt > 0")
	}
	fe := r.fonts.Get(args.FontFamily)
	w := 0.0
	for _, line := range strings.Split(args.Text, "\n") {
		w = max(w, fe.MeasureStringMm(line, args.FontSizePt))
	}
	return map[string]any{"widthMm": round2(w)}, nil
}

func (r *agentRun) opPaper(_ context.Context, _, _ string, raw json.RawMessage) (any, error) {
	var args struct {
		Preset      string `json:"preset"`
		Orientation string `json:"orientation"`
	}
	if err := parseArgs(raw, &args); err != nil {
		return nil, err
	}
	w, h, continuous, ok := schema.PaperDimensions(schema.PaperPreset(strings.ToUpper(strings.TrimSpace(args.Preset))))
	if !ok {
		return nil, fmt.Errorf("unknown paper preset %q; presets: A4, A5, A3, DOT_241_2, DOT_241_3, THERMAL_80, THERMAL_58, LABEL_100_150, INVOICE_VAT", args.Preset)
	}
	if args.Orientation == "landscape" && w < h {
		w, h = h, w
	}
	return map[string]any{"widthMm": w, "heightMm": h, "continuous": continuous}, nil
}

// ---------------------------------------------------------------------------------------------
// Datasources
// ---------------------------------------------------------------------------------------------

func (r *agentRun) opDatasourceList(ctx context.Context, _, _ string, _ json.RawMessage) (any, error) {
	list, err := r.deps.Datasources.List(ctx)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []DatasourceInfo{}
	}
	return map[string]any{"datasources": list}, nil
}

func (r *agentRun) datasource(ctx context.Context, id string) (DatasourceInfo, error) {
	list, err := r.deps.Datasources.List(ctx)
	if err != nil {
		return DatasourceInfo{}, err
	}
	for _, d := range list {
		if d.ID == id {
			return d, nil
		}
	}
	return DatasourceInfo{}, fmt.Errorf("unknown datasource %q; use datasource_list", id)
}

func (r *agentRun) opDatasourceSchema(ctx context.Context, _, _ string, raw json.RawMessage) (any, error) {
	var args struct {
		DatasourceID string   `json:"datasourceId"`
		Tables       []string `json:"tables"`
	}
	if err := parseArgs(raw, &args); err != nil {
		return nil, err
	}
	ds, err := r.datasource(ctx, args.DatasourceID)
	if err != nil {
		return nil, err
	}
	info, err := r.deps.Datasources.Schema(ctx, ds.ID)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, t := range args.Tables {
		want[strings.ToLower(strings.TrimSpace(t))] = true
	}
	tables := []map[string]any{}
	for _, t := range info.Tables {
		if len(want) > 0 && !want[strings.ToLower(t.Name)] {
			continue
		}
		cols := make([]map[string]string, len(t.Columns))
		for i, c := range t.Columns {
			cols[i] = map[string]string{"name": c.Name, "type": c.Type}
		}
		tables = append(tables, map[string]any{"name": t.Name, "columns": cols})
	}
	return map[string]any{"datasource": ds, "tables": tables}, nil
}

func (r *agentRun) opDatasourceQuery(ctx context.Context, _, _ string, raw json.RawMessage) (any, error) {
	var args struct {
		DatasourceID string `json:"datasourceId"`
		SQL          string `json:"sql"`
		Limit        int    `json:"limit"`
	}
	if err := parseArgs(raw, &args); err != nil {
		return nil, err
	}
	ds, err := r.datasource(ctx, args.DatasourceID)
	if err != nil {
		return nil, err
	}
	if err := validateReadOnly(ds.Type, args.SQL); err != nil {
		return nil, err
	}
	limit := args.Limit
	if limit <= 0 {
		limit = queryDefaultLimit
	}
	limit = min(limit, queryMaxLimit)
	rows, err := r.deps.Datasources.Query(ctx, ds.ID, args.SQL, limit)
	if err != nil {
		return nil, err
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return map[string]any{"rowCount": len(rows), "rows": rows}, nil
}

// validateReadOnly enforces the read-only SQL sandbox for query-backed datasources (HTTP and CSV
// datasources ignore the query).
func validateReadOnly(dsType, query string) error {
	switch t := strings.ToLower(dsType); t {
	case "http", "csv":
		return nil
	case datasource.DialectSQLite, datasource.DialectMySQL, datasource.DialectPostgres:
		return datasource.ValidateReadOnlySQLFor(t, query)
	default:
		return datasource.ValidateReadOnlySQL(query)
	}
}

// ---------------------------------------------------------------------------------------------
// Marketplace
// ---------------------------------------------------------------------------------------------

func (r *agentRun) opMarketSearch(_ context.Context, _, _ string, raw json.RawMessage) (any, error) {
	var args struct{ Query, Mode, Industry string }
	if err := parseArgs(raw, &args); err != nil {
		return nil, err
	}
	items, cats := marketplace.List(args.Industry, args.Mode, "", args.Query)
	out := make([]map[string]any, 0, min(len(items), marketplaceMaxResult))
	for _, it := range items {
		if len(out) == marketplaceMaxResult {
			break
		}
		out = append(out, map[string]any{
			"id": it.ID, "name": it.Name, "industry": it.Category, "mode": it.Mode,
			"paper": it.SizeLabel, "description": it.Description, "tags": it.Tags,
		})
	}
	return map[string]any{"count": len(items), "templates": out, "industries": cats}, nil
}

func (r *agentRun) opMarketGet(_ context.Context, _, _ string, raw json.RawMessage) (any, error) {
	var args struct{ ID string }
	if err := parseArgs(raw, &args); err != nil {
		return nil, err
	}
	it, ok := marketplace.Get(strings.TrimSpace(args.ID))
	if !ok {
		return nil, fmt.Errorf("unknown marketplace template %q; use marketplace_search", args.ID)
	}
	return map[string]any{"id": it.ID, "name": it.Name, "industry": it.Category, "description": it.Description, "template": it.Template}, nil
}

// ---------------------------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------------------------

// parseArgs decodes tool arguments; absent arguments leave dst zero.
func parseArgs(raw json.RawMessage, dst any) error {
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return nil
	}
	if err := reactagent.ParseToolArgs(raw, dst); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

func round2(v float64) float64 {
	return float64(int64(v*100+copySign(0.5, v))) / 100
}

func copySign(a, b float64) float64 {
	if b < 0 {
		return -a
	}
	return a
}

func objectSchema(props map[string]any, required ...string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func stringArraySchema(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

func enumString(values ...string) map[string]any {
	return map[string]any{"type": "string", "enum": values}
}

// ---------------------------------------------------------------------------------------------
// Tool call streaming previews
// ---------------------------------------------------------------------------------------------

var streamingLabelRe = regexp.MustCompile(`"(?:stepLabel|name|script|op|ref|id)"\s*:\s*"([^"\\]{1,48})"`)

// toolStreamTracker turns streamed tool-call arguments into short throttled previews.
type toolStreamTracker struct {
	mu       sync.Mutex
	bufByID  map[string]*strings.Builder
	lastEmit map[string]time.Time
}

func newToolStreamTracker() *toolStreamTracker {
	return &toolStreamTracker{bufByID: map[string]*strings.Builder{}, lastEmit: map[string]time.Time{}}
}

func (tr *toolStreamTracker) appendAndSummarize(callID, delta string) (string, bool) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	key := callID
	if key == "" {
		key = "_default"
	}
	b, ok := tr.bufByID[key]
	if !ok {
		b = &strings.Builder{}
		tr.bufByID[key] = b
	}
	if b.Len() < 32768 {
		b.WriteString(delta)
	}
	now := time.Now()
	if last, exists := tr.lastEmit[key]; exists && now.Sub(last) < 160*time.Millisecond {
		return "", false
	}
	matches := streamingLabelRe.FindAllStringSubmatch(b.String(), -1)
	var seen []string
	dedup := map[string]bool{}
	for i := len(matches) - 1; i >= 0 && len(seen) < 4; i-- {
		val := strings.TrimSpace(matches[i][1])
		if val == "" || dedup[val] {
			continue
		}
		dedup[val] = true
		seen = append([]string{val}, seen...)
	}
	if len(seen) == 0 {
		return "", false
	}
	tr.lastEmit[key] = now
	return strings.Join(seen, " · "), true
}

func (tr *toolStreamTracker) clear(callID string) {
	tr.mu.Lock()
	delete(tr.bufByID, callID)
	delete(tr.lastEmit, callID)
	tr.mu.Unlock()
}
