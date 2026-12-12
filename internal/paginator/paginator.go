package paginator

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/tokeny-ai/inkgrid/internal/expr"
	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

type Options struct {
	PrintOffset schema.OffsetMm
	Fonts       *font.Registry
}

// PaginateGrid converts an ExpandedSheet into a physically paginated LayoutDocument (D03 §3).
func PaginateGrid(sheet *grid.ExpandedSheet, opts Options) (*layout.LayoutDocument, error) {
	if opts.Fonts == nil {
		opts.Fonts = font.Default()
	}
	tpl := sheet.Template
	ps := tpl.PageSetup
	offX := ps.PrintOffset.X + opts.PrintOffset.X
	offY := ps.PrintOffset.Y + opts.PrintOffset.Y

	// Index cells by starting row
	cellsByRow := make([][]*grid.ExpandedCell, sheet.RowCount)
	for i := range sheet.Cells {
		c := &sheet.Cells[i]
		if c.Row >= 0 && c.Row < sheet.RowCount {
			cellsByRow[c.Row] = append(cellsByRow[c.Row], c)
		}
	}

	// Step 1: Recalculate AutoHeight rows using authoritative TTF metrics
	rowHeights := make([]float64, sheet.RowCount)
	for r := 0; r < sheet.RowCount; r++ {
		h := sheet.Rows[r].HeightMm
		if h <= 0 {
			h = 7.5
		}
		if sheet.Rows[r].AutoHeight {
			for _, c := range cellsByRow[r] {
				if c.RowSpan != 1 || c.DisplayText == "" {
					continue
				}
				cw := spanWidth(sheet.ColWidthsMm, c.Col, c.ColSpan) - c.Style.Padding.Left - c.Style.Padding.Right
				_, _, textH := font.WrapText(
					opts.Fonts, c.Style.FontFamily, c.DisplayText, c.Style.FontSize,
					c.Style.LineHeight, cw, 0, c.Style.Wrap, c.Style.ShrinkToFit,
					c.Style.Align, c.Style.Valign,
				)
				req := textH + c.Style.Padding.Top + c.Style.Padding.Bottom
				if req > h {
					h = req
				}
			}
		}
		rowHeights[r] = layout.Quantize(h)
	}

	// Step 2: Partition rows by Band
	var reportHeaderRows, pageHeaderRows, detailRows, pageFooterRows, reportFooterRows []int
	for r := 0; r < sheet.RowCount; r++ {
		switch sheet.Rows[r].Band {
		case schema.BandReportHeader:
			reportHeaderRows = append(reportHeaderRows, r)
		case schema.BandPageHeader:
			pageHeaderRows = append(pageHeaderRows, r)
		case schema.BandPageFooter:
			pageFooterRows = append(pageFooterRows, r)
		case schema.BandReportFooter:
			reportFooterRows = append(reportFooterRows, r)
		default:
			detailRows = append(detailRows, r)
		}
	}

	sumH := func(rows []int) float64 {
		s := 0.0
		for _, r := range rows {
			s += rowHeights[r]
		}
		return s
	}

	rhH := sumH(reportHeaderRows)
	phH := sumH(pageHeaderRows)
	pfH := sumH(pageFooterRows)
	rfH := sumH(reportFooterRows)
	usableH := ps.HeightMm - ps.Margins.Top - ps.Margins.Bottom
	usableW := ps.WidthMm - ps.Margins.Left - ps.Margins.Right

	// Step 3: Slice detail rows into vertical pages. A page closes when it holds fixedDetailRowsPerPage
	// rows, when the next row would overflow the page body, or when pageBreakAfterGroupCell's group changes.
	type vPageSpec struct {
		detailIdx  []int
		detailH    float64
		blankCount int
		isFirst    bool
		isLast     bool
	}
	var vPages []vPageSpec
	fixedN := sheet.Pagination.FixedDetailRowsPerPage
	blankRowH := 7.5
	if bt := sheet.Pagination.BlankRowTemplateRow; bt >= 0 && bt < len(tpl.Grid.Rows) {
		blankRowH = tpl.Grid.Rows[bt].HeightMm
	}
	availFor := func(pageIdx int) float64 {
		avail := usableH - phH - pfH
		if pageIdx == 0 {
			avail -= rhH
		}
		return math.Max(avail, 10)
	}

	if ps.Continuous {
		vPages = []vPageSpec{{detailIdx: detailRows, detailH: sumH(detailRows)}}
	} else {
		var cur []int
		curH := 0.0
		prevKey := ""
		for _, r := range detailRows {
			key := sheet.Rows[r].GroupKey
			if len(cur) > 0 && ((fixedN > 0 && len(cur) >= fixedN) ||
				curH+rowHeights[r] > availFor(len(vPages))+0.001 ||
				(prevKey != "" && key != "" && key != prevKey)) {
				vPages = append(vPages, vPageSpec{detailIdx: cur, detailH: curH})
				cur, curH = nil, 0
			}
			cur = append(cur, r)
			curH += rowHeights[r]
			prevKey = key
		}
		vPages = append(vPages, vPageSpec{detailIdx: cur, detailH: curH})
		// Push the report footer to an extra page when it does not fit under the last detail rows
		if last := vPages[len(vPages)-1]; rfH > 0 && len(last.detailIdx) > 0 && last.detailH+rfH > availFor(len(vPages)-1)+0.001 {
			vPages = append(vPages, vPageSpec{})
		}
		if fixedN > 0 && sheet.Pagination.PadBlankRows && blankRowH > 0 {
			lastIdx := len(vPages) - 1
			for i := range vPages {
				vp := &vPages[i]
				// A footer-only overflow page carries no detail grid to complete.
				if len(vp.detailIdx) == 0 && len(vPages) > 1 {
					continue
				}
				room := availFor(i) - vp.detailH
				if i == lastIdx {
					room -= rfH
				}
				n := min(fixedN-len(vp.detailIdx), int(math.Floor((room+0.001)/blankRowH)))
				vp.blankCount = max(n, 0)
			}
		}
	}
	vPages[0].isFirst = true
	vPages[len(vPages)-1].isLast = true

	// Step 4: Horizontal column slicing for wide reports
	type hSlice struct {
		cols []int // original column indices included on this horizontal slice
	}
	var hSlices []hSlice
	repeatCols := sheet.Pagination.RepeatHorizontalHeaderCols
	if repeatCols < 0 {
		repeatCols = 0
	}
	if repeatCols >= sheet.ColCount {
		repeatCols = 0
	}
	totalW := 0.0
	for _, w := range sheet.ColWidthsMm {
		totalW += w
	}
	if totalW <= usableW+0.5 || sheet.ColCount == 0 {
		cols := make([]int, sheet.ColCount)
		for i := range cols {
			cols[i] = i
		}
		hSlices = []hSlice{{cols: cols}}
	} else {
		prefixCols := make([]int, repeatCols)
		prefixW := 0.0
		for i := 0; i < repeatCols; i++ {
			prefixCols[i] = i
			prefixW += sheet.ColWidthsMm[i]
		}
		cur := append([]int(nil), prefixCols...)
		curW := prefixW
		for c := repeatCols; c < sheet.ColCount; c++ {
			w := sheet.ColWidthsMm[c]
			if len(cur) > repeatCols && curW+w > usableW+0.5 {
				hSlices = append(hSlices, hSlice{cols: cur})
				cur = append(append([]int(nil), prefixCols...), c)
				curW = prefixW + w
			} else {
				cur = append(cur, c)
				curW += w
			}
		}
		if len(cur) > 0 {
			hSlices = append(hSlices, hSlice{cols: cur})
		}
	}

	// Step 5: Compute cumulative page sums for PAGE_SUM / BROUGHT_FORWARD / CARRY_FORWARD
	totalPages := len(vPages) * len(hSlices)
	pageOriginSums := make([]map[string]decimal.Decimal, len(vPages))
	pageOriginCounts := make([]map[string]int64, len(vPages))
	for vpIdx, vp := range vPages {
		sums := map[string]decimal.Decimal{}
		cnts := map[string]int64{}
		for _, r := range vp.detailIdx {
			for _, c := range cellsByRow[r] {
				if c.OriginCoord != "" {
					if d, ok := c.Value.AsDecimal(); ok {
						sums[c.OriginCoord] = sums[c.OriginCoord].Add(d)
					}
					if !c.Value.IsNull() && c.DisplayText != "" {
						cnts[c.OriginCoord]++
					}
				}
			}
		}
		pageOriginSums[vpIdx] = sums
		pageOriginCounts[vpIdx] = cnts
	}

	fontsUsedSet := map[string]bool{}
	var pages []layout.LayoutPage
	pageNum := 0

	for vpIdx, vp := range vPages {
		// Assemble ordered physical rows for this vertical page. Header and footer bands keep their
		// template order, so a report footer designed between two page footers prints between them.
		type physRow struct {
			srcRow  int // -1 for padded blank row
			height  float64
			isBlank bool
		}
		var pRows []physRow
		heads := pageHeaderRows
		if vp.isFirst {
			heads = mergeSorted(reportHeaderRows, pageHeaderRows)
		}
		feet := pageFooterRows
		if vp.isLast {
			feet = mergeSorted(pageFooterRows, reportFooterRows)
		}
		for _, r := range heads {
			pRows = append(pRows, physRow{srcRow: r, height: rowHeights[r]})
		}
		for _, r := range vp.detailIdx {
			pRows = append(pRows, physRow{srcRow: r, height: rowHeights[r]})
		}
		for range vp.blankCount {
			pRows = append(pRows, physRow{srcRow: -1, height: blankRowH, isBlank: true})
		}
		for _, r := range feet {
			pRows = append(pRows, physRow{srcRow: r, height: rowHeights[r]})
		}

		// Map srcRow -> physical Y positions on this page
		yPos := make([]float64, len(pRows))
		srcToPhysIdx := map[int]int{}
		curY := ps.Margins.Top + offY
		for i, pr := range pRows {
			yPos[i] = curY
			if !pr.isBlank {
				srcToPhysIdx[pr.srcRow] = i
			}
			curY += pr.height
		}

		for _, hs := range hSlices {
			pageNum++
			// Map original col -> X offset on this horizontal slice
			colToX := map[int]float64{}
			colInSlice := map[int]bool{}
			curX := ps.Margins.Left + offX
			for _, col := range hs.cols {
				colToX[col] = curX
				colInSlice[col] = true
				curX += sheet.ColWidthsMm[col]
			}
			// sliceSpan clips a column span to this slice: x of its first visible column and the visible
			// width, so cells merged across a horizontal page break still print on every slice they cover.
			sliceSpan := func(col, span int) (float64, float64, bool) {
				x, w, found := 0.0, 0.0, false
				for cc := col; cc < col+span && cc < sheet.ColCount; cc++ {
					if colInSlice[cc] {
						if !found {
							x, found = colToX[cc], true
						}
						w += sheet.ColWidthsMm[cc]
					}
				}
				return x, w, found && w > 0
			}

			var ops []layout.DrawOp
			emittedOnPage := map[*grid.ExpandedCell]bool{}

			// Build page-scoped deferred evaluator on top of the cell's own scoped environment
			evalDeferred := func(c *grid.ExpandedCell) string {
				env := makePageDeferredEnv(c.EvalEnv(), pageNum, totalPages, vpIdx, pageOriginSums, pageOriginCounts)
				if c.DeferredIsFormula {
					v, err := expr.Eval(c.DeferredExpr, env)
					if err != nil {
						return grid.ErrMarker
					}
					return expr.FormatValue(v, c.Style.Format)
				}
				s, err := expr.Interpolate(c.DeferredExpr, env)
				if err != nil {
					// Same marker as a failed deferred formula; never leak the template source.
					return grid.ErrMarker
				}
				return s
			}
			cellText := func(c *grid.ExpandedCell) string {
				if c.DeferredExpr != "" {
					return evalDeferred(c)
				}
				return c.DisplayText
			}

			for i, pr := range pRows {
				if pr.isBlank {
					for bi := range sheet.BlankRowCells {
						bc := &sheet.BlankRowCells[bi]
						if x, w, ok := sliceSpan(bc.Col, bc.ColSpan); ok {
							ops = append(ops, emitCellOps(bc, "", x, yPos[i], w, pr.height, opts.Fonts, fontsUsedSet)...)
						}
					}
					continue
				}

				for _, c := range cellsByRow[pr.srcRow] {
					if emittedOnPage[c] {
						continue
					}
					x, w, ok := sliceSpan(c.Col, c.ColSpan)
					if !ok {
						continue
					}
					emittedOnPage[c] = true

					// Compute clipped height within current vPage
					h := 0.0
					for rr := c.Row; rr < c.Row+c.RowSpan; rr++ {
						if pi, ok := srcToPhysIdx[rr]; ok {
							h += pRows[pi].height
						}
					}
					if h <= 0 {
						h = pr.height
					}
					ops = append(ops, emitCellOps(c, cellText(c), x, yPos[i], w, h, opts.Fonts, fontsUsedSet)...)
				}
			}

			// Handle split vertical merged cells carried over from an earlier page
			if len(vp.detailIdx) > 0 {
				firstDetail := vp.detailIdx[0]
				for idx := range sheet.Cells {
					c := &sheet.Cells[idx]
					if c.Row >= firstDetail || c.Row+c.RowSpan <= firstDetail || emittedOnPage[c] {
						continue
					}
					x, w, ok := sliceSpan(c.Col, c.ColSpan)
					if !ok {
						continue
					}
					emittedOnPage[c] = true
					h := 0.0
					startPi := -1
					for rr := firstDetail; rr < c.Row+c.RowSpan; rr++ {
						if pi, ok := srcToPhysIdx[rr]; ok {
							if startPi < 0 {
								startPi = pi
							}
							h += pRows[pi].height
						}
					}
					if startPi >= 0 && h > 0 {
						ops = append(ops, emitCellOps(c, cellText(c), x, yPos[startPi], w, h, opts.Fonts, fontsUsedSet)...)
					}
				}
			}

			pageH := ps.HeightMm
			if ps.Continuous {
				pageH = layout.Quantize(curY + ps.Margins.Bottom)
				if pageH < 40 {
					pageH = 40
				}
			}

			var wm *layout.WatermarkOp
			if ps.Watermark != nil && ps.Watermark.Enabled && ps.Watermark.Text != "" {
				wm = BuildWatermark(ps.Watermark)
			}

			// Order cell border lines (ZIndex == 5) from thinner to thicker so strong header/summary/frame
			// borders always render cleanly on top of thinner adjacent detail cell borders.
			sort.SliceStable(ops, func(i, j int) bool {
				if ops[i].ZIndex != ops[j].ZIndex {
					return ops[i].ZIndex < ops[j].ZIndex
				}
				if ops[i].ZIndex == 5 && ops[i].Kind == layout.OpLine && ops[j].Kind == layout.OpLine {
					return ops[i].StrokeWidth < ops[j].StrokeWidth
				}
				return false
			})

			pages = append(pages, layout.LayoutPage{
				PageNumber: pageNum,
				TotalPages: totalPages,
				WidthMm:    layout.Quantize(ps.WidthMm),
				HeightMm:   layout.Quantize(pageH),
				Watermark:  wm,
				Ops:        ops,
			})
		}
	}

	fontsUsed := make([]string, 0, len(fontsUsedSet))
	for f := range fontsUsedSet {
		fontsUsed = append(fontsUsed, f)
	}
	if len(fontsUsed) == 0 {
		fontsUsed = []string{font.DefaultFontFamily}
	}

	return &layout.LayoutDocument{
		SchemaVersion: schema.CurrentSchemaVersion,
		Title:         tpl.Name,
		Pages:         pages,
		FontsUsed:     fontsUsed,
		Stats: layout.RenderStats{
			TotalPages:   len(pages),
			ExpandedRows: sheet.RowCount,
			ExpandedCols: sheet.ColCount,
		},
	}, nil
}

