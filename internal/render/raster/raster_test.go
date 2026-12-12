package raster_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/internal/marketplace"
	"github.com/tokeny-ai/inkgrid/internal/render/raster"
	"github.com/tokeny-ai/inkgrid/internal/seed"
	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

const scale = 4.0 // default px per mm

func needFont(t *testing.T) {
	t.Helper()
	if fe := font.Default().Get(font.DefaultFontFamily); fe == nil {
		t.Skip("no CJK TTF font available on this machine")
	}
}

func layoutPage(t *testing.T, tpl *schema.Template, datasets map[string][]map[string]any) *layout.LayoutPage {
	t.Helper()
	tpl.Normalize()
	out, err := engine.RenderLayout(engine.RenderInput{Template: tpl, Datasets: datasets})
	if err != nil {
		t.Fatalf("RenderLayout: %v", err)
	}
	if len(out.Document.Pages) == 0 {
		t.Fatal("no pages")
	}
	return &out.Document.Pages[0]
}

func renderPNG(t *testing.T, page *layout.LayoutPage, opts raster.Options) image.Image {
	t.Helper()
	start := time.Now()
	b, err := raster.RenderPagePNG(page, opts)
	if err != nil {
		t.Fatalf("RenderPagePNG: %v", err)
	}
	t.Logf("rendered %.0f×%.0f mm page in %v (%d KB)", page.WidthMm, page.HeightMm, time.Since(start), len(b)/1024)
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	return img
}

func luma(img image.Image, x, y int) float64 {
	r, g, b, _ := img.At(x, y).RGBA()
	return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 257
}

// pxBox converts a box in mm (shrunk by insetMm on every side) to image pixels.
func pxBox(x, y, w, h, insetMm float64) image.Rectangle {
	return image.Rect(
		int(math.Ceil((x+insetMm)*scale)), int(math.Ceil((y+insetMm)*scale)),
		int(math.Floor((x+w-insetMm)*scale)), int(math.Floor((y+h-insetMm)*scale)),
	)
}

// ink returns the number of dark pixels in r and their mean row.
func ink(img image.Image, r image.Rectangle) (n int, meanY float64) {
	r = r.Intersect(img.Bounds())
	sum := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if luma(img, x, y) < 128 {
				n++
				sum += y
			}
		}
	}
	if n > 0 {
		meanY = float64(sum) / float64(n)
	}
	return n, meanY
}

func gridTemplate() *schema.Template {
	border := &schema.BorderSet{All: &schema.BorderSide{Width: 0.3, Color: "#000000"}}
	return &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeGrid,
		Name:          "raster grid",
		PageSetup:     schema.PageSetup{Paper: schema.PaperA4, Margins: schema.Margins{Top: 10, Right: 10, Bottom: 10, Left: 10}},
		Styles: map[string]schema.Style{
			"th": {FontSize: 11, Bold: new(true), Align: "center", Valign: "middle", BgColor: "#F1F5F9", Border: border},
			"td": {FontSize: 10, Align: "left", Valign: "middle", Border: border},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 60}, {WidthMm: 40}},
			Rows: []schema.RowDef{
				{HeightMm: 12, Band: schema.BandReportHeader},
				{HeightMm: 10, Band: schema.BandDetail},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, Kind: schema.CellText, Value: "物料名称", StyleRef: "th"},
				{Row: 0, Col: 1, Kind: schema.CellText, Value: "数量", StyleRef: "th"},
				{Row: 1, Col: 0, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "name", Mode: "list"}, Expand: schema.ExpandDown, StyleRef: "td"},
				{Row: 1, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "qty", Mode: "list"}, LeftParent: "A2", StyleRef: "td"},
			},
		},
	}
}

