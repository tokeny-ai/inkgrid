// Package aitpl is the template toolkit of the AI agent: a compact view of a template, structured
// edits (ops) addressed by A1 references and element ids, and a check that validates, renders with
// sample data and lints the result. It has no LLM dependency; the agent's tools are thin wrappers.
package aitpl

import (
	"encoding/json"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// ViewOptions narrows View for large templates.
type ViewOptions struct {
	// Sections limits the output: any of "meta", "page", "params", "datasets", "styles", "grid",
	// "form". Empty means all.
	Sections []string `json:"sections,omitempty"`
	// Range limits grid cells to an A1 range such as "A1:F20". Empty means all cells.
	Range string `json:"range,omitempty"`
	// IDs limits form elements to these ids. Empty means all elements.
	IDs []string `json:"ids,omitempty"`
}

// View returns a compact, JSON-ready description of the template for the model: page and printable
// area in mm, datasets with their known fields, parameters, style names, grid columns by letter and
// width, rows with band and height, cells keyed by A1 reference (kind, value/formula/binding,
// expand, parents, spans, style), and form elements by id.
//
// Defaults are omitted (text kind, expand none, parents auto); grid cells are grouped by 1-based
// row number; a merged cell shows "merge": "A1:D1"; pagination.blankRowTemplateRow is shown as a
// 1-based row; embedded data URIs are elided. Field names match the template so they can be sent
// back in ops unchanged.
func View(t *schema.Template, opts ViewOptions) (map[string]any, error) {
	return buildView(t, opts)
}

// EditResult reports what an edit changed, in terms the model can act on.
type EditResult struct {
	Applied  int      `json:"applied"`
	Changed  []string `json:"changed,omitempty"`  // A1 refs, element ids, dataset/style/param names
	Warnings []string `json:"warnings,omitempty"` // e.g. a reference rewritten by a row insert
}

// Apply applies ops in order to a copy of t and returns the new template. It fails on the first
// invalid op without changing t; the error names the op index and the problem.
func Apply(t *schema.Template, ops []json.RawMessage) (*schema.Template, *EditResult, error) {
	return applyOps(t, ops)
}

// CheckInput is the data used to render the template for the check.
type CheckInput struct {
	Params   map[string]any
	Datasets map[string][]map[string]any // overrides DatasetDef.SampleData by dataset name
	Fonts    *font.Registry              // nil means font.Default()
}

// Finding is one problem or note from the check.
type Finding struct {
	Severity string   `json:"severity"` // error | warning | info
	Code     string   `json:"code"`     // stable id, e.g. grid.width_overflow, text.overflow
	Message  string   `json:"message"`  // Chinese, actionable
	Refs     []string `json:"refs,omitempty"`
}

// Report is the result of Check.
type Report struct {
	Valid            bool      `json:"valid"`  // schema valid and rendered without error
	Passed           bool      `json:"passed"` // valid and no error/warning findings
	Score            int       `json:"score"`  // 0-100
	Pages            int       `json:"pages"`
	PageWidthMm      float64   `json:"pageWidthMm"`
	PageHeightMm     float64   `json:"pageHeightMm"`
	PrintableWidthMm float64   `json:"printableWidthMm"`
	ContentWidthMm   float64   `json:"contentWidthMm,omitempty"` // grid: sum of column widths
	ExpandedRows     int       `json:"expandedRows,omitempty"`
	ExpandedCols     int       `json:"expandedCols,omitempty"`
	Findings         []Finding `json:"findings"`
	// Doc is the rendered layout (for previews); nil when rendering failed.
	Doc *layout.LayoutDocument `json:"-"`
}

// Check validates t, renders it with in, and lints the template and the rendered pages.
func Check(t *schema.Template, in CheckInput) *Report {
	return runCheck(t, in)
}