func emitCellOps(c *grid.ExpandedCell, text string, x, y, w, h float64, fonts *font.Registry, fontsUsed map[string]bool) []layout.DrawOp {
	var ops []layout.DrawOp
	x, y, w, h = layout.Quantize(x), layout.Quantize(y), layout.Quantize(w), layout.Quantize(h)
	st := c.Style

	// 1. Background fill
	if st.BgColor != "" {
		ops = append(ops, layout.DrawOp{
			Kind:      layout.OpRect,
			ZIndex:    1,
			X:         x,
			Y:         y,
			W:         w,
			H:         h,
			FillColor: st.BgColor,
		})
	}

	// 2. Borders
	if st.BorderTop != nil && st.BorderTop.Width > 0 {
		ops = append(ops, layout.DrawOp{Kind: layout.OpLine, ZIndex: 5, X: x, Y: y, X2: x + w, Y2: y, StrokeColor: st.BorderTop.Color, StrokeWidth: st.BorderTop.Width, LineStyle: st.BorderTop.Style})
	}
	if st.BorderRight != nil && st.BorderRight.Width > 0 {
		ops = append(ops, layout.DrawOp{Kind: layout.OpLine, ZIndex: 5, X: x + w, Y: y, X2: x + w, Y2: y + h, StrokeColor: st.BorderRight.Color, StrokeWidth: st.BorderRight.Width, LineStyle: st.BorderRight.Style})
	}
	if st.BorderBottom != nil && st.BorderBottom.Width > 0 {
		ops = append(ops, layout.DrawOp{Kind: layout.OpLine, ZIndex: 5, X: x, Y: y + h, X2: x + w, Y2: y + h, StrokeColor: st.BorderBottom.Color, StrokeWidth: st.BorderBottom.Width, LineStyle: st.BorderBottom.Style})
	}
	if st.BorderLeft != nil && st.BorderLeft.Width > 0 {
		ops = append(ops, layout.DrawOp{Kind: layout.OpLine, ZIndex: 5, X: x, Y: y, X2: x, Y2: y + h, StrokeColor: st.BorderLeft.Color, StrokeWidth: st.BorderLeft.Width, LineStyle: st.BorderLeft.Style})
	}

	// 3. Content by kind
	switch c.Kind {
	case schema.CellDiagonal:
		if c.Diagonal != nil && len(c.Diagonal.Titles) >= 2 {
			ops = append(ops, EmitDiagonalOps(c.Diagonal, st, x, y, w, h, fonts, fontsUsed)...)
		}
	case schema.CellBarcode:
		if c.Barcode != nil && c.Barcode.Value != "" {
			pad := 1.0
			ops = append(ops, layout.DrawOp{
				Kind:     layout.OpBarcode,
				ZIndex:   10,
				X:        x + pad,
				Y:        y + pad,
				W:        math.Max(2, w-2*pad),
				H:        math.Max(2, h-2*pad),
				Format:   c.Barcode.Format,
				Content:  c.Barcode.Value,
				ShowText: c.Barcode.ShowText,
			})
		} else {
			// No symbol (e.g. its value failed to evaluate): show the cell text, such as "#ERR".
			ops = append(ops, textOps(st, text, x, y, w, h, fonts, fontsUsed)...)
		}
	case schema.CellQRCode:
		if c.QRCode != nil && c.QRCode.Value != "" {
			side := math.Min(w, h) - 1.6
			if side < 4 {
				side = math.Min(w, h)
			}
			ops = append(ops, layout.DrawOp{
				Kind:    layout.OpQRCode,
				ZIndex:  10,
				X:       layout.Quantize(x + (w-side)/2),
				Y:       layout.Quantize(y + (h-side)/2),
				W:       layout.Quantize(side),
				H:       layout.Quantize(side),
				Content: c.QRCode.Value,
				ECLevel: c.QRCode.ECLevel,
			})
		} else {
			ops = append(ops, textOps(st, text, x, y, w, h, fonts, fontsUsed)...)
		}
	case schema.CellChart:
		if c.Chart != nil && len(c.ChartPoints) > 0 {
			ops = append(ops, emitChartOps(c.Chart, c.ChartPoints, st, x, y, w, h, fonts, fontsUsed)...)
		}
	case schema.CellImage:
		if c.Image != nil && (c.Image.AssetID != "" || c.Image.DataURI != "") {
			ops = append(ops, layout.DrawOp{
				Kind:    layout.OpImage,
				ZIndex:  10,
				X:       x + st.Padding.Left,
				Y:       y + st.Padding.Top,
				W:       math.Max(1, w-st.Padding.Left-st.Padding.Right),
				H:       math.Max(1, h-st.Padding.Top-st.Padding.Bottom),
				AssetID: c.Image.AssetID,
				DataURI: c.Image.DataURI,
				Fit:     c.Image.Fit,
				Opacity: c.Image.Opacity,
			})
		}
	default:
		ops = append(ops, textOps(st, text, x, y, w, h, fonts, fontsUsed)...)
	}

	return ops
}

