package engine

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/expr"
	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/internal/form"
	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/internal/paginator"
	"github.com/tokeny-ai/inkgrid/internal/render/excel"
	"github.com/tokeny-ai/inkgrid/internal/render/pdf"
	"github.com/tokeny-ai/inkgrid/internal/render/raster"
	"github.com/tokeny-ai/inkgrid/internal/render/svg"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

type RenderInput struct {
	Template        *schema.Template
	Params          map[string]any
	Datasets        map[string][]map[string]any
	PrintOffset     schema.OffsetMm
	PrintBackground *bool
	ResolveAsset    pdf.AssetResolver
	Fonts           *font.Registry
}

type RenderOutput struct {
	Document *layout.LayoutDocument
	Sheet    *grid.ExpandedSheet // populated in grid mode
}

// RenderLayout executes the full stateless pipeline -> LayoutDocument IR (R2).
func RenderLayout(in RenderInput) (*RenderOutput, error) {
	start := time.Now()
	if in.Template == nil {
		return nil, fmt.Errorf("inkgrid.schema.validation_failed: 模板不能为空")
	}
	if err := schema.Validate(in.Template); err != nil {
		return nil, err
	}
	fonts := in.Fonts
	if fonts == nil {
		fonts = font.Default()
	}
	dc := grid.NewDataContext(ApplyParamDefaults(in.Template, in.Params), in.Datasets)

	switch in.Template.Mode {
	case schema.ModeGrid:
		sheet, err := grid.Expand(in.Template, dc)
		if err != nil {
			return nil, err
		}
		doc, err := paginator.PaginateGrid(sheet, paginator.Options{
			PrintOffset: in.PrintOffset,
			Fonts:       fonts,
		})
		if err != nil {
			return nil, err
		}
		doc.Stats.DurationMs = time.Since(start).Milliseconds()
		return &RenderOutput{Document: doc, Sheet: sheet}, nil

	case schema.ModeForm:
		doc, err := form.RenderForm(in.Template, dc, form.Options{
			PrintOffset: in.PrintOffset,
			Fonts:       fonts,
		})
		if err != nil {
			return nil, err
		}
		doc.Stats.DurationMs = time.Since(start).Milliseconds()
		return &RenderOutput{Document: doc}, nil

	default:
		return nil, fmt.Errorf("inkgrid.schema.validation_failed: 不支持的模板模式 %q", in.Template.Mode)
	}
}

// ApplyParamDefaults returns a new map holding params plus, for every declared parameter that is
// absent or nil in params, its defaultValue typed by Parameter.Type as a plain Go scalar usable as
// a SQL argument: "number" -> float64, "boolean" -> bool, everything else (string/enum/date) ->
// string as written. Unparseable number/boolean defaults stay strings. params is never modified;
// tpl and params may be nil.
func ApplyParamDefaults(tpl *schema.Template, params map[string]any) map[string]any {
	out := make(map[string]any, len(params))
	for k, v := range params {
		out[k] = v
	}
	if tpl == nil {
		return out
	}
	for _, p := range tpl.Parameters {
		if p.DefaultValue == nil {
			continue
		}
		if v, ok := out[p.Name]; ok && v != nil {
			continue
		}
		out[p.Name] = typedDefault(p)
	}
	return out
}

func typedDefault(p schema.Parameter) any {
	v := expr.FromAny(p.DefaultValue)
	switch strings.ToLower(p.Type) {
	case "number":
		if d, ok := v.AsDecimal(); ok {
			f, _ := d.Float64()
			return f
		}
	case "boolean":
		switch v.Kind {
		case expr.KindBool:
			return v.Bool
		case expr.KindString:
			if b, err := strconv.ParseBool(strings.TrimSpace(v.Str)); err == nil {
				return b
			}
		}
	}
	return v.AsString()
}

// RenderPDF renders a single template+data directly into a Pure-Go vector PDF.
func RenderPDF(in RenderInput) ([]byte, *layout.LayoutDocument, error) {
	out, err := RenderLayout(in)
	if err != nil {
		return nil, nil, err
	}
	b, err := pdf.Render(out.Document, pdf.Options{
		Fonts:           in.Fonts,
		ResolveAsset:    in.ResolveAsset,
		PrintBackground: in.PrintBackground,
	})
	return b, out.Document, err
}

// RenderBatchPDF renders multiple business records into a single merged vector PDF sharing one CJK font subset.
func RenderBatchPDF(tpl *schema.Template, items []RenderInput, resolveAsset pdf.AssetResolver, fonts *font.Registry) ([]byte, int, error) {
	docs := make([]*layout.LayoutDocument, 0, len(items))
	totalPages := 0
	for _, it := range items {
		it.Template = tpl
		it.ResolveAsset = resolveAsset
		it.Fonts = fonts
		out, err := RenderLayout(it)
		if err != nil {
			return nil, 0, err
		}
		docs = append(docs, out.Document)
		totalPages += len(out.Document.Pages)
	}
	b, err := pdf.RenderBatch(docs, pdf.Options{
		Fonts:        fonts,
		ResolveAsset: resolveAsset,
	})
	return b, totalPages, err
}

// RenderExcel exports a Grid template directly into a native .xlsx workbook.
func RenderExcel(in RenderInput) ([]byte, error) {
	out, err := RenderLayout(in)
	if err != nil {
		return nil, err
	}
	if out.Sheet == nil {
		return nil, fmt.Errorf("inkgrid.render.unsupported_format: 套打(form)模式请导出 PDF 或 SVG，Excel 导出仅适用于网格(grid)报表")
	}
	totalPages := 1
	if out.Document != nil && len(out.Document.Pages) > 0 {
		totalPages = len(out.Document.Pages)
	}
	return excel.RenderWithOptions(out.Sheet, excel.Options{
		Fonts:        in.Fonts,
		ResolveAsset: excel.AssetResolver(in.ResolveAsset),
		TotalPages:   totalPages,
	})
}

// RenderPNG renders either a single 1-indexed page (pageNum > 0) or a vertically stitched HD
// long-image of all pages (pageNum == 0, up to raster.MaxLongImagePages pages) in pure Go.
func RenderPNG(in RenderInput, pageNum int) ([]byte, *layout.LayoutDocument, int, error) {
	out, err := RenderLayout(in)
	if err != nil {
		return nil, nil, 0, err
	}
	pngBytes, pagesRendered, err := raster.RenderDocumentPNG(out.Document, pageNum, raster.Options{
		Fonts:                   in.Fonts,
		ResolveAsset:            raster.AssetResolver(in.ResolveAsset),
		PrintBackgroundOverride: in.PrintBackground,
	})
	return pngBytes, out.Document, pagesRendered, err
}

// RenderSVG renders page 1 (or specified 1-indexed page) to standalone vector SVG.
func RenderSVG(in RenderInput, pageNum int) (string, error) {
	out, err := RenderLayout(in)
	if err != nil {
		return "", err
	}
	if len(out.Document.Pages) == 0 {
		return "", fmt.Errorf("inkgrid.render.empty_document: 无页面输出")
	}
	// pageNum is 1-based; 0 (unset) selects the first page. Anything else outside the document is a
	// caller error, not a silent fallback to page 1.
	idx := pageNum - 1
	if pageNum == 0 {
		idx = 0
	}
	if idx < 0 || idx >= len(out.Document.Pages) {
		return "", fmt.Errorf("inkgrid.render.page_out_of_range: 页码 %d 超出范围（共 %d 页）", pageNum, len(out.Document.Pages))
	}
	return svg.RenderPage(&out.Document.Pages[idx]), nil
}
