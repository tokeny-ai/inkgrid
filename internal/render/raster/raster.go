// Package raster renders a laid-out page (layout.LayoutPage) to a PNG image in pure Go. The AI
// agent uses it to look at a report page the way it will print.
//
// Drawing follows internal/render/pdf (the print) op by op: the same z-order, colours, line
// geometry (dash pattern, "double" strokes), text placement (TextLine.OffsetY is the top of the
// em box, baseline = top + typographic ascender), faux bold, barcode fallback, QR geometry,
// image fit and opacity conventions. Shapes are anti-aliased with golang.org/x/image/vector.
package raster

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sort"

	"golang.org/x/image/vector"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
)

// AssetResolver returns the bytes and MIME type of an uploaded asset (same contract as pdf.AssetResolver).
type AssetResolver func(assetID string) ([]byte, string, error)

// Options controls the raster output.
type Options struct {
	// PxPerMm is the scale; 0 means 4 px/mm (A4 portrait ≈ 840×1188 px).
	PxPerMm float64
	// MaxSidePx caps the longest side; the scale is reduced to fit. 0 means 1600.
	MaxSidePx int
	// Fonts measures and draws text; nil means font.Default().
	Fonts *font.Registry
	// ResolveAsset loads image assets referenced by AssetID; nil skips such images.
	ResolveAsset AssetResolver
	// PrintBackground draws the page background (e.g. a scanned form) even when it is not printed.
	PrintBackground bool
	// PrintBackgroundOverride, when non-nil, explicitly forces or suppresses page.Background (matching pdf.Options).
	PrintBackgroundOverride *bool
}

const (
	defaultPxPerMm   = 4.0
	defaultMaxSidePx = 1600
	// High-DPI export defaults (~203 DPI; A4 ≈ 1680×2376 px) and stitched long-image safety bounds.
	exportPxPerMm       = 8.0
	exportMaxSidePx     = 3200
	maxStitchedHeightPx = 16000
	stitchGapPx         = 14
	MaxLongImagePages   = 10
	// minStrokePx keeps hairlines visible, as PDF viewers draw any stroke at least one device pixel wide.
	minStrokePx = 1.0
)

