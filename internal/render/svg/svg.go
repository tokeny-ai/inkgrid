package svg

import (
	"fmt"
	"html"
	"math"
	"net/url"
	"sort"
	"strings"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/qr"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
)

// Defaults and geometry shared with the PDF renderer so both outputs match (mm / pt).
const (
	defaultInk     = "#0F172A"
	defaultTextPt  = 9.5
	dashPattern    = "1.5,1"
	doubleMinGapMm = 0.3
	barcodeTextMm  = 3.2
	barcodeTextPt  = 7.5
)

// RenderPage renders a single LayoutPage into a crisp standalone vector SVG in physical mm units,
// measuring baselines with the default font registry. Every template- or data-derived string is
// XML-escaped (and stripped of characters XML forbids), so report content can never inject markup
// or break the document.
func RenderPage(page *layout.LayoutPage) string {
	return renderPage(page, font.Default())
}

// renderPage draws the page exactly as the PDF renderer does: the background only when it is
// marked for printing, and every text baseline at the em box top + the font's typographic ascender.
func renderPage(page *layout.LayoutPage, fonts *font.Registry) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" width="%.2fmm" height="%.2fmm" viewBox="0 0 %.2f %.2f">`,
		page.WidthMm, page.HeightMm, page.WidthMm, page.HeightMm)
	fmt.Fprintf(&sb, `<rect x="0" y="0" width="%.2f" height="%.2f" fill="#ffffff"/>`, page.WidthMm, page.HeightMm)

	if bg := page.Background; bg != nil && bg.PrintBackground {
		if href := imageHref(bg.AssetID, bg.DataURI); href != "" {
			fmt.Fprintf(&sb, `<image href="%s" x="%.2f" y="%.2f" width="%.2f" height="%.2f" opacity="%.2f" preserveAspectRatio="none"/>`,
				href, bg.XMm, bg.YMm, bg.WidthMm, bg.HeightMm, opacity(bg.Opacity))
		}
	}

	ops := append([]layout.DrawOp(nil), page.Ops...)
	sort.SliceStable(ops, func(i, j int) bool { return ops[i].ZIndex < ops[j].ZIndex })

	for _, op := range ops {
		switch op.Kind {
		case layout.OpRect:
			renderRect(&sb, op)
		case layout.OpLine:
			renderLine(&sb, op)
		case layout.OpText:
			renderText(&sb, op, fonts.Get(op.FontFamily).AscentEm())
		case layout.OpImage:
			if href := imageHref(op.AssetID, op.DataURI); href != "" {
				fmt.Fprintf(&sb, `<image href="%s" x="%.2f" y="%.2f" width="%.2f" height="%.2f" opacity="%.2f" preserveAspectRatio="%s"/>`,
					href, op.X, op.Y, op.W, op.H, opacity(op.Opacity), aspectRatio(op.Fit))
			}
		case layout.OpBarcode:
			renderBarcodeSVG(&sb, op, fonts.Get(font.DefaultFontFamily).AscentEm())
		case layout.OpQRCode:
			renderQRSVG(&sb, op)
		}
	}
	if wm := page.Watermark; wm != nil && wm.Text != "" {
		cx, cy := page.WidthMm/2, page.HeightMm/2
		fsMm := layout.PtToMM(wm.FontSizePt)
		baseline := cy - fsMm/2 + fonts.Get(wm.FontFamily).AscentEm()*fsMm
		fmt.Fprintf(&sb, `<text x="%.2f" y="%.2f" font-family="%s, sans-serif" font-size="%.2f" fill="%s" fill-opacity="%.2f" text-anchor="middle" transform="rotate(%.1f %.2f %.2f)">%s</text>`,
			cx, baseline, attr(fontFamily(wm.FontFamily)), fsMm, attr(orDefault(wm.Color, "#CBD5E1")), opacity(wm.Opacity), wm.Angle, cx, cy, text(wm.Text))
	}
	sb.WriteString(`</svg>`)
	return sb.String()
}