func TestGridPageTextAndLines(t *testing.T) {
	needFont(t)
	page := layoutPage(t, gridTemplate(), map[string][]map[string]any{"items": {
		{"name": "精密伺服电机", "qty": 2},
		{"name": "行星减速机 PXW90", "qty": 14},
		{"name": "编码器电缆", "qty": 7},
	}})
	img := renderPNG(t, page, raster.Options{})

	if got, want := img.Bounds().Size(), image.Pt(int(math.Round(page.WidthMm*scale)), int(math.Round(page.HeightMm*scale))); got != want {
		t.Fatalf("image size %v, want %v", got, want)
	}

	texts := 0
	for _, op := range page.Ops {
		switch op.Kind {
		case layout.OpText:
			if len(op.Lines) == 0 {
				continue
			}
			texts++
			n, meanY := ink(img, pxBox(op.X, op.Y, op.W, op.H, 0.5))
			if n == 0 {
				t.Errorf("no text pixels inside the box of %q", op.Lines[0].Text)
				continue
			}
			// Single-line cells: the ink sits around the middle of the em box that starts at OffsetY.
			em := layout.PtToMM(op.FontSizePt)
			wantY := (op.Y + op.Lines[0].OffsetY + em/2) * scale
			if math.Abs(meanY-wantY) > 0.3*em*scale {
				t.Errorf("text %q ink centred at y=%.1fpx, want ≈%.1fpx (em %.1fpx)", op.Lines[0].Text, meanY, wantY, em*scale)
			}
		case layout.OpLine:
			mx, my := (op.X+op.X2)/2*scale, (op.Y+op.Y2)/2*scale
			if l := luma(img, int(mx), int(my)); l > 160 {
				t.Errorf("line (%.1f,%.1f)-(%.1f,%.1f) not drawn at its midpoint: luma %.0f", op.X, op.Y, op.X2, op.Y2, l)
			}
		}
	}
	if texts < 8 {
		t.Fatalf("expected header and detail texts, got %d text ops", texts)
	}
	// Outside the table the page stays white.
	if n, _ := ink(img, pxBox(150, 200, 40, 40, 0)); n != 0 {
		t.Errorf("unexpected ink outside the table: %d px", n)
	}
}

// solidPNG returns a w×h PNG of one colour as a base64 data URI.
func solidPNG(c color.Color) string {
	m := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			m.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, m)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func formTemplate() *schema.Template {
	return &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeForm,
		Name:          "raster form",
		PageSetup:     schema.PageSetup{Paper: schema.PaperLabel100150},
		Form: &schema.FormDef{
			Background: &schema.FormBackground{DataURI: solidPNG(color.RGBA{R: 255, A: 255}), Opacity: 1},
			Elements: []schema.FormElement{
				{ID: "box", Kind: "rect", XMm: 5, YMm: 5, WidthMm: 90, HeightMm: 20, LineWidthMm: 0.4, StrokeColor: "#000000", LineStyle: "double"},
				{ID: "dash", Kind: "line", XMm: 5, YMm: 30, WidthMm: 90, HeightMm: 0, LineWidthMm: 0.5, StrokeColor: "#000000", LineStyle: "dashed"},
				{ID: "bc", Kind: "barcode", XMm: 10, YMm: 35, WidthMm: 80, HeightMm: 18, BarcodeFormat: "ean13", Value: "6901234567899", ShowText: true},
				{ID: "qr", Kind: "qrcode", XMm: 10, YMm: 60, WidthMm: 25, HeightMm: 25, Value: "https://inkgrid.dev/t/1"},
				{ID: "rot", Kind: "text", XMm: 50, YMm: 80, WidthMm: 40, HeightMm: 8, Rotation: 90, Value: "ROTATED TEXT", Style: &schema.Style{FontSize: 12}},
				{ID: "badimg", Kind: "image", XMm: 40, YMm: 60, WidthMm: 10, HeightMm: 10, DataURI: "data:image/png;base64,iVBORw0KGgo=broken"},
				{ID: "garbage", Kind: "image", XMm: 40, YMm: 72, WidthMm: 10, HeightMm: 10, AssetID: "asset-garbage"},
				{ID: "emptycode", Kind: "barcode", XMm: 10, YMm: 120, WidthMm: 40, HeightMm: 10, BarcodeFormat: "code39", Value: "  "},
			},
		},
	}
}

