package pdf

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/qr"
	"github.com/signintech/gopdf"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
)

type AssetResolver func(assetID string) ([]byte, string, error)

type Options struct {
	Fonts           *font.Registry
	ResolveAsset    AssetResolver
	PrintBackground *bool // overrides page.Background.PrintBackground if non-nil
}

// Dash pattern and double-line geometry shared with the SVG renderer (mm).
const (
	dashOnMm         = 1.5
	dashOffMm        = 1.0
	doubleMinGapMm   = 0.3
	barcodeTextMm    = 3.2
	barcodeTextPt    = 7.5
	defaultTextPt    = 9.5
	fauxBoldOffsetPt = 0.22
)

// Render converts a single LayoutDocument into a pure-vector PDF with embedded CJK font subsets.
func Render(doc *layout.LayoutDocument, opts Options) ([]byte, error) {
	return RenderBatch([]*layout.LayoutDocument{doc}, opts)
}

// RenderBatch merges multiple LayoutDocuments into a single vector PDF sharing one embedded font subset.
func RenderBatch(docs []*layout.LayoutDocument, opts Options) ([]byte, error) {
	if len(docs) == 0 {
		return nil, fmt.Errorf("inkgrid.render.empty_document: 无可渲染文档")
	}
	if opts.Fonts == nil {
		opts.Fonts = font.Default()
	}

	// Pick initial page size from first page
	initW, initH := 210.0, 297.0
	for _, d := range docs {
		if d != nil && len(d.Pages) > 0 {
			initW = d.Pages[0].WidthMm
			initH = d.Pages[0].HeightMm
			break
		}
	}

	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{
		PageSize: gopdf.Rect{W: layout.MMToPt(initW), H: layout.MMToPt(initH)},
		Unit:     gopdf.UnitPT,
	})

	// Requested families resolve to registry entries; every distinct font file is embedded once,
	// however many family names (or unknown families falling back to it) point at it.
	aliasOf := map[string]string{}  // requested family -> PDF font name ("" = unavailable)
	embedded := map[string]string{} // font file key -> PDF font name
	usedNames := map[string]bool{}  // PDF internal font names already added to gopdf
	tryEmbedEntry := func(fe *font.FontEntry) string {
		if fe == nil || len(fe.Data) == 0 {
			return ""
		}
		key := fe.Path
		if key == "" {
			key = "family:" + fe.Family
		}
		if a, ok := embedded[key]; ok {
			return a
		}
		pdfName := sanitizePDFFontName(fe.Family, len(usedNames)+1)
		for usedNames[pdfName] {
			pdfName = fmt.Sprintf("%s-%d", pdfName, len(usedNames)+1)
		}
		if err := pdf.AddTTFFontData(pdfName, fe.Data); err != nil {
			return ""
		}
		usedNames[pdfName] = true
		embedded[key] = pdfName
		return pdfName
	}

	var registerFont func(string) string
	registerFont = func(family string) string {
		if family == "" {
			family = font.DefaultFontFamily
		}
		if alias, ok := aliasOf[family]; ok {
			return alias
		}
		alias := tryEmbedEntry(opts.Fonts.Get(family))
		if alias == "" && opts.Fonts != font.Default() {
			alias = tryEmbedEntry(font.Default().Get(family))
		}
		if alias == "" && family != font.DefaultFontFamily {
			alias = registerFont(font.DefaultFontFamily)
		}
		aliasOf[family] = alias
		return alias
	}

	defaultAlias := registerFont(font.DefaultFontFamily)
	if defaultAlias == "" && docsHaveText(docs) {
		return nil, fmt.Errorf("inkgrid.render.font_unavailable: 未找到可用的 TrueType 字体，无法导出包含文字的 PDF")
	}
	for _, d := range docs {
		if d == nil {
			continue
		}
		for _, f := range d.FontsUsed {
			registerFont(f)
		}
	}

	for _, doc := range docs {
		if doc == nil {
			continue
		}
		for _, page := range doc.Pages {
			pdf.AddPageWithOption(gopdf.PageOption{
				PageSize: &gopdf.Rect{W: layout.MMToPt(page.WidthMm), H: layout.MMToPt(page.HeightMm)},
			})

			// 1. Optional pre-printed form background (only when PrintBackground is true)
			if page.Background != nil {
				shouldPrint := page.Background.PrintBackground
				if opts.PrintBackground != nil {
					shouldPrint = *opts.PrintBackground
				}
				if shouldPrint {
					bg := page.Background
					drawImage(pdf, loadImage(bg.AssetID, bg.DataURI, opts.ResolveAsset),
						bg.XMm, bg.YMm, bg.WidthMm, bg.HeightMm, bg.Opacity, "stretch")
				}
			}

			// 2. Sort ops stably by ZIndex
			ops := append([]layout.DrawOp(nil), page.Ops...)
			sort.SliceStable(ops, func(i, j int) bool { return ops[i].ZIndex < ops[j].ZIndex })

			for _, op := range ops {
				switch op.Kind {
				case layout.OpRect:
					drawRect(pdf, op)
				case layout.OpLine:
					drawLine(pdf, op)
				case layout.OpText:
					if fam := registerFont(op.FontFamily); fam != "" {
						drawText(pdf, op, fam)
					}
				case layout.OpBarcode:
					drawBarcode(pdf, op, registerFont(font.DefaultFontFamily))
				case layout.OpQRCode:
					drawQRCode(pdf, op)
				case layout.OpImage:
					drawImage(pdf, loadImage(op.AssetID, op.DataURI, opts.ResolveAsset), op.X, op.Y, op.W, op.H, op.Opacity, op.Fit)
				}
			}

			// 3. Optional Watermark
			if page.Watermark != nil && page.Watermark.Text != "" {
				if fam := registerFont(page.Watermark.FontFamily); fam != "" {
					drawWatermark(pdf, page, fam)
				}
			}
		}
	}

	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("inkgrid.render.pdf_write_failed: %w", err)
	}
	return buf.Bytes(), nil
}

