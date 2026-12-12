package form

import (
	"fmt"
	"math"
	"sort"

	"github.com/tokeny-ai/inkgrid/internal/expr"
	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/internal/paginator"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

type Options struct {
	PrintOffset schema.OffsetMm
	Fonts       *font.Registry
}

// RenderForm compiles a millimeter-precision Form (套打/面单/小票) template into LayoutDocument (D03 §3.5).
func RenderForm(tpl *schema.Template, dc *grid.DataContext, opts Options) (*layout.LayoutDocument, error) {
	if tpl == nil || tpl.Form == nil {
		return nil, fmt.Errorf("inkgrid.form.invalid_template: 模板缺少 form 定义")
	}
	if opts.Fonts == nil {
		opts.Fonts = font.Default()
	}
	if dc == nil {
		dc = &grid.DataContext{Params: map[string]expr.Value{}, Datasets: map[string][]map[string]expr.Value{}}
	}
	for _, ds := range tpl.Datasets {
		if _, ok := dc.Datasets[ds.Name]; !ok && len(ds.SampleData) > 0 {
			rows := make([]map[string]expr.Value, len(ds.SampleData))
			for i, r := range ds.SampleData {
				m := make(map[string]expr.Value, len(r))
				for k, v := range r {
					m[k] = expr.FromAny(v)
				}
				rows[i] = m
			}
			dc.Datasets[ds.Name] = rows
		}
	}

	ps := tpl.PageSetup
	offX := ps.PrintOffset.X + opts.PrintOffset.X
	offY := ps.PrintOffset.Y + opts.PrintOffset.Y

	baseVars := make(map[string]expr.Value, len(dc.Params)+len(dc.Datasets))
	for k, v := range dc.Params {
		baseVars[k] = v
	}
	for dsName, rows := range dc.Datasets {
		list := make([]expr.Value, len(rows))
		for i, r := range rows {
			list[i] = expr.MapVal(r)
		}
		baseVars[dsName] = expr.ListVal(list)
	}

	// Sort elements stably by zIndex
	elems := append([]schema.FormElement(nil), tpl.Form.Elements...)
	sort.SliceStable(elems, func(i, j int) bool { return elems[i].ZIndex < elems[j].ZIndex })

	// Every paginating table slices its own dataset by its own rows-per-page; the document has as
	// many pages as the longest table needs.
	totalPages := 1
	for i := range elems {
		if el := &elems[i]; el.Kind == "table" && el.OverflowBehavior != "grow" {
			if n := len(dc.Datasets[el.Dataset]); n > 0 {
				per := rowsPerPage(el)
				totalPages = max(totalPages, (n+per-1)/per)
			}
		}
	}

	var watermark *layout.WatermarkOp
	if wm := ps.Watermark; wm != nil && wm.Enabled && wm.Text != "" {
		watermark = paginator.BuildWatermark(wm)
	}

	fontsUsedSet := map[string]bool{}
	if watermark != nil {
		fontsUsedSet[watermark.FontFamily] = true
	}
	var pages []layout.LayoutPage

	for p := range totalPages {
		pageNum := p + 1
		vars := make(map[string]expr.Value, len(baseVars)+2)
		for k, v := range baseVars {
			vars[k] = v
		}
		vars["__page_num"] = expr.IntVal(int64(pageNum))
		vars["__total_pages"] = expr.IntVal(int64(totalPages))
		env := &expr.Env{Vars: vars}

		// Calculate dynamic grow deltaY for thermal receipts (continuous mode)
		growDeltaY := 0.0
		growTriggerY := math.MaxFloat64
		for _, el := range elems {
			if el.Kind == "table" && el.OverflowBehavior == "grow" {
				rows := dc.Datasets[el.Dataset]
				rh := el.RowHeightMm
				if rh <= 0 {
					rh = 5.5
				}
				hh := 0.0
				if el.ShowHeader {
					hh = el.HeaderHeightMm
					if hh <= 0 {
						hh = rh
					}
				}
				actualH := hh + float64(len(rows))*rh
				if actualH > el.HeightMm {
					growDeltaY = actualH - el.HeightMm
					growTriggerY = el.YMm + el.HeightMm - 0.01
				}
			}
		}

		var ops []layout.DrawOp
		maxBottomY := 0.0

		for _, el := range elems {
			// Skip non-repeating elements on subsequent pages
			if pageNum > 1 && el.RepeatOnEveryPage != nil && !*el.RepeatOnEveryPage && el.Kind != "table" {
				continue
			}
			if el.VisibleWhen != "" {
				v, err := expr.Eval(el.VisibleWhen, env)
				if err != nil || !v.AsBool() {
					continue
				}
			}

			ex := layout.Quantize(el.XMm + offX)
			ey := layout.Quantize(el.YMm + offY)
			if growDeltaY > 0 && el.YMm >= growTriggerY {
				ey = layout.Quantize(ey + growDeltaY)
			}
			ew := layout.Quantize(el.WidthMm)
			eh := layout.Quantize(el.HeightMm)

			switch el.Kind {
			case "text":
				txt := interpolate(el.Value, env)
				st := schema.ResolveStyle(tpl.Styles, el.StyleRef, el.Style)
				if st.Format != "" {
					txt = expr.FormatValue(expr.FromAny(txt), st.Format)
				}
				fontsUsedSet[st.FontFamily] = true
				lines, effSize := paginator.FitText(opts.Fonts, st, txt, ew, eh)
				ops = append(ops, boxOps(el.ZIndex, ex, ey, ew, eh, st)...)
				ops = append(ops, textOp(el.ZIndex, ex, ey, ew, eh, st, effSize, lines, el.Rotation))
				if ey+eh > maxBottomY {
					maxBottomY = ey + eh
				}

			case "line":
				lw := el.LineWidthMm
				if lw <= 0 {
					lw = 0.25
				}
				col := el.StrokeColor
				if col == "" {
					col = "#1E293B"
				}
				ls := el.LineStyle
				if ls == "" {
					ls = "solid"
				}
				x2, y2 := ex+ew, ey+eh
				if math.Abs(eh) < 0.05 {
					y2 = ey
				}
				if math.Abs(ew) < 0.05 {
					x2 = ex
				}
				ops = append(ops, layout.DrawOp{
					Kind: layout.OpLine, ZIndex: el.ZIndex,
					X: ex, Y: ey, X2: layout.Quantize(x2), Y2: layout.Quantize(y2),
					StrokeColor: col, StrokeWidth: lw, LineStyle: ls,
				})
				if math.Max(ey, y2) > maxBottomY {
					maxBottomY = math.Max(ey, y2)
				}

			case "rect":
				col := el.StrokeColor
				if col == "" && el.FillColor == "" {
					col = "#334155"
				}
				lw := el.LineWidthMm
				if lw <= 0 && col != "" {
					lw = 0.25
				}
				ops = append(ops, layout.DrawOp{
					Kind: layout.OpRect, ZIndex: el.ZIndex,
					X: ex, Y: ey, W: ew, H: eh,
					FillColor: el.FillColor, StrokeColor: col, StrokeWidth: lw,
					LineStyle: el.LineStyle, Radius: el.BorderRadiusMm,
				})
				if ey+eh > maxBottomY {
					maxBottomY = ey + eh
				}

			case "barcode":
				content, ok := evalTemplate(el.Value, env)
				if !ok {
					ops = append(ops, errorTextOp(opts.Fonts, fontsUsedSet, el.ZIndex, ex, ey, ew, eh))
				} else {
					fmtName := el.BarcodeFormat
					if fmtName == "" {
						fmtName = "code128"
					}
					ops = append(ops, layout.DrawOp{
						Kind: layout.OpBarcode, ZIndex: el.ZIndex,
						X: ex, Y: ey, W: ew, H: eh, Rotation: el.Rotation,
						Format: fmtName, Content: content, ShowText: el.ShowText,
					})
				}
				if ey+eh > maxBottomY {
					maxBottomY = ey + eh
				}

			case "qrcode":
				content, ok := evalTemplate(el.Value, env)
				if !ok {
					ops = append(ops, errorTextOp(opts.Fonts, fontsUsedSet, el.ZIndex, ex, ey, ew, eh))
				} else {
					ops = append(ops, layout.DrawOp{
						Kind: layout.OpQRCode, ZIndex: el.ZIndex,
						X: ex, Y: ey, W: ew, H: eh,
						Content: content, ECLevel: el.ECLevel,
					})
				}
				if ey+eh > maxBottomY {
					maxBottomY = ey + eh
				}

			case "image":
				opVal := el.Opacity
				if opVal <= 0 {
					opVal = 1.0
				}
				ops = append(ops, layout.DrawOp{
					Kind: layout.OpImage, ZIndex: el.ZIndex,
					X: ex, Y: ey, W: ew, H: eh,
					AssetID: el.AssetID, DataURI: el.DataURI,
					Opacity: opVal, Fit: el.Fit,
				})
				if ey+eh > maxBottomY {
					maxBottomY = ey + eh
				}

			case "table":
				perPage := 0
				if el.OverflowBehavior != "grow" {
					perPage = rowsPerPage(&el)
				}
				tOps, bottomY := renderFormTable(&el, tpl, dc, vars, p, perPage, ex, ey, opts.Fonts, fontsUsedSet)
				ops = append(ops, tOps...)
				if bottomY > maxBottomY {
					maxBottomY = bottomY
				}
			}
		}

		var bg *layout.PageBg
		if tpl.Form.Background != nil && (tpl.Form.Background.AssetID != "" || tpl.Form.Background.DataURI != "") {
			b := tpl.Form.Background
			bw := b.WidthMm
			if bw <= 0 {
				bw = ps.WidthMm
			}
			bh := b.HeightMm
			if bh <= 0 {
				bh = ps.HeightMm
			}
			op := b.Opacity
			if op <= 0 {
				op = 0.45
			}
			bg = &layout.PageBg{
				AssetID:         b.AssetID,
				DataURI:         b.DataURI,
				Opacity:         op,
				PrintBackground: b.PrintBackground,
				XMm:             layout.Quantize(b.OffsetXMm),
				YMm:             layout.Quantize(b.OffsetYMm),
				WidthMm:         layout.Quantize(bw),
				HeightMm:        layout.Quantize(bh),
			}
		}

		pageH := ps.HeightMm
		if ps.Continuous {
			pageH = layout.Quantize(maxBottomY + ps.Margins.Bottom + 4)
			if pageH < 40 {
				pageH = 40
			}
		}

		pages = append(pages, layout.LayoutPage{
			PageNumber: pageNum,
			TotalPages: totalPages,
			WidthMm:    layout.Quantize(ps.WidthMm),
			HeightMm:   layout.Quantize(pageH),
			Background: bg,
			Watermark:  watermark,
			Ops:        ops,
		})
	}

	fontsUsed := make([]string, 0, len(fontsUsedSet))
	for f := range fontsUsedSet {
		fontsUsed = append(fontsUsed, f)
	}
	sort.Strings(fontsUsed)
	if len(fontsUsed) == 0 {
		fontsUsed = []string{font.DefaultFontFamily}
	}

	return &layout.LayoutDocument{
		SchemaVersion: schema.CurrentSchemaVersion,
		Title:         tpl.Name,
		Pages:         pages,
		FontsUsed:     fontsUsed,
		Stats: layout.RenderStats{
			TotalPages: len(pages),
		},
	}, nil
}

// rowsPerPage is the number of data rows a paginating table holds per page: maxRowsPerPage, or as
// many rows as fit the table height below its header.
func rowsPerPage(el *schema.FormElement) int {
	if el.MaxRowsPerPage > 0 {
		return el.MaxRowsPerPage
	}
	rh := el.RowHeightMm
	if rh <= 0 {
		rh = 6.5
	}
	hh := 0.0
	if el.ShowHeader {
		hh = el.HeaderHeightMm
		if hh <= 0 {
			hh = rh
		}
	}
	return max(1, int(math.Floor((el.HeightMm-hh)/rh)))
}

// renderFormTable draws the header and the rows of an inline table for page pageIdx. perPage > 0
// slices the dataset (paginate mode, optionally padded with blank rows); 0 draws every row (grow).
func renderFormTable(
	el *schema.FormElement,
	tpl *schema.Template,
	dc *grid.DataContext,
	baseVars map[string]expr.Value,
	pageIdx int,
	perPage int,
	x, y float64,
	fonts *font.Registry,
	fontsUsed map[string]bool,
) ([]layout.DrawOp, float64) {
	var ops []layout.DrawOp
	rows := dc.Datasets[el.Dataset]
	rh := el.RowHeightMm
	if rh <= 0 {
		rh = 6.5
	}
	curY := y

	if el.ShowHeader {
		hh := el.HeaderHeightMm
		if hh <= 0 {
			hh = rh
		}
		hst := schema.ResolveStyle(tpl.Styles, "", el.HeaderStyle)
		if el.HeaderStyle == nil {
			hst.Bold = true
			hst.Align = "center"
			hst.BgColor = "#F1F5F9"
			hst.BorderBottom = &schema.BorderSide{Width: 0.25, Color: "#334155", Style: "solid"}
		}
		fontsUsed[hst.FontFamily] = true
		curX := x
		for _, col := range el.Columns {
			ops = append(ops, boxOps(el.ZIndex, curX, curY, col.WidthMm, hh, hst)...)
			hst.Wrap, hst.ShrinkToFit, hst.Valign = false, true, "middle"
			lines, eff := paginator.FitText(fonts, hst, col.Title, col.WidthMm-1.6, hh-1)
			ops = append(ops, textOp(el.ZIndex+2, curX+0.8, curY+0.5, col.WidthMm-1.6, hh-1, hst, eff, lines, 0))
			curX += col.WidthMm
		}
		curY += hh
	}

	start := 0
	slice := rows
	if perPage > 0 {
		start = min(pageIdx*perPage, len(rows))
		slice = rows[start:min(start+perPage, len(rows))]
	}

	colStyles := make([]schema.ResolvedStyle, len(el.Columns))
	for i, col := range el.Columns {
		colStyles[i] = schema.ResolveStyle(tpl.Styles, "", col.Style)
	}

	for ri, r := range slice {
		rowVars := make(map[string]expr.Value, len(baseVars)+len(r)+2)
		for k, v := range baseVars {
			rowVars[k] = v
		}
		for k, v := range r {
			rowVars[k] = v
		}
		rowVars["__row_num"] = expr.IntVal(int64(start + ri + 1))
		rowEnv := &expr.Env{Vars: rowVars}

		curX := x
		for i, col := range el.Columns {
			st := colStyles[i]
			fontsUsed[st.FontFamily] = true
			txt := interpolate(col.Value, rowEnv)
			if st.Format != "" {
				txt = expr.FormatValue(expr.FromAny(txt), st.Format)
			}
			ops = append(ops, boxOps(el.ZIndex, curX, curY, col.WidthMm, rh, st)...)
			lines, eff := paginator.FitText(fonts, st, txt, col.WidthMm-1.2, rh-0.6)
			ops = append(ops, textOp(el.ZIndex+2, curX+0.6, curY+0.3, col.WidthMm-1.2, rh-0.6, st, eff, lines, 0))
			curX += col.WidthMm
		}
		curY += rh
	}

	// padBlankRows: fill the page's remaining row slots with empty rows that keep the columns'
	// borders and fills, so the rows below the table print at a fixed position on every page.
	if el.PadBlankRows && perPage > 0 {
		for range perPage - len(slice) {
			curX := x
			for i, col := range el.Columns {
				ops = append(ops, boxOps(el.ZIndex, curX, curY, col.WidthMm, rh, colStyles[i])...)
				curX += col.WidthMm
			}
			curY += rh
		}
	}

	return ops, curY
}

// boxOps draws a cell's background fill and its border sides.
func boxOps(z int, x, y, w, h float64, st schema.ResolvedStyle) []layout.DrawOp {
	x, y, w, h = layout.Quantize(x), layout.Quantize(y), layout.Quantize(w), layout.Quantize(h)
	var ops []layout.DrawOp
	if st.BgColor != "" {
		ops = append(ops, layout.DrawOp{Kind: layout.OpRect, ZIndex: z, X: x, Y: y, W: w, H: h, FillColor: st.BgColor})
	}
	side := func(b *schema.BorderSide, x1, y1, x2, y2 float64) {
		if b != nil && b.Width > 0 {
			ops = append(ops, layout.DrawOp{Kind: layout.OpLine, ZIndex: z + 1, X: x1, Y: y1, X2: x2, Y2: y2,
				StrokeColor: b.Color, StrokeWidth: b.Width, LineStyle: b.Style})
		}
	}
	side(st.BorderTop, x, y, x+w, y)
	side(st.BorderRight, x+w, y, x+w, y+h)
	side(st.BorderBottom, x, y+h, x+w, y+h)
	side(st.BorderLeft, x, y, x, y+h)
	return ops
}

func textOp(z int, x, y, w, h float64, st schema.ResolvedStyle, sizePt float64, lines []layout.TextLine, rotation float64) layout.DrawOp {
	return layout.DrawOp{
		Kind:          layout.OpText,
		ZIndex:        z,
		X:             layout.Quantize(x),
		Y:             layout.Quantize(y),
		W:             layout.Quantize(w),
		H:             layout.Quantize(h),
		Rotation:      rotation,
		FontFamily:    st.FontFamily,
		FontSizePt:    sizePt,
		Bold:          st.Bold,
		Italic:        st.Italic,
		Underline:     st.Underline,
		Strikethrough: st.Strikethrough,
		Color:         st.Color,
		Align:         st.Align,
		Valign:        st.Valign,
		Lines:         lines,
	}
}

// errMarker is what a failed expression prints, as in grid mode, so mistakes are visible on the
// page (and to the AI check) instead of printing blank.
const errMarker = "#ERR"

// interpolate expands ${…} placeholders for printed text, yielding errMarker when an expression
// fails to evaluate.
func interpolate(tmpl string, env *expr.Env) string {
	if s, ok := evalTemplate(tmpl, env); ok {
		return s
	}
	return errMarker
}

// evalTemplate expands ${…} placeholders; ok is false when an expression fails to evaluate.
func evalTemplate(tmpl string, env *expr.Env) (string, bool) {
	s, err := expr.Interpolate(tmpl, env)
	return s, err == nil
}

// errorTextOp shows errMarker centred in the box of a barcode/QR code whose value failed to
// evaluate: no symbol is drawn, since a scannable "#ERR" could be read into a business system.
func errorTextOp(fonts *font.Registry, fontsUsed map[string]bool, z int, x, y, w, h float64) layout.DrawOp {
	st := schema.DefaultResolvedStyle()
	st.Align, st.Valign, st.Wrap, st.ShrinkToFit = "center", "middle", false, true
	fontsUsed[st.FontFamily] = true
	lines, eff := paginator.FitText(fonts, st, errMarker, w, h)
	return textOp(z, x, y, w, h, st, eff, lines, 0)
}