func TestFormPageShapesCodesAndBrokenMedia(t *testing.T) {
	needFont(t)
	page := layoutPage(t, formTemplate(), nil)
	img := renderPNG(t, page, raster.Options{ResolveAsset: func(string) ([]byte, string, error) {
		return []byte("not an image"), "image/png", nil
	}})

	// Double rect: two strokes left of / right of the nominal top edge with a clear gap on it.
	x := int(50 * scale)
	d := (0.4 + 0.4) / 2 // doubleOffsetMm(0.4)
	for _, yMm := range []float64{5 - d, 5 + d} {
		if l := luma(img, x, int(yMm*scale)); l > 128 {
			t.Errorf("double rect stroke at y=%.2fmm missing: luma %.0f", yMm, l)
		}
	}
	if l := luma(img, x, int(5*scale)); l < 128 {
		t.Errorf("double rect has no gap on its nominal edge: luma %.0f", l)
	}

	// Dashed line: alternating ink and gaps along y = 30 mm.
	transitions, prev := 0, false
	for px := int(5 * scale); px < int(95*scale); px++ {
		dark := luma(img, px, int(30*scale)) < 128
		if px > int(5*scale) && dark != prev {
			transitions++
		}
		prev = dark
	}
	if transitions < 50 { // 90 mm / 2.5 mm per dash ≈ 36 dashes ≈ 72 transitions
		t.Errorf("dashed line shows %d ink/gap transitions, want a dash pattern", transitions)
	}

	// The invalid EAN-13 still prints (Code128 fallback) and so does the QR code.
	if n, _ := ink(img, pxBox(10, 35, 80, 14, 0)); n < 500 {
		t.Errorf("barcode bars missing: %d dark px", n)
	}
	if n, _ := ink(img, pxBox(10, 60, 25, 25, 0)); n < 500 {
		t.Errorf("QR modules missing: %d dark px", n)
	}

	// Text rotated 90° about its box centre (70, 84) mm runs vertically.
	r := pxBox(70-25, 84-25, 50, 50, 0)
	minX, minY, maxX, maxY := r.Max.X, r.Max.Y, r.Min.X, r.Min.Y
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if luma(img, x, y) < 128 {
				minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
			}
		}
	}
	if maxX < minX || maxY-minY < 3*(maxX-minX) {
		t.Errorf("rotated text ink box %v-%v is not vertical", image.Pt(minX, minY), image.Pt(maxX, maxY))
	}

	// The background is not printed unless asked for.
	if l := luma(img, int(60*scale), int(120*scale)); l < 250 {
		t.Errorf("background drawn without PrintBackground: luma %.0f", l)
	}
	withBg := renderPNG(t, page, raster.Options{PrintBackground: true})
	if r, g, b, _ := withBg.At(int(60*scale), int(120*scale)).RGBA(); r>>8 < 200 || g>>8 > 60 || b>>8 > 60 {
		t.Errorf("background not drawn with PrintBackground: rgb(%d,%d,%d)", r>>8, g>>8, b>>8)
	}
}

func TestScaleCappedByMaxSide(t *testing.T) {
	page := &layout.LayoutPage{WidthMm: 210, HeightMm: 297}
	img := renderPNG(t, page, raster.Options{PxPerMm: 10, MaxSidePx: 600})
	if got := img.Bounds().Size(); got != image.Pt(424, 600) {
		t.Fatalf("size %v, want 424×600", got)
	}
}

// TestMarketplaceSample writes PNGs of seeded marketplace templates for visual inspection.
func TestMarketplaceSample(t *testing.T) {
	needFont(t)
	dir := filepath.Join(os.TempDir(), "inkgrid-raster-sample")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"mkt_contract_seal", "mkt_vat_invoice", "mkt_delivery"} {
		it, ok := marketplace.Get(id)
		if !ok {
			t.Fatalf("marketplace template %s missing", id)
		}
		out, err := engine.RenderLayout(engine.RenderInput{Template: it.Template})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		start := time.Now()
		b, err := raster.RenderPagePNG(&out.Document.Pages[0], raster.Options{})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		el := time.Since(start)
		p := filepath.Join(dir, id+".png")
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d ops in %v -> %s", id, len(out.Document.Pages[0].Ops), el, p)
	}
}