func renderRect(sb *strings.Builder, op layout.DrawOp) {
	fill := attr(orDefault(op.FillColor, "none"))
	stroke := "none"
	if op.StrokeColor != "" && op.StrokeWidth > 0 {
		stroke = attr(op.StrokeColor)
	}
	extra := ""
	if op.Opacity > 0 && op.Opacity < 1 {
		extra = fmt.Sprintf(` opacity="%.2f"`, op.Opacity)
	}
	if stroke != "none" && op.LineStyle == "double" {
		if fill != "none" {
			fmt.Fprintf(sb, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.2f" fill="%s"%s/>`,
				op.X, op.Y, op.W, op.H, op.Radius, fill, extra)
		}
		d := doubleOffsetMm(op.StrokeWidth)
		fmt.Fprintf(sb, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.2f" fill="none" stroke="%s" stroke-width="%.2f"%s/>`,
			op.X-d, op.Y-d, op.W+2*d, op.H+2*d, op.Radius+d, stroke, op.StrokeWidth, extra)
		if op.W > 2*d && op.H > 2*d {
			fmt.Fprintf(sb, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.2f" fill="none" stroke="%s" stroke-width="%.2f"%s/>`,
				op.X+d, op.Y+d, op.W-2*d, op.H-2*d, math.Max(op.Radius-d, 0), stroke, op.StrokeWidth, extra)
		}
		return
	}
	if op.LineStyle == "dashed" {
		extra += ` stroke-dasharray="` + dashPattern + `"`
	}
	fmt.Fprintf(sb, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.2f" fill="%s" stroke="%s" stroke-width="%.2f"%s/>`,
		op.X, op.Y, op.W, op.H, op.Radius, fill, stroke, op.StrokeWidth, extra)
}

func renderLine(sb *strings.Builder, op layout.DrawOp) {
	if op.StrokeWidth <= 0 {
		return
	}
	stroke := attr(orDefault(op.StrokeColor, defaultInk))
	line := func(x1, y1, x2, y2 float64, dash string) {
		capAttr := ""
		if dash == "" && (math.Abs(x1-x2) < 0.001 || math.Abs(y1-y2) < 0.001) {
			capAttr = ` stroke-linecap="square"`
		}
		fmt.Fprintf(sb, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="%.2f"%s%s/>`,
			x1, y1, x2, y2, stroke, op.StrokeWidth, capAttr, dash)
	}
	dx, dy := op.X2-op.X, op.Y2-op.Y
	switch length := math.Hypot(dx, dy); {
	case op.LineStyle == "double" && length > 0:
		d := doubleOffsetMm(op.StrokeWidth)
		nx, ny := -dy/length*d, dx/length*d
		line(op.X+nx, op.Y+ny, op.X2+nx, op.Y2+ny, "")
		line(op.X-nx, op.Y-ny, op.X2-nx, op.Y2-ny, "")
	case op.LineStyle == "dashed":
		line(op.X, op.Y, op.X2, op.Y2, ` stroke-dasharray="`+dashPattern+`"`)
	default:
		line(op.X, op.Y, op.X2, op.Y2, "")
	}
}

func renderText(sb *strings.Builder, op layout.DrawOp, ascentEm float64) {
	if len(op.Lines) == 0 {
		return
	}
	fs := op.FontSizePt
	if fs <= 0 {
		fs = defaultTextPt
	}
	style := ""
	if op.Bold {
		style += ` font-weight="700"`
	}
	if op.Italic {
		style += ` font-style="italic"`
	}
	var deco []string
	if op.Underline {
		deco = append(deco, "underline")
	}
	if op.Strikethrough {
		deco = append(deco, "line-through")
	}
	if len(deco) > 0 {
		style += ` text-decoration="` + strings.Join(deco, " ") + `"`
	}
	if op.Rotation != 0 {
		fmt.Fprintf(sb, `<g transform="rotate(%.2f %.2f %.2f)">`, op.Rotation, op.X+op.W/2, op.Y+op.H/2)
	}
	fsMm := layout.PtToMM(fs)
	for _, ln := range op.Lines {
		if ln.Text == "" {
			continue
		}
		fmt.Fprintf(sb, `<text x="%.2f" y="%.2f" font-family="%s, sans-serif" font-size="%.2f"%s fill="%s" xml:space="preserve">%s</text>`,
			op.X+ln.OffsetX, op.Y+ln.OffsetY+ascentEm*fsMm, attr(fontFamily(op.FontFamily)), fsMm, style, attr(orDefault(op.Color, defaultInk)), text(ln.Text))
	}
	if op.Rotation != 0 {
		sb.WriteString(`</g>`)
	}
}

// encodeBarcode mirrors the PDF renderer: content invalid for the requested symbology falls back to
// Code128 so preview and print show the same symbol.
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

func renderBarcodeSVG(sb *strings.Builder, op layout.DrawOp, captionAscentEm float64) {
	if strings.TrimSpace(op.Content) == "" {
		return
	}
	bc := encodeBarcode(op.Format, op.Content)
	if bc == nil {
		return
	}
	b := bc.Bounds()
	cols := b.Dx()
	if cols <= 0 {
		return
	}
	textH := 0.0
	if op.ShowText {
		textH = barcodeTextMm
	}
	barH := math.Max(2, op.H-textH)
	modW := op.W / float64(cols)
	if op.Rotation != 0 {
		fmt.Fprintf(sb, `<g transform="rotate(%.2f %.2f %.2f)">`, op.Rotation, op.X+op.W/2, op.Y+op.H/2)
	}
	yMid := b.Min.Y + b.Dy()/2
	for x := 0; x < cols; {
		if isDark(bc, b.Min.X+x, yMid) {
			run := 1
			for x+run < cols && isDark(bc, b.Min.X+x+run, yMid) {
				run++
			}
			fmt.Fprintf(sb, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="#000"/>`,
				op.X+float64(x)*modW, op.Y, float64(run)*modW, barH)
			x += run
		} else {
			x++
		}
	}
	if op.ShowText {
		// Human-readable text shows what is encoded (EAN-13 includes the computed check digit).
		capMm := layout.PtToMM(barcodeTextPt)
		fmt.Fprintf(sb, `<text x="%.2f" y="%.2f" font-family="NotoSansSC, sans-serif" font-size="%.2f" fill="%s" text-anchor="middle">%s</text>`,
			op.X+op.W/2, op.Y+barH+0.4+captionAscentEm*capMm, capMm, defaultInk, text(bc.Content()))
	}
	if op.Rotation != 0 {
		sb.WriteString(`</g>`)
	}
}