// textOps lays text out inside the cell's padded box (see FitText); nothing for empty text.
func textOps(st schema.ResolvedStyle, text string, x, y, w, h float64, fonts *font.Registry, fontsUsed map[string]bool) []layout.DrawOp {
	if text == "" {
		return nil
	}
	fontsUsed[st.FontFamily] = true
	ix := x + st.Padding.Left
	iy := y + st.Padding.Top
	iw := math.Max(1, w-st.Padding.Left-st.Padding.Right)
	ih := math.Max(1, h-st.Padding.Top-st.Padding.Bottom)
	lines, effSize := FitText(fonts, st, text, iw, ih)
	return []layout.DrawOp{{
		Kind:          layout.OpText,
		ZIndex:        10,
		X:             layout.Quantize(ix),
		Y:             layout.Quantize(iy),
		W:             layout.Quantize(iw),
		H:             layout.Quantize(ih),
		FontFamily:    st.FontFamily,
		FontSizePt:    effSize,
		Bold:          st.Bold,
		Italic:        st.Italic,
		Underline:     st.Underline,
		Strikethrough: st.Strikethrough,
		Color:         st.Color,
		Align:         st.Align,
		Valign:        st.Valign,
		Lines:         lines,
	}}
}

func emitChartOps(ch *schema.ChartSpec, pts []grid.ChartPoint, st schema.ResolvedStyle, x, y, w, h float64, fonts *font.Registry, fontsUsed map[string]bool) []layout.DrawOp {
	var ops []layout.DrawOp
	fontsUsed[st.FontFamily] = true
	accent := ch.Color
	if accent == "" {
		accent = "#4F46E5"
	}
	large := h >= 45.0
	titlePt, valPt, labelPt := 8.5, 6.8, 7.2
	padL, padR, padT, padB := 6.0, 4.0, 7.0, 8.0
	titleH, valBoxH, labelBoxH := 5.0, 3.6, 5.5
	if large {
		titlePt, valPt, labelPt = 9.5, 8.0, 8.5
		padT, padB = 8.5, 9.0
		titleH, valBoxH, labelBoxH = 6.0, 4.2, 6.2
	}
	if ch.Title != "" {
		tl, _, _ := font.WrapText(fonts, st.FontFamily, ch.Title, titlePt, 1.2, w-8, titleH, false, true, "center", "top")
		ops = append(ops, layout.DrawOp{
			Kind: layout.OpText, ZIndex: 10, X: x + 4, Y: y + 1.5, W: w - 8, H: titleH,
			FontFamily: st.FontFamily, FontSizePt: titlePt, Bold: true, Color: "#0F172A", Align: "center", Lines: tl,
		})
	} else {
		padT = 4.5
	}

	plotX := x + padL
	plotY := y + padT
	plotW := math.Max(10, w-padL-padR)
	plotH := math.Max(10, h-padT-padB)

	// Axes & horizontal gridlines
	ops = append(ops,
		layout.DrawOp{Kind: layout.OpLine, ZIndex: 6, X: plotX, Y: plotY + plotH, X2: plotX + plotW, Y2: plotY + plotH, StrokeColor: "#64748B", StrokeWidth: 0.25},
		layout.DrawOp{Kind: layout.OpLine, ZIndex: 6, X: plotX, Y: plotY, X2: plotX, Y2: plotY + plotH, StrokeColor: "#CBD5E1", StrokeWidth: 0.2},
		layout.DrawOp{Kind: layout.OpLine, ZIndex: 5, X: plotX, Y: plotY + plotH*0.5, X2: plotX + plotW, Y2: plotY + plotH*0.5, StrokeColor: "#E2E8F0", StrokeWidth: 0.15, LineStyle: "dashed"},
	)

	maxVal := 0.0
	for _, p := range pts {
		if p.Value > maxVal {
			maxVal = p.Value
		}
	}
	if maxVal <= 0 {
		maxVal = 1
	}

	slotW := plotW / float64(len(pts))
	palette := []string{accent, "#0EA5E9", "#10B981", "#F59E0B", "#8B5CF6", "#EC4899"}
	var prevX, prevY float64
	headroom := 3.5
	if large {
		headroom = 4.5
	}

	for i, pt := range pts {
		ratio := pt.Value / maxVal
		if ratio < 0 {
			ratio = 0
		}
		barH := ratio * math.Max(4, plotH-headroom)
		cx := plotX + (float64(i)+0.5)*slotW
		topY := plotY + plotH - barH

		if ch.Type == "line" {
			if i > 0 {
				ops = append(ops, layout.DrawOp{
					Kind: layout.OpLine, ZIndex: 9,
					X: layout.Quantize(prevX), Y: layout.Quantize(prevY),
					X2: layout.Quantize(cx), Y2: layout.Quantize(topY),
					StrokeColor: accent, StrokeWidth: 0.55,
				})
			}
			ops = append(ops, layout.DrawOp{
				Kind: layout.OpRect, ZIndex: 10,
				X: layout.Quantize(cx - 1.0), Y: layout.Quantize(topY - 1.0), W: 2.0, H: 2.0,
				FillColor: accent, Radius: 1.0,
			})
			prevX, prevY = cx, topY
		} else {
			bw := math.Min(slotW*0.58, 16.0)
			bx := cx - bw/2
			col := palette[i%len(palette)]
			if ch.Color != "" {
				col = ch.Color
			}
			ops = append(ops, layout.DrawOp{
				Kind: layout.OpRect, ZIndex: 8,
				X: layout.Quantize(bx), Y: layout.Quantize(topY), W: layout.Quantize(bw), H: layout.Quantize(barH),
				FillColor: col, Radius: 0.6,
			})
		}

		// Value label above point/bar
		valTxt := formatCompactVal(pt.Value)
		vl, _, _ := font.WrapText(fonts, st.FontFamily, valTxt, valPt, 1.1, slotW, valBoxH, false, true, "center", "bottom")
		ops = append(ops, layout.DrawOp{
			Kind: layout.OpText, ZIndex: 11,
			X: layout.Quantize(plotX + float64(i)*slotW), Y: layout.Quantize(math.Max(plotY-1.5, topY-valBoxH-0.4)), W: layout.Quantize(slotW), H: valBoxH,
			FontFamily: st.FontFamily, FontSizePt: valPt, Color: "#334155", Align: "center", Lines: vl,
		})

		// X-axis label
		xl, _, _ := font.WrapText(fonts, st.FontFamily, pt.Label, labelPt, 1.1, slotW-0.5, labelBoxH, false, true, "center", "top")
		ops = append(ops, layout.DrawOp{
			Kind: layout.OpText, ZIndex: 11,
			X: layout.Quantize(plotX + float64(i)*slotW + 0.25), Y: layout.Quantize(plotY + plotH + 1.4), W: layout.Quantize(slotW - 0.5), H: labelBoxH,
			FontFamily: st.FontFamily, FontSizePt: labelPt, Color: "#475569", Align: "center", Lines: xl,
		})
	}
	return ops
}

