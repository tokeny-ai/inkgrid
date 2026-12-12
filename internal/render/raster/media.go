package raster

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/qr"
	xdraw "golang.org/x/image/draw"

	"github.com/tokeny-ai/inkgrid/pkg/layout"
)

// maxImagePixels bounds the decoded size of one image so a hostile asset cannot exhaust memory.
const maxImagePixels = 50 << 20

// loadImage decodes the image of a data URI, or else of the asset; undecodable images give nil.
// Decoded images are cached per page, since grids repeat the same picture on many rows.
func (r *renderer) loadImage(assetID, dataURI string) image.Image {
	key := "a:" + assetID
	if dataURI != "" {
		key = "d:" + dataURI
	}
	if img, ok := r.images[key]; ok {
		return img
	}
	raw := decodeDataURI(dataURI)
	if len(raw) == 0 && assetID != "" && r.resolve != nil {
		if b, _, err := r.resolve(assetID); err == nil {
			raw = b
		}
	}
	var img image.Image
	if len(raw) > 0 {
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil &&
			cfg.Width > 0 && cfg.Height > 0 && cfg.Width*cfg.Height <= maxImagePixels {
			img, _, _ = image.Decode(bytes.NewReader(raw))
		}
	}
	r.images[key] = img
	return img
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

// drawImage places img into the box (mm) per fit: "contain" (default) keeps the aspect ratio
// inside the box, "cover" fills the box and clips the overflow, "stretch"/"fill" distorts to the box.
func (r *renderer) drawImage(img image.Image, x, y, w, h, opacity float64, fit string) {
	if img == nil || w <= 0 || h <= 0 {
		return
	}
	sb := img.Bounds()
	if sb.Empty() {
		return
	}
	dx, dy, dw, dh := x, y, w, h
	cover := fit == "cover"
	if fit != "stretch" && fit != "fill" {
		sx, sy := w/float64(sb.Dx()), h/float64(sb.Dy())
		s := math.Min(sx, sy)
		if cover {
			s = math.Max(sx, sy)
		}
		dw, dh = float64(sb.Dx())*s, float64(sb.Dy())*s
		dx, dy = x+(w-dw)/2, y+(h-dh)/2
	}
	var dst draw.Image = r.img
	if cover {
		clip := r.pxRect(x, y, w, h).Intersect(r.img.Bounds())
		if clip.Empty() {
			return
		}
		dst = r.img.SubImage(clip).(*image.RGBA)
	}
	dr := r.pxRect(dx, dy, dw, dh)
	if dr.Empty() {
		return
	}
	var o *xdraw.Options
	if a := alpha(opacity); a < 0xff {
		o = &xdraw.Options{DstMask: image.NewUniform(color.Alpha{A: a})}
	}
	xdraw.BiLinear.Scale(dst, dr, img, sb, draw.Over, o)
}

// pxRect rounds a box in mm to image pixels.
func (r *renderer) pxRect(x, y, w, h float64) image.Rectangle {
	return image.Rect(
		int(math.Round(x*r.s)), int(math.Round(y*r.s)),
		int(math.Round((x+w)*r.s)), int(math.Round((y+h)*r.s)),
	)
}

// encodeBarcode encodes a 1D barcode; content invalid for the requested symbology (e.g. an EAN-13
// with a wrong check digit) falls back to Code128, as in the PDF renderer.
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

func (r *renderer) drawBarcode(op *layout.DrawOp) {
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
	barH := math.Max(2.0, op.H-textH)
	modW := op.W / float64(cols)
	t := r.frame(op.Rotation, op.X+op.W/2, op.Y+op.H/2)

	var bars path
	yMid := b.Min.Y + b.Dy()/2
	for x := 0; x < cols; {
		if !isDark(bc.At(b.Min.X+x, yMid)) {
			x++
			continue
		}
		run := 1
		for x+run < cols && isDark(bc.At(b.Min.X+x+run, yMid)) {
			run++
		}
		bars.rect(t, op.X+float64(x)*modW, op.Y, float64(run)*modW, barH)
		x += run
	}
	r.fill(&bars, color.NRGBA{A: 0xff})

	if !op.ShowText {
		return
	}
	fe, fc := r.fontFor("")
	if fe == nil {
		return
	}
	// Human-readable text shows what is encoded (EAN-13 includes the computed check digit).
	text := bc.Content()
	tx := math.Max(op.X, op.X+(op.W-fe.MeasureStringMm(text, barcodeTextPt))/2)
	var p path
	textRun(&p, t, fe, fc, text, tx, op.Y+barH+0.4, barcodeTextPt)
	r.fill(&p, color.NRGBA{R: 15, G: 23, B: 42, A: 0xff})
}

func (r *renderer) drawQRCode(op *layout.DrawOp) {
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
	t := r.frame(0, 0, 0)

	// One path for all modules: abutting modules merge without seams.
	var p path
	for row := range n {
		for col := 0; col < n; {
			if !isDark(bc.At(b.Min.X+col, b.Min.Y+row)) {
				col++
				continue
			}
			run := 1
			for col+run < n && isDark(bc.At(b.Min.X+col+run, b.Min.Y+row)) {
				run++
			}
			p.rect(t, sx+float64(col)*cell, sy+float64(row)*cell, float64(run)*cell, cell)
			col += run
		}
	}
	r.fill(&p, color.NRGBA{A: 0xff})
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

func isDark(c color.Color) bool {
	r, g, b, a := c.RGBA()
	if a < 0x8000 {
		return false
	}
	return (r+g+b)/3 < 0x8000
}

// parseHexColor parses #RGB / #RRGGBB; anything else is the default ink (#0F172A), as in the PDF.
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
	return uint8(v >> 16), uint8(v >> 8), uint8(v)
}