// RenderPagePNG draws one page with its rectangles, lines, text, images, barcodes, QR codes,
// background and watermark, and returns PNG bytes.
func RenderPagePNG(page *layout.LayoutPage, opts Options) ([]byte, error) {
	if page == nil {
		return nil, errors.New("raster: nil page")
	}
	if !(page.WidthMm > 0) || !(page.HeightMm > 0) {
		return nil, errors.New("raster: page has no size")
	}
	s := resolvePageScale(page.WidthMm, page.HeightMm, opts.PxPerMm, opts.MaxSidePx, defaultPxPerMm, defaultMaxSidePx)
	img, err := renderPageRGBA(page, s, opts, nil)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RenderDocumentPNG exports either a single 1-indexed page (pageNum > 0) or all pages stitched into
// a vertical HD long-image (pageNum == 0, up to MaxLongImagePages pages) at ~203 DPI.
// Returns the encoded PNG bytes and the number of pages rendered.
func RenderDocumentPNG(doc *layout.LayoutDocument, pageNum int, opts Options) ([]byte, int, error) {
	if doc == nil || len(doc.Pages) == 0 {
		return nil, 0, fmt.Errorf("inkgrid.render.empty_document: 无页面输出")
	}
	if pageNum < 0 || pageNum > len(doc.Pages) {
		return nil, 0, fmt.Errorf("inkgrid.render.page_out_of_range: 页码 %d 超出范围（共 %d 页）", pageNum, len(doc.Pages))
	}

	pxPerMm := opts.PxPerMm
	if !(pxPerMm > 0) {
		pxPerMm = exportPxPerMm
	}
	maxSide := opts.MaxSidePx
	if maxSide <= 0 {
		maxSide = exportMaxSidePx
	}

	// Single-page export (either explicitly requested or a 1-page document).
	if pageNum > 0 || len(doc.Pages) == 1 {
		idx := 0
		if pageNum > 0 {
			idx = pageNum - 1
		}
		p := &doc.Pages[idx]
		if !(p.WidthMm > 0) || !(p.HeightMm > 0) {
			return nil, 0, fmt.Errorf("inkgrid.render.empty_document: 页面尺寸无效")
		}
		s := resolvePageScale(p.WidthMm, p.HeightMm, pxPerMm, maxSide, exportPxPerMm, exportMaxSidePx)
		img, err := renderPageRGBA(p, s, opts, nil)
		if err != nil {
			return nil, 0, err
		}
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.DefaultCompression}
		if err := enc.Encode(&buf, img); err != nil {
			return nil, 0, fmt.Errorf("inkgrid.render.png_encode_failed: %w", err)
		}
		return buf.Bytes(), 1, nil
	}

	// Multi-page stitched long-image export.
	if len(doc.Pages) > MaxLongImagePages {
		return nil, 0, fmt.Errorf("inkgrid.render.png_page_limit_exceeded: 当前报表共 %d 页，长图拼接最多支持 %d 页，请指定单页导出或导出 PDF", len(doc.Pages), MaxLongImagePages)
	}

	maxWmm := 0.0
	totalHmm := 0.0
	for i := range doc.Pages {
		p := &doc.Pages[i]
		if !(p.WidthMm > 0) || !(p.HeightMm > 0) {
			return nil, 0, fmt.Errorf("inkgrid.render.empty_document: 页面尺寸无效")
		}
		if p.WidthMm > maxWmm {
			maxWmm = p.WidthMm
		}
		totalHmm += p.HeightMm
	}

	s := pxPerMm
	if maxWmm*s > float64(maxSide) {
		s = float64(maxSide) / maxWmm
	}
	totalGapPx := (len(doc.Pages) - 1) * stitchGapPx
	availHeightPx := float64(maxStitchedHeightPx - totalGapPx)
	if totalHmm*s > availHeightPx && totalHmm > 0 {
		s = availHeightPx / totalHmm
	}

	sharedImages := map[string]image.Image{}
	pageImgs := make([]*image.RGBA, len(doc.Pages))
	canvasW := 1
	canvasH := totalGapPx
	for i := range doc.Pages {
		img, err := renderPageRGBA(&doc.Pages[i], s, opts, sharedImages)
		if err != nil {
			return nil, 0, err
		}
		pageImgs[i] = img
		if img.Bounds().Dx() > canvasW {
			canvasW = img.Bounds().Dx()
		}
		canvasH += img.Bounds().Dy()
	}

	canvas := image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))
	// Subtle slate separator background (#F1F5F9) between pages.
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.RGBA{R: 0xF1, G: 0xF5, B: 0xF9, A: 0xFF}}, image.Point{}, draw.Src)
	borderLine := &image.Uniform{C: color.RGBA{R: 0xCB, G: 0xD5, B: 0xE1, A: 0xFF}}

	curY := 0
	for i, img := range pageImgs {
		pw, ph := img.Bounds().Dx(), img.Bounds().Dy()
		ox := (canvasW - pw) / 2
		draw.Draw(canvas, image.Rect(ox, curY, ox+pw, curY+ph), img, image.Point{}, draw.Src)
		if i < len(pageImgs)-1 {
			// Crisp 1px divider lines framing the inter-page gap band.
			draw.Draw(canvas, image.Rect(ox, curY+ph, ox+pw, curY+ph+1), borderLine, image.Point{}, draw.Src)
			nextW := pageImgs[i+1].Bounds().Dx()
			nextOx := (canvasW - nextW) / 2
			draw.Draw(canvas, image.Rect(nextOx, curY+ph+stitchGapPx-1, nextOx+nextW, curY+ph+stitchGapPx), borderLine, image.Point{}, draw.Src)
		}
		curY += ph + stitchGapPx
	}

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(&buf, canvas); err != nil {
		return nil, 0, fmt.Errorf("inkgrid.render.png_encode_failed: %w", err)
	}
	return buf.Bytes(), len(doc.Pages), nil
}

func resolvePageScale(wMm, hMm, reqPxPerMm float64, reqMaxSide int, defPxPerMm float64, defMaxSide int) float64 {
	s := reqPxPerMm
	if !(s > 0) {
		s = defPxPerMm
	}
	maxSide := reqMaxSide
	if maxSide <= 0 {
		maxSide = defMaxSide
	}
	if longest := math.Max(wMm, hMm) * s; longest > float64(maxSide) {
		s = float64(maxSide) / math.Max(wMm, hMm)
	}
	return s
}

