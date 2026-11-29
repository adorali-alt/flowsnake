package main

import (
	"math/rand"
	"testing"
)

// The 2-SAT solver must agree with brute force on small random instances.
func TestTwoSatMatchesBruteForce(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for trial := 0; trial < 500; trial++ {
		n := 1 + rng.Intn(6)
		type clause struct {
			x, y int
			a, b bool
		}
		var cs []clause
		for i := rng.Intn(10); i > 0; i-- {
			cs = append(cs, clause{rng.Intn(n), rng.Intn(n), rng.Intn(2) == 0, rng.Intn(2) == 0})
		}
		ts := newTwoSat(n)
		for _, c := range cs {
			ts.forbid(c.x, c.a, c.y, c.b)
		}
		got, ok := ts.solve()
		holds := func(assign []int) bool {
			for _, c := range cs {
				if (assign[c.x] == 1) == c.a && (assign[c.y] == 1) == c.b {
					return false
				}
			}
			return true
		}
		want := false
		for m := 0; m < 1<<n; m++ {
			a := make([]int, n)
			for i := range a {
				a[i] = (m >> i) & 1
			}
			if holds(a) {
				want = true
				break
			}
		}
		if ok != want {
			t.Fatalf("trial %d: solver says %v, brute force %v", trial, ok, want)
		}
		if ok && !holds(got) {
			t.Fatalf("trial %d: solver's assignment violates a clause", trial)
		}
	}
}

func TestDisphenoidSplitsIntoEightHalfCopies(t *testing.T) {
	kids := childQuads(canonDisph)
	pts := tenPoints(canonDisph)
	vol := 0.0
	for _, k := range kids {
		vol += SCell{V: [4]vec3{pts[k[0]], pts[k[1]], pts[k[2]], pts[k[3]]}}.volume()
	}
	if len(kids) != 8 || abs(vol-SCell{V: canonDisph}.volume()) > 1e-12 {
		t.Errorf("got %d children with volume %v", len(kids), vol)
	}
}

func TestFaceSchemeClosedSet(t *testing.T) {
	for _, rule := range []string{"end", "mid"} {
		if n := len(BuildFaceScheme(rule).Rules); n != 9 {
			t.Errorf("mark rule %q: %d usable states, want 9", rule, n)
		}
		if n := len(BuildFaceSchemeWith(rule, true).Rules); n != 0 {
			t.Errorf("mark rule %q with interior faces: %d usable states, want 0 (first/last children are corner pieces)", rule, n)
		}
	}
}

// A top-level face path exists, and refining it keeps every consecutive pair
// of faces sharing an edge while the cells keep filling the solid.
func TestFacePathIsEdgeContinuous(t *testing.T) {
	if testing.Short() {
		t.Skip("search")
	}
	fs := BuildFaceScheme("end")
	fp := SolveFacePathParallel(fs, 6, 150000, nil)
	if fp == nil {
		t.Fatal("no top-level face path")
	}
	if r := CheckFaceStrip(fp.States); r.Breaks != 0 || r.Duplicates != 0 || len(fp.States) != 48 {
		t.Fatalf("top level: %v", r)
	}
	if !fp.Translation.IsTilingVector() {
		t.Errorf("chain translation %v is not a tiling vector", fp.Translation)
	}
	for d := 1; d <= 2; d++ {
		r := CheckFaceStrip(fs.Refine(fp.States, d))
		if r.Breaks != 0 || abs(r.Volume-32) > 1e-9 {
			t.Errorf("level %d: %v", d+1, r)
		}
	}
}

