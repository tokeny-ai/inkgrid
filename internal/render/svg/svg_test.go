package svg

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/pkg/layout"
)

type element struct {
	name  string
	attrs map[string]string
	text  string
}

// parseSVG decodes the document with encoding/xml (failing the test on malformed XML) and returns
// every element with its attributes and direct character data.
func parseSVG(t *testing.T, doc string) []element {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(doc))
	var out []element
	var stack []int
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("SVG is not well-formed XML: %v\n%s", err, doc)
		}
		switch tk := tok.(type) {
		case xml.StartElement:
			e := element{name: tk.Name.Local, attrs: map[string]string{}}
			for _, a := range tk.Attr {
				e.attrs[a.Name.Local] = a.Value
			}
			out = append(out, e)
			stack = append(stack, len(out)-1)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				out[stack[len(stack)-1]].text += string(tk)
			}
		}
	}
	return out
}

func find(els []element, name string) []element {
	var out []element
	for _, e := range els {
		if e.name == name {
			out = append(out, e)
		}
	}
	return out
}

func page(ops ...layout.DrawOp) *layout.LayoutPage {
	return &layout.LayoutPage{PageNumber: 1, TotalPages: 1, WidthMm: 100, HeightMm: 100, Ops: ops}
}

func TestSVGColorsCannotInjectAttributes(t *testing.T) {
	evil := `red" onload="alert(1)`
	p := page(
		layout.DrawOp{Kind: layout.OpRect, X: 1, Y: 1, W: 10, H: 10, FillColor: evil, StrokeColor: evil, StrokeWidth: 0.2},
		layout.DrawOp{Kind: layout.OpLine, X: 1, Y: 1, X2: 10, Y2: 1, StrokeColor: evil, StrokeWidth: 0.2},
		layout.DrawOp{Kind: layout.OpText, X: 1, Y: 1, W: 20, H: 5, FontSizePt: 9, Color: evil, Lines: []layout.TextLine{{Text: "x"}}},
	)
	p.Watermark = &layout.WatermarkOp{Text: "W", FontSizePt: 20, Color: evil, Opacity: 0.2, Angle: -30}
	for _, e := range parseSVG(t, RenderPage(p)) {
		if _, ok := e.attrs["onload"]; ok {
			t.Fatalf("<%s> gained an injected onload attribute: %v", e.name, e.attrs)
		}
	}
}

func TestSVGControlCharactersKeepDocumentWellFormed(t *testing.T) {
	p := page(layout.DrawOp{Kind: layout.OpText, X: 1, Y: 1, W: 40, H: 5, FontSizePt: 9,
		Lines: []layout.TextLine{{Text: "备注\x0b第二\x00行 <b>&"}}})
	texts := find(parseSVG(t, RenderPage(p)), "text")
	if len(texts) != 1 || texts[0].text != "备注第二行 <b>&" {
		t.Fatalf("text elements = %+v", texts)
	}
}

func TestSVGTextStyleAndRotation(t *testing.T) {
	p := page(layout.DrawOp{Kind: layout.OpText, X: 10, Y: 20, W: 30, H: 8, FontSizePt: 9, Rotation: 90,
		Italic: true, Underline: true, Strikethrough: true, Lines: []layout.TextLine{{Text: "斜体"}}})
	els := parseSVG(t, RenderPage(p))
	txt := find(els, "text")[0]
	if txt.attrs["font-style"] != "italic" {
		t.Errorf("italic missing: %v", txt.attrs)
	}
	if txt.attrs["text-decoration"] != "underline line-through" {
		t.Errorf("decoration = %q", txt.attrs["text-decoration"])
	}
	g := find(els, "g")
	if len(g) != 1 || g[0].attrs["transform"] != "rotate(90.00 25.00 24.00)" {
		t.Fatalf("rotation group = %+v, want rotate about the box centre", g)
	}
}

