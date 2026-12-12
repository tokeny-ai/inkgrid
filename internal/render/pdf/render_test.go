package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
)

// testFonts holds a single Latin TTF registered as the default family, so the tests do not depend
// on fonts installed on the machine.
func testFonts(t *testing.T) *font.Registry {
	t.Helper()
	reg := font.NewRegistry()
	if err := reg.RegisterBytes(font.DefaultFontFamily, goregular.TTF, "goregular.ttf"); err != nil {
		t.Fatal(err)
	}
	return reg
}

var streamRe = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)

// inspect returns the PDF object dictionaries (stream bodies removed) followed by every inflated
// textual stream (page content), so tests can search both dictionaries and drawing operators
// without matching bytes inside embedded font programs.
func inspect(t *testing.T, b []byte) string {
	t.Helper()
	var sb strings.Builder
	sb.Write(streamRe.ReplaceAll(b, []byte("stream\nendstream")))
	for _, m := range streamRe.FindAllSubmatch(b, -1) {
		r, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			continue
		}
		out, _ := io.ReadAll(r)
		if len(out) > 0 && utf8.Valid(out) {
			sb.WriteString("\n%%CONTENT%%\n")
			sb.Write(out)
		}
	}
	return sb.String()
}

func renderPage(t *testing.T, page layout.LayoutPage, fontsUsed ...string) string {
	t.Helper()
	page.PageNumber, page.TotalPages, page.WidthMm, page.HeightMm = 1, 1, 100, 100
	doc := &layout.LayoutDocument{Pages: []layout.LayoutPage{page}, FontsUsed: fontsUsed}
	b, err := Render(doc, Options{Fonts: testFonts(t)})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return inspect(t, b)
}

func renderOps(t *testing.T, ops ...layout.DrawOp) string {
	t.Helper()
	return renderPage(t, layout.LayoutPage{Ops: ops})
}