// The OwnFace scheme: 6 states with 6 rules each, and a top-level path whose
// refinements are edge-continuous with no triangle ever used twice.
func TestOwnFaceCurve(t *testing.T) {
	fs := BuildOwnFaceScheme()
	if len(fs.Rules) != 6 {
		t.Fatalf("%d usable states, want 6", len(fs.Rules))
	}
	for k := range fs.Rules {
		if n := len(fs.allRules(fs.reps[k], 1000)); n != 6 {
			t.Errorf("state has %d rules, want 6", n)
		}
	}
	fp := SolveFacePathParallel(fs, 6, 150000, ChainFacesDistinct)
	if fp == nil {
		t.Fatal("no top-level path")
	}
	if !fp.Translation.IsTilingVector() || !ChainFacesDistinct(fp) {
		t.Fatalf("bad chain: T=%v", fp.Translation)
	}
	for d := 0; d <= 3; d++ {
		r := CheckFaceStrip(fs.Refine(fp.States, d))
		if r.Breaks != 0 || r.Duplicates != 0 || abs(r.Volume-32) > 1e-9 {
			t.Errorf("level %d: %v", d+1, r)
		}
	}
	// across the chain join: refined faces of this solid and the next never coincide
	for d := 1; d <= 2; d++ {
		mine := map[faceKey]bool{}
		ref := fs.Refine(fp.States, d)
		for _, s := range ref {
			mine[keyOfFace(s.Face())] = true
		}
		tv := ivec(fp.Translation)
		for _, s := range ref {
			f := s.Face()
			if mine[keyOfFace([3]vec3{f[0].add(tv), f[1].add(tv), f[2].add(tv)})] {
				t.Fatalf("level %d: a face repeats in the next solid", d+1)
			}
		}
	}
	states := fs.Refine(fp.States, 1)
	if pts := JunctionPoints(states); len(pts) != len(states)+1 {
		t.Errorf("line view has %d points for %d faces", len(pts), len(states))
	}
	var faces [][3]vec3
	for _, s := range states {
		faces = append(faces, s.Face())
	}
	if err := SaveFacesGLB(faces, DefaultFaceStyle, t.TempDir()+"/faces.glb"); err != nil {
		t.Fatal(err)
	}
}

// Faces run red to violet in curve order, repeating once per cycle.
func TestFaceRainbowOrder(t *testing.T) {
	st := FaceStyle{Opacity: 0.35, Cycles: 1}
	red, violet := st.FaceColor(0, 100), st.FaceColor(99, 100)
	if red[0] < 0.99 || red[1] > 0.2 || red[2] > 0.2 {
		t.Errorf("first face should be red, got %v", red)
	}
	if violet[2] < 0.99 || violet[1] > 0.2 || violet[0] < 0.4 {
		t.Errorf("last face should be violet, got %v", violet)
	}
	if mid := st.FaceColor(50, 100); mid[1] < 0.9 {
		t.Errorf("middle face should be green, got %v", mid)
	}
	two := FaceStyle{Opacity: 1, Cycles: 2}
	if c := two.FaceColor(50, 101); c[0] < 0.99 || c[1] > 0.2 {
		t.Errorf("with 2 cycles the halfway face should be red again, got %v", c)
	}
}

// The cell-center line view and the offscreen snapshot work, and table
// scoring covers every OwnFace table (all keep the zero-repeat guarantee).
func TestFaceCenterViewAndScoring(t *testing.T) {
	fs := BuildOwnFaceScheme()
	rt := fs.RuleTable()
	if rt.Size() != 46656 {
		t.Errorf("got %d rule tables, want 6^6 = 46656", rt.Size())
	}
	f := rt.Apply(fs, 1262)
	states := f.Refine([]FState{fs.reps[rt.Keys[0]]}, 2)
	if r := CheckFaceStrip(states); r.Breaks != 0 || r.Duplicates != 0 {
		t.Errorf("table 1262: %v", r)
	}
	pts := FaceCurveCenters(states)
	if len(pts) != len(states)+2 {
		t.Errorf("center view has %d points for %d cells", len(pts), len(states))
	}
	if s := rt.ScoreTable(fs, 1262, 2); s.TurnKinds == 0 || s.Locality <= 0 {
		t.Errorf("bad score %+v", s)
	}
	if err := RenderPNG(pts, t.TempDir()+"/view.png", 128); err != nil {
		t.Fatal(err)
	}
}
