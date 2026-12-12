package raster

import (
	"encoding/binary"
	"math"
	"sync"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
)

// Text geometry shared with the PDF renderer (pt / mm).
const (
	defaultTextPt    = 9.5
	fauxBoldOffsetPt = 0.22
	barcodeTextMm    = 3.2
	barcodeTextPt    = 7.5
)

// face is a parsed font with cached glyph outlines in font units (y down).
type face struct {
	f      *sfnt.Font
	upem   float64
	ascent float64 // baseline below the em box top, in em (OS/2 typographic ascender, as gopdf)
	mu     sync.Mutex
	buf    sfnt.Buffer
	glyphs map[rune][]sfnt.Segment // nil = no glyph
}

var faces sync.Map // *font.FontEntry -> *face (nil when unparseable)

func faceFor(fe *font.FontEntry) *face {
	if v, ok := faces.Load(fe); ok {
		return v.(*face)
	}
	var fc *face
	if f, err := sfnt.Parse(fe.Data); err == nil {
		upem := float64(f.UnitsPerEm())
		fc = &face{f: f, upem: upem, glyphs: map[rune][]sfnt.Segment{}}
		if asc, ok := typoAscender(fe.Data); ok && asc > 0 {
			fc.ascent = float64(asc) / upem
		} else if m, err := f.Metrics(&fc.buf, fixed.I(int(upem)), 0); err == nil {
			fc.ascent = float64(m.Ascent) / 64 / upem
		} else {
			fc.ascent = 0.88
		}
	}
	v, _ := faces.LoadOrStore(fe, fc)
	return v.(*face)
}

// glyph returns the outline of r in font units (y down), nil when the font has no glyph for it.
func (fc *face) glyph(r rune) []sfnt.Segment {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	if segs, ok := fc.glyphs[r]; ok {
		return segs
	}
	var out []sfnt.Segment
	if gi, err := fc.f.GlyphIndex(&fc.buf, r); err == nil && gi != 0 {
		if segs, err := fc.f.LoadGlyph(&fc.buf, gi, fixed.I(int(fc.upem)), nil); err == nil {
			out = append([]sfnt.Segment(nil), segs...)
		}
	}
	fc.glyphs[r] = out
	return out
}

// typoAscender reads sTypoAscender from the OS/2 table of a TrueType/OpenType font.
func typoAscender(data []byte) (int, bool) {
	if len(data) < 12 {
		return 0, false
	}
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := range n {
		rec := 12 + 16*i
		if rec+16 > len(data) {
			break
		}
		if string(data[rec:rec+4]) != "OS/2" {
			continue
		}
		off := int(binary.BigEndian.Uint32(data[rec+8:]))
		if off < 0 || off+70 > len(data) {
			return 0, false
		}
		return int(int16(binary.BigEndian.Uint16(data[off+68:]))), true
	}
	return 0, false
}

// textRun adds the glyph outlines of s to p with the em box top-left at (x, top) mm, advancing
// by the registry's metrics (the same widths the layout measured).
func textRun(p *path, t xform, fe *font.FontEntry, fc *face, s string, x, top, sizePt float64) {
	emMm := layout.PtToMM(sizePt)
	k := emMm / fc.upem / 64 // mm per 26.6 font unit
	base := top + fc.ascent*emMm
	for _, ch := range s {
		for _, seg := range fc.glyph(ch) {
			var pts [3][2]float64
			n := 1
			switch seg.Op {
			case sfnt.SegmentOpQuadTo:
				n = 2
			case sfnt.SegmentOpCubeTo:
				n = 3
			}
			for i := range n {
				a := seg.Args[i]
				pts[i] = t.apply(x+float64(a.X)*k, base+float64(a.Y)*k)
			}
			switch seg.Op {
			case sfnt.SegmentOpMoveTo:
				p.add(opMove, pts[0])
			case sfnt.SegmentOpLineTo:
				p.add(opLine, pts[0])
			case sfnt.SegmentOpQuadTo:
				p.add(opQuad, pts[0], pts[1])
			case sfnt.SegmentOpCubeTo:
				p.add(opCube, pts[0], pts[1], pts[2])
			}
		}
		x += fe.MeasureRuneMm(ch, sizePt)
	}
}

// fontFor resolves a family (empty = default) to a registry entry and its parsed face.
func (r *renderer) fontFor(family string) (*font.FontEntry, *face) {
	if family == "" {
		family = font.DefaultFontFamily
	}
	fe := r.fonts.Get(family)
	if fe == nil || len(fe.Data) == 0 {
		fe = font.Default().Get(family)
	}
	if fe == nil || len(fe.Data) == 0 {
		return nil, nil
	}
	fc := faceFor(fe)
	if fc == nil {
		return nil, nil
	}
	return fe, fc
}

func (r *renderer) drawText(op *layout.DrawOp) {
	if len(op.Lines) == 0 {
		return
	}
	fe, fc := r.fontFor(op.FontFamily)
	if fe == nil {
		return
	}
	fs := op.FontSizePt
	if fs <= 0 {
		fs = defaultTextPt
	}
	t := r.frame(op.Rotation, op.X+op.W/2, op.Y+op.H/2)
	ink := rgba(op.Color, 0xff)
	var glyphs, deco path
	decoHW := r.halfStroke(layout.PtToMM(math.Max(fs*0.06, 0.5)))
	for _, ln := range op.Lines {
		if ln.Text == "" {
			continue
		}
		x, top := op.X+ln.OffsetX, op.Y+ln.OffsetY
		textRun(&glyphs, t, fe, fc, ln.Text, x, top, fs)
		if op.Bold {
			// Faux bold (single-weight CJK fonts have no bold face), as the PDF overprints.
			textRun(&glyphs, t, fe, fc, ln.Text, x+layout.PtToMM(fauxBoldOffsetPt), top, fs)
		}
		if op.Underline {
			y := top + layout.PtToMM(fs*1.08)
			deco.quad(t, pt{x, y}, pt{x + ln.WidthMm, y}, decoHW)
		}
		if op.Strikethrough {
			y := top + layout.PtToMM(fs*0.52)
			deco.quad(t, pt{x, y}, pt{x + ln.WidthMm, y}, decoHW)
		}
	}
	r.fill(&glyphs, ink)
	r.fill(&deco, ink)
}

func (r *renderer) drawWatermark(page *layout.LayoutPage) {
	wm := page.Watermark
	if wm.FontSizePt <= 0 {
		return
	}
	fe, fc := r.fontFor(wm.FontFamily)
	if fe == nil {
		return
	}
	cx, cy := page.WidthMm/2, page.HeightMm/2
	t := r.frame(wm.Angle, cx, cy)
	tw := fe.MeasureStringMm(wm.Text, wm.FontSizePt)
	var p path
	textRun(&p, t, fe, fc, wm.Text, cx-tw/2, cy-layout.PtToMM(wm.FontSizePt)/2, wm.FontSizePt)
	r.fill(&p, rgba(wm.Color, alpha(wm.Opacity)))
}
