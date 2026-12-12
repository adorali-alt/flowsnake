package main

import (
	"encoding/binary"
	"image"
	"image/png"
	"math"
	"os"
	"sort"
)

// Island surfaces, cross-sections and straight-on views.
//
// The level-k approximation of an island is a union of small copies of
// Escher's solid, A⁻ᵏ(E + l) for the lattice points l of the level-k digit set,
// all in the same orientation. Neighboring copies of Escher's solid in its
// lattice tiling meet face to face, so the island's surface is exactly the
// triangles of the copies that appear once (shared triangles are internal).
// Working in lattice-scaled integer coordinates keeps the matching exact.

// LatticePoints returns the level-k digit set D + A·D + … + A^(k-1)·D (in
// lattice coordinates) with each point's top-level piece.
func (t *DigitTile) LatticePoints(k int) ([][]int, []int) {
	lat := make([][]int, len(t.D))
	top := make([]int, len(t.D))
	for i, d := range t.D {
		lat[i], top[i] = d, i
	}
	for step := 1; step < k; step++ {
		var nl [][]int
		var nt []int
		for i, x := range lat {
			ax := matVecI(t.A, x)
			for _, d := range t.D {
				nl = append(nl, addI(ax, d))
				nt = append(nt, top[i])
			}
		}
		lat, top = nl, nt
	}
	return lat, top
}

// escherTriangles are the 48 surface triangles of Escher's solid centered at
// the origin, with integer vertices.
func escherTriangles() [][3][3]int {
	var out [][3][3]int
	for _, t := range BuildTetrahedra() {
		f := t.ExteriorFace()
		var tri [3][3]int
		for i, v := range f {
			tri[i] = [3]int{int(math.Round(float64(v.X))), int(math.Round(float64(v.Y))), int(math.Round(float64(v.Z)))}
		}
		out = append(out, tri)
	}
	return out
}

type triKey [3][3]int

func sortedTri(t [3][3]int) triKey {
	v := [][3]int{t[0], t[1], t[2]}
	sort.Slice(v, func(a, b int) bool {
		for i := 0; i < 3; i++ {
			if v[a][i] != v[b][i] {
				return v[a][i] < v[b][i]
			}
		}
		return false
	})
	return triKey{v[0], v[1], v[2]}
}

// SurfaceStats describes an extracted surface.
type SurfaceStats struct {
	Cells, Triangles, Boundary int
	Closed                     bool // every boundary edge is used by an even number of boundary triangles
}

// Surface extracts the level-k island's surface. Triangles are in Cartesian
// coordinates (shrunk by A⁻ᵏ), each with its top-level piece.
func (t *DigitTile) Surface(k int) ([][3]vec3, []int, SurfaceStats) {
	lat, top := t.LatticePoints(k)
	base := escherTriangles()
	count := map[triKey]int{}
	owner := map[triKey]int{}
	orient := map[triKey][3][3]int{}
	for ci, l := range lat {
		c := t.cart(l)
		off := [3]int{int(math.Round(c[0])), int(math.Round(c[1])), int(math.Round(c[2]))}
		for _, tr := range base {
			var moved [3][3]int
			for i := range tr {
				for j := 0; j < 3; j++ {
					moved[i][j] = tr[i][j] + off[j]
				}
			}
			k := sortedTri(moved)
			count[k]++
			owner[k] = top[ci]
			orient[k] = moved
		}
	}
	st := SurfaceStats{Cells: len(lat), Triangles: len(lat) * len(base)}
	inv := identityF(3)
	for s := 0; s < k; s++ {
		inv = matMulF(t.acInv, inv)
	}
	edgeUse := map[[2][3]int]int{}
	var tris [][3]vec3
	var tops []int
	for key, n := range count {
		if n != 1 {
			continue
		}
		st.Boundary++
		tr := orient[key]
		var out [3]vec3
		for i, v := range tr {
			p := matVecF(inv, []float64{float64(v[0]), float64(v[1]), float64(v[2])})
			out[i] = vec3{p[0], p[1], p[2]}
		}
		tris = append(tris, out)
		tops = append(tops, owner[key])
		for i := 0; i < 3; i++ {
			a, b := tr[i], tr[(i+1)%3]
			if lessArr(b, a) {
				a, b = b, a
			}
			edgeUse[[2][3]int{a, b}]++
		}
	}
	st.Closed = true
	for _, u := range edgeUse {
		if u%2 != 0 {
			st.Closed = false
			break
		}
	}
	return tris, tops, st
}