// rotateAbout opens a rotation scope (closed by pdf.RotateReset) of deg degrees about (cxMm, cyMm).
// The layout IR follows the SVG/CSS convention (positive = clockwise on the page); gopdf rotates
// counter-clockwise, hence the sign flip.
func rotateAbout(pdf *gopdf.GoPdf, deg, cxMm, cyMm float64) {
	pdf.Rotate(-deg, layout.MMToPt(cxMm), layout.MMToPt(cyMm))
}

// setLineStyle applies the dash pattern of an IR line style ("double" is drawn as two solid strokes).
func setLineStyle(pdf *gopdf.GoPdf, style string) {
	if style == "dashed" {
		pdf.SetCustomLineType([]float64{layout.MMToPt(dashOnMm), layout.MMToPt(dashOffMm)}, 0)
	} else {
		pdf.SetLineType("solid")
	}
}

// doubleOffsetMm is the distance of each stroke of a "double" line from the nominal centre line:
// two strokes of the given width separated by a clear gap of at least doubleMinGapMm.
func doubleOffsetMm(strokeWidthMm float64) float64 {
	return (strokeWidthMm + math.Max(strokeWidthMm, doubleMinGapMm)) / 2
}

func drawRect(pdf *gopdf.GoPdf, op layout.DrawOp) {
	hasFill := op.FillColor != ""
	hasStroke := op.StrokeColor != "" && op.StrokeWidth > 0
	if !hasFill && !hasStroke {
		return
	}
	// Opacity applies to fill and stroke alike; 0 means unset (opaque), as in SVG and raster.
	if op.Opacity > 0 && op.Opacity < 1 {
		_ = pdf.SetTransparency(gopdf.Transparency{Alpha: op.Opacity, BlendModeType: gopdf.NormalBlendMode})
		defer pdf.ClearTransparency()
	}
	if hasFill {
		r, g, b := parseHexColor(op.FillColor)
		pdf.SetFillColor(r, g, b)
	}
	if hasStroke {
		r, g, b := parseHexColor(op.StrokeColor)
		pdf.SetStrokeColor(r, g, b)
		pdf.SetLineWidth(layout.MMToPt(op.StrokeWidth))
		setLineStyle(pdf, op.LineStyle)
	}

	if hasStroke && op.LineStyle == "double" {
		if hasFill {
			roundRect(pdf, op.X, op.Y, op.W, op.H, op.Radius, "F")
		}
		d := doubleOffsetMm(op.StrokeWidth)
		roundRect(pdf, op.X-d, op.Y-d, op.W+2*d, op.H+2*d, op.Radius+d, "D")
		if op.W > 2*d && op.H > 2*d {
			roundRect(pdf, op.X+d, op.Y+d, op.W-2*d, op.H-2*d, math.Max(op.Radius-d, 0), "D")
		}
	} else {
		style := "F"
		if hasFill && hasStroke {
			style = "DF"
		} else if hasStroke {
			style = "D"
		}
		roundRect(pdf, op.X, op.Y, op.W, op.H, op.Radius, style)
	}
	pdf.SetLineType("solid")
}

