package excel

import (
	"bytes"
	"fmt"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	"github.com/tokeny-ai/inkgrid/internal/expr"
	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/internal/paginator"
	"github.com/tokeny-ai/inkgrid/internal/render/raster"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

const (
	defaultSheetName  = "报表"
	chartDataSheet    = "_ChartData"
	pxPerMm           = 96.0 / 25.4
	hiDPIScale        = 2.0 // 2x Hi-DPI (~192 DPI) rasterization paired with exact 0.50 Excel scale
	maxDigitWidthPx   = 7.0
	maxSheetNameUTF16 = 31
)

// AssetResolver loads binary assets (icons, logos, electronic red seals) referenced by AssetID.
type AssetResolver func(assetID string) ([]byte, string, error)

// Options configures font metrics, asset resolution, and page-count context for Excel export.
type Options struct {
	Fonts        *font.Registry
	ResolveAsset AssetResolver
	TotalPages   int
}

// Render converts an ExpandedSheet directly into a native, editable .xlsx workbook (D03 §5.2).
func Render(sheet *grid.ExpandedSheet) ([]byte, error) {
	return RenderWithOptions(sheet, Options{})
}

// RenderWithOptions converts an ExpandedSheet into a high-fidelity .xlsx workbook including
// native editable Office charts, crisp Hi-DPI icons/images/seals/barcodes/QRCodes, vector-accurate
// 2-way and 3-way Chinese diagonal headers, AutoHeight rows, desktop CJK font mapping, and print PageSetup.
func RenderWithOptions(sheet *grid.ExpandedSheet, opts Options) ([]byte, error) {
	if sheet == nil {
		return nil, fmt.Errorf("inkgrid.render.empty_sheet: 无可导出表格")
	}
	fonts := opts.Fonts
	if fonts == nil {
		fonts = font.Default()
	}
	totalPages := opts.TotalPages
	if totalPages <= 0 {
		totalPages = 1
	}

	f := excelize.NewFile()
	defer f.Close()

	sheetName := defaultSheetName
	if sheet.Template != nil {
		if clean := sanitizeSheetName(sheet.Template.Name); clean != "" {
			sheetName = clean
		}
	}
	if err := f.SetSheetName("Sheet1", sheetName); err != nil {
		sheetName = defaultSheetName
		if err := f.SetSheetName("Sheet1", sheetName); err != nil {
			return nil, fmt.Errorf("inkgrid.render.excel_write_failed: %w", err)
		}
	}

	// Precompute sheet-wide origin sums/counts so deferred expressions (PAGE_NUM, TOTAL_PAGES,
	// PAGE_SUM, CARRY_FORWARD, BROUGHT_FORWARD) resolve cleanly instead of leaving blank cells.
	originSums := map[string]decimal.Decimal{}
	originCounts := map[string]int64{}
	hasAnyBorder := false
	for i := range sheet.Cells {
		c := &sheet.Cells[i]
		if c.Style.BorderTop != nil || c.Style.BorderRight != nil || c.Style.BorderBottom != nil || c.Style.BorderLeft != nil {
			hasAnyBorder = true
		}
		if c.OriginCoord != "" && c.Row >= 0 && c.Row < len(sheet.Rows) && sheet.Rows[c.Row].Band == schema.BandDetail {
			if d, ok := c.Value.AsDecimal(); ok {
				originSums[c.OriginCoord] = originSums[c.OriginCoord].Add(d)
			}
			if !c.Value.IsNull() && c.DisplayText != "" {
				originCounts[c.OriginCoord]++
			}
		}
	}

	resolveCellValAndText := func(c *grid.ExpandedCell) (expr.Value, string) {
		if c.DeferredExpr == "" {
			return c.Value, c.DisplayText
		}
		env := makeSheetDeferredEnv(c.EvalEnv(), totalPages, originSums, originCounts)
		if c.DeferredIsFormula {
			v, err := expr.Eval(c.DeferredExpr, env)
			if err != nil {
				return expr.StrVal(grid.ErrMarker), grid.ErrMarker
			}
			return v, expr.FormatValue(v, c.Style.Format)
		}
		s, err := expr.Interpolate(c.DeferredExpr, env)
		if err != nil {
			return expr.StrVal(grid.ErrMarker), grid.ErrMarker
		}
		return expr.StrVal(s), s
	}

	// Recalculate AutoHeight rows using authoritative TTF metrics so wrapped cells never clip vertically.
	rowHeightsMm := computeRowHeightsMm(sheet, fonts, resolveCellValAndText)

	// Column widths: mm -> Excel width units, so the printed column keeps its physical width.
	for c, wMm := range sheet.ColWidthsMm {
		colName, err := excelize.ColumnNumberToName(c + 1)
		if err == nil && wMm > 0 {
			_ = f.SetColWidth(sheetName, colName, colName, wMm*pxPerMm/maxDigitWidthPx)
		}
	}

	// Row heights: mm -> pt
	for r, hMm := range rowHeightsMm {
		if hMm > 0 {
			_ = f.SetRowHeight(sheetName, r+1, layout.MMToPt(hMm))
		}
	}

	// Hide distracting default spreadsheet gridlines when the report defines explicit table borders,
	// so unbordered report titles, metadata headers, and signature footers look clean like PDF/Studio.
	if hasAnyBorder {
		hideGrid := false
		_ = f.SetSheetView(sheetName, 0, &excelize.ViewOptions{ShowGridLines: &hideGrid})
	}

	// Apply PageSetup (paper size, landscape/portrait orientation, physical margins, fit-to-1-page-wide).
	if sheet.Template != nil {
		applyPageSetup(f, sheetName, sheet.Template.PageSetup)
	}

	// Style cache to stay well under Excel's 64K style table limit (crucial for 10K+ row exports!)
	styleCache := make(map[string]int, 64)
	getStyleID := func(st schema.ResolvedStyle) int {
		mappedFont := mapExcelFontFamily(st.FontFamily)
		indent := horizontalIndent(st)
		shrink := st.ShrinkToFit && !st.Wrap
		key := fmt.Sprintf("%s|%.1f|%v|%v|%v|%v|%s|%s|%s|%s|%v|%v|%d|%s|%v|%v|%v|%v",
			mappedFont, st.FontSize, st.Bold, st.Italic, st.Underline, st.Strikethrough, st.Color, st.BgColor,
			st.Align, st.Valign, st.Wrap, shrink, indent, st.Format,
			borderKey(st.BorderTop), borderKey(st.BorderRight), borderKey(st.BorderBottom), borderKey(st.BorderLeft),
		)
		if id, ok := styleCache[key]; ok {
			return id
		}
		est := &excelize.Style{
			Font: &excelize.Font{
				Family: mappedFont,
				Size:   st.FontSize,
				Bold:   st.Bold,
				Italic: st.Italic,
				Strike: st.Strikethrough,
				Color:  excelColor(st.Color),
			},
			Alignment: &excelize.Alignment{
				Horizontal:  mapAlign(st.Align),
				Vertical:    mapValign(st.Valign),
				WrapText:    st.Wrap,
				ShrinkToFit: shrink,
				Indent:      indent,
			},
		}
		if st.Underline {
			est.Font.Underline = "single"
		}
		if bg := excelColor(st.BgColor); bg != "" {
			est.Fill = excelize.Fill{
				Type:    "pattern",
				Pattern: 1,
				Color:   []string{bg},
			}
		}
		var borders []excelize.Border
		addB := func(side string, b *schema.BorderSide) {
			if b != nil && b.Width > 0 {
				borders = append(borders, excelize.Border{
					Type:  side,
					Color: excelColor(b.Color),
					Style: excelBorderStyle(b),
				})
			}
		}
		addB("top", st.BorderTop)
		addB("right", st.BorderRight)
		addB("bottom", st.BorderBottom)
		addB("left", st.BorderLeft)
		est.Border = borders
		if st.Format != "" {
			est.CustomNumFmt = &st.Format
		}
		id, err := f.NewStyle(est)
		if err != nil {
			return 0
		}
		styleCache[key] = id
		return id
	}

	picCache := make(map[string][]byte, 16)
	chartSeq := 0
	chartSheetReady := false
	ensureChartDataSheet := func() string {
		if chartSheetReady {
			return chartDataSheet
		}
		target := chartDataSheet
		if strings.EqualFold(sheetName, target) {
			target = "_IGChartData"
		}
		if idx, err := f.NewSheet(target); err == nil && idx >= 0 {
			_ = f.SetSheetVisible(target, false)
		}
		chartSheetReady = true
		return target
	}

	for i := range sheet.Cells {
		c := &sheet.Cells[i]
		startRef, err := excelize.CoordinatesToCellName(c.Col+1, c.Row+1)
		if err != nil {
			continue
		}
		val, disp := resolveCellValAndText(c)
		cellSt := c.Style

		// Merge and apply cell style first so merged anchors exist when embedding charts/pictures.
		applyCellStyle := func(st schema.ResolvedStyle) {
			sid := getStyleID(st)
			if c.RowSpan > 1 || c.ColSpan > 1 {
				endRef, err := excelize.CoordinatesToCellName(c.Col+c.ColSpan, c.Row+c.RowSpan)
				if err == nil {
					_ = f.MergeCell(sheetName, startRef, endRef)
					if sid > 0 {
						_ = f.SetCellStyle(sheetName, startRef, endRef, sid)
					}
				}
			} else if sid > 0 {
				_ = f.SetCellStyle(sheetName, startRef, startRef, sid)
			}
		}

		switch c.Kind {
		case schema.CellDiagonal:
			if c.Diagonal != nil && len(c.Diagonal.Titles) >= 2 {
				joined := strings.Join(c.Diagonal.Titles, " / ")
				_ = f.SetCellValue(sheetName, startRef, joined)
				// Hide raw flat text behind the vector-accurate diagonal header graphic while keeping
				// the text searchable via Ctrl+F and readable in the formula bar.
				hiddenSt := cellSt
				if excelColor(hiddenSt.BgColor) != "" {
					hiddenSt.Color = hiddenSt.BgColor
				} else {
					hiddenSt.Color = "#FFFFFF"
				}
				applyCellStyle(hiddenSt)
				boxWPx := excelizeSpanColPixels(sheet.ColWidthsMm, c.Col, c.ColSpan)
				boxHPx := excelizeSpanRowPixels(rowHeightsMm, c.Row, c.RowSpan)
				if pngBytes := renderDiagonalPNG(c.Diagonal, cellSt, float64(boxWPx)/pxPerMm, float64(boxHPx)/pxPerMm, fonts, picCache); len(pngBytes) > 0 {
					addTwoCellHiDPIPicture(f, sheetName, startRef, pngBytes, joined, false)
				}
			} else {
				if c.Diagonal != nil && len(c.Diagonal.Titles) > 0 {
					_ = f.SetCellValue(sheetName, startRef, strings.Join(c.Diagonal.Titles, " / "))
				}
				applyCellStyle(cellSt)
			}

		case schema.CellBarcode:
			applyCellStyle(cellSt)
			if c.Barcode != nil && strings.TrimSpace(c.Barcode.Value) != "" {
				boxWPx := excelizeSpanColPixels(sheet.ColWidthsMm, c.Col, c.ColSpan)
				boxHPx := excelizeSpanRowPixels(rowHeightsMm, c.Row, c.RowSpan)
				if pngBytes := renderBarcodePNG(c.Barcode, cellSt.BgColor, float64(boxWPx)/pxPerMm, float64(boxHPx)/pxPerMm, fonts, picCache); len(pngBytes) > 0 {
					addTwoCellHiDPIPicture(f, sheetName, startRef, pngBytes, c.Barcode.Value, true)
				} else {
					_ = f.SetCellValue(sheetName, startRef, c.Barcode.Value)
				}
			} else if disp != "" {
				_ = f.SetCellValue(sheetName, startRef, disp)
			}

		case schema.CellQRCode:
			applyCellStyle(cellSt)
			if c.QRCode != nil && strings.TrimSpace(c.QRCode.Value) != "" {
				boxWPx := excelizeSpanColPixels(sheet.ColWidthsMm, c.Col, c.ColSpan)
				boxHPx := excelizeSpanRowPixels(rowHeightsMm, c.Row, c.RowSpan)
				if pngBytes := renderQRCodePNG(c.QRCode, cellSt.BgColor, float64(boxWPx)/pxPerMm, float64(boxHPx)/pxPerMm, fonts, picCache); len(pngBytes) > 0 {
					addTwoCellHiDPIPicture(f, sheetName, startRef, pngBytes, c.QRCode.Value, true)
				} else {
					_ = f.SetCellValue(sheetName, startRef, c.QRCode.Value)
				}
			} else if disp != "" {
				_ = f.SetCellValue(sheetName, startRef, disp)
			}

		case schema.CellImage:
			applyCellStyle(cellSt)
			if c.Image != nil && (c.Image.DataURI != "" || c.Image.AssetID != "") {
				boxWPx := excelizeSpanColPixels(sheet.ColWidthsMm, c.Col, c.ColSpan)
				boxHPx := excelizeSpanRowPixels(rowHeightsMm, c.Row, c.RowSpan)
				if pngBytes := renderImagePNG(c.Image, cellSt, float64(boxWPx)/pxPerMm, float64(boxHPx)/pxPerMm, fonts, opts.ResolveAsset, picCache); len(pngBytes) > 0 {
					addTwoCellHiDPIPicture(f, sheetName, startRef, pngBytes, "Image", true)
				}
			}

		case schema.CellChart:
			applyCellStyle(cellSt)
			if c.Chart != nil && len(c.ChartPoints) > 0 {
				dsSheet := ensureChartDataSheet()
				boxWPx := excelizeSpanColPixels(sheet.ColWidthsMm, c.Col, c.ColSpan)
				boxHPx := excelizeSpanRowPixels(rowHeightsMm, c.Row, c.RowSpan)
				if err := addNativeExcelChart(f, sheetName, dsSheet, startRef, chartSeq, c.Chart, c.ChartPoints, cellSt, boxWPx, boxHPx); err != nil {
					if pngBytes := renderChartFallbackPNG(c.Chart, c.ChartPoints, cellSt, float64(boxWPx)/pxPerMm, float64(boxHPx)/pxPerMm, fonts); len(pngBytes) > 0 {
						addTwoCellHiDPIPicture(f, sheetName, startRef, pngBytes, c.Chart.Title, false)
					}
				}
				chartSeq++
			}

		default:
			if num, ok := numericValueFrom(val, cellSt.Format); ok {
				_ = f.SetCellValue(sheetName, startRef, num)
			} else if disp != "" {
				_ = f.SetCellValue(sheetName, startRef, disp)
			}
			applyCellStyle(cellSt)
		}
	}

	// Set PrintTitles for pageHeader rows
	firstPH, lastPH := -1, -1
	for r, row := range sheet.Rows {
		if row.Band == schema.BandPageHeader {
			if firstPH < 0 {
				firstPH = r + 1
			}
			lastPH = r + 1
		}
	}
	if firstPH > 0 {
		_ = f.SetDefinedName(&excelize.DefinedName{
			Name:     "_xlnm.Print_Titles",
			RefersTo: fmt.Sprintf("'%s'!$%d:$%d", strings.ReplaceAll(sheetName, "'", "''"), firstPH, lastPH),
			Scope:    sheetName,
		})
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("inkgrid.render.excel_write_failed: %w", err)
	}
	return buf.Bytes(), nil
}

func computeRowHeightsMm(
	sheet *grid.ExpandedSheet,
	fonts *font.Registry,
	resolve func(*grid.ExpandedCell) (expr.Value, string),
) []float64 {
	heights := make([]float64, len(sheet.Rows))
	hasAuto := false
	for r, row := range sheet.Rows {
		h := row.HeightMm
		if h <= 0 {
			h = 7.5
		}
		heights[r] = h
		if row.AutoHeight {
			hasAuto = true
		}
	}
	if !hasAuto {
		return heights
	}
	for i := range sheet.Cells {
		c := &sheet.Cells[i]
		if c.Row < 0 || c.Row >= len(heights) {
			continue
		}
		if c.Kind != schema.CellText && c.Kind != schema.CellField && c.Kind != schema.CellFormula {
			continue
		}
		_, disp := resolve(c)
		if disp == "" {
			continue
		}
		if c.RowSpan == 1 && sheet.Rows[c.Row].AutoHeight {
			cw := spanMm(sheet.ColWidthsMm, c.Col, c.ColSpan) - c.Style.Padding.Left - c.Style.Padding.Right
			_, _, textH := font.WrapText(
				fonts, c.Style.FontFamily, disp, c.Style.FontSize,
				c.Style.LineHeight, cw, 0, c.Style.Wrap, c.Style.ShrinkToFit,
				c.Style.Align, c.Style.Valign,
			)
			if req := layout.Quantize(textH + c.Style.Padding.Top + c.Style.Padding.Bottom); req > heights[c.Row] {
				heights[c.Row] = req
			}
		} else if c.RowSpan > 1 {
			lastR := min(len(heights)-1, c.Row+c.RowSpan-1)
			if !sheet.Rows[lastR].AutoHeight {
				continue
			}
			cw := spanMm(sheet.ColWidthsMm, c.Col, c.ColSpan) - c.Style.Padding.Left - c.Style.Padding.Right
			_, _, textH := font.WrapText(
				fonts, c.Style.FontFamily, disp, c.Style.FontSize,
				c.Style.LineHeight, cw, 0, c.Style.Wrap, c.Style.ShrinkToFit,
				c.Style.Align, c.Style.Valign,
			)
			req := layout.Quantize(textH + c.Style.Padding.Top + c.Style.Padding.Bottom)
			cur := spanMm(heights, c.Row, c.RowSpan)
			if req > cur {
				heights[lastR] = layout.Quantize(heights[lastR] + (req - cur))
			}
		}
	}
	return heights
}

func makeSheetDeferredEnv(
	base *expr.Env,
	totalPages int,
	originSums map[string]decimal.Decimal,
	originCounts map[string]int64,
) *expr.Env {
	vars := make(map[string]expr.Value, len(base.Vars)+2)
	for k, v := range base.Vars {
		vars[k] = v
	}
	vars["__page_num"] = expr.IntVal(1)
	vars["__total_pages"] = expr.IntVal(int64(totalPages))
	return &expr.Env{
		Vars:        vars,
		ResolveCell: base.ResolveCell,
		ResolveFunc: func(name string, args []expr.Node, eval func(expr.Node) (expr.Value, error)) (expr.Value, bool, error) {
			switch name {
			case "PAGE_SUM", "CARRY_FORWARD":
				if len(args) == 1 {
					if id, ok := args[0].(expr.IdentNode); ok {
						return expr.DecVal(originSums[strings.ToUpper(id.Name)]), true, nil
					}
				}
			case "PAGE_COUNT":
				if len(args) == 1 {
					if id, ok := args[0].(expr.IdentNode); ok {
						return expr.IntVal(originCounts[strings.ToUpper(id.Name)]), true, nil
					}
				}
			case "BROUGHT_FORWARD":
				if len(args) == 1 {
					return expr.DecVal(decimal.Zero), true, nil
				}
			}
			if base.ResolveFunc != nil {
				return base.ResolveFunc(name, args, eval)
			}
			return expr.NullVal(), false, nil
		},
	}
}

func applyPageSetup(f *excelize.File, sheetName string, ps schema.PageSetup) {
	orient := "portrait"
	if strings.EqualFold(ps.Orientation, "landscape") || (ps.WidthMm > ps.HeightMm && ps.HeightMm > 0) {
		orient = "landscape"
	}
	paperSize := 9 // A4
	switch ps.Paper {
	case schema.PaperA3:
		paperSize = 8
	case schema.PaperA5:
		paperSize = 11
	}
	fitW, fitH := 1, 0
	_ = f.SetPageLayout(sheetName, &excelize.PageLayoutOptions{
		Size:        &paperSize,
		Orientation: &orient,
		FitToWidth:  &fitW,
		FitToHeight: &fitH,
	})
	mmToIn := func(mm float64) float64 {
		if mm < 0 {
			return 0.25
		}
		return math.Round((mm/25.4)*100) / 100
	}
	top, right, bottom, left := mmToIn(ps.Margins.Top), mmToIn(ps.Margins.Right), mmToIn(ps.Margins.Bottom), mmToIn(ps.Margins.Left)
	hdr, ftr := 0.2, 0.2
	horiz := true
	_ = f.SetPageMargins(sheetName, &excelize.PageLayoutMarginsOptions{
		Top:          &top,
		Right:        &right,
		Bottom:       &bottom,
		Left:         &left,
		Header:       &hdr,
		Footer:       &ftr,
		Horizontally: &horiz,
	})
}

// excelizeSpanColPixels mirrors excelize's internal getColWidth (int(width*8 + 0.5)) so
// twoCellAnchor charts and cell graphics span merged columns from left edge to right edge.
func excelizeSpanColPixels(colWidthsMm []float64, startCol, colSpan int) int {
	if colSpan <= 0 {
		colSpan = 1
	}
	total := 0
	for cc := startCol; cc < startCol+colSpan && cc < len(colWidthsMm); cc++ {
		if cc >= 0 && colWidthsMm[cc] > 0 {
			colUnits := colWidthsMm[cc] * pxPerMm / maxDigitWidthPx
			total += int(colUnits*8.0 + 0.5)
		}
	}
	if total <= 0 {
		return 64
	}
	return total
}

// excelizeSpanRowPixels mirrors excelize's internal getRowHeight (int(math.Ceil(4.0/3.4 * htPt)))
// so twoCellAnchor charts and cell graphics land inside the exact target end row without spilling.
func excelizeSpanRowPixels(rowHeightsMm []float64, startRow, rowSpan int) int {
	if rowSpan <= 0 {
		rowSpan = 1
	}
	total := 0
	for rr := startRow; rr < startRow+rowSpan && rr < len(rowHeightsMm); rr++ {
		if rr >= 0 && rowHeightsMm[rr] > 0 {
			htPt := layout.MMToPt(rowHeightsMm[rr])
			total += int(math.Ceil(4.0 / 3.4 * htPt))
		}
	}
	if total <= 0 {
		return 24
	}
	return total
}

// addNativeExcelChart embeds a live, editable Office Open XML chart spanning the full merged cell box.
// Positioning MUST use twoCell (default) rather than "oneCell": excelize always serializes charts as
// <xdr:twoCellAnchor>, and passing "oneCell" prevents positionObjectPixels from advancing to.Col across
// merged columns (cramming multi-column charts into the first column).
func addNativeExcelChart(
	f *excelize.File,
	sheetName, dataSheet, anchorCell string,
	chartIdx int,
	ch *schema.ChartSpec,
	pts []grid.ChartPoint,
	st schema.ResolvedStyle,
	boxWPx, boxHPx int,
) error {
	catColIdx := chartIdx*2 + 1
	valColIdx := chartIdx*2 + 2
	catCol, err := excelize.ColumnNumberToName(catColIdx)
	if err != nil {
		return err
	}
	valCol, err := excelize.ColumnNumberToName(valColIdx)
	if err != nil {
		return err
	}
	seriesTitle := ch.Title
	if seriesTitle == "" {
		seriesTitle = ch.ValueField
	}
	if seriesTitle == "" {
		seriesTitle = "数值"
	}
	_ = f.SetCellValue(dataSheet, catCol+"1", ch.LabelField)
	_ = f.SetCellValue(dataSheet, valCol+"1", seriesTitle)
	for i, pt := range pts {
		rowStr := strconv.Itoa(i + 2)
		_ = f.SetCellValue(dataSheet, catCol+rowStr, pt.Label)
		_ = f.SetCellValue(dataSheet, valCol+rowStr, pt.Value)
	}

	lastRow := len(pts) + 1
	quotedDS := "'" + strings.ReplaceAll(dataSheet, "'", "''") + "'"
	catRange := fmt.Sprintf("%s!$%s$2:$%s$%d", quotedDS, catCol, catCol, lastRow)
	valRange := fmt.Sprintf("%s!$%s$2:$%s$%d", quotedDS, valCol, valCol, lastRow)
	nameRef := fmt.Sprintf("%s!$%s$1", quotedDS, valCol)

	accent := excelColor(ch.Color)
	if accent == "" {
		accent = "4F46E5"
	}
	chartType := excelize.Col
	marker := excelize.ChartMarker{}
	lineOpts := excelize.LineOptions{}
	vary := ch.Color == "" // multi-color bars when no single fixed color is specified, matching Studio!
	if strings.EqualFold(ch.Type, "line") {
		chartType = excelize.Line
		vary = false
		marker = excelize.ChartMarker{Symbol: "circle", Size: 6}
		lineOpts = excelize.LineOptions{Width: 2.0}
	}

	const chartInsetPx = 2
	wPx := max(80, boxWPx-2*chartInsetPx)
	hPx := max(60, boxHPx-2*chartInsetPx)
	enable := true

	var titleParagraph []excelize.RichTextRun
	if strings.TrimSpace(ch.Title) != "" {
		titleParagraph = []excelize.RichTextRun{{
			Text: ch.Title,
			Font: &excelize.Font{
				Bold:   true,
				Size:   9.5,
				Color:  "0F172A",
				Family: mapExcelFontFamily(st.FontFamily),
			},
		}}
	}

	seriesFill := excelize.Fill{}
	if !vary {
		seriesFill = excelize.Fill{
			Type:    "pattern",
			Pattern: 1,
			Color:   []string{accent},
		}
	}

	return f.AddChart(sheetName, anchorCell, &excelize.Chart{
		Type:       chartType,
		VaryColors: &vary,
		Border:     excelize.LineOptions{Type: excelize.LineNone},
		Dimension: excelize.ChartDimension{
			Width:  uint(wPx),
			Height: uint(hPx),
		},
		Format: excelize.GraphicOptions{
			OffsetX:     chartInsetPx,
			OffsetY:     chartInsetPx,
			ScaleX:      1.0,
			ScaleY:      1.0,
			PrintObject: &enable,
			Positioning: "twoCell",
			AltText:     seriesTitle,
		},
		Title: excelize.ChartTitle{
			Paragraph: titleParagraph,
		},
		Legend: excelize.ChartLegend{
			Position: "none",
		},
		PlotArea: excelize.ChartPlotArea{
			ShowVal: true,
		},
		Series: []excelize.ChartSeries{{
			Name:       nameRef,
			Categories: catRange,
			Values:     valRange,
			Fill:       seriesFill,
			Line:       lineOpts,
			Marker:     marker,
		}},
	})
}

const cellInsetPx = 2

// addTwoCellHiDPIPicture places a 2x Hi-DPI PNG anchored across the full merged cell box (inset by 2px)
// so diagonal headers, barcodes, QRCodes, and seals fill merged ranges and resize smoothly with cells.
func addTwoCellHiDPIPicture(f *excelize.File, sheetName, cellRef string, pngBytes []byte, altText string, lockAspect bool) {
	enable := true
	_ = f.AddPictureFromBytes(sheetName, cellRef, &excelize.Picture{
		Extension: ".png",
		File:      pngBytes,
		Format: &excelize.GraphicOptions{
			AltText:         altText,
			OffsetX:         cellInsetPx,
			OffsetY:         cellInsetPx,
			ScaleX:          1.0 / hiDPIScale, // 0.50 exact
			ScaleY:          1.0 / hiDPIScale, // 0.50 exact
			PrintObject:     &enable,
			LockAspectRatio: lockAspect,
			Positioning:     "twoCell",
		},
	})
}

func innerBoxMm(wMm, hMm float64) (float64, float64) {
	insetMm := float64(2*cellInsetPx) / pxPerMm
	return math.Max(2.0, wMm-insetMm), math.Max(2.0, hMm-insetMm)
}

func rasterCellOps(innerW, innerH float64, bgColor string, ops []layout.DrawOp, fonts *font.Registry, resolve AssetResolver) []byte {
	var allOps []layout.DrawOp
	if excelColor(bgColor) != "" {
		allOps = append(allOps, layout.DrawOp{
			Kind:      layout.OpRect,
			ZIndex:    0,
			X:         0,
			Y:         0,
			W:         innerW,
			H:         innerH,
			FillColor: bgColor,
		})
	}
	allOps = append(allOps, ops...)
	page := layout.LayoutPage{
		PageNumber: 1,
		TotalPages: 1,
		WidthMm:    innerW,
		HeightMm:   innerH,
		Ops:        allOps,
	}
	b, err := raster.RenderPagePNG(&page, raster.Options{
		PxPerMm:      pxPerMm * hiDPIScale,
		MaxSidePx:    3200,
		Fonts:        fonts,
		ResolveAsset: raster.AssetResolver(resolve),
	})
	if err != nil {
		return nil
	}
	return b
}

func renderBarcodePNG(bc *schema.BarcodeSpec, bgColor string, wMm, hMm float64, fonts *font.Registry, cache map[string][]byte) []byte {
	iw, ih := innerBoxMm(wMm, hMm)
	key := fmt.Sprintf("bc|%s|%s|%v|%s|%.2f|%.2f", bc.Format, bc.Value, bc.ShowText, bgColor, iw, ih)
	if hit, ok := cache[key]; ok {
		return hit
	}
	pad := math.Min(0.8, math.Min(iw, ih)*0.08)
	pngBytes := rasterCellOps(iw, ih, bgColor, []layout.DrawOp{{
		Kind:     layout.OpBarcode,
		ZIndex:   10,
		X:        pad,
		Y:        pad,
		W:        math.Max(2, iw-2*pad),
		H:        math.Max(2, ih-2*pad),
		Format:   bc.Format,
		Content:  bc.Value,
		ShowText: bc.ShowText,
	}}, fonts, nil)
	cache[key] = pngBytes
	return pngBytes
}

func renderQRCodePNG(qr *schema.QRCodeSpec, bgColor string, wMm, hMm float64, fonts *font.Registry, cache map[string][]byte) []byte {
	iw, ih := innerBoxMm(wMm, hMm)
	key := fmt.Sprintf("qr|%s|%s|%s|%.2f|%.2f", qr.ECLevel, qr.Value, bgColor, iw, ih)
	if hit, ok := cache[key]; ok {
		return hit
	}
	side := math.Max(3.0, math.Min(iw, ih)-1.0)
	pngBytes := rasterCellOps(iw, ih, bgColor, []layout.DrawOp{{
		Kind:    layout.OpQRCode,
		ZIndex:  10,
		X:       (iw - side) / 2,
		Y:       (ih - side) / 2,
		W:       side,
		H:       side,
		Content: qr.Value,
		ECLevel: qr.ECLevel,
	}}, fonts, nil)
	cache[key] = pngBytes
	return pngBytes
}

func renderImagePNG(
	im *schema.ImageSpec,
	st schema.ResolvedStyle,
	wMm, hMm float64,
	fonts *font.Registry,
	resolve AssetResolver,
	cache map[string][]byte,
) []byte {
	iw, ih := innerBoxMm(wMm, hMm)
	key := fmt.Sprintf("img|%s|%d|%s|%.2f|%s|%.2f|%.2f",
		im.AssetID, len(im.DataURI), im.Fit, im.Opacity, st.BgColor, iw, ih)
	if im.AssetID != "" {
		if hit, ok := cache[key]; ok {
			return hit
		}
	}
	padL := math.Min(st.Padding.Left, iw*0.2)
	padR := math.Min(st.Padding.Right, iw*0.2)
	padT := math.Min(st.Padding.Top, ih*0.2)
	padB := math.Min(st.Padding.Bottom, ih*0.2)
	pngBytes := rasterCellOps(iw, ih, st.BgColor, []layout.DrawOp{{
		Kind:    layout.OpImage,
		ZIndex:  10,
		X:       padL,
		Y:       padT,
		W:       math.Max(1.5, iw-padL-padR),
		H:       math.Max(1.5, ih-padT-padB),
		AssetID: im.AssetID,
		DataURI: im.DataURI,
		Fit:     im.Fit,
		Opacity: im.Opacity,
	}}, fonts, resolve)
	if im.AssetID != "" {
		cache[key] = pngBytes
	}
	return pngBytes
}

func renderDiagonalPNG(
	diag *schema.DiagonalDef,
	st schema.ResolvedStyle,
	wMm, hMm float64,
	fonts *font.Registry,
	cache map[string][]byte,
) []byte {
	iw, ih := innerBoxMm(wMm, hMm)
	key := fmt.Sprintf("diag|%s|%s|%.1f|%v|%s|%s|%.2f|%.2f",
		strings.Join(diag.Titles, "\x1f"), st.FontFamily, st.FontSize, st.Bold, st.Color, st.BgColor, iw, ih)
	if hit, ok := cache[key]; ok {
		return hit
	}
	ops := paginator.EmitDiagonalOps(diag, st, 0, 0, iw, ih, fonts, nil)
	pngBytes := rasterCellOps(iw, ih, st.BgColor, ops, fonts, nil)
	cache[key] = pngBytes
	return pngBytes
}

func renderChartFallbackPNG(
	ch *schema.ChartSpec,
	pts []grid.ChartPoint,
	st schema.ResolvedStyle,
	wMm, hMm float64,
	fonts *font.Registry,
) []byte {
	iw, ih := innerBoxMm(wMm, hMm)
	accent := ch.Color
	if accent == "" {
		accent = "#4F46E5"
	}
	titlePt, titleH := 8.5, 5.0
	padL, padR, padT, padB := 6.0, 4.0, 7.0, 8.0
	if ih >= 45.0 {
		titlePt, titleH = 9.5, 6.0
		padT, padB = 8.5, 9.0
	}
	var ops []layout.DrawOp
	if ch.Title != "" {
		tl, _, _ := font.WrapText(fonts, st.FontFamily, ch.Title, titlePt, 1.2, iw-8, titleH, false, true, "center", "top")
		ops = append(ops, layout.DrawOp{
			Kind: layout.OpText, ZIndex: 10, X: 4, Y: 1.5, W: iw - 8, H: titleH,
			FontFamily: st.FontFamily, FontSizePt: titlePt, Bold: true, Color: "#0F172A", Align: "center", Lines: tl,
		})
	} else {
		padT = 4.5
	}
	plotX, plotY := padL, padT
	plotW, plotH := math.Max(10, iw-padL-padR), math.Max(10, ih-padT-padB)
	ops = append(ops,
		layout.DrawOp{Kind: layout.OpLine, ZIndex: 6, X: plotX, Y: plotY + plotH, X2: plotX + plotW, Y2: plotY + plotH, StrokeColor: "#64748B", StrokeWidth: 0.25},
		layout.DrawOp{Kind: layout.OpLine, ZIndex: 6, X: plotX, Y: plotY, X2: plotX, Y2: plotY + plotH, StrokeColor: "#CBD5E1", StrokeWidth: 0.2},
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
	var prevX, prevY float64
	for i, pt := range pts {
		ratio := math.Max(0, pt.Value/maxVal)
		barH := ratio * (plotH - 3)
		cx := plotX + (float64(i)+0.5)*slotW
		topY := plotY + plotH - barH
		if strings.EqualFold(ch.Type, "line") {
			if i > 0 {
				ops = append(ops, layout.DrawOp{Kind: layout.OpLine, ZIndex: 9, X: prevX, Y: prevY, X2: cx, Y2: topY, StrokeColor: accent, StrokeWidth: 0.55})
			}
			ops = append(ops, layout.DrawOp{Kind: layout.OpRect, ZIndex: 10, X: cx - 1, Y: topY - 1, W: 2, H: 2, FillColor: accent, Radius: 1})
			prevX, prevY = cx, topY
		} else {
			bw := math.Min(slotW*0.58, 16)
			ops = append(ops, layout.DrawOp{Kind: layout.OpRect, ZIndex: 8, X: cx - bw/2, Y: topY, W: bw, H: barH, FillColor: accent, Radius: 0.6})
		}
	}
	return rasterCellOps(iw, ih, st.BgColor, ops, fonts, nil)
}

func spanMm(sizes []float64, start, span int) float64 {
	if span <= 0 {
		span = 1
	}
	total := 0.0
	for i := start; i < start+span && i < len(sizes); i++ {
		if i >= 0 {
			total += sizes[i]
		}
	}
	return total
}

// mapExcelFontFamily translates internal web/PDF font names into desktop Office/WPS CJK font names.
func mapExcelFontFamily(fam string) string {
	switch strings.TrimSpace(fam) {
	case "", "NotoSansSC", "Noto Sans SC", "MicrosoftYaHei":
		return "Microsoft YaHei"
	case "SimHei":
		return "SimHei"
	case "SimSun":
		return "SimSun"
	case "FangSong":
		return "FangSong"
	case "KaiTi":
		return "KaiTi"
	default:
		return fam
	}
}

func excelBorderStyle(b *schema.BorderSide) int {
	switch strings.ToLower(b.Style) {
	case "double":
		return 6
	case "dashed":
		return 3
	case "dotted":
		return 4
	}
	switch {
	case b.Width >= 0.65:
		return 5 // thick
	case b.Width >= 0.32:
		return 2 // medium (differentiates 0.35mm header/total borders from 0.20mm detail borders)
	default:
		return 1 // thin
	}
}

func horizontalIndent(st schema.ResolvedStyle) int {
	switch st.Align {
	case "center":
		return 0
	case "right":
		if st.Padding.Right >= 3.0 {
			return int(math.Min(8, math.Round(st.Padding.Right/2.5)))
		}
	default:
		if st.Padding.Left >= 3.0 {
			return int(math.Min(8, math.Round(st.Padding.Left/2.5)))
		}
	}
	return 0
}

// numericValueFrom returns the number to store for a cell: decimals always, and numeric strings
// (CSV/HTTP data) when the cell carries a number format, which Excel then applies itself.
func numericValueFrom(v expr.Value, format string) (float64, bool) {
	switch v.Kind {
	case expr.KindDecimal:
		f, _ := v.Dec.Float64()
		return f, true
	case expr.KindString:
		if isNumberFormat(format) {
			if d, ok := v.AsDecimal(); ok {
				f, _ := d.Float64()
				return f, true
			}
		}
	}
	return 0, false
}

// isNumberFormat mirrors expr.FormatValue: patterns with digit placeholders format numbers,
// patterns made of date letters only format dates.
func isNumberFormat(pattern string) bool {
	return strings.ContainsAny(pattern, "#0")
}

// excelColor converts "#RGB", "#RRGGBB" or "#RRGGBBAA" into the RRGGBB form excelize expects;
// anything else yields "" (no color) instead of an invalid ARGB value Excel rejects.
func excelColor(c string) string {
	s := strings.TrimPrefix(strings.TrimSpace(c), "#")
	switch len(s) {
	case 3:
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	case 8:
		s = s[:6]
	case 6:
	default:
		return ""
	}
	if _, err := strconv.ParseUint(s, 16, 32); err != nil {
		return ""
	}
	return strings.ToUpper(s)
}

func borderKey(b *schema.BorderSide) string {
	if b == nil {
		return ""
	}
	return fmt.Sprintf("%.2f:%s:%s", b.Width, b.Color, b.Style)
}

func mapAlign(a string) string {
	switch a {
	case "center", "right":
		return a
	default:
		return "left"
	}
}

func mapValign(v string) string {
	switch v {
	case "top":
		return "top"
	case "bottom":
		return "bottom"
	default:
		return "center"
	}
}

// sanitizeSheetName makes a template name a legal worksheet name: no : \ / ? * [ ], no leading or
// trailing apostrophe, at most 31 UTF-16 code units.
func sanitizeSheetName(name string) string {
	repl := strings.NewReplacer(":", "", "\\", "", "/", "", "?", "", "*", "", "[", "", "]", "")
	s := strings.Trim(strings.TrimSpace(repl.Replace(name)), "'")
	units := 0
	for i, r := range s {
		units += utf16.RuneLen(r)
		if units > maxSheetNameUTF16 {
			s = s[:i]
			break
		}
	}
	return strings.TrimSpace(strings.TrimRight(s, "'"))
}
