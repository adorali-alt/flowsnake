package main

import (
	"math"
	"testing"
)

func TestSchemeIsClosedOverFourShapes(t *testing.T) {
	s := BuildSierpinskiScheme()
	if s.Shapes != 4 {
		t.Errorf("got %d shapes, want 4", s.Shapes)
	}
	d := []vec3{{0, 0, 0}, {1, 1, 1}, {1, 1, -1}, {2, 0, 0}}
	for i := range d {
		for j := range d {
			if i != j && !s.Usable(traversal(d, d[i], d[j])) {
				t.Errorf("disphenoid traversal %v -> %v is not usable", d[i], d[j])
			}
		}
	}
}

// After the first split (disphenoid -> shape A), shapes cycle A -> B -> C -> A:
// three more bisections give 8 half-size copies of each shape-A cell that
// exactly fill it, and the curve stays continuous through them.
func TestThreeBisectionsGiveHalfSizeCopies(t *testing.T) {
	s := BuildSierpinskiScheme()
	d := []vec3{{0, 0, 0}, {1, 1, 1}, {1, 1, -1}, {2, 0, 0}}
	for _, parent := range s.Refine([]SCell{traversal(d, d[0], d[3])}, 1) {
		leaves := s.Refine([]SCell{parent}, 3)
		if len(leaves) != 8 {
			t.Fatalf("got %d leaves", len(leaves))
		}
		vol := 0.0
		for k, l := range leaves {
			vol += l.volume()
			if shapeKey(l) != shapeKey(parent) || math.Abs(l.diameter()-parent.diameter()/2) > 1e-12 {
				t.Errorf("leaf %d is not a half-size copy of its shape-A ancestor", k)
			}
			if k > 0 && !sameVec(leaves[k-1].V[1], l.V[0]) {
				t.Errorf("curve breaks between leaves %d and %d", k-1, k)
			}
		}
		if math.Abs(vol-parent.volume()) > 1e-12 {
			t.Errorf("leaves fill volume %v, parent %v", vol, parent.volume())
		}
		if !sameVec(leaves[0].V[0], parent.V[0]) || !sameVec(leaves[7].V[1], parent.V[1]) {
			t.Error("refined curve must keep the parent's entry and exit")
		}
	}
}

func checkSierpinskiPath(t *testing.T, sp *SierpinskiPath) {
	t.Helper()
	if sp == nil {
		t.Fatal("no top-level path")
	}
	if len(sp.Cells) != 48 {
		t.Fatalf("got %d cells", len(sp.Cells))
	}
	seen := map[string]bool{}
	for k, c := range sp.Cells {
		key := ""
		for _, v := range sortedVerts(c) {
			key += fmtVec(v)
		}
		if seen[key] {
			t.Fatalf("cell %d visited twice", k)
		}
		seen[key] = true
		if k > 0 && !sameVec(sp.Cells[k-1].V[1], c.V[0]) {
			t.Fatalf("junction %d broken", k)
		}
	}
	start, end := sp.Cells[0].V[0], sp.Cells[47].V[1]
	img := start
	if sp.Mirror != nil {
		img = toVec3(sp.Mirror.Apply(Vec3i{int(start[0]), int(start[1]), int(start[2])}.Vector3()))
	}
	if !sameVec(end, img.add(ivec(sp.Translation))) || !sp.Translation.IsTilingVector() {
		t.Errorf("end %v is not the chained image of start %v", end, start)
	}
	s := BuildSierpinskiScheme()
	leaves := s.Refine(sp.Cells, 6)
	vol := 0.0
	for _, l := range leaves {
		vol += l.volume()
	}
	if math.Abs(vol-32) > 1e-9 {
		t.Errorf("level-3 cells fill volume %v, want 32", vol)
	}
}

func TestSierpinskiTopLevelPath(t *testing.T) {
	checkSierpinskiPath(t, SolveSierpinski(BuildSierpinskiScheme(), false))
}

func sortedVerts(c SCell) []vec3 {
	v := []vec3{c.V[0], c.V[1], c.V[2], c.V[3]}
	for i := range v {
		for j := i + 1; j < len(v); j++ {
			if fmtVec(v[j]) < fmtVec(v[i]) {
				v[i], v[j] = v[j], v[i]
			}
		}
	}
	return v
}

func fmtVec(v vec3) string { return fmtFloat(v[0]) + "," + fmtFloat(v[1]) + "," + fmtFloat(v[2]) + ";" }

func fmtFloat(x float64) string {
	return string(rune('0' + int(math.Round(x)+5))) // vertices are small integers
}

// The incremental checker must agree with the batch checker on the same curve.
func TestPrefixCheckerMatchesBatch(t *testing.T) {
	s := BuildSierpinskiScheme()
	sp := SolveSierpinski(s, false) // the first path found crosses itself
	for _, depth := range []int{0, 3} {
		pc := newPrefixChecker(s, sp.Cells[0].V[0], []int{depth})
		ok := true
		for k, c := range sp.Cells {
			if !pc.push(c, k == len(sp.Cells)-1, sp.Cells[len(sp.Cells)-1].V[1]) {
				ok = false
				break
			}
		}
		batch := CheckSelfIntersection(CurvePoints(s.Refine(sp.Cells, depth)), 1e-9).Clean()
		if ok != batch {
			t.Errorf("depth %d: incremental says clean=%v, batch says %v", depth, ok, batch)
		}
	}
}

func TestNonCrossingPath(t *testing.T) {
	if testing.Short() {
		t.Skip("search")
	}
	s := BuildSierpinskiScheme()
	sp, _ := SolveSierpinskiNonCrossing(s, false, []int{0, 3, 6}, func(p *SierpinskiPath) bool { return s.CrossingFree(p, 4) }, 100000)
	if sp == nil {
		t.Skip("no non-crossing path within the search limit")
	}
	checkSierpinskiPath(t, sp)
	if !s.CrossingFree(sp, 4) {
		t.Error("returned path crosses itself")
	}
}

// The printed L-system, parsed back and expanded, must rebuild exactly the
// curve the solver verified.
func TestSierpinskiLSystemRoundTrip(t *testing.T) {
	s := BuildSierpinskiScheme()
	sp, _ := SolveSierpinskiNonCrossing(s, false, []int{0, 3, 6}, func(p *SierpinskiPath) bool { return s.CrossingFree(p, 4) }, 100000)
	if sp == nil {
		t.Fatal("no non-crossing path")
	}
	ls := s.LSystem(sp)
	axiom, rules, err := ParseSierpinskiLSystem(ls.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(axiom) != 48 || len(rules) != len(ls.Order) {
		t.Fatalf("parsed %d axiom cells and %d rules, want 48 and %d", len(axiom), len(rules), len(ls.Order))
	}
	for _, depth := range []int{1, 3, 6, 9} {
		got, err := ExpandParsed(axiom, rules, depth)
		if err != nil {
			t.Fatal(err)
		}
		want := s.Refine(sp.Cells, depth)
		if len(got) != len(want) {
			t.Fatalf("depth %d: %d cells, want %d", depth, len(got), len(want))
		}
		for i := range got {
			for k := 0; k < 4; k++ {
				if !sameVec(got[i].V[k], want[i].V[k]) {
					t.Fatalf("depth %d cell %d corner %d: %v, want %v", depth, i, k, got[i].V[k], want[i].V[k])
				}
			}
		}
	}
}