func TestRenderDocumentPNGSingleStitchedLongImageAndPageLimit(t *testing.T) {
	needFont(t)
	mkPage := func(num, total int, label string) layout.LayoutPage {
		return layout.LayoutPage{
			PageNumber: num,
			TotalPages: total,
			WidthMm:    100,
			HeightMm:   60,
			Ops: []layout.DrawOp{{
				Kind: layout.OpText, X: 10, Y: 15, W: 80, H: 10, FontSizePt: 12,
				Lines: []layout.TextLine{{Text: label, WidthMm: 40}},
			}},
		}
	}

	// 1. 3-page document with pageNum=0 stitches vertically into one tall HD PNG.
	doc3 := &layout.LayoutDocument{
		Pages: []layout.LayoutPage{mkPage(1, 3, "第1页"), mkPage(2, 3, "第2页"), mkPage(3, 3, "第3页")},
	}
	stitchedRaw, cnt, err := raster.RenderDocumentPNG(doc3, 0, raster.Options{PxPerMm: 4})
	if err != nil || cnt != 3 {
		t.Fatalf("stitched RenderDocumentPNG failed: cnt=%d err=%v", cnt, err)
	}
	stitchedCfg, err := png.DecodeConfig(bytes.NewReader(stitchedRaw))
	if err != nil {
		t.Fatalf("decode stitched PNG: %v", err)
	}
	if stitchedCfg.Width != 400 || stitchedCfg.Height <= 3*240 {
		t.Fatalf("unexpected stitched dimensions %d×%d, expected 400×(>720)", stitchedCfg.Width, stitchedCfg.Height)
	}

	// 2. Specific page (pageNum=2) exports just that single page.
	singleRaw, cnt, err := raster.RenderDocumentPNG(doc3, 2, raster.Options{PxPerMm: 4})
	if err != nil || cnt != 1 {
		t.Fatalf("single-page RenderDocumentPNG failed: cnt=%d err=%v", cnt, err)
	}
	singleCfg, err := png.DecodeConfig(bytes.NewReader(singleRaw))
	if err != nil || singleCfg.Width != 400 || singleCfg.Height != 240 {
		t.Fatalf("unexpected single-page dimensions %+v err=%v", singleCfg, err)
	}

	// 3. > MaxLongImagePages rejects pageNum=0 long-image stitching while still allowing single-page export.
	var many []layout.LayoutPage
	for i := 1; i <= raster.MaxLongImagePages+2; i++ {
		many = append(many, mkPage(i, raster.MaxLongImagePages+2, "页"))
	}
	docMany := &layout.LayoutDocument{Pages: many}
	if _, _, err := raster.RenderDocumentPNG(docMany, 0, raster.Options{PxPerMm: 2}); err == nil {
		t.Fatal("expected error when stitching more than MaxLongImagePages pages")
	}
	if _, cnt, err := raster.RenderDocumentPNG(docMany, 1, raster.Options{PxPerMm: 2}); err != nil || cnt != 1 {
		t.Fatalf("single-page export on large document should succeed, got cnt=%d err=%v", cnt, err)
	}
}

func TestBuiltInDiagonalTemplatesRenderCrisply(t *testing.T) {
	needFont(t)
	cases := []struct {
		name string
		tpl  *schema.Template
	}{
		{"3way_attendance", seed.AttendanceAndChartTemplate()},
		{"2way_crosstab", seed.CrossTabSalesTemplate()},
	}
	previewDir := os.Getenv("INKGRID_PREVIEW_DIR")
	for _, tc := range cases {
		raw, _, cnt, err := engine.RenderPNG(engine.RenderInput{Template: tc.tpl}, 1)
		if err != nil || cnt != 1 || len(raw) == 0 {
			t.Fatalf("%s RenderPNG failed: cnt=%d len=%d err=%v", tc.name, cnt, len(raw), err)
		}
		if previewDir != "" {
			_ = os.WriteFile(filepath.Join(previewDir, tc.name+".png"), raw, 0o644)
			if img, err := png.Decode(bytes.NewReader(raw)); err == nil {
				if sub, ok := img.(interface {
					SubImage(r image.Rectangle) image.Image
				}); ok {
					b := img.Bounds()
					crop := sub.SubImage(image.Rect(0, 0, min(b.Max.X, 1400), min(b.Max.Y, 450)))
					var buf bytes.Buffer
					if png.Encode(&buf, crop) == nil {
						_ = os.WriteFile(filepath.Join(previewDir, tc.name+"_closeup.png"), buf.Bytes(), 0o644)
					}
				}
			}
		}
	}
}