func lessArr(a, b [3]int) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func identityF(n int) [][]float64 {
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n)
		m[i][i] = 1
	}
	return m
}

// MemberFunc tests points against the level-k island: it returns the point's
// top-level piece, or -1 outside. A point belongs to the copy of Escher's
// solid around the nearest suitable lattice point; the island contains it iff
// that lattice point is in the level-k digit set.
func (t *DigitTile) MemberFunc(k int) func(p vec3) int {
	lat, top := t.LatticePoints(k)
	topOf := map[[3]int]int{}
	for i, l := range lat {
		c := t.cart(l)
		topOf[[3]int{int(math.Round(c[0])), int(math.Round(c[1])), int(math.Round(c[2]))}] = top[i]
	}
	ak := identityF(3)
	for s := 0; s < k; s++ {
		ak = matMulF(t.ac, ak)
	}
	return func(p vec3) int {
		y := matVecF(ak, p[:])
		// BCC lattice points: 4Z³ and 4Z³ + (2,2,2); try those around y
		best, bestG := [3]int{}, math.Inf(1)
		for _, off := range []float64{0, 2} {
			var base [3]int
			for i := 0; i < 3; i++ {
				base[i] = int(math.Round((y[i]-off)/4))*4 + int(off)
			}
			for dx := -4; dx <= 4; dx += 4 {
				for dy := -4; dy <= 4; dy += 4 {
					for dz := -4; dz <= 4; dz += 4 {
						l := [3]int{base[0] + dx, base[1] + dy, base[2] + dz}
						g := escherGauge([]float64{y[0] - float64(l[0]), y[1] - float64(l[1]), y[2] - float64(l[2])})
						if g < bestG {
							best, bestG = l, g
						}
					}
				}
			}
		}
		if top, ok := topOf[best]; ok {
			return top
		}
		return -1
	}
}

// SliceGrid renders n×n cross-sections perpendicular to z at evenly spaced
// heights through the island, each cell px pixels, colored by top-level piece;
// Escher's solid's own cross-section shows faintly where the island isn't.
// It returns the image and the heights (row by row).
func (t *DigitTile) SliceGrid(k, n, px int) (*image.RGBA, []float64) {
	member := t.MemberFunc(k)
	colors := t.PieceColors()
	pts, _ := t.Points(k)
	ext := 0.0
	zmin, zmax := math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		ext = math.Max(ext, math.Max(math.Abs(p[0]), math.Abs(p[1])))
		zmin, zmax = math.Min(zmin, p[2]), math.Max(zmax, p[2])
	}
	ext *= 1.15
	gap := 4
	size := n*px + (n+1)*gap
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 60, 60, 66, 255
	}
	var heights []float64
	for s := 0; s < n*n; s++ {
		h := zmin + (zmax-zmin)*(float64(s)+0.5)/float64(n*n)
		heights = append(heights, h)
		ox, oy := gap+(s%n)*(px+gap), gap+(s/n)*(px+gap)
		for yy := 0; yy < px; yy++ {
			for xx := 0; xx < px; xx++ {
				p := vec3{(float64(xx)/float64(px-1)*2 - 1) * ext, (1 - float64(yy)/float64(px-1)*2) * ext, h}
				c := [3]float64{20.0 / 255, 20.0 / 255, 25.0 / 255}
				if top := member(p); top >= 0 {
					c = colors[top]
				} else if escherGauge(p[:]) <= 1 {
					c = [3]float64{0.22, 0.22, 0.26} // Escher's solid, for reference
				}
				o := img.PixOffset(ox+xx, oy+yy)
				img.Pix[o], img.Pix[o+1], img.Pix[o+2] = uint8(255*c[0]), uint8(255*c[1]), uint8(255*c[2])
			}
		}
	}
	return img, heights
}