// roundRect draws a (rounded) rectangle in mm; the corner radius is clamped to half the shorter
// side, as in SVG, instead of letting gopdf reject the shape.
func roundRect(pdf *gopdf.GoPdf, x, y, w, h, radius float64, style string) {
	radius = math.Min(radius, math.Min(w, h)/2)
	if radius > 0 {
		_ = pdf.Rectangle(layout.MMToPt(x), layout.MMToPt(y), layout.MMToPt(x+w), layout.MMToPt(y+h), style, layout.MMToPt(radius), 8)
		return
	}
	pdf.RectFromUpperLeftWithStyle(layout.MMToPt(x), layout.MMToPt(y), layout.MMToPt(w), layout.MMToPt(h), style)
}

func drawLine(pdf *gopdf.GoPdf, op layout.DrawOp) {
	if op.StrokeWidth <= 0 {
		return
	}
	r, g, b := parseHexColor(op.StrokeColor)
	pdf.SetStrokeColor(r, g, b)
	pdf.SetLineWidth(layout.MMToPt(op.StrokeWidth))
	setLineStyle(pdf, op.LineStyle)
	line := func(x1, y1, x2, y2 float64) {
		pdf.Line(layout.MMToPt(x1), layout.MMToPt(y1), layout.MMToPt(x2), layout.MMToPt(y2))
	}
	dx, dy := op.X2-op.X, op.Y2-op.Y
	if length := math.Hypot(dx, dy); op.LineStyle == "double" && length > 0 {
		d := doubleOffsetMm(op.StrokeWidth)
		nx, ny := -dy/length*d, dx/length*d
		line(op.X+nx, op.Y+ny, op.X2+nx, op.Y2+ny)
		line(op.X-nx, op.Y-ny, op.X2-nx, op.Y2-ny)
	} else {
		line(op.X, op.Y, op.X2, op.Y2)
	}
	pdf.SetLineType("solid")
}

func drawText(pdf *gopdf.GoPdf, op layout.DrawOp, family string) {
	if len(op.Lines) == 0 {
		return
	}
	fs := op.FontSizePt
	if fs <= 0 {
		fs = defaultTextPt
	}
	_ = pdf.SetFont(family, "", fs)
	r, g, b := parseHexColor(op.Color)
	pdf.SetTextColor(r, g, b)

	if op.Rotation != 0 {
		rotateAbout(pdf, op.Rotation, op.X+op.W/2, op.Y+op.H/2)
		defer pdf.RotateReset()
	}

	for _, ln := range op.Lines {
		if ln.Text == "" {
			continue
		}
		lx := layout.MMToPt(op.X + ln.OffsetX)
		ly := layout.MMToPt(op.Y + ln.OffsetY)
		pdf.SetXY(lx, ly)
		_ = pdf.Cell(nil, ln.Text)
		if op.Bold {
			// Faux bold (single-weight CJK TTF subsets have no bold face): overprint with a micro offset.
			pdf.SetXY(lx+fauxBoldOffsetPt, ly)
			_ = pdf.Cell(nil, ln.Text)
		}
		if op.Underline || op.Strikethrough {
			pdf.SetStrokeColor(r, g, b)
			pdf.SetLineWidth(math.Max(fs*0.06, 0.5))
			pdf.SetLineType("solid")
			wPt := layout.MMToPt(ln.WidthMm)
			if op.Underline {
				uy := ly + fs*1.08
				pdf.Line(lx, uy, lx+wPt, uy)
			}
			if op.Strikethrough {
				sy := ly + fs*0.52
				pdf.Line(lx, sy, lx+wPt, sy)
			}
		}
	}
}

// encodeBarcode encodes a 1D barcode; content invalid for the requested symbology (e.g. an EAN-13
// with a wrong check digit) falls back to Code128 so the value still prints and scans.
func encodeBarcode(format, content string) barcode.Barcode {
	var bc barcode.Barcode
	var err error
	switch strings.ToLower(format) {
	case "ean13":
		bc, err = ean.Encode(content)
	case "code39":
		bc, err = code39.Encode(content, false, true)
	default:
		bc, err = code128.Encode(content)
	}
	if err != nil || bc == nil {
		if bc, err = code128.Encode(content); err != nil {
			return nil
		}
	}
	return bc
}