func renderQRSVG(sb *strings.Builder, op layout.DrawOp) {
	if strings.TrimSpace(op.Content) == "" {
		return
	}
	bc, err := qr.Encode(op.Content, qrLevel(op.ECLevel), qr.Auto)
	if err != nil || bc == nil {
		return
	}
	b := bc.Bounds()
	n := b.Dx()
	if n <= 0 {
		return
	}
	side := math.Min(op.W, op.H)
	cell := side / float64(n)
	sx := op.X + (op.W-side)/2
	sy := op.Y + (op.H-side)/2
	for row := range n {
		for col := 0; col < n; {
			if isDark(bc, b.Min.X+col, b.Min.Y+row) {
				run := 1
				for col+run < n && isDark(bc, b.Min.X+col+run, b.Min.Y+row) {
					run++
				}
				fmt.Fprintf(sb, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="#000"/>`,
					sx+float64(col)*cell, sy+float64(row)*cell, float64(run)*cell+0.02, cell+0.02)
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

func isDark(bc barcode.Barcode, x, y int) bool {
	r, g, b, a := bc.At(x, y).RGBA()
	return a >= 0x8000 && (r+g+b)/3 < 0x8000
}

// doubleOffsetMm is the distance of each stroke of a "double" line from the nominal centre line.
func doubleOffsetMm(strokeWidthMm float64) float64 {
	return (strokeWidthMm + math.Max(strokeWidthMm, doubleMinGapMm)) / 2
}

// imageHref returns an escaped href: inline images must be data:image URIs (no remote fetches or
// script URLs from template content); assets go through the asset API with an escaped id.
func imageHref(assetID, dataURI string) string {
	if dataURI != "" {
		if strings.HasPrefix(strings.ToLower(dataURI), "data:image/") {
			return attr(dataURI)
		}
		return ""
	}
	if assetID != "" {
		return attr("/api/v1/assets/" + url.PathEscape(assetID))
	}
	return ""
}

func aspectRatio(fit string) string {
	switch fit {
	case "cover":
		return "xMidYMid slice"
	case "stretch", "fill":
		return "none"
	default:
		return "xMidYMid meet"
	}
}

// opacity maps the IR convention (0 = unset = opaque, as in the PDF renderer) to SVG.
func opacity(v float64) float64 {
	if v <= 0 || v > 1 {
		return 1
	}
	return v
}

func fontFamily(f string) string {
	return orDefault(f, "NotoSansSC")
}

func orDefault(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// attr escapes a value for use inside a double-quoted XML attribute.
func attr(s string) string {
	return html.EscapeString(validXML(s))
}

// text escapes character data.
func text(s string) string {
	return html.EscapeString(validXML(s))
}

// validXML drops characters that are not allowed in XML 1.0 documents (control characters,
// lone surrogates, U+FFFE/U+FFFF); a single one would make the whole SVG unparseable.
func validXML(s string) string {
	ok := true
	for _, r := range s {
		if !isXMLChar(r) {
			ok = false
			break
		}
	}
	if ok {
		return s
	}
	return strings.Map(func(r rune) rune {
		if isXMLChar(r) {
			return r
		}
		return -1
	}, s)
}

func isXMLChar(r rune) bool {
	switch {
	case r == '\t' || r == '\n' || r == '\r':
		return true
	case r < 0x20:
		return false
	case r == 0xFFFD:
		return true // also what invalid UTF-8 decodes to; harmless
	case r >= 0xD800 && r <= 0xDFFF, r == 0xFFFE, r == 0xFFFF:
		return false
	default:
		return r <= 0x10FFFF
	}
}