// pngBytes encodes a w×h opaque PNG.
func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0x80
		if i%4 == 3 {
			img.Pix[i] = 0xFF // opaque: no soft-mask image object
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func dataURI(raw []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
}

func TestImageOpacityIsAppliedWithNormalBlending(t *testing.T) {
	out := renderOps(t, layout.DrawOp{Kind: layout.OpImage, X: 10, Y: 10, W: 20, H: 20, DataURI: dataURI(pngBytes(t, 4, 4)), Opacity: 0.5})
	if strings.Contains(out, "/ColorBurn") {
		t.Fatal("image transparency uses the ColorBurn blend mode")
	}
	if !strings.Contains(out, "/ca 0.500") {
		t.Fatal("no ExtGState with alpha 0.5")
	}
	if !regexp.MustCompile(`/GS\d+ gs\s+q\s+[^Q]*/I\d+ Do`).MatchString(out) {
		t.Fatal("image is drawn without its transparency graphics state")
	}
}

func TestWatermarkHasValidBlendModeAndRotatesLikeSVG(t *testing.T) {
	out := renderPage(t, layout.LayoutPage{Watermark: &layout.WatermarkOp{
		Text: "SAMPLE", FontFamily: font.DefaultFontFamily, FontSizePt: 28, Color: "#CBD5E1", Opacity: 0.25, Angle: -30,
	}})
	if regexp.MustCompile(`/BM\s*[\n>]`).MatchString(out) {
		t.Fatal("ExtGState has an empty /BM entry (malformed PDF)")
	}
	// SVG rotate(-30) turns counter-clockwise on the page: in PDF space that is +30°.
	if !strings.Contains(out, "0.86603 0.50000 -0.50000") {
		t.Fatal("watermark rotation does not match the SVG direction")
	}
}

func TestTextRotatesClockwiseAboutBoxCentre(t *testing.T) {
	out := renderOps(t, layout.DrawOp{Kind: layout.OpText, X: 10, Y: 10, W: 40, H: 10, FontSizePt: 10, Rotation: 90,
		Lines: []layout.TextLine{{Text: "Hi", WidthMm: 5}}})
	// Centre (30mm, 15mm) → (85.04pt, 283.46-42.52 = 240.94pt); clockwise 90° on the page.
	if !strings.Contains(out, "0.00000 -1.00000 1.00000\n 0.00000 85.04 240.94 cm") {
		t.Fatalf("unexpected rotation matrix:\n%s", out[strings.Index(out, "%%CONTENT%%"):])
	}
}

func TestRoundedRectWithOversizedRadiusIsStillDrawn(t *testing.T) {
	out := renderOps(t, layout.DrawOp{Kind: layout.OpRect, X: 10, Y: 10, W: 4, H: 4, StrokeColor: "#000000", StrokeWidth: 0.3, Radius: 5})
	if !regexp.MustCompile(`\d m [^\n]* l\s+[sSbBfF]`).MatchString(out) {
		t.Fatal("rounded rectangle with radius larger than the box was dropped")
	}
}

func TestDoubleLineDrawsTwoStrokes(t *testing.T) {
	out := renderOps(t, layout.DrawOp{Kind: layout.OpLine, X: 10, Y: 50, X2: 50, Y2: 50, StrokeColor: "#000000", StrokeWidth: 0.3, LineStyle: "double"})
	if n := len(regexp.MustCompile(`\d m [\d.]+ [\d.]+ l S`).FindAllString(out, -1)); n != 2 {
		t.Fatalf("double line drew %d strokes, want 2", n)
	}
}

func TestUnknownFamiliesShareOneEmbeddedFont(t *testing.T) {
	var ops []layout.DrawOp
	for i, fam := range []string{"Arial", "宋体", font.DefaultFontFamily} {
		ops = append(ops, layout.DrawOp{Kind: layout.OpText, X: 10, Y: float64(10 + 10*i), W: 50, H: 8, FontSizePt: 10, FontFamily: fam,
			Lines: []layout.TextLine{{Text: "Total", WidthMm: 10}}})
	}
	out := renderPage(t, layout.LayoutPage{Ops: ops}, "Arial", "宋体")
	if n := strings.Count(out, "/FontFile2"); n != 1 {
		t.Fatalf("embedded %d font programs for one font file, want 1", n)
	}
}

func TestBrokenImagesAreSkippedAndLenientDataURIsEmbed(t *testing.T) {
	// Unpadded URL-safe base64 wrapped with spaces, as produced by some browsers/encoders.
	good := base64.RawURLEncoding.EncodeToString(pngBytes(t, 8, 8))
	var wrapped strings.Builder
	for i := 0; i < len(good); i += 64 {
		wrapped.WriteString(good[i:min(i+64, len(good))])
		wrapped.WriteString(" ")
	}
	out := renderOps(t,
		layout.DrawOp{Kind: layout.OpImage, X: 0, Y: 0, W: 10, H: 10, DataURI: dataURI(pngBytes(t, 8, 8)[:30])},
		layout.DrawOp{Kind: layout.OpImage, X: 0, Y: 20, W: 10, H: 10, DataURI: "data:image/png;base64,not-an-image"},
		layout.DrawOp{Kind: layout.OpImage, X: 0, Y: 40, W: 10, H: 10, DataURI: "data:image/png;base64, " + wrapped.String()},
	)
	if n := strings.Count(out, "/Subtype /Image"); n != 1 {
		t.Fatalf("embedded %d images, want only the valid one", n)
	}
}

func TestImageFitModes(t *testing.T) {
	img := dataURI(pngBytes(t, 4, 2)) // 2:1
	contain := renderOps(t, layout.DrawOp{Kind: layout.OpImage, X: 10, Y: 10, W: 20, H: 20, DataURI: img})
	// 20mm × 10mm (56.69pt × 28.35pt), centred vertically.
	if !strings.Contains(contain, "56.69 0 0\n 28.35 ") {
		t.Fatalf("default fit did not keep the aspect ratio:\n%s", contain[strings.Index(contain, "%%CONTENT%%"):])
	}
	cover := renderOps(t, layout.DrawOp{Kind: layout.OpImage, X: 10, Y: 10, W: 20, H: 20, DataURI: img, Fit: "cover"})
	if !strings.Contains(cover, "113.39 0 0\n 56.69 ") || !strings.Contains(cover, "W n") {
		t.Fatal("cover fit must scale to fill the box and clip")
	}
	stretch := renderOps(t, layout.DrawOp{Kind: layout.OpImage, X: 10, Y: 10, W: 20, H: 20, DataURI: img, Fit: "stretch"})
	if !strings.Contains(stretch, "56.69 0 0\n 56.69 ") {
		t.Fatal("stretch fit must fill the box")
	}
}

func TestRectOpacityAppliesToFillAndStroke(t *testing.T) {
	out := renderOps(t, layout.DrawOp{Kind: layout.OpRect, X: 10, Y: 10, W: 20, H: 10,
		FillColor: "#FF0000", StrokeColor: "#000000", StrokeWidth: 0.3, Opacity: 0.4})
	if !strings.Contains(out, "/ca 0.400") || !strings.Contains(out, "/CA 0.400") {
		t.Fatal("no ExtGState with fill and stroke alpha 0.4")
	}
	if !regexp.MustCompile(`/GS\d+ gs\s[^Q]*\bre\b`).MatchString(out) {
		t.Fatalf("rectangle drawn without its transparency state:\n%s", out[strings.Index(out, "%%CONTENT%%"):])
	}
}

func TestEmptyFontRegistryFallsBackToDefaultCJKFontWithoutDroppingText(t *testing.T) {
	doc := &layout.LayoutDocument{
		Pages: []layout.LayoutPage{{
			PageNumber: 1,
			TotalPages: 1,
			WidthMm:    210,
			HeightMm:   297,
			Watermark:  &layout.WatermarkOp{Text: "内部样本", FontSizePt: 24, Color: "#CBD5E1", Opacity: 0.25, Angle: -30},
			Ops: []layout.DrawOp{
				{
					Kind:       layout.OpText,
					X:          15,
					Y:          20,
					W:          120,
					H:          10,
					FontSizePt: 12,
					Lines:      []layout.TextLine{{Text: "墨格报表导出文字完整性测试 ¥12,345.67", WidthMm: 80}},
				},
				{
					Kind:     layout.OpBarcode,
					X:        15,
					Y:        40,
					W:        60,
					H:        15,
					Format:   "code128",
					Content:  "IG20261210",
					ShowText: true,
				},
			},
		}},
	}
	raw, err := Render(doc, Options{Fonts: font.NewRegistry()})
	if err != nil {
		t.Fatalf("Render with empty font registry failed: %v", err)
	}
	out := inspect(t, raw)
	if !strings.Contains(out, "/FontFile2") || !strings.Contains(out, "/ToUnicode") {
		t.Fatal("PDF rendered with empty registry did not embed fallback TrueType font + ToUnicode map")
	}
	// gopdf emits hex glyph IDs as "[<XXXX...>] TJ"; verify all 3 text runs emitted non-empty glyph hex.
	matches := regexp.MustCompile(`\[<[0-9A-F]{16,}>\] TJ`).FindAllString(out, -1)
	if len(matches) < 3 {
		t.Fatalf("expected >= 3 non-empty glyph TJ runs (body + barcode caption + watermark), got %d", len(matches))
	}
}

func TestEmbeddedCJKFontRendersDigitsEnglishPunctuationAndChineseInToUnicode(t *testing.T) {
	reg := font.NewRegistry()
	if err := reg.RegisterEmbeddedFallback(); err != nil {
		t.Fatal(err)
	}
	sample := "2026 年 11 月考勤 迟到/早退 满勤率(%) 96.4 Go PDF"
	doc := &layout.LayoutDocument{
		Pages: []layout.LayoutPage{{
			PageNumber: 1, TotalPages: 1, WidthMm: 210, HeightMm: 100,
			Ops: []layout.DrawOp{{
				Kind: layout.OpText, X: 10, Y: 15, W: 180, H: 12, FontSizePt: 11,
				Lines: []layout.TextLine{{Text: sample, WidthMm: 120}},
			}},
		}},
	}
	raw, err := Render(doc, Options{Fonts: reg})
	if err != nil {
		t.Fatal(err)
	}
	// /ToUnicode stream in gopdf is uncompressed plain ASCII, whereas page content is Flate-compressed.
	combined := string(raw) + "\n" + inspect(t, raw)
	// Every non-space character (digits, /, (, %, ), ., English letters, and Chinese characters)
	// must be mapped in the PDF /ToUnicode CMap so viewers render both numbers and CJK.
	for _, ch := range []rune{'2', '0', '6', '1', '/', '(', '%', ')', '9', '.', '4', 'G', 'o', 'P', 'D', 'F', '考', '勤', '满', '率'} {
		hexCode := regexp.MustCompile(`(?i)<0*` + strconv.FormatInt(int64(ch), 16) + `>`)
		if !hexCode.MatchString(combined) {
			t.Fatalf("exported PDF /ToUnicode CMap is missing character %q (U+%04X)", ch, ch)
		}
	}
	// Also verify the inflated page content stream emitted all 39 non-empty characters in [<...>] TJ (39 * 4 = 156 hex digits).
	if !regexp.MustCompile(`\[<[0-9A-F]{140,}>\] TJ`).MatchString(combined) {
		t.Fatalf("expected full mixed ASCII+CJK TJ glyph run in PDF content stream")
	}
}

func TestNonASCIIAndSpacedFontNamesEmitCleanPDFBaseFont(t *testing.T) {
	reg := font.NewRegistry()
	if err := reg.RegisterBytes("企业黑体 2026", goregular.TTF, "brand.ttf"); err != nil {
		t.Fatal(err)
	}
	doc := &layout.LayoutDocument{
		FontsUsed: []string{"企业黑体 2026"},
		Pages: []layout.LayoutPage{{
			PageNumber: 1, TotalPages: 1, WidthMm: 100, HeightMm: 100,
			Ops: []layout.DrawOp{{
				Kind: layout.OpText, X: 10, Y: 10, W: 50, H: 10, FontSizePt: 10, FontFamily: "企业黑体 2026",
				Lines: []layout.TextLine{{Text: "Invoice 001", WidthMm: 25}},
			}},
		}},
	}
	raw, err := Render(doc, Options{Fonts: reg})
	if err != nil {
		t.Fatal(err)
	}
	out := inspect(t, raw)
	if !regexp.MustCompile(`/BaseFont /([A-Z]{6}\+)?[A-Za-z][A-Za-z0-9_-]*\r?\n`).MatchString(out) {
		t.Fatalf("malformed /BaseFont entry in PDF:\n%s", out[:min(1200, len(out))])
	}
	if !regexp.MustCompile(`\[<[0-9A-F]{20,}>\] TJ`).MatchString(out) {
		t.Fatal("custom-named font did not draw glyph hex run")
	}
}