// drawBarcode renders crisp pure-vector 1D barcode rectangles (zero blurry raster scaling!).
func drawBarcode(pdf *gopdf.GoPdf, op layout.DrawOp, family string) {
	if strings.TrimSpace(op.Content) == "" {
		return
	}
	bc := encodeBarcode(op.Format, op.Content)
	if bc == nil {
		return
	}
	bounds := bc.Bounds()
	cols := bounds.Dx()
	if cols <= 0 {
		return
	}

	textH := 0.0
	if op.ShowText {
		textH = barcodeTextMm
	}
	barH := math.Max(2.0, op.H-textH)
	modW := op.W / float64(cols)

	if op.Rotation != 0 {
		rotateAbout(pdf, op.Rotation, op.X+op.W/2, op.Y+op.H/2)
		defer pdf.RotateReset()
	}

	pdf.SetFillColor(0, 0, 0)
	// Merge adjacent black bars into single vector rectangles for tiny PDF size & ultra-crisp edges
	yMid := bounds.Min.Y + bounds.Dy()/2
	for x := 0; x < cols; {
		if isDark(bc.At(bounds.Min.X+x, yMid)) {
			run := 1
			for x+run < cols && isDark(bc.At(bounds.Min.X+x+run, yMid)) {
				run++
			}
			rx := layout.MMToPt(op.X + float64(x)*modW)
			ry := layout.MMToPt(op.Y)
			rw := layout.MMToPt(float64(run) * modW)
			rh := layout.MMToPt(barH)
			pdf.RectFromUpperLeftWithStyle(rx, ry, rw, rh, "F")
			x += run
		} else {
			x++
		}
	}

	if op.ShowText && family != "" {
		// Human-readable text shows what is encoded (EAN-13 includes the computed check digit).
		text := bc.Content()
		_ = pdf.SetFont(family, "", barcodeTextPt)
		pdf.SetTextColor(15, 23, 42)
		tw, _ := pdf.MeasureTextWidth(text)
		tx := layout.MMToPt(op.X) + (layout.MMToPt(op.W)-tw)/2
		if tx < layout.MMToPt(op.X) {
			tx = layout.MMToPt(op.X)
		}
		pdf.SetXY(tx, layout.MMToPt(op.Y+barH+0.4))
		_ = pdf.Cell(nil, text)
	}
}

// drawQRCode renders crisp pure-vector QR code modules.
func drawQRCode(pdf *gopdf.GoPdf, op layout.DrawOp) {
	if strings.TrimSpace(op.Content) == "" {
		return
	}
	bc, err := qr.Encode(op.Content, qrLevel(op.ECLevel), qr.Auto)
	if err != nil || bc == nil {
		return
	}
	bounds := bc.Bounds()
	n := bounds.Dx()
	if n <= 0 {
		return
	}
	side := math.Min(op.W, op.H)
	cellMm := side / float64(n)
	startX := op.X + (op.W-side)/2
	startY := op.Y + (op.H-side)/2

	pdf.SetFillColor(0, 0, 0)
	for row := range n {
		for col := 0; col < n; {
			if isDark(bc.At(bounds.Min.X+col, bounds.Min.Y+row)) {
				run := 1
				for col+run < n && isDark(bc.At(bounds.Min.X+col+run, bounds.Min.Y+row)) {
					run++
				}
				pdf.RectFromUpperLeftWithStyle(
					layout.MMToPt(startX+float64(col)*cellMm),
					layout.MMToPt(startY+float64(row)*cellMm),
					layout.MMToPt(float64(run)*cellMm)+0.05,
					layout.MMToPt(cellMm)+0.05,
					"F",
				)
				col += run
			} else {
				col++
			}
		}
	}
}

func qrLevel(level string) qr.ErrorCorrectionLevel {
	switch strings.ToUpper(level) {
	case "L":
		return qr.L
	case "Q":
		return qr.Q
	case "H":
		return qr.H
	default:
		return qr.M
	}
}

// loadImage returns the image bytes from a data URI, or else from the asset resolver.
func loadImage(assetID, dataURI string, resolve AssetResolver) []byte {
	if raw := decodeDataURI(dataURI); len(raw) > 0 {
		return raw
	}
	if assetID != "" && resolve != nil {
		if b, _, err := resolve(assetID); err == nil {
			return b
		}
	}
	return nil
}

// decodeDataURI decodes "data:[mime][;base64],payload". Base64 payloads may be wrapped (MIME line
// breaks), unpadded or URL-safe; other payloads are percent-encoded.
func decodeDataURI(uri string) []byte {
	head, payload, ok := strings.Cut(uri, ",")
	if !ok {
		return nil
	}
	if !strings.HasSuffix(strings.ToLower(head), ";base64") {
		s, err := url.PathUnescape(payload)
		if err != nil {
			return nil
		}
		return []byte(s)
	}
	payload = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, payload)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(payload); err == nil {
			return b
		}
	}
	return nil
}

