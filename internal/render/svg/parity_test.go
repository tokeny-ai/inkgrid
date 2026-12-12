package svg

import (
	"fmt"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
)

func testFonts(t *testing.T) *font.Registry {
	t.Helper()
	reg := font.NewRegistry()
	if err := reg.RegisterBytes(font.DefaultFontFamily, goregular.TTF, "goregular.ttf"); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSVGBackgroundFollowsPrintBackground(t *testing.T) {
	for _, print := range []bool{false, true} {
		p := page()
		p.Background = &layout.PageBg{DataURI: "data:image/png;base64,AAAA", WidthMm: 100, HeightMm: 100, Opacity: 0.45, PrintBackground: print}
		imgs := find(parseSVG(t, renderPage(p, testFonts(t))), "image")
		if (len(imgs) == 1) != print {
			t.Fatalf("printBackground=%v: %d background images", print, len(imgs))
		}
	}
}

func TestSVGTextBaselineUsesFontAscenderLikePDF(t *testing.T) {
	reg := testFonts(t)
	p := page(layout.DrawOp{Kind: layout.OpText, X: 10, Y: 20, W: 40, H: 8, FontSizePt: 10,
		Lines: []layout.TextLine{{Text: "Total", OffsetY: 1.5}}})
	txt := find(parseSVG(t, renderPage(p, reg)), "text")[0]
	if _, ok := txt.attrs["dominant-baseline"]; ok {
		t.Fatalf("text still positioned by dominant-baseline=%q", txt.attrs["dominant-baseline"])
	}
	asc := reg.Get(font.DefaultFontFamily).AscentEm()
	want := fmt.Sprintf("%.2f", 20+1.5+asc*layout.PtToMM(10))
	if txt.attrs["y"] != want {
		t.Fatalf("baseline y = %s, want %s (em top + ascender %.3f em)", txt.attrs["y"], want, asc)
	}
}

func TestSVGWatermarkIsNotBold(t *testing.T) {
	p := page()
	p.Watermark = &layout.WatermarkOp{Text: "样本", FontFamily: font.DefaultFontFamily, FontSizePt: 28, Color: "#CBD5E1", Opacity: 0.25, Angle: -30}
	wm := find(parseSVG(t, renderPage(p, testFonts(t))), "text")[0]
	if w, ok := wm.attrs["font-weight"]; ok {
		t.Fatalf("watermark font-weight=%q, PDF draws it regular", w)
	}
}

func TestSVGBarcodeWithoutCaptionUsesPDFMinimumBarHeight(t *testing.T) {
	p := page(layout.DrawOp{Kind: layout.OpBarcode, X: 5, Y: 5, W: 40, H: 1.5, Format: "code128", Content: "IG001"})
	for _, r := range find(parseSVG(t, renderPage(p, testFonts(t))), "rect") {
		if r.attrs["fill"] == "#000" && r.attrs["height"] != "2.00" {
			t.Fatalf("bar height = %s, want 2.00 (max(2, H) as in PDF)", r.attrs["height"])
		}
	}
}
