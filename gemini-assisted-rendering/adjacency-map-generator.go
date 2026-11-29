package main

import (
	"math"

	"github.com/solarlune/tetra3d"
)

// Tetrahedron is one of the 48 congruent cells of Escher's solid (the first
// stellation of the rhombic dodecahedron). Every cell is the cone from the body
// center over one of the solid's 48 triangular surface faces, so:
//
//	Vertices[0] = body center              (0,0,0)
//	Vertices[1] = inner vertex             a cube corner (±1,±1,±1), concave on the solid
//	Vertices[2] = outer vertex             an octahedron tip (±2,0,0)...
//	Vertices[3] = stellation apex          (±2,±2,0)..., twice a rhombic face center
//
// Vertices[1:4] is always the cell's exterior face. Each cell has volume 2/3,
// and the 48 cells exactly fill the solid (total volume 32).
type Tetrahedron struct {
	ID        int
	Vertices  [4]tetra3d.Vector3
	Neighbors []int // IDs of the cells that share a face (always exactly 3 for these cone cells)

	// Exterior lists the faces on the solid's surface when a cell type has more
	// or fewer than one (the disphenoid cells). Nil means the cone layout:
	// exactly one, Vertices[1:4].
	Exterior [][3]tetra3d.Vector3
}

const epsilon = 0.001

var sqrt3 = float32(math.Sqrt(3))

func approxEqual(a, b float32) bool {
	return math.Abs(float64(a-b)) < epsilon
}

// BuildTetrahedra generates the 48 cells of Escher's solid.
func BuildTetrahedra() []Tetrahedron {
	// 1. Define the component vertices of the rhombic dodecahedron core
	inner := []tetra3d.Vector3{} // Cube
	for _, x := range []float32{-1, 1} {
		for _, y := range []float32{-1, 1} {
			for _, z := range []float32{-1, 1} {
				inner = append(inner, tetra3d.Vector3{X: x, Y: y, Z: z})
			}
		}
	}

	outer := []tetra3d.Vector3{ // Octahedron
		{X: 2}, {X: -2}, {Y: 2}, {Y: -2}, {Z: 2}, {Z: -2},
	}

	center := tetra3d.Vector3{}

	// 2. Generate the 48 tetrahedra.
	// Each inner/outer pair at distance sqrt(3) is an edge of the rhombic
	// dodecahedron (24 edges). Every edge borders two rhombic faces; each face is
	// identified by the edge's inner vertex plus a second outer vertex adjacent to
	// it. The face's stellation apex is outer + otherOuter (twice the face center),
	// giving 24 edges * 2 faces = 48 tetrahedra.
	var tetras []Tetrahedron
	for _, iV := range inner {
		for _, oV := range outer {
			if !approxEqual(iV.DistanceTo(oV), sqrt3) {
				continue
			}
			for _, oV2 := range outer {
				if oV2.Equals(oV) || !approxEqual(iV.DistanceTo(oV2), sqrt3) {
					continue
				}
				apex := oV.Add(oV2)
				tetras = append(tetras, Tetrahedron{
					ID:       len(tetras),
					Vertices: [4]tetra3d.Vector3{center, iV, oV, apex},
				})
			}
		}
	}

	return tetras
}

// BuildAdjacency fills in Neighbors: two tetras are neighbors if they share
// 3 vertices (a face). Returns the number of undirected connections.
func BuildAdjacency(tetras []Tetrahedron) int {
	connections := 0
	for i := range tetras {
		for j := i + 1; j < len(tetras); j++ {
			if len(sharedVertices(tetras[i], tetras[j])) == 3 {
				tetras[i].Neighbors = append(tetras[i].Neighbors, j)
				tetras[j].Neighbors = append(tetras[j].Neighbors, i)
				connections++
			}
		}
	}
	return connections
}

func sharedVertices(t1, t2 Tetrahedron) []tetra3d.Vector3 {
	var common []tetra3d.Vector3
	for _, v1 := range t1.Vertices {
		for _, v2 := range t2.Vertices {
			if v1.DistanceTo(v2) < epsilon {
				common = append(common, v1)
			}
		}
	}
	return common
}

// ExteriorFace returns the face that lies on the surface of the solid
// (the one without the body center) for a cone cell.
func (t Tetrahedron) ExteriorFace() [3]tetra3d.Vector3 {
	return [3]tetra3d.Vector3{t.Vertices[1], t.Vertices[2], t.Vertices[3]}
}

// ExteriorFaces returns every face of the cell that lies on the solid's surface.
func (t Tetrahedron) ExteriorFaces() [][3]tetra3d.Vector3 {
	if t.Exterior != nil {
		return t.Exterior
	}
	return [][3]tetra3d.Vector3{t.ExteriorFace()}
}

func centroid(face [3]tetra3d.Vector3) tetra3d.Vector3 {
	return face[0].Add(face[1]).Add(face[2]).Scale(1.0 / 3.0)
}