func formatCompactVal(v float64) string {
	if math.Abs(v) >= 10000 {
		return fmt.Sprintf("%.1f万", v/10000)
	}
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

// EmitDiagonalOps lays out 2-way and 3-way Chinese diagonal table headers by anchoring each
// title at the inscribed visual centroid of its triangular/kite sector rather than hugging
// the outer cell borders, while keeping every sector box strictly clear of the dividing rays.
func EmitDiagonalOps(diag *schema.DiagonalDef, st schema.ResolvedStyle, x, y, w, h float64, fonts *font.Registry, fontsUsed map[string]bool) []layout.DrawOp {
	var ops []layout.DrawOp
	lineColor := "#334155"
	if st.BorderBottom != nil && st.BorderBottom.Color != "" {
		lineColor = st.BorderBottom.Color
	}
	if fontsUsed != nil {
		fontsUsed[st.FontFamily] = true
	}
	baseSize := st.FontSize
	if baseSize <= 0 {
		baseSize = 9.0
	}
	fs := math.Min(baseSize, math.Max(7.5, baseSize-0.5))

	// title fits one title centered within its inscribed sector box; every glyph stays inside
	// both the sector box and the cell, shrinking smoothly only when narrow cells require it.
	title := func(text string, size, bx, by, bw, bh float64) layout.DrawOp {
		ts := st
		ts.FontSize, ts.LineHeight, ts.Wrap, ts.ShrinkToFit, ts.Align, ts.Valign = size, 1.15, false, true, "center", "middle"
		bw, bh = math.Max(1, bw), math.Max(1, bh)
		lines, eff := FitText(fonts, ts, text, bw, bh)
		return layout.DrawOp{
			Kind: layout.OpText, ZIndex: 10,
			X: layout.Quantize(bx), Y: layout.Quantize(by), W: layout.Quantize(bw), H: layout.Quantize(bh),
			FontFamily: st.FontFamily, FontSizePt: eff, Bold: st.Bold, Color: st.Color, Align: "center", Valign: "middle", Lines: lines,
		}
	}

	if len(diag.Titles) == 2 {
		ops = append(ops, layout.DrawOp{
			Kind: layout.OpLine, ZIndex: 6,
			X: x, Y: y, X2: x + w, Y2: y + h,
			StrokeColor: lineColor, StrokeWidth: 0.24, LineStyle: "solid",
		})
		ops = append(ops,
			// Bottom-left sector (row dimension): centered around (29% W, 72% H)
			title(diag.Titles[0], fs, x+w*0.06, y+h*0.52, w*0.46, h*0.40),
			// Top-right sector (column dimension): centered around (71% W, 28% H)
			title(diag.Titles[1], fs, x+w*0.48, y+h*0.08, w*0.46, h*0.40),
		)
	} else if len(diag.Titles) >= 3 {
		// 3-way Chinese diagonal header with symmetric 0.52 sector rays:
		// Ray 1: (x,y) -> (x+0.52w, y+h), Ray 2: (x,y) -> (x+w, y+0.52h)
		ops = append(ops,
			layout.DrawOp{Kind: layout.OpLine, ZIndex: 6, X: x, Y: y, X2: layout.Quantize(x + w*0.52), Y2: y + h, StrokeColor: lineColor, StrokeWidth: 0.24, LineStyle: "solid"},
			layout.DrawOp{Kind: layout.OpLine, ZIndex: 6, X: x, Y: y, X2: x + w, Y2: layout.Quantize(y + h*0.52), StrokeColor: lineColor, StrokeWidth: 0.24, LineStyle: "solid"},
		)
		ops = append(ops,
			// Bottom-left triangle (row dimension): centered around (19% W, 73% H)
			title(diag.Titles[0], fs, x+w*0.04, y+h*0.54, w*0.30, h*0.38),
			// Middle diagonal kite (measure/summary dimension): centered around (62% W, 65% H)
			title(diag.Titles[1], fs, x+w*0.44, y+h*0.46, w*0.36, h*0.38),
			// Top-right triangle (column dimension): centered around (82% W, 24% H)
			title(diag.Titles[2], fs, x+w*0.68, y+h*0.06, w*0.28, h*0.36),
		)
	}
	return ops
}

// MinFitFontPt is the smallest size FitText steps overflowing text down to before truncating it.
const MinFitFontPt = 6.0

// FitText lays text out in a boxW×boxH (mm) box with the style's font, wrap and alignment and keeps
// every glyph inside the box: text that overflows is shrunk in 0.5pt steps down to MinFitFontPt
// (shrinkToFit styles may already go lower); if it still does not fit, only the lines that fit are
// kept and the last kept line (or any line wider than the box) ends with "…". boxH <= 0 means the
// height is unbounded.
func FitText(fonts *font.Registry, st schema.ResolvedStyle, text string, boxW, boxH float64) ([]layout.TextLine, float64) {
	lineH := st.LineHeight
	if lineH <= 0 {
		lineH = 1.35 // font.WrapText default
	}
	wrapAt := func(size float64, shrink bool, s string, wrap bool) ([]layout.TextLine, float64) {
		lines, eff, _ := font.WrapText(fonts, st.FontFamily, s, size, st.LineHeight, boxW, boxH, wrap, shrink, st.Align, st.Valign)
		return lines, eff
	}
	fits := func(lines []layout.TextLine, size float64) bool {
		for _, l := range lines {
			if l.WidthMm > boxW+0.01 {
				return false
			}
		}
		if boxH <= 0 || len(lines) == 0 {
			return true
		}
		em := layout.PtToMM(size)
		return float64(len(lines)-1)*em*lineH+em <= boxH+0.01
	}

	lines, size := wrapAt(st.FontSize, st.ShrinkToFit, text, st.Wrap)
	if fits(lines, size) {
		return lines, size
	}
	for s := math.Min(size, st.FontSize) - 0.5; s >= MinFitFontPt-1e-9; s -= 0.5 {
		lines, size = wrapAt(s, false, text, st.Wrap)
		if fits(lines, size) {
			return lines, size
		}
	}

	// Still too big at the smallest size: keep the lines that fit and mark the cut with an ellipsis.
	fe := fonts.Get(st.FontFamily)
	keep := len(lines)
	if boxH > 0 {
		em := layout.PtToMM(size)
		keep = min(keep, max(1, 1+int(math.Floor((boxH-em)/(em*lineH)+1e-6))))
	}
	kept := make([]string, keep)
	for i := range kept {
		s := lines[i].Text
		if (i == keep-1 && keep < len(lines)) || fe.MeasureStringMm(s, size) > boxW+0.01 {
			s = ellipsize(fe, s, size, boxW)
		}
		kept[i] = s
	}
	lines, _ = wrapAt(size, false, strings.Join(kept, "\n"), false)
	return lines, size
}

// ellipsize shortens s until s+"…" fits widthMm.
func ellipsize(fe *font.FontEntry, s string, sizePt, widthMm float64) string {
	r := []rune(strings.TrimRight(s, " "))
	for len(r) > 0 && fe.MeasureStringMm(string(r)+"…", sizePt) > widthMm+0.01 {
		r = []rune(strings.TrimRight(string(r[:len(r)-1]), " "))
	}
	return string(r) + "…"
}

// makePageDeferredEnv layers page-level values (PAGE_NUM, TOTAL_PAGES, PAGE_SUM, ...) over the cell's
// scoped environment, so deferred expressions still see parameters, datasets and cell references.
func makePageDeferredEnv(
	base *expr.Env,
	pageNum, totalPages, vpIdx int,
	pageSums []map[string]decimal.Decimal,
	pageCounts []map[string]int64,
) *expr.Env {
	vars := make(map[string]expr.Value, len(base.Vars)+2)
	for k, v := range base.Vars {
		vars[k] = v
	}
	vars["__page_num"] = expr.IntVal(int64(pageNum))
	vars["__total_pages"] = expr.IntVal(int64(totalPages))
	return &expr.Env{
		Vars:        vars,
		ResolveCell: base.ResolveCell,
		ResolveFunc: func(name string, args []expr.Node, eval func(expr.Node) (expr.Value, error)) (expr.Value, bool, error) {
			switch name {
			case "PAGE_SUM":
				if len(args) == 1 {
					if id, ok := args[0].(expr.IdentNode); ok {
						return expr.DecVal(pageSums[vpIdx][strings.ToUpper(id.Name)]), true, nil
					}
				}
			case "PAGE_COUNT":
				if len(args) == 1 {
					if id, ok := args[0].(expr.IdentNode); ok {
						return expr.IntVal(pageCounts[vpIdx][strings.ToUpper(id.Name)]), true, nil
					}
				}
			case "BROUGHT_FORWARD": // 承前页: pages 0..vpIdx-1
				if len(args) == 1 {
					if id, ok := args[0].(expr.IdentNode); ok {
						key := strings.ToUpper(id.Name)
						sum := decimal.Zero
						for i := 0; i < vpIdx; i++ {
							sum = sum.Add(pageSums[i][key])
						}
						return expr.DecVal(sum), true, nil
					}
				}
			case "CARRY_FORWARD": // 过次页: pages 0..vpIdx
				if len(args) == 1 {
					if id, ok := args[0].(expr.IdentNode); ok {
						key := strings.ToUpper(id.Name)
						sum := decimal.Zero
						for i := 0; i <= vpIdx; i++ {
							sum = sum.Add(pageSums[i][key])
						}
						return expr.DecVal(sum), true, nil
					}
				}
			}
			if base.ResolveFunc != nil {
				return base.ResolveFunc(name, args, eval)
			}
			return expr.NullVal(), false, nil
		},
	}
}

// mergeSorted merges two ascending row-index lists into one ascending list.
func mergeSorted(a, b []int) []int {
	out := make([]int, 0, len(a)+len(b))
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if a[i] <= b[j] {
			out = append(out, a[i])
			i++
		} else {
			out = append(out, b[j])
			j++
		}
	}
	out = append(out, a[i:]...)
	return append(out, b[j:]...)
}

func spanWidth(colWidths []float64, col, span int) float64 {
	s := 0.0
	for c := col; c < col+span && c < len(colWidths); c++ {
		s += colWidths[c]
	}
	return s
}

// BuildWatermark turns the page-setup watermark into a draw op with defaults applied; shared by grid and form mode.
func BuildWatermark(wm *schema.Watermark) *layout.WatermarkOp {
	fs := wm.FontSize
	if fs <= 0 {
		fs = 28
	}
	col := wm.Color
	if col == "" {
		col = "#CBD5E1"
	}
	op := wm.Opacity
	if op <= 0 {
		op = 0.25
	}
	ang := wm.Angle
	if ang == 0 && wm.FontSize == 0 && wm.Color == "" && wm.Opacity == 0 {
		ang = -30
	}
	return &layout.WatermarkOp{
		Text:       wm.Text,
		FontFamily: font.DefaultFontFamily,
		FontSizePt: fs,
		Color:      col,
		Opacity:    op,
		Angle:      ang,
	}
}

// Placeholder to keep fmt used if needed later
var _ = fmt.Sprintf