// drawImage places raw image bytes into the box (mm) per fit: "contain" (default) keeps the aspect
// ratio inside the box, "cover" fills the box and clips the overflow, "stretch"/"fill" distorts to
// the box. Undecodable images are skipped so one broken asset never aborts the document.
func drawImage(pdf *gopdf.GoPdf, raw []byte, x, y, w, h, opacity float64, fit string) {
	if len(raw) == 0 || w <= 0 || h <= 0 {
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return
	}
	holder, err := gopdf.ImageHolderByBytes(raw)
	if err != nil {
		return
	}
	dx, dy, dw, dh := x, y, w, h
	cover := fit == "cover"
	if fit != "stretch" && fit != "fill" {
		sx, sy := w/float64(cfg.Width), h/float64(cfg.Height)
		s := math.Min(sx, sy)
		if cover {
			s = math.Max(sx, sy)
		}
		dw, dh = float64(cfg.Width)*s, float64(cfg.Height)*s
		dx, dy = x+(w-dw)/2, y+(h-dh)/2
	}
	opts := gopdf.ImageOptions{
		X:    layout.MMToPt(dx),
		Y:    layout.MMToPt(dy),
		Rect: &gopdf.Rect{W: layout.MMToPt(dw), H: layout.MMToPt(dh)},
	}
	if opacity > 0 && opacity < 1.0 {
		opts.Transparency = &gopdf.Transparency{Alpha: opacity, BlendModeType: gopdf.NormalBlendMode}
	}
	if cover {
		x0, y0, x1, y1 := layout.MMToPt(x), layout.MMToPt(y), layout.MMToPt(x+w), layout.MMToPt(y+h)
		pdf.SaveGraphicsState()
		pdf.ClipPolygon([]gopdf.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}})
		defer pdf.RestoreGraphicsState()
	}
	_ = pdf.ImageByHolderWithOptions(holder, opts)
}

func drawWatermark(pdf *gopdf.GoPdf, page layout.LayoutPage, family string) {
	wm := page.Watermark
	_ = pdf.SetFont(family, "", wm.FontSizePt)
	r, g, b := parseHexColor(wm.Color)
	pdf.SetTextColor(r, g, b)
	if wm.Opacity > 0 && wm.Opacity < 1.0 {
		_ = pdf.SetTransparency(gopdf.Transparency{Alpha: wm.Opacity, BlendModeType: gopdf.NormalBlendMode})
		defer pdf.ClearTransparency()
	}
	cx, cy := page.WidthMm/2, page.HeightMm/2
	if wm.Angle != 0 {
		rotateAbout(pdf, wm.Angle, cx, cy)
	}
	tw, _ := pdf.MeasureTextWidth(wm.Text)
	pdf.SetXY(layout.MMToPt(cx)-tw/2, layout.MMToPt(cy)-wm.FontSizePt/2)
	_ = pdf.Cell(nil, wm.Text)
	if wm.Angle != 0 {
		pdf.RotateReset()
	}
}

func isDark(c color.Color) bool {
	r, g, b, a := c.RGBA()
	if a < 0x8000 {
		return false
	}
	return (r+g+b)/3 < 0x8000
}

// sanitizePDFFontName keeps PDF /BaseFont names strictly ASCII and delimiter-free so custom
// uploaded fonts with spaces or CJK filenames never emit malformed PDF name tokens.
func sanitizePDFFontName(family string, seq int) string {
	var b strings.Builder
	for _, r := range family {
		switch {
		case (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-_")
	if s == "" {
		return fmt.Sprintf("IGFont%d", seq)
	}
	if c := s[0]; !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
		return "IGFont_" + s
	}
	return s
}

func docsHaveText(docs []*layout.LayoutDocument) bool {
	for _, d := range docs {
		if d == nil {
			continue
		}
		for _, p := range d.Pages {
			if p.Watermark != nil && p.Watermark.Text != "" {
				return true
			}
			for _, op := range p.Ops {
				if op.Kind == layout.OpText {
					for _, ln := range op.Lines {
						if ln.Text != "" {
							return true
						}
					}
				}
				if op.Kind == layout.OpBarcode && op.ShowText && strings.TrimSpace(op.Content) != "" {
					return true
				}
			}
		}
	}
	return false
}

func parseHexColor(hex string) (uint8, uint8, uint8) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return 15, 23, 42
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 15, 23, 42
	}
	return uint8((v >> 16) & 0xFF), uint8((v >> 8) & 0xFF), uint8(v & 0xFF)
}
