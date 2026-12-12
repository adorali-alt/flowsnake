package main

import (
	"math"

	"github.com/qmuntal/gltf"
	"github.com/qmuntal/gltf/modeler"
)

// A curve's host is the shape whose cells the curve's pieces fill, drawn as a
// ghost behind the curve: a fill (the host's outer surface) and the edges of
// every cell, so each piece can be seen inside its own cell.
//
//   - Face model: the host is Escher's solid split into its 48 disphenoid
//     cells, refined 8 ways per level; each cell contributes one of its own
//     faces to the ribbon.
//   - Island curves (venue A/B): the level-k host is the union of small copies
//     of Escher's solid, A⁻ᵏ(E + l) for the level-k lattice points l. Each
//     level-1 piece enters and leaves at tips of its own copy.

// SaveGhostGLB writes a host as one mesh with two primitives: the fill
// triangles and the cell edges (glTF lines).
func SaveGhostGLB(fill [][3]vec3, edges [][2]vec3, filename string) error {
	var tri, lin [][3]float32
	for _, f := range fill {
		for _, v := range f {
			tri = append(tri, [3]float32{float32(v[0]), float32(v[1]), float32(v[2])})
		}
	}
	for _, e := range edges {
		for _, v := range e {
			lin = append(lin, [3]float32{float32(v[0]), float32(v[1]), float32(v[2])})
		}
	}
	doc := gltf.NewDocument()
	triIdx := modeler.WritePosition(doc, tri)
	linIdx := modeler.WritePosition(doc, lin)
	doc.Materials = []*gltf.Material{{Name: "ghost", DoubleSided: true, AlphaMode: gltf.AlphaBlend}}
	doc.Meshes = []*gltf.Mesh{{
		Name: "Host",
		Primitives: []*gltf.Primitive{
			{Attributes: gltf.PrimitiveAttributes{gltf.POSITION: triIdx}, Material: gltf.Index(0), Mode: gltf.PrimitiveTriangles},
			{Attributes: gltf.PrimitiveAttributes{gltf.POSITION: linIdx}, Material: gltf.Index(0), Mode: gltf.PrimitiveLines},
		},
	}}
	doc.Nodes = []*gltf.Node{{Name: "Root", Mesh: gltf.Index(0)}}
	doc.Scenes[0].Nodes = []int{0}
	return gltf.SaveBinary(doc, filename)
}

type ghostEdgeKey [2][3]int64

func vkey(v vec3) [3]int64 {
	return [3]int64{int64(math.Round(v[0] * 1e6)), int64(math.Round(v[1] * 1e6)), int64(math.Round(v[2] * 1e6))}
}

func sortedEdge(a, b vec3) (ghostEdgeKey, [2]vec3) {
	ka, kb := vkey(a), vkey(b)
	if kb[0] < ka[0] || (kb[0] == ka[0] && (kb[1] < ka[1] || (kb[1] == ka[1] && kb[2] < ka[2]))) {
		ka, kb = kb, ka
		a, b = b, a
	}
	return ghostEdgeKey{ka, kb}, [2]vec3{a, b}
}

// FaceHost returns the face model's host at the level of the given states:
// Escher's solid's surface and the edges of every cell, each edge once.
func FaceHost(states []FState) ([][3]vec3, [][2]vec3) {
	seen := map[ghostEdgeKey]bool{}
	var edges [][2]vec3
	for _, s := range states {
		for i := 0; i < 4; i++ {
			for j := i + 1; j < 4; j++ {
				k, e := sortedEdge(s.V[i], s.V[j])
				if !seen[k] {
					seen[k] = true
					edges = append(edges, e)
				}
			}
		}
	}
	return EscherSurface(), edges
}

// escherOutline is Escher's solid's outline: the edges between surface
// triangles that are not coplanar (integer coordinates, centered at 0).
func escherOutline() [][2][3]int {
	tris := escherTriangles()
	normal := func(t [3][3]int) [3]int {
		a := [3]int{t[1][0] - t[0][0], t[1][1] - t[0][1], t[1][2] - t[0][2]}
		b := [3]int{t[2][0] - t[0][0], t[2][1] - t[0][1], t[2][2] - t[0][2]}
		return [3]int{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	}
	type ek [2][3]int
	adj := map[ek][][3]int{}
	var order []ek
	for _, t := range tris {
		n := normal(t)
		for i := 0; i < 3; i++ {
			a, b := t[i], t[(i+1)%3]
			if lessArr(b, a) {
				a, b = b, a
			}
			k := ek{a, b}
			if _, ok := adj[k]; !ok {
				order = append(order, k)
			}
			adj[k] = append(adj[k], n)
		}
	}
	var out [][2][3]int
	for _, k := range order {
		ns := adj[k]
		if len(ns) == 2 {
			a, b := ns[0], ns[1]
			c := [3]int{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
			if c == [3]int{} {
				continue // coplanar: a diagonal inside a flat face
			}
		}
		out = append(out, [2][3]int(k))
	}
	return out
}

// Host returns the island curve's level-k host: the island's surface at level
// k and the outline of each small copy of Escher's solid, each edge once.
func (c *IslandCurve) Host(k int) ([][3]vec3, [][2]vec3) {
	t := c.Tile
	fill, _, _ := t.Surface(k)
	lat, _ := t.LatticePoints(k)
	inv := identityF(3)
	for s := 0; s < k; s++ {
		inv = matMulF(t.acInv, inv)
	}
	outline := escherOutline()
	seen := map[[2][3]int]bool{}
	var edges [][2]vec3
	for _, l := range lat {
		cc := t.cart(l)
		off := [3]int{int(math.Round(cc[0])), int(math.Round(cc[1])), int(math.Round(cc[2]))}
		for _, e := range outline {
			var m [2][3]int
			for i := range e {
				for j := 0; j < 3; j++ {
					m[i][j] = e[i][j] + off[j]
				}
			}
			if lessArr(m[1], m[0]) {
				m[0], m[1] = m[1], m[0]
			}
			if seen[m] {
				continue
			}
			seen[m] = true
			var out [2]vec3
			for i, v := range m {
				p := matVecF(inv, []float64{float64(v[0]), float64(v[1]), float64(v[2])})
				out[i] = vec3{p[0], p[1], p[2]}
			}
			edges = append(edges, out)
		}
	}
	return fill, edges
}

// HostCell returns the vertices of piece i's own level-1 cell: Escher's
// solid's vertices moved to the piece's digit and shrunk by A⁻¹.
func (c *IslandCurve) HostCell(i int) []vec3 {
	t := c.Tile
	d := t.cart(c.Pieces[i].Vec[:t.n])
	seen := map[[3]int]bool{}
	var out []vec3
	for _, tr := range escherTriangles() {
		for _, v := range tr {
			if seen[v] {
				continue
			}
			seen[v] = true
			p := matVecF(t.acInv, []float64{float64(v[0]) + d[0], float64(v[1]) + d[1], float64(v[2]) + d[2]})
			out = append(out, vec3{p[0], p[1], p[2]})
		}
	}
	return out
}
