package raster

import "math"

// Dash pattern and double-line geometry shared with the PDF and SVG renderers (mm).
const (
	dashOnMm       = 1.5
	dashOffMm      = 1.0
	doubleMinGapMm = 0.3
)

// doubleOffsetMm is the distance of each stroke of a "double" line from the nominal centre line:
// two strokes of the given width separated by a clear gap of at least doubleMinGapMm.
func doubleOffsetMm(strokeWidthMm float64) float64 {
	return (strokeWidthMm + math.Max(strokeWidthMm, doubleMinGapMm)) / 2
}

// xform is an affine map from page mm to image px: x' = a·x + b·y + c, y' = d·x + e·y + f.
type xform struct{ a, b, c, d, e, f float64 }

func (t xform) apply(x, y float64) [2]float64 {
	return [2]float64{t.a*x + t.b*y + t.c, t.d*x + t.e*y + t.f}
}

type pt struct{ x, y float64 }

const (
	opMove uint8 = iota
	opLine
	opQuad
	opCube
)

type pathOp struct {
	kind uint8
	p    [3][2]float64 // px
}

// path collects closed sub-paths in image px with their bounding box.
type path struct {
	ops                    []pathOp
	minX, minY, maxX, maxY float64
}

func (p *path) add(kind uint8, pts ...[2]float64) {
	o := pathOp{kind: kind}
	for i, v := range pts {
		o.p[i] = v
		if len(p.ops) == 0 && i == 0 {
			p.minX, p.maxX, p.minY, p.maxY = v[0], v[0], v[1], v[1]
		} else {
			p.minX, p.maxX = math.Min(p.minX, v[0]), math.Max(p.maxX, v[0])
			p.minY, p.maxY = math.Min(p.minY, v[1]), math.Max(p.maxY, v[1])
		}
	}
	p.ops = append(p.ops, o)
}

// poly adds a closed polygon (mm points through t), optionally in reverse order to cut a hole.
func (p *path) poly(t xform, pts []pt, reverse bool) {
	n := len(pts)
	if n < 3 {
		return
	}
	for i := range n {
		v := pts[i]
		if reverse {
			v = pts[n-1-i]
		}
		kind := opLine
		if i == 0 {
			kind = opMove
		}
		p.add(kind, t.apply(v.x, v.y))
	}
}

// quad adds the rectangle of half width hw around the segment a→b. Every quad has the same
// orientation, so overlapping quads merge instead of cancelling.
func (p *path) quad(t xform, a, b pt, hw float64) {
	dx, dy := b.x-a.x, b.y-a.y
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	nx, ny := -dy/l*hw, dx/l*hw
	p.add(opMove, t.apply(a.x+nx, a.y+ny))
	p.add(opLine, t.apply(b.x+nx, b.y+ny))
	p.add(opLine, t.apply(b.x-nx, b.y-ny))
	p.add(opLine, t.apply(a.x-nx, a.y-ny))
}

// rect adds an axis-aligned (in the t frame) rectangle with the same orientation as quad.
func (p *path) rect(t xform, x, y, w, h float64) {
	p.quad(t, pt{x, y + h/2}, pt{x + w, y + h/2}, h/2)
}

// strokePolyline strokes pts (mm) with butt caps and half width hw; interior vertices get a
// square join (a miter for the right angles of tables). dashed applies the 1.5 mm on / 1 mm off
// pattern from the first point.
func strokePolyline(p *path, t xform, pts []pt, hw float64, dashed bool) {
	join := func(v pt) { p.quad(t, pt{v.x - hw, v.y}, pt{v.x + hw, v.y}, hw) }
	if !dashed {
		for i := 1; i < len(pts); i++ {
			p.quad(t, pts[i-1], pts[i], hw)
			if i > 1 {
				join(pts[i-1])
			}
		}
		return
	}
	on, remain := true, dashOnMm
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		l := math.Hypot(b.x-a.x, b.y-a.y)
		if l == 0 {
			continue
		}
		if i > 1 && on && remain < dashOnMm {
			join(a) // the dash runs through this corner
		}
		ux, uy := (b.x-a.x)/l, (b.y-a.y)/l
		for pos := 0.0; pos < l; {
			step := math.Min(remain, l-pos)
			if on {
				p.quad(t, pt{a.x + ux*pos, a.y + uy*pos}, pt{a.x + ux*(pos+step), a.y + uy*(pos+step)}, hw)
			}
			pos += step
			if remain -= step; remain <= 1e-9 {
				on = !on
				remain = dashOffMm
				if on {
					remain = dashOnMm
				}
			}
		}
	}
}

// clampRadius limits a corner radius to half the shorter side, as SVG and the PDF renderer do.
func clampRadius(radius, w, h float64) float64 {
	return math.Max(0, math.Min(radius, math.Min(w, h)/2))
}

// roundRectPts returns the clockwise outline of a rectangle with corner radius (clamped), each
// corner approximated by segs segments; the first point is the start of the top edge.
func roundRectPts(x, y, w, h, radius float64, segs int) []pt {
	radius = clampRadius(radius, w, h)
	if radius == 0 {
		return []pt{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
	}
	pts := make([]pt, 0, 4*(segs+1))
	corners := [4]struct{ cx, cy, start float64 }{
		{x + w - radius, y + radius, -math.Pi / 2},
		{x + w - radius, y + h - radius, 0},
		{x + radius, y + h - radius, math.Pi / 2},
		{x + radius, y + radius, math.Pi},
	}
	// Start at the end of the top-left arc so the outline begins on the top edge.
	pts = append(pts, pt{x + radius, y})
	for _, c := range corners {
		for i := range segs + 1 {
			sin, cos := math.Sincos(c.start + float64(i)*math.Pi/2/float64(segs))
			pts = append(pts, pt{c.cx + radius*cos, c.cy + radius*sin})
		}
	}
	return pts[:len(pts)-1] // the last arc ends where the outline started
}
