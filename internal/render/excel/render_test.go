package excel

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/tokeny-ai/inkgrid/internal/expr"
	"github.com/tokeny-ai/inkgrid/internal/grid"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func openSheet(t *testing.T, sheet *grid.ExpandedSheet) *excelize.File {
	t.Helper()
	b, err := Render(sheet)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	wb, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { wb.Close() })
	return wb
}

func textCell(row, col int, s string) grid.ExpandedCell {
	return grid.ExpandedCell{Row: row, Col: col, RowSpan: 1, ColSpan: 1, Kind: schema.CellText,
		Value: expr.StrVal(s), DisplayText: s, Style: schema.DefaultResolvedStyle()}
}

func TestSheetNameWithApostrophesStillHoldsData(t *testing.T) {
	for _, name := range []string{"'月报'", "Bob's 报表", strings.Repeat("𠀀", 20)} {
		sheet := &grid.ExpandedSheet{
			Template:    &schema.Template{Name: name},
			ColWidthsMm: []float64{30},
			Rows:        []grid.ExpandedRow{{HeightMm: 8, Band: schema.BandPageHeader}},
			Cells:       []grid.ExpandedCell{textCell(0, 0, "表头")},
		}
		wb := openSheet(t, sheet)
		list := wb.GetSheetList()
		if len(list) != 1 {
			t.Fatalf("%q: sheets = %v", name, list)
		}
		if v, _ := wb.GetCellValue(list[0], "A1"); v != "表头" {
			t.Fatalf("%q: sheet %q A1 = %q, data was lost", name, list[0], v)
		}
		if name == "Bob's 报表" {
			var refersTo string
			for _, dn := range wb.GetDefinedName() {
				if dn.Name == "_xlnm.Print_Titles" {
					refersTo = dn.RefersTo
				}
			}
			if refersTo != "'Bob''s 报表'!$1:$1" {
				t.Fatalf("print titles = %q", refersTo)
			}
		}
	}
}

func TestColumnWidthAndRowHeightKeepPhysicalSize(t *testing.T) {
	sheet := &grid.ExpandedSheet{
		ColWidthsMm: []float64{100, 5},
		Rows:        []grid.ExpandedRow{{HeightMm: 4}},
		Cells:       []grid.ExpandedCell{textCell(0, 0, "x")},
	}
	wb := openSheet(t, sheet)
	name := wb.GetSheetList()[0]
	for col, wantMm := range map[string]float64{"A": 100, "B": 5} {
		w, err := wb.GetColWidth(name, col)
		if err != nil {
			t.Fatal(err)
		}
		gotMm := w * 7 / (96.0 / 25.4)
		if math.Abs(gotMm-wantMm) > 0.5 {
			t.Errorf("column %s renders %.1f mm wide, want %.0f mm", col, gotMm, wantMm)
		}
	}
	h, _ := wb.GetRowHeight(name, 1)
	if math.Abs(h-4*72/25.4) > 0.1 {
		t.Errorf("row height = %.2f pt, want %.2f", h, 4*72/25.4)
	}
}

func TestShortHexColorsProduceValidStyles(t *testing.T) {
	st := schema.DefaultResolvedStyle()
	st.Color = "#333"
	st.BgColor = "#FFEEDDAA"
	c := textCell(0, 0, "红")
	c.Style = st
	wb := openSheet(t, &grid.ExpandedSheet{ColWidthsMm: []float64{20}, Rows: []grid.ExpandedRow{{HeightMm: 8}}, Cells: []grid.ExpandedCell{c}})
	name := wb.GetSheetList()[0]
	id, _ := wb.GetCellStyle(name, "A1")
	style, err := wb.GetStyle(id)
	if err != nil {
		t.Fatal(err)
	}
	if got := style.Font.Color; got != "333333" && got != "FF333333" {
		t.Errorf("font color = %q, want 333333", style.Font.Color)
	}
	if len(style.Fill.Color) != 1 || (style.Fill.Color[0] != "FFEEDD" && style.Fill.Color[0] != "FFFFEEDD") {
		t.Errorf("fill = %v, want FFEEDD", style.Fill.Color)
	}
}