func renderPageRGBA(page *layout.LayoutPage, s float64, opts Options, sharedImages map[string]image.Image) (*image.RGBA, error) {
	w := max(1, int(math.Round(page.WidthMm*s)))
	h := max(1, int(math.Round(page.HeightMm*s)))
	if sharedImages == nil {
		sharedImages = map[string]image.Image{}
	}
	r := &renderer{
		img:     image.NewRGBA(image.Rect(0, 0, w, h)),
		s:       s,
		fonts:   opts.Fonts,
		resolve: opts.ResolveAsset,
		ras:     vector.NewRasterizer(1, 1),
		images:  sharedImages,
	}
	if r.fonts == nil {
		r.fonts = font.Default()
	}
	for i := range r.img.Pix {
		r.img.Pix[i] = 0xff
	}

	if bg := page.Background; bg != nil {
		shouldDraw := opts.PrintBackground || bg.PrintBackground
		if opts.PrintBackgroundOverride != nil {
			shouldDraw = *opts.PrintBackgroundOverride
		}
		if shouldDraw {
			r.drawImage(r.loadImage(bg.AssetID, bg.DataURI), bg.XMm, bg.YMm, bg.WidthMm, bg.HeightMm, bg.Opacity, "stretch")
		}
	}

	ops := append([]layout.DrawOp(nil), page.Ops...)
	sort.SliceStable(ops, func(i, j int) bool { return ops[i].ZIndex < ops[j].ZIndex })
	for i := range ops {
		op := &ops[i]
		switch op.Kind {
		case layout.OpRect:
			r.drawRect(op)
		case layout.OpLine:
			r.drawLine(op)
		case layout.OpText:
			r.drawText(op)
		case layout.OpBarcode:
			r.drawBarcode(op)
		case layout.OpQRCode:
			r.drawQRCode(op)
		case layout.OpImage:
			r.drawImage(r.loadImage(op.AssetID, op.DataURI), op.X, op.Y, op.W, op.H, op.Opacity, op.Fit)
		}
	}

	if wm := page.Watermark; wm != nil && wm.Text != "" {
		r.drawWatermark(page)
	}
	return r.img, nil
}

type renderer struct {
	img     *image.RGBA
	s       float64 // px per mm
	fonts   *font.Registry
	resolve AssetResolver
	ras     *vector.Rasterizer
	images  map[string]image.Image // decoded images by source, nil = undecodable
}

// frame returns the mm→px transform for a box rotated deg degrees clockwise about (cx, cy) (mm).
func (r *renderer) frame(deg, cx, cy float64) xform {
	s := r.s
	if deg == 0 {
		return xform{a: s, e: s}
	}
	sin, cos := math.Sincos(deg * math.Pi / 180)
	return xform{
		a: s * cos, b: -s * sin, c: s * (cx - cos*cx + sin*cy),
		d: s * sin, e: s * cos, f: s * (cy - sin*cx - cos*cy),
	}
}

// halfStroke is half the drawn stroke width in mm (at least minStrokePx wide on the image).
func (r *renderer) halfStroke(widthMm float64) float64 {
	return math.Max(widthMm, minStrokePx/r.s) / 2
}

// arcSegs is the number of polygon segments used for a quarter circle of radius mm.
func (r *renderer) arcSegs(radiusMm float64) int {
	return min(24, max(2, int(math.Ceil(radiusMm*r.s/1.5))))
}

// fill rasterizes the path (non-zero, overlaps clamp to full coverage) with c over the image.
func (r *renderer) fill(p *path, c color.NRGBA) {
	if len(p.ops) == 0 || c.A == 0 {
		return
	}
	b := image.Rect(
		int(math.Floor(p.minX)), int(math.Floor(p.minY)),
		int(math.Ceil(p.maxX)), int(math.Ceil(p.maxY)),
	).Intersect(r.img.Bounds())
	if b.Empty() {
		return
	}
	r.ras.Reset(b.Dx(), b.Dy())
	ox, oy := float64(b.Min.X), float64(b.Min.Y)
	pt := func(v [2]float64) (float32, float32) { return float32(v[0] - ox), float32(v[1] - oy) }
	for i, o := range p.ops {
		switch o.kind {
		case opMove:
			if i > 0 {
				r.ras.ClosePath()
			}
			r.ras.MoveTo(pt(o.p[0]))
		case opLine:
			r.ras.LineTo(pt(o.p[0]))
		case opQuad:
			x1, y1 := pt(o.p[0])
			x2, y2 := pt(o.p[1])
			r.ras.QuadTo(x1, y1, x2, y2)
		case opCube:
			x1, y1 := pt(o.p[0])
			x2, y2 := pt(o.p[1])
			x3, y3 := pt(o.p[2])
			r.ras.CubeTo(x1, y1, x2, y2, x3, y3)
		}
	}
	r.ras.ClosePath()
	r.ras.Draw(r.img, b, image.NewUniform(c), image.Point{})
}

