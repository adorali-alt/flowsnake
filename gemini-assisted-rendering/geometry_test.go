package main

import (
	"math"
	"testing"

	"github.com/solarlune/tetra3d"
)

func signedVolume(t Tetrahedron) float64 {
	a := t.Vertices[1].Sub(t.Vertices[0])
	b := t.Vertices[2].Sub(t.Vertices[0])
	c := t.Vertices[3].Sub(t.Vertices[0])
	det := a.X*(b.Y*c.Z-b.Z*c.Y) - a.Y*(b.X*c.Z-b.Z*c.X) + a.Z*(b.X*c.Y-b.Y*c.X)
	return float64(det) / 6
}

func TestTetrahedraFillEschersSolid(t *testing.T) {
	tetras := BuildTetrahedra()
	if len(tetras) != 48 {
		t.Fatalf("got %d tetrahedra, want 48", len(tetras))
	}
	total := 0.0
	for _, tet := range tetras {
		v := math.Abs(signedVolume(tet))
		if math.Abs(v-2.0/3.0) > 1e-5 {
			t.Errorf("tetra %d has volume %v, want 2/3", tet.ID, v)
		}
		total += v
	}
	if math.Abs(total-32) > 1e-4 {
		t.Errorf("total volume %v, want 32 (Escher's solid)", total)
	}
}

func TestAdjacencyIsCubicAndBipartiteByHandedness(t *testing.T) {
	tetras := BuildTetrahedra()
	if got := BuildAdjacency(tetras); got != 72 {
		t.Errorf("got %d connections, want 72", got)
	}
	for _, tet := range tetras {
		if len(tet.Neighbors) != 3 {
			t.Errorf("tetra %d has %d neighbors, want 3", tet.ID, len(tet.Neighbors))
		}
		for _, n := range tet.Neighbors {
			if (signedVolume(tet) > 0) == (signedVolume(tetras[n]) > 0) {
				t.Errorf("neighbors %d and %d have the same handedness", tet.ID, n)
			}
		}
	}
}

func TestIsValidTilingVector(t *testing.T) {
	for _, v := range []tetra3d.Vector3{{X: 4}, {Y: -4}, {X: 2, Y: 2, Z: 2}, {X: -2, Y: 2, Z: -2}, {X: 4, Y: 4}} {
		if !isValidTilingVector(v) {
			t.Errorf("%v should be a tiling vector", v)
		}
	}
	for _, v := range []tetra3d.Vector3{{}, {X: 2}, {X: 2, Y: 2}, {X: 1, Y: 1, Z: 1}, {X: 4, Y: 2, Z: 2}} {
		if isValidTilingVector(v) {
			t.Errorf("%v should not be a tiling vector", v)
		}
	}
}

// With the exit constraint removed, the search must find a Hamiltonian path,
// so a nil result from Solve reflects the constraint, not a broken search.
func TestSearchFindsUnconstrainedHamiltonianPath(t *testing.T) {
	tetras := BuildTetrahedra()
	BuildAdjacency(tetras)
	s := &solver{
		tetras:      tetras,
		exitVectors: make([]tetra3d.Vector3, len(tetras)),
		exitMirrors: make([]*Symmetry, len(tetras)),
		exitFaces:   make([][3]tetra3d.Vector3, len(tetras)),
		exitOK:      make([]bool, len(tetras)),
	}
	for i := range s.exitOK {
		s.exitOK[i] = true
	}
	res := s.findGosperPath(0, 0, nil)
	if res == nil || len(res.Order) != 48 {
		t.Fatal("expected a Hamiltonian path through all 48 cells")
	}
	seen := map[int]bool{}
	for i, id := range res.Order {
		if seen[id] {
			t.Fatalf("cell %d visited twice", id)
		}
		seen[id] = true
		if i > 0 && len(sharedVertices(tetras[res.Order[i-1]], tetras[id])) != 3 {
			t.Fatalf("cells %d and %d are not face-adjacent", res.Order[i-1], id)
		}
	}
	if pts := BuildStringPath(res.Order, tetras); len(pts) != 49 {
		t.Errorf("string path has %d points, want 49", len(pts))
	}
}

func TestOnlyExitForStartIsSameHanded(t *testing.T) {
	tetras := BuildTetrahedra()
	BuildAdjacency(tetras)
	exits := 0
	for id := range tetras {
		if _, ok := exitTranslation(tetras[id], tetras[0]); ok {
			exits++
			if (signedVolume(tetras[id]) > 0) != (signedVolume(tetras[0]) > 0) {
				t.Errorf("cell %d is an opposite-handed valid exit; Solve should be able to succeed", id)
			}
		}
	}
	if exits == 0 {
		t.Fatal("expected at least one translated exit face")
	}
	// Bipartite graph + same-handed exits => no 48-cell path can satisfy the exit rule.
	if Solve(tetras, 0, false) != nil {
		t.Error("Solve found a path the parity argument says cannot exist")
	}
}

func TestMirrorSymmetries(t *testing.T) {
	syms := MirrorSymmetries()
	if len(syms) != 24 {
		t.Fatalf("got %d mirror symmetries, want 24", len(syms))
	}
	tetras := BuildTetrahedra()
	for _, s := range syms {
		img := Tetrahedron{Vertices: [4]tetra3d.Vector3{
			s.Apply(tetras[0].Vertices[0]), s.Apply(tetras[0].Vertices[1]),
			s.Apply(tetras[0].Vertices[2]), s.Apply(tetras[0].Vertices[3]),
		}}
		if (signedVolume(img) > 0) == (signedVolume(tetras[0]) > 0) {
			t.Errorf("%v does not reverse handedness", s)
		}
	}
}

func TestMirrorChainPathIsValid(t *testing.T) {
	tetras := BuildTetrahedra()
	BuildAdjacency(tetras)
	res := Solve(tetras, 0, true)
	if res == nil {
		t.Skip("no mirror-chain path exists for this geometry")
	}
	if len(res.Order) != 48 || res.Mirror == nil {
		t.Fatalf("bad result: %d cells, mirror %v", len(res.Order), res.Mirror)
	}
	last := tetras[res.Order[47]]
	if (signedVolume(last) > 0) == (signedVolume(tetras[0]) > 0) {
		t.Error("exit cell should be opposite-handed to the entry cell")
	}
	entry := tetras[0].ExteriorFace()
	mirrored := [3]tetra3d.Vector3{res.Mirror.Apply(entry[0]), res.Mirror.Apply(entry[1]), res.Mirror.Apply(entry[2])}
	if _, ok := faceTranslation(last.ExteriorFace(), mirrored); !ok {
		t.Error("exit face is not a mirrored translate of the entry face")
	}
}
