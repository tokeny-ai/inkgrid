package schema

import (
	"fmt"
	"strings"
)

type FieldIssue struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

type ValidationError struct {
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Issues  []FieldIssue `json:"issues,omitempty"`
}

func (e *ValidationError) Error() string {
	if len(e.Issues) == 0 {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	var sb strings.Builder
	sb.WriteString(e.Code)
	sb.WriteString(": ")
	sb.WriteString(e.Message)
	for _, is := range e.Issues {
		sb.WriteString(fmt.Sprintf(" [%s: %s]", is.Path, is.Message))
	}
	return sb.String()
}

// Validate enforces all D01 structural, geometric, and reference invariants.
func Validate(t *Template) error {
	if t == nil {
		return &ValidationError{Code: "inkgrid.schema.validation_failed", Message: "模板不能为空"}
	}
	t.Normalize()
	var issues []FieldIssue

	if t.SchemaVersion != CurrentSchemaVersion {
		issues = append(issues, FieldIssue{
			Path:    "$.schemaVersion",
			Message: fmt.Sprintf("不支持的 schemaVersion %q，当前仅支持 %q", t.SchemaVersion, CurrentSchemaVersion),
		})
	}
	if t.Mode != ModeGrid && t.Mode != ModeForm {
		issues = append(issues, FieldIssue{
			Path:    "$.mode",
			Message: fmt.Sprintf("mode 必须为 grid 或 form，收到 %q", t.Mode),
		})
	}

	// Page setup validation
	ps := t.PageSetup
	if ps.WidthMm < 10 || ps.WidthMm > 2000 {
		issues = append(issues, FieldIssue{Path: "$.pageSetup.widthMm", Message: "纸张宽度必须在 10mm - 2000mm 之间"})
	}
	if ps.HeightMm < 10 || ps.HeightMm > 2000 {
		issues = append(issues, FieldIssue{Path: "$.pageSetup.heightMm", Message: "纸张高度必须在 10mm - 2000mm 之间"})
	}
	if ps.Margins.Left+ps.Margins.Right >= ps.WidthMm {
		issues = append(issues, FieldIssue{Path: "$.pageSetup.margins", Message: "左右边距之和不得超过纸张宽度"})
	}
	if !ps.Continuous && ps.Margins.Top+ps.Margins.Bottom >= ps.HeightMm {
		issues = append(issues, FieldIssue{Path: "$.pageSetup.margins", Message: "上下边距之和不得超过纸张高度"})
	}
	if ps.Margins.Top < 0 || ps.Margins.Right < 0 || ps.Margins.Bottom < 0 || ps.Margins.Left < 0 {
		issues = append(issues, FieldIssue{Path: "$.pageSetup.margins", Message: "页边距不能为负数"})
	}

	switch t.Mode {
	case ModeGrid:
		if t.Grid == nil {
			issues = append(issues, FieldIssue{Path: "$.grid", Message: "grid 模式下 $.grid 不能为空"})
		} else {
			issues = append(issues, validateGrid(t.Grid)...)
		}
	case ModeForm:
		if t.Form == nil {
			issues = append(issues, FieldIssue{Path: "$.form", Message: "form 模式下 $.form 不能为空"})
		} else {
			issues = append(issues, validateForm(t.Form)...)
		}
	}

	if len(issues) > 0 {
		return &ValidationError{
			Code:    "inkgrid.schema.validation_failed",
			Message: fmt.Sprintf("模板校验发现 %d 处问题", len(issues)),
			Issues:  issues,
		}
	}
	return nil
}

func validateGrid(g *GridDef) []FieldIssue {
	var issues []FieldIssue
	if len(g.Columns) == 0 {
		issues = append(issues, FieldIssue{Path: "$.grid.columns", Message: "至少需要 1 列"})
	}
	if len(g.Rows) == 0 {
		issues = append(issues, FieldIssue{Path: "$.grid.rows", Message: "至少需要 1 行"})
	}
	if len(g.Columns) == 0 || len(g.Rows) == 0 {
		return issues
	}

	starts := make(map[[2]int]*GridCellDef, len(g.Cells))
	for i := range g.Cells {
		starts[[2]int{g.Cells[i].Row, g.Cells[i].Col}] = &g.Cells[i]
	}
	// parentIssue reports a leftParent/topParent that is not "auto"/"none" and not the A1 of an existing cell.
	parentIssue := func(ref string) string {
		if ref == "auto" || ref == "none" {
			return ""
		}
		pr, pc, ok := ParseA1(ref)
		if !ok || pr >= len(g.Rows) || pc >= len(g.Columns) {
			return fmt.Sprintf("无效父格引用 %q", ref)
		}
		if starts[[2]int{pr, pc}] == nil {
			return fmt.Sprintf("父格 %s 处没有单元格", ref)
		}
		return ""
	}

	occupied := make(map[[2]int]string)
	for i, c := range g.Cells {
		p := fmt.Sprintf("$.grid.cells[%d]", i)
		if c.Row < 0 || c.Col < 0 || c.Row+c.RowSpan > len(g.Rows) || c.Col+c.ColSpan > len(g.Columns) {
			issues = append(issues, FieldIssue{
				Path:    p,
				Message: fmt.Sprintf("单元格 (%d,%d) span(%d,%d) 越界（表大小 %dx%d）", c.Row, c.Col, c.RowSpan, c.ColSpan, len(g.Rows), len(g.Columns)),
			})
			continue
		}
		coord := CoordToA1(c.Row, c.Col)
		for rr := c.Row; rr < c.Row+c.RowSpan; rr++ {
			for cc := c.Col; cc < c.Col+c.ColSpan; cc++ {
				key := [2]int{rr, cc}
				if prev, exists := occupied[key]; exists {
					issues = append(issues, FieldIssue{
						Path:    p,
						Message: fmt.Sprintf("单元格 %s 与 %s 合并区域重叠于 (%d,%d)", coord, prev, rr, cc),
					})
				} else {
					occupied[key] = coord
				}
			}
		}
		if msg := parentIssue(c.LeftParent); msg != "" {
			issues = append(issues, FieldIssue{Path: p + ".leftParent", Message: msg})
		}
		if msg := parentIssue(c.TopParent); msg != "" {
			issues = append(issues, FieldIssue{Path: p + ".topParent", Message: msg})
		}
		switch c.Kind {
		case CellText, CellField, CellFormula, CellDiagonal, CellImage, CellBarcode, CellQRCode, CellChart:
		default:
			issues = append(issues, FieldIssue{Path: p + ".kind", Message: fmt.Sprintf("不支持的单元格类型 %q", c.Kind)})
		}
		switch c.Expand {
		case ExpandNone, ExpandDown, ExpandRight:
		default:
			issues = append(issues, FieldIssue{Path: p + ".expand", Message: fmt.Sprintf("expand 必须为 none/down/right，收到 %q", c.Expand)})
		}
		if c.Kind == CellDiagonal && (c.Diagonal == nil || len(c.Diagonal.Titles) < 2 || len(c.Diagonal.Titles) > 3) {
			issues = append(issues, FieldIssue{Path: p + ".diagonal", Message: "斜线表头 titles 必须为 2 或 3 项"})
		}
		if c.Kind == CellField && (c.Binding == nil || c.Binding.Dataset == "" || c.Binding.Field == "") {
			issues = append(issues, FieldIssue{Path: p + ".binding", Message: "field 单元格必须指定 dataset 与 field"})
		}
		if b := c.Binding; b != nil {
			switch b.Mode {
			case "", "list", "group", "summary":
			default:
				issues = append(issues, FieldIssue{Path: p + ".binding.mode", Message: fmt.Sprintf("mode 必须为 list/group/summary，收到 %q", b.Mode)})
			}
			switch strings.ToLower(b.SummaryOp) {
			case "", "sum", "avg", "count", "min", "max", "first":
			default:
				issues = append(issues, FieldIssue{Path: p + ".binding.summaryOp", Message: fmt.Sprintf("不支持的汇总方式 %q", b.SummaryOp)})
			}
		}
	}
	if ref := g.Pagination.PageBreakAfterGroupCell; ref != "" {
		pr, pc, ok := ParseA1(ref)
		if !ok || starts[[2]int{pr, pc}] == nil || starts[[2]int{pr, pc}].Expand != ExpandDown {
			issues = append(issues, FieldIssue{Path: "$.grid.pagination.pageBreakAfterGroupCell", Message: fmt.Sprintf("%q 必须指向纵向扩展（expand=down）单元格", ref)})
		}
	}
	if g.Pagination.FixedDetailRowsPerPage < 0 {
		issues = append(issues, FieldIssue{Path: "$.grid.pagination.fixedDetailRowsPerPage", Message: "每页固定明细行数不能为负数"})
	}
	return issues
}

func validateForm(f *FormDef) []FieldIssue {
	var issues []FieldIssue
	seen := make(map[string]bool)
	for i, el := range f.Elements {
		p := fmt.Sprintf("$.form.elements[%d]", i)
		if el.ID == "" {
			issues = append(issues, FieldIssue{Path: p + ".id", Message: "元素 id 不能为空"})
		} else if seen[el.ID] {
			issues = append(issues, FieldIssue{Path: p + ".id", Message: fmt.Sprintf("重复的元素 id %q", el.ID)})
		} else {
			seen[el.ID] = true
		}
		switch el.Kind {
		case "text", "line", "rect", "barcode", "qrcode", "image", "table":
		default:
			issues = append(issues, FieldIssue{Path: p + ".kind", Message: fmt.Sprintf("不支持的套打元素类型 %q", el.Kind)})
		}
		if el.Kind == "table" && len(el.Columns) == 0 {
			issues = append(issues, FieldIssue{Path: p + ".columns", Message: "明细表格至少需要 1 列"})
		}
	}
	return issues
}
