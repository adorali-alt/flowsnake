package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"sort"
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

// RenderPointsPNG draws a 3D point cloud offscreen (each point a small square
// in its own color, farthest first) viewed after turning by yaw, then pitch
// (radians); 0, 0 looks straight down the z axis, which suits 2D islands.
func RenderPointsPNG(pts [][]float64, colors [][3]float64, filename string, size int, yaw, pitch float64) error {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 20, 20, 25, 255
	}
	cy, sy, cp, sp := math.Cos(yaw), math.Sin(yaw), math.Cos(pitch), math.Sin(pitch)
	type proj struct {
		x, y, depth float64
		c           [3]float64
	}
	ps := make([]proj, len(pts))
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, p := range pts {
		x := cy*p[0] + sy*p[2]
		z := -sy*p[0] + cy*p[2]
		y := cp*p[1] - sp*z
		depth := sp*p[1] + cp*z
		ps[i] = proj{x, -y, depth, colors[i]}
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, -y), math.Max(maxY, -y)
	}
	sort.Slice(ps, func(a, b int) bool { return ps[a].depth < ps[b].depth })
	scale := 0.9 * float64(size) / math.Max(maxX-minX, maxY-minY)
	ox := (float64(size) - scale*(maxX-minX)) / 2
	oy := (float64(size) - scale*(maxY-minY)) / 2
	dot := max(2, size/200)
	for _, p := range ps {
		px, py := int(ox+(p.x-minX)*scale), int(oy+(p.y-minY)*scale)
		for dx := 0; dx < dot; dx++ {
			for dy := 0; dy < dot; dy++ {
				x, y := px+dx, py+dy
				if x < 0 || y < 0 || x >= size || y >= size {
					continue
				}
				o := img.PixOffset(x, y)
				img.Pix[o], img.Pix[o+1], img.Pix[o+2] = uint8(255*p.c[0]), uint8(255*p.c[1]), uint8(255*p.c[2])
			}
		}
	}
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// RenderFacesPNG draws triangles offscreen in the face model's style: rainbow
// along the curve, semi-transparent, farthest first, shaded by how squarely
// each faces the viewer.
func RenderFacesPNG(faces [][3]vec3, style FaceStyle, filename string, size int) error {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 20, 20, 25, 255
	}
	yaw, pitch := 0.6, 0.45
	cy, sy, cp, sp := math.Cos(yaw), math.Sin(yaw), math.Cos(pitch), math.Sin(pitch)
	view := func(p vec3) vec3 { // x right, y down, z depth (larger = nearer)
		x := cy*p[0] + sy*p[2]
		z := -sy*p[0] + cy*p[2]
		y := cp*p[1] - sp*z
		return vec3{x, -y, sp*p[1] + cp*z}
	}
	type tri struct {
		v     [3]vec3
		depth float64
		c     [3]float64
	}
	ts := make([]tri, len(faces))
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, f := range faces {
		var t tri
		for k, p := range f {
			t.v[k] = view(p)
			t.depth += t.v[k][2]
			minX, maxX = math.Min(minX, t.v[k][0]), math.Max(maxX, t.v[k][0])
			minY, maxY = math.Min(minY, t.v[k][1]), math.Max(maxY, t.v[k][1])
		}
		n := t.v[1].sub(t.v[0]).cross(t.v[2].sub(t.v[0]))
		light := 0.35
		if l := n.length(); l > 0 {
			light += 0.65 * math.Abs(n[2]/l)
		}
		col := style.FaceColor(i, len(faces))
		t.c = [3]float64{col[0] * light, col[1] * light, col[2] * light}
		ts[i] = t
	}
	sort.Slice(ts, func(a, b int) bool { return ts[a].depth < ts[b].depth })
	scale := 0.9 * float64(size) / math.Max(maxX-minX, maxY-minY)
	ox := (float64(size) - scale*(maxX-minX)) / 2
	oy := (float64(size) - scale*(maxY-minY)) / 2
	a := style.Opacity
	for _, t := range ts {
		var px [3][2]float64
		for k := range t.v {
			px[k] = [2]float64{ox + (t.v[k][0]-minX)*scale, oy + (t.v[k][1]-minY)*scale}
		}
		x0 := int(math.Floor(math.Min(px[0][0], math.Min(px[1][0], px[2][0]))))
		x1 := int(math.Ceil(math.Max(px[0][0], math.Max(px[1][0], px[2][0]))))
		y0 := int(math.Floor(math.Min(px[0][1], math.Min(px[1][1], px[2][1]))))
		y1 := int(math.Ceil(math.Max(px[0][1], math.Max(px[1][1], px[2][1]))))
		area := (px[1][0]-px[0][0])*(px[2][1]-px[0][1]) - (px[2][0]-px[0][0])*(px[1][1]-px[0][1])
		if math.Abs(area) < 1e-9 {
			continue
		}
		for y := max(0, y0); y <= min(size-1, y1); y++ {
			for x := max(0, x0); x <= min(size-1, x1); x++ {
				fx, fy := float64(x)+0.5, float64(y)+0.5
				w0 := ((px[1][0]-fx)*(px[2][1]-fy) - (px[2][0]-fx)*(px[1][1]-fy)) / area
				w1 := ((px[2][0]-fx)*(px[0][1]-fy) - (px[0][0]-fx)*(px[2][1]-fy)) / area
				w2 := 1 - w0 - w1
				if w0 < 0 || w1 < 0 || w2 < 0 {
					continue
				}
				o := img.PixOffset(x, y)
				for k := 0; k < 3; k++ {
					img.Pix[o+k] = uint8(float64(img.Pix[o+k])*(1-a) + 255*t.c[k]*a)
				}
			}
		}
	}
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
