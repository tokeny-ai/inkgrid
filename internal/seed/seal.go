package seed

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
)

// GenerateRedSealPNG creates a crisp transparent red circular Chinese company seal PNG (pure Go, zero dependencies).
func GenerateRedSealPNG(size int) ([]byte, string) {
	if size < 120 {
		size = 240
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cx, cy := float64(size)/2, float64(size)/2
	rOuter := float64(size)*0.46
	rInner := float64(size)*0.405
	rDotRing := float64(size)*0.33
	red := color.NRGBA{R: 215, G: 28, B: 36, A: 230}
	redSoft := color.NRGBA{R: 215, G: 28, B: 36, A: 195}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			dist := math.Hypot(dx, dy)

			// Outer thick border ring
			if dist <= rOuter && dist >= rOuter-float64(size)*0.036 {
				img.SetNRGBA(x, y, red)
				continue
			}
			// Inner subtle hairline ring
			if dist <= rInner && dist >= rInner-float64(size)*0.01 {
				img.SetNRGBA(x, y, redSoft)
				continue
			}
			// Stylized engraved ring glyphs (12 crisp seal dashes around upper arc)
			if dist <= rDotRing+float64(size)*0.035 && dist >= rDotRing-float64(size)*0.035 {
				ang := math.Atan2(dy, dx) // -pi..pi
				if ang < math.Pi*0.28 || ang > math.Pi*0.72 {
					sector := math.Mod(ang+math.Pi*2, math.Pi/7.0)
					if sector > 0.12 && sector < 0.30 {
						img.SetNRGBA(x, y, redSoft)
						continue
					}
				}
			}
			// Classic centered 5-pointed star
			if pointInStar(dx, dy, float64(size)*0.165, float64(size)*0.066) {
				img.SetNRGBA(x, y, red)
			}
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	raw := buf.Bytes()
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
	return raw, dataURI
}

func pointInStar(x, y, rOuter, rInner float64) bool {
	var verts [10][2]float64
	for i := 0; i < 10; i++ {
		r := rOuter
		if i%2 == 1 {
			r = rInner
		}
		ang := -math.Pi/2 + float64(i)*math.Pi/5.0
		verts[i] = [2]float64{r * math.Cos(ang), r * math.Sin(ang)}
	}
	inside := false
	j := 9
	for i := 0; i < 10; i++ {
		xi, yi := verts[i][0], verts[i][1]
		xj, yj := verts[j][0], verts[j][1]
		if ((yi > y) != (yj > y)) && (x < (xj-xi)*(y-yi)/(yj-yi+1e-9)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}