// RenderSurfacePNG renders opaque triangles with a depth buffer and no
// perspective, looking along dir (toward the origin), lit from the viewer
// and a little from above.
func RenderSurfacePNG(tris [][3]vec3, colors [][3]float64, dir vec3, filename string, size int) error {
	f := dir.normalized().scale(-1) // from the object toward the viewer
	upHint := vec3{0, 0, 1}
	if math.Abs(f.dot(upHint)) > 0.9 {
		upHint = vec3{0, 1, 0}
	}
	right := upHint.cross(f).normalized()
	up := f.cross(right)
	type pv struct{ x, y, z float64 }
	proj := func(p vec3) pv { return pv{p.dot(right), p.dot(up), p.dot(f)} }
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, t := range tris {
		for _, v := range t {
			q := proj(v)
			minX, maxX = math.Min(minX, q.x), math.Max(maxX, q.x)
			minY, maxY = math.Min(minY, q.y), math.Max(maxY, q.y)
		}
	}
	scale := 0.92 * float64(size) / math.Max(maxX-minX, maxY-minY)
	ox := (float64(size) - scale*(maxX-minX)) / 2
	oy := (float64(size) - scale*(maxY-minY)) / 2
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 20, 20, 25, 255
	}
	zbuf := make([]float64, size*size)
	for i := range zbuf {
		zbuf[i] = math.Inf(-1)
	}
	light := f.add(up.scale(0.5)).add(right.scale(-0.3)).normalized()
	for ti, t := range tris {
		var s [3]pv
		for i, v := range t {
			q := proj(v)
			s[i] = pv{ox + (q.x-minX)*scale, float64(size) - (oy + (q.y-minY)*scale), q.z}
		}
		n := t[1].sub(t[0]).cross(t[2].sub(t[0]))
		if n.length() == 0 {
			continue
		}
		shade := 0.25 + 0.75*math.Abs(n.normalized().dot(light))
		c := colors[ti]
		area := (s[1].x-s[0].x)*(s[2].y-s[0].y) - (s[2].x-s[0].x)*(s[1].y-s[0].y)
		if math.Abs(area) < 1e-12 {
			continue
		}
		x0 := max(0, int(math.Floor(math.Min(s[0].x, math.Min(s[1].x, s[2].x)))))
		x1 := min(size-1, int(math.Ceil(math.Max(s[0].x, math.Max(s[1].x, s[2].x)))))
		y0 := max(0, int(math.Floor(math.Min(s[0].y, math.Min(s[1].y, s[2].y)))))
		y1 := min(size-1, int(math.Ceil(math.Max(s[0].y, math.Max(s[1].y, s[2].y)))))
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				fx, fy := float64(x)+0.5, float64(y)+0.5
				w0 := ((s[1].x-fx)*(s[2].y-fy) - (s[2].x-fx)*(s[1].y-fy)) / area
				w1 := ((s[2].x-fx)*(s[0].y-fy) - (s[0].x-fx)*(s[2].y-fy)) / area
				w2 := 1 - w0 - w1
				if w0 < 0 || w1 < 0 || w2 < 0 {
					continue
				}
				z := w0*s[0].z + w1*s[1].z + w2*s[2].z
				i := y*size + x
				if z <= zbuf[i] {
					continue
				}
				zbuf[i] = z
				o := img.PixOffset(x, y)
				img.Pix[o], img.Pix[o+1], img.Pix[o+2] = uint8(255*c[0]*shade), uint8(255*c[1]*shade), uint8(255*c[2]*shade)
			}
		}
	}
	return savePNG(img, filename)
}

func savePNG(img image.Image, filename string) error {
	fh, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer fh.Close()
	return png.Encode(fh, img)
}

// SaveSTL writes triangles as a binary STL (opens in ParaView, MeshLab,
// Blender and most 3D tools).
func SaveSTL(tris [][3]vec3, filename string) error {
	buf := make([]byte, 84+50*len(tris))
	copy(buf, "flowsnake-game island surface")
	binary.LittleEndian.PutUint32(buf[80:], uint32(len(tris)))
	put := func(o int, v vec3) {
		for i := 0; i < 3; i++ {
			binary.LittleEndian.PutUint32(buf[o+4*i:], math.Float32bits(float32(v[i])))
		}
	}
	for i, t := range tris {
		o := 84 + 50*i
		n := t[1].sub(t[0]).cross(t[2].sub(t[0]))
		if l := n.length(); l > 0 {
			n = n.scale(1 / l)
		}
		put(o, n)
		put(o+12, t[0])
		put(o+24, t[1])
		put(o+36, t[2])
	}
	return os.WriteFile(filename, buf, 0o644)
}

// EscherSurface is the surface of Escher's solid: the exterior faces of its
// 48 disphenoid cells, in the coordinates every model is drawn in.
func EscherSurface() [][3]vec3 {
	var faces [][3]vec3
	for _, c := range BuildDisphenoidCells() {
		for _, f := range c.ExteriorFaces() {
			var t [3]vec3
			for i, v := range f {
				t[i] = vec3{float64(v.X), float64(v.Y), float64(v.Z)}
			}
			faces = append(faces, t)
		}
	}
	return faces
}