func (r *renderer) drawRect(op *layout.DrawOp) {
	if op.W <= 0 || op.H <= 0 {
		return
	}
	hasFill := op.FillColor != ""
	hasStroke := op.StrokeColor != "" && op.StrokeWidth > 0
	if !hasFill && !hasStroke {
		return
	}
	t := r.frame(0, 0, 0)
	a := alpha(op.Opacity)
	if hasFill {
		var p path
		p.poly(t, roundRectPts(op.X, op.Y, op.W, op.H, op.Radius, r.arcSegs(op.Radius)), false)
		r.fill(&p, rgba(op.FillColor, a))
	}
	if !hasStroke {
		return
	}
	stroke := rgba(op.StrokeColor, a)
	hw := r.halfStroke(op.StrokeWidth)
	var p path
	switch op.LineStyle {
	case "double":
		d := doubleOffsetMm(op.StrokeWidth)
		r.strokeRect(&p, t, op.X-d, op.Y-d, op.W+2*d, op.H+2*d, op.Radius+d, hw, false)
		if op.W > 2*d && op.H > 2*d {
			r.strokeRect(&p, t, op.X+d, op.Y+d, op.W-2*d, op.H-2*d, math.Max(op.Radius-d, 0), hw, false)
		}
	default:
		r.strokeRect(&p, t, op.X, op.Y, op.W, op.H, op.Radius, hw, op.LineStyle == "dashed")
	}
	r.fill(&p, stroke)
}

// strokeRect outlines a (rounded) rectangle centred on its edges with half width hw (mm).
func (r *renderer) strokeRect(p *path, t xform, x, y, w, h, radius, hw float64, dashed bool) {
	radius = clampRadius(radius, w, h)
	if dashed {
		pts := roundRectPts(x, y, w, h, radius, r.arcSegs(radius))
		strokePolyline(p, t, append(pts, pts[0]), hw, true)
		return
	}
	outerR := 0.0
	if radius > 0 {
		outerR = radius + hw
	}
	p.poly(t, roundRectPts(x-hw, y-hw, w+2*hw, h+2*hw, outerR, r.arcSegs(outerR)), false)
	if w > 2*hw && h > 2*hw {
		innerR := math.Max(radius-hw, 0)
		p.poly(t, roundRectPts(x+hw, y+hw, w-2*hw, h-2*hw, innerR, r.arcSegs(innerR)), true)
	}
}

func (r *renderer) drawLine(op *layout.DrawOp) {
	if op.StrokeWidth <= 0 {
		return
	}
	t := r.frame(0, 0, 0)
	hw := r.halfStroke(op.StrokeWidth)
	var p path
	dx, dy := op.X2-op.X, op.Y2-op.Y
	if length := math.Hypot(dx, dy); op.LineStyle == "double" && length > 0 {
		d := doubleOffsetMm(op.StrokeWidth)
		nx, ny := -dy/length*d, dx/length*d
		strokePolyline(&p, t, []pt{{op.X + nx, op.Y + ny}, {op.X2 + nx, op.Y2 + ny}}, hw, false)
		strokePolyline(&p, t, []pt{{op.X - nx, op.Y - ny}, {op.X2 - nx, op.Y2 - ny}}, hw, false)
	} else {
		strokePolyline(&p, t, []pt{{op.X, op.Y}, {op.X2, op.Y2}}, hw, op.LineStyle == "dashed")
	}
	r.fill(&p, rgba(op.StrokeColor, 0xff))
}

// alpha maps the IR opacity convention (0 = unset = opaque) to an 8-bit alpha.
func alpha(opacity float64) uint8 {
	if opacity <= 0 || opacity >= 1 {
		return 0xff
	}
	return uint8(math.Round(opacity * 0xff))
}

func rgba(hex string, a uint8) color.NRGBA {
	cr, cg, cb := parseHexColor(hex)
	return color.NRGBA{R: cr, G: cg, B: cb, A: a}
}