func TestSVGBarcodeShowsEncodedTextAndFallsBack(t *testing.T) {
	p := page(
		// 12 digits: the encoder appends the check digit, which the human-readable line must show.
		layout.DrawOp{Kind: layout.OpBarcode, X: 5, Y: 5, W: 60, H: 15, Format: "ean13", Content: "690123456789", ShowText: true},
		// Invalid EAN-13 (letters) prints as Code128 like the PDF renderer does.
		layout.DrawOp{Kind: layout.OpBarcode, X: 5, Y: 30, W: 60, H: 15, Format: "ean13", Content: "SKU-1", ShowText: true},
	)
	els := parseSVG(t, RenderPage(p))
	var texts []string
	for _, e := range find(els, "text") {
		texts = append(texts, e.text)
	}
	if len(texts) != 2 || texts[0] != "6901234567892" || texts[1] != "SKU-1" {
		t.Fatalf("barcode texts = %q", texts)
	}
	bars := 0
	for _, r := range find(els, "rect") {
		if r.attrs["fill"] == "#000" && r.attrs["y"] == "30.00" {
			bars++
		}
	}
	if bars == 0 {
		t.Fatal("invalid EAN-13 content rendered no bars")
	}
}

func TestSVGQRCodeHonoursErrorCorrectionLevel(t *testing.T) {
	render := func(level string) int {
		p := page(layout.DrawOp{Kind: layout.OpQRCode, X: 0, Y: 0, W: 40, H: 40, Content: "https://inkgrid.dev/track/IG9876543210CN", ECLevel: level})
		return len(RenderPage(p))
	}
	if render("L") == render("H") {
		t.Fatal("QR output identical for EC levels L and H")
	}
}

func TestSVGZeroOpacityMeansOpaqueAndLineDefaultsToInk(t *testing.T) {
	p := page(layout.DrawOp{Kind: layout.OpLine, X: 0, Y: 0, X2: 10, Y2: 0, StrokeWidth: 0.3})
	p.Background = &layout.PageBg{DataURI: "data:image/png;base64,AAAA", WidthMm: 100, HeightMm: 100, PrintBackground: true}
	p.Watermark = &layout.WatermarkOp{Text: "样本", FontSizePt: 20, Color: "#CBD5E1"}
	els := parseSVG(t, RenderPage(p))
	if img := find(els, "image"); len(img) != 1 || img[0].attrs["opacity"] != "1.00" {
		t.Fatalf("background image = %+v", img)
	}
	if wm := find(els, "text"); wm[0].attrs["fill-opacity"] != "1.00" {
		t.Fatalf("watermark fill-opacity = %q", wm[0].attrs["fill-opacity"])
	}
	if ln := find(els, "line"); ln[0].attrs["stroke"] != "#0F172A" {
		t.Fatalf("line stroke = %q", ln[0].attrs["stroke"])
	}
}

func TestSVGDoubleLineDrawsTwoStrokes(t *testing.T) {
	p := page(layout.DrawOp{Kind: layout.OpLine, X: 0, Y: 10, X2: 50, Y2: 10, StrokeColor: "#000", StrokeWidth: 0.3, LineStyle: "double"})
	lines := find(parseSVG(t, RenderPage(p)), "line")
	if len(lines) != 2 || lines[0].attrs["y1"] == lines[1].attrs["y1"] {
		t.Fatalf("double line = %+v", lines)
	}
}

func TestSVGImageFitAndHrefSafety(t *testing.T) {
	p := page(
		layout.DrawOp{Kind: layout.OpImage, X: 0, Y: 0, W: 10, H: 10, DataURI: "data:image/png;base64,AAAA", Fit: "cover"},
		layout.DrawOp{Kind: layout.OpImage, X: 0, Y: 0, W: 10, H: 10, DataURI: "data:image/png;base64,AAAA", Fit: "stretch"},
		layout.DrawOp{Kind: layout.OpImage, X: 0, Y: 0, W: 10, H: 10, DataURI: "javascript:alert(1)"},
		layout.DrawOp{Kind: layout.OpImage, X: 0, Y: 0, W: 10, H: 10, AssetID: "../../admin?x=1"},
	)
	imgs := find(parseSVG(t, RenderPage(p)), "image")
	if len(imgs) != 3 {
		t.Fatalf("images = %+v (javascript: href must be dropped)", imgs)
	}
	if imgs[0].attrs["preserveAspectRatio"] != "xMidYMid slice" || imgs[1].attrs["preserveAspectRatio"] != "none" {
		t.Fatalf("fit mapping = %q, %q", imgs[0].attrs["preserveAspectRatio"], imgs[1].attrs["preserveAspectRatio"])
	}
	if href := imgs[2].attrs["href"]; href != "/api/v1/assets/..%2F..%2Fadmin%3Fx=1" {
		t.Fatalf("asset href = %q", href)
	}
}
