package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

// RenderPNG draws a polyline offscreen (white at the start shading to orange
// at the end, like the viewer) from a fixed oblique viewpoint and saves it.
// It lets results be compared without opening a window.
func RenderPNG(pts []vec3, filename string, size int) error {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bg := color.RGBA{20, 20, 25, 255}
	for i := range img.Pix {
		img.Pix[i] = []uint8{bg.R, bg.G, bg.B, bg.A}[i%4]
	}
	// fixed view: yaw then pitch, orthographic
	yaw, pitch := 0.6, 0.45
	cy, sy, cp, sp := math.Cos(yaw), math.Sin(yaw), math.Cos(pitch), math.Sin(pitch)
	proj := make([][2]float64, len(pts))
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, p := range pts {
		x := cy*p[0] + sy*p[2]
		z := -sy*p[0] + cy*p[2]
		y := cp*p[1] - sp*z
		proj[i] = [2]float64{x, -y}
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, -y), math.Max(maxY, -y)
	}
	scale := 0.9 * float64(size) / math.Max(maxX-minX, maxY-minY)
	ox := (float64(size) - scale*(maxX-minX)) / 2
	oy := (float64(size) - scale*(maxY-minY)) / 2
	toPx := func(q [2]float64) (float64, float64) {
		return ox + (q[0]-minX)*scale, oy + (q[1]-minY)*scale
	}
	n := len(pts)
	for i := 0; i+1 < n; i++ {
		t := float64(i) / float64(max(1, n-2))
		c := [3]float64{255, 255 - 100*t, 255 - 255*t}
		x0, y0 := toPx(proj[i])
		x1, y1 := toPx(proj[i+1])
		drawLine(img, x0, y0, x1, y1, c, 0.85)
	}
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// drawLine plots a 1.5px line by sampling along it, blending with alpha a.
func drawLine(img *image.RGBA, x0, y0, x1, y1 float64, c [3]float64, a float64) {
	steps := int(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))*2) + 1
	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		x, y := x0+(x1-x0)*t, y0+(y1-y0)*t
		for _, d := range [][2]float64{{0, 0}, {0.5, 0}, {0, 0.5}} {
			px, py := int(x+d[0]), int(y+d[1])
			if px < 0 || py < 0 || px >= img.Rect.Dx() || py >= img.Rect.Dy() {
				continue
			}
			o := img.PixOffset(px, py)
			for k := 0; k < 3; k++ {
				img.Pix[o+k] = uint8(float64(img.Pix[o+k])*(1-a) + c[k]*a)
			}
		}
	}
}
