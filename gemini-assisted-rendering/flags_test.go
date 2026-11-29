package main

import (
	"math"
	"testing"

	"github.com/solarlune/tetra3d"
)

func flagVolume(f Flag) float64 {
	a, b, c := f.Vertices[1].Sub(f.Vertices[0]), f.Vertices[2].Sub(f.Vertices[0]), f.Vertices[3].Sub(f.Vertices[0])
	det := a[0]*(b[1]*c[2]-b[2]*c[1]) - a[1]*(b[0]*c[2]-b[2]*c[0]) + a[2]*(b[0]*c[1]-b[1]*c[0])
	return math.Abs(float64(det)) / 6
}

func TestDisphenoidsFillEschersSolid(t *testing.T) {
	all := BuildDisphenoids()
	if len(all) != 48 {
		t.Fatalf("got %d disphenoids, want 48", len(all))
	}
	total := 0.0
	for _, f := range all {
		total += flagVolume(f)
		var lens []int
		for i := 0; i < 4; i++ {
			for j := i + 1; j < 4; j++ {
				lens = append(lens, f.Vertices[i].Dist2(f.Vertices[j]))
			}
		}
		threes, fours := 0, 0
		for _, l := range lens {
			switch l {
			case 3:
				threes++
			case 4:
				fours++
			}
		}
		if threes != 4 || fours != 2 {
			t.Errorf("cell %d edge lengths^2 %v, want four 3s and two 4s", f.ID, lens)
		}
	}
	if math.Abs(total-32) > 1e-9 {
		t.Errorf("total volume %v, want 32", total)
	}
}

func TestFlagsAreHalfTheSolidWithNoSharedFaces(t *testing.T) {
	flags := BuildFlags()
	if len(flags) != 24 {
		t.Fatalf("got %d flags, want 24", len(flags))
	}
	total := 0.0
	for i, f := range flags {
		total += flagVolume(f)
		for j := i + 1; j < len(flags); j++ {
			if sharedCount(f, flags[j]) == 3 {
				t.Errorf("flags %d and %d share a face", i, j)
			}
		}
	}
	if math.Abs(total-16) > 1e-9 {
		t.Errorf("flags fill volume %v, want 16 (half the solid)", total)
	}
	if g := NewFlagGraph(flags); len(g.Vertices) != 27 {
		t.Errorf("got %d vertices, want 27", len(g.Vertices))
	}
}

// Every stellation apex lies in exactly one flag, which is what rules out a
// flag path on Escher's solid (see FlagGraph.Obstruction).
func TestApexesLieInOneFlagAndBlockAPath(t *testing.T) {
	g := NewFlagGraph(BuildFlags())
	single := g.SingleFlagVertices()
	if len(single) != 12 {
		t.Fatalf("got %d single-flag vertices, want the 12 apexes", len(single))
	}
	for _, v := range single {
		p := g.Vertices[v]
		zeros, twos := 0, 0
		for _, c := range p {
			if c == 0 {
				zeros++
			} else if c == 2 || c == -2 {
				twos++
			}
		}
		if zeros != 1 || twos != 2 {
			t.Errorf("single-flag vertex %v is not an apex", p)
		}
	}
	if g.Obstruction() == "" {
		t.Error("expected the counting obstruction to apply")
	}
	if p, _ := SolveFlags(g); p != nil {
		t.Error("SolveFlags found a path the obstruction rules out")
	}
}

// A two-flag toy region where a path exists, so the search itself is exercised.
func TestFlagSearchFindsToyPath(t *testing.T) {
	g := NewFlagGraph([]Flag{
		{ID: 0, Vertices: [4]Vec3i{{0, 0, 0}, {1, 1, 1}, {9, 0, 0}, {0, 9, 0}}},
		{ID: 1, Vertices: [4]Vec3i{{1, 1, 1}, {2, 2, 2}, {0, 0, 9}, {9, 9, 9}}},
	})
	if r := g.Obstruction(); r != "" {
		t.Fatalf("unexpected obstruction: %s", r)
	}
	p, reason := SolveFlags(g)
	if p == nil {
		t.Fatalf("expected a toy path, got none: %s", reason)
	}
	if !p.Translation.IsTilingVector() || len(p.Vertices) != 3 || p.EdgeFlags[0] == p.EdgeFlags[1] {
		t.Errorf("bad toy path %+v", p)
	}
}

func TestDisphenoidCellsSurfaceFaces(t *testing.T) {
	cells := BuildDisphenoidCells()
	total := 0
	for _, c := range cells {
		n := len(c.ExteriorFaces())
		total += n
		if IsCore(c) && n != 0 || !IsCore(c) && n != 2 {
			t.Errorf("cell %d (core=%v) has %d surface faces", c.ID, IsCore(c), n)
		}
		if IsCore(c) && len(c.Neighbors) != 4 || !IsCore(c) && len(c.Neighbors) != 2 {
			t.Errorf("cell %d (core=%v) has %d neighbors", c.ID, IsCore(c), len(c.Neighbors))
		}
	}
	if total != 48 {
		t.Errorf("got %d surface faces, want 48 (Escher's solid's triangles)", total)
	}
}

func TestDisphenoidMirrorPathVisitsEveryCell(t *testing.T) {
	cells := BuildDisphenoidCells()
	var res *PathResult
	for i := 0; i < len(cells) && res == nil; i++ {
		for _, f := range cells[i].ExteriorFaces() {
			if res = SolveFrom(cells, i, f, true); res != nil {
				break
			}
		}
	}
	if res == nil {
		t.Fatal("expected a mirror-chain disphenoid path")
	}
	seen := map[int]bool{}
	for i, id := range res.Order {
		seen[id] = true
		if i > 0 && len(sharedVertices(cells[res.Order[i-1]], cells[id])) != 3 {
			t.Fatalf("cells %d and %d are not face-adjacent", res.Order[i-1], id)
		}
	}
	if len(seen) != 48 {
		t.Fatalf("visited %d distinct cells, want 48", len(seen))
	}
	mirrored := [3]tetra3d.Vector3{res.Mirror.Apply(res.EntryFace[0]), res.Mirror.Apply(res.EntryFace[1]), res.Mirror.Apply(res.EntryFace[2])}
	if _, ok := faceTranslation(res.ExitFace, mirrored); !ok {
		t.Error("exit face is not a mirrored translate of the entry face")
	}
}