func TestNumericStringWithNumberFormatIsWrittenAsNumber(t *testing.T) {
	st := schema.DefaultResolvedStyle()
	st.Format = "#,##0.00"
	c := grid.ExpandedCell{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Kind: schema.CellField,
		Value: expr.StrVal("1234.5"), DisplayText: "1,234.50", Style: st}
	code := textCell(0, 1, "00123") // no number format: stays text
	wb := openSheet(t, &grid.ExpandedSheet{ColWidthsMm: []float64{20, 20}, Rows: []grid.ExpandedRow{{HeightMm: 8}}, Cells: []grid.ExpandedCell{c, code}})
	name := wb.GetSheetList()[0]
	if typ, _ := wb.GetCellType(name, "A1"); typ == excelize.CellTypeSharedString || typ == excelize.CellTypeInlineString {
		t.Fatalf("A1 stored as text (type %v), want a number", typ)
	}
	if v, _ := wb.GetCellValue(name, "A1", excelize.Options{RawCellValue: true}); v != "1234.5" {
		t.Fatalf("A1 raw = %q", v)
	}
	if v, _ := wb.GetCellValue(name, "B1"); v != "00123" {
		t.Fatalf("B1 = %q", v)
	}
}

func TestDoubleBorderMapsToExcelDouble(t *testing.T) {
	st := schema.DefaultResolvedStyle()
	st.BorderBottom = &schema.BorderSide{Width: 0.3, Color: "#000000", Style: "double"}
	c := textCell(0, 0, "合计")
	c.Style = st
	wb := openSheet(t, &grid.ExpandedSheet{ColWidthsMm: []float64{20}, Rows: []grid.ExpandedRow{{HeightMm: 8}}, Cells: []grid.ExpandedCell{c}})
	id, _ := wb.GetCellStyle(wb.GetSheetList()[0], "A1")
	style, _ := wb.GetStyle(id)
	if len(style.Border) != 1 || style.Border[0].Style != 6 {
		t.Fatalf("borders = %+v, want one double (6)", style.Border)
	}
}

func sampleIconPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			img.SetNRGBA(x, y, color.NRGBA{R: 79, G: 70, B: 229, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestChartsBarcodesQRCodesImagesAndDiagonalHeadersEmbedInExcel(t *testing.T) {
	iconRaw := sampleIconPNG(t)
	iconURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(iconRaw)
	st := schema.DefaultResolvedStyle()
	st.BgColor = "#F1F5F9"
	st.BorderBottom = &schema.BorderSide{Width: 0.35, Color: "#0F172A", Style: "solid"}

	sheet := &grid.ExpandedSheet{
		Template: &schema.Template{
			Name: "图表图标导出测试",
			PageSetup: schema.PageSetup{
				Paper:       schema.PaperA4,
				WidthMm:     297,
				HeightMm:    210,
				Orientation: "landscape",
				Margins:     schema.Margins{Top: 10, Right: 12, Bottom: 10, Left: 12},
			},
		},
		RowCount:    3,
		ColCount:    5,
		ColWidthsMm: []float64{38, 45, 28, 28, 28},
		Rows: []grid.ExpandedRow{
			{HeightMm: 18, Band: schema.BandPageHeader},
			{HeightMm: 56, Band: schema.BandReportFooter},
			{HeightMm: 52, Band: schema.BandReportFooter},
		},
		Cells: []grid.ExpandedCell{
			{
				Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Kind: schema.CellDiagonal,
				Diagonal: &schema.DiagonalDef{Titles: []string{"部门", "统计", "指标"}},
				Style:    st,
			},
			{
				Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Kind: schema.CellBarcode,
				Barcode: &schema.BarcodeSpec{Format: "code128", Value: "IG-2026-8899", ShowText: true},
				Style:   schema.DefaultResolvedStyle(),
			},
			{
				Row: 0, Col: 2, RowSpan: 1, ColSpan: 1, Kind: schema.CellQRCode,
				QRCode: &schema.QRCodeSpec{Value: "https://inkgrid.tokeny-ai.com/v/8899", ECLevel: "M"},
				Style:  schema.DefaultResolvedStyle(),
			},
			{
				Row: 0, Col: 3, RowSpan: 1, ColSpan: 1, Kind: schema.CellImage,
				Image: &schema.ImageSpec{DataURI: iconURI, Fit: "contain"},
				Style: schema.DefaultResolvedStyle(),
			},
			{
				Row: 0, Col: 4, RowSpan: 1, ColSpan: 1, Kind: schema.CellImage,
				Image: &schema.ImageSpec{AssetID: "seal-001", Fit: "contain", Opacity: 0.85},
				Style: schema.DefaultResolvedStyle(),
			},
			{
				Row: 1, Col: 0, RowSpan: 1, ColSpan: 5, Kind: schema.CellChart,
				Chart: &schema.ChartSpec{Type: "bar", Title: "各部门满勤率对比", LabelField: "dept", ValueField: "rate"},
				ChartPoints: []grid.ChartPoint{
					{Label: "研发部", Value: 96.5},
					{Label: "交付部", Value: 91.2},
					{Label: "运营部", Value: 100.0},
				},
				Style: st,
			},
			{
				Row: 2, Col: 0, RowSpan: 1, ColSpan: 5, Kind: schema.CellChart,
				Chart: &schema.ChartSpec{Type: "line", Title: "月度营收趋势", Color: "#0EA5E9", LabelField: "month", ValueField: "amt"},
				ChartPoints: []grid.ChartPoint{
					{Label: "10月", Value: 120},
					{Label: "11月", Value: 168},
					{Label: "12月", Value: 215},
				},
				Style: st,
			},
		},
	}

	raw, err := RenderWithOptions(sheet, Options{
		ResolveAsset: func(id string) ([]byte, string, error) {
			if id == "seal-001" {
				return iconRaw, "image/png", nil
			}
			return nil, "", nil
		},
		TotalPages: 2,
	})
	if err != nil {
		t.Fatalf("RenderWithOptions failed: %v", err)
	}

	wb, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("OpenReader failed: %v", err)
	}
	defer wb.Close()

	// Diagonal cell retains searchable titles while embedding a crisp graphic
	if v, _ := wb.GetCellValue("图表图标导出测试", "A1"); v != "部门 / 统计 / 指标" {
		t.Fatalf("diagonal cell A1 text = %q, want 部门 / 统计 / 指标", v)
	}
	for _, cellRef := range []string{"A1", "B1", "C1", "D1", "E1"} {
		pics, err := wb.GetPictures("图表图标导出测试", cellRef)
		if err != nil || len(pics) == 0 || len(pics[0].File) == 0 {
			t.Fatalf("expected embedded picture in %s, got len=%d err=%v", cellRef, len(pics), err)
		}
	}

	// Verify hidden _ChartData backing sheet and 2 native OOXML charts inside the .xlsx zip
	vis, err := wb.GetSheetVisible(chartDataSheet)
	if err != nil || vis {
		t.Fatalf("expected hidden %s sheet, visible=%v err=%v", chartDataSheet, vis, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	chartXMLCount := 0
	var drawingXML string
	for _, zf := range zr.File {
		if strings.HasPrefix(zf.Name, "xl/charts/chart") && strings.HasSuffix(zf.Name, ".xml") {
			chartXMLCount++
		}
		if zf.Name == "xl/drawings/drawing1.xml" {
			rc, err := zf.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			rc.Close()
			drawingXML = string(b)
		}
	}
	if chartXMLCount != 2 {
		t.Fatalf("expected 2 native OOXML chart parts in xlsx, got %d", chartXMLCount)
	}
	// Both ColSpan=5 charts (rows 2 and 3, i.e. 0-indexed rows 1 and 2) must anchor <to><col>4</col>
	// (Column E, spanning all 5 columns A..E) instead of being squeezed into Column A (<col>0</col>)!
	if !strings.Contains(drawingXML, "<xdr:to><xdr:col>4</xdr:col>") && !strings.Contains(drawingXML, "<to><col>4</col>") {
		t.Fatalf("multi-column chart twoCellAnchor did not span across columns 0..4:\n%s", drawingXML)
	}

	// Verify Landscape PageSetup was written
	pl, err := wb.GetPageLayout("图表图标导出测试")
	if err != nil || pl.Orientation == nil || *pl.Orientation != "landscape" {
		t.Fatalf("page layout orientation not set to landscape: %+v err=%v", pl, err)
	}
}

func TestStyleFidelityFontMappingBorderWeightsAutoHeightAndDeferredPageText(t *testing.T) {
	tpl := &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeGrid,
		Name:          "样式保真测试",
		PageSetup:     schema.PageSetup{Paper: schema.PaperA4, Margins: schema.Margins{Top: 10, Right: 10, Bottom: 10, Left: 10}},
		Styles: map[string]schema.Style{
			"th": {
				FontFamily: "NotoSansSC",
				FontSize:   10,
				Bold:       ptrBool(true),
				Border: &schema.BorderSet{
					Top:    &schema.BorderSide{Width: 0.70, Color: "#0F172A"},
					Bottom: &schema.BorderSide{Width: 0.35, Color: "#0F172A"},
				},
			},
			"td": {
				FontSize:    9.5,
				Wrap:        ptrBool(true),
				ShrinkToFit: ptrBool(false),
				Border:      &schema.BorderSet{All: &schema.BorderSide{Width: 0.20, Color: "#64748B"}},
			},
			"sum": {
				FontSize: 9.5,
				Format:   "#,##0.00",
			},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 18}, {WidthMm: 28}},
			Rows: []schema.RowDef{
				{HeightMm: 8, Band: schema.BandPageHeader},
				{HeightMm: 7, Band: schema.BandDetail, AutoHeight: true},
				{HeightMm: 8, Band: schema.BandPageFooter},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, Kind: schema.CellText, Value: "描述", StyleRef: "th"},
				{Row: 0, Col: 1, Kind: schema.CellText, Value: "金额", StyleRef: "th"},
				{Row: 1, Col: 0, Kind: schema.CellText, Value: "这是一段在窄列中自动折行并撑高行高的超长中文物料规格说明文本", StyleRef: "td"},
				{Row: 1, Col: 1, Kind: schema.CellFormula, Formula: "=128.5", StyleRef: "sum"},
				{Row: 2, Col: 0, Kind: schema.CellText, Value: "第 ${PAGE_NUM()} / ${TOTAL_PAGES()} 页", StyleRef: "td"},
				{Row: 2, Col: 1, Kind: schema.CellFormula, Formula: "=PAGE_SUM(B2)", StyleRef: "sum"},
			},
		},
	}
	tpl.Normalize()
	sheet, err := grid.Expand(tpl, grid.NewDataContext(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := RenderWithOptions(sheet, Options{TotalPages: 3})
	if err != nil {
		t.Fatal(err)
	}
	wb, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer wb.Close()

	// 1. Desktop CJK font mapping ("NotoSansSC" -> "Microsoft YaHei") & border weight hierarchy (0.70->thick 5, 0.35->medium 2)
	sid, _ := wb.GetCellStyle("样式保真测试", "A1")
	st, _ := wb.GetStyle(sid)
	if st.Font.Family != "Microsoft YaHei" {
		t.Fatalf("mapped font family = %q, want Microsoft YaHei", st.Font.Family)
	}
	borderStyles := map[string]int{}
	for _, b := range st.Border {
		borderStyles[b.Type] = b.Style
	}
	if borderStyles["top"] != 5 || borderStyles["bottom"] != 2 {
		t.Fatalf("border hierarchy = %+v, want top=5 (thick) bottom=2 (medium)", borderStyles)
	}

	// 2. AutoHeight row expanded well beyond initial 7mm (19.84pt)
	hPt, _ := wb.GetRowHeight("样式保真测试", 2)
	if hPt <= 25.0 {
		t.Fatalf("AutoHeight row 2 height = %.2f pt, expected wrapped multi-line expansion > 25pt", hPt)
	}

	// 3. Deferred page text & PAGE_SUM resolved instead of blank cells
	if got, _ := wb.GetCellValue("样式保真测试", "A3"); got != "第 1 / 3 页" {
		t.Fatalf("deferred page text A3 = %q, want 第 1 / 3 页", got)
	}
	if got, _ := wb.GetCellValue("样式保真测试", "B3", excelize.Options{RawCellValue: true}); got != "128.5" {
		t.Fatalf("deferred PAGE_SUM B3 raw = %q, want 128.5", got)
	}
}
