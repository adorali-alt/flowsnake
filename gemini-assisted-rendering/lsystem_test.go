package main

import (
	"math"
	"testing"

	"github.com/solarlune/tetra3d"
)

func mirrorChainLSystem(t *testing.T) *LSystem {
	t.Helper()
	tetras := BuildTetrahedra()
	BuildAdjacency(tetras)
	res := Solve(tetras, 0, true)
	if res == nil {
		t.Fatal("no mirror-chain path")
	}
	ls, err := BuildLSystem(tetras, res)
	if err != nil {
		t.Fatal(err)
	}
	return ls
}

func assertSamePoints(t *testing.T, what string, got, want []vec3) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %d points, want %d", what, len(got), len(want))
	}
	for i := range got {
		if got[i].dist(want[i]) > 1e-6 {
			t.Fatalf("%s: point %d is %v, want %v", what, i, got[i], want[i])
		}
	}
}

// One rewrite of A redraws the solved path exactly.
func TestRuleARedrawsSolvedPath(t *testing.T) {
	ls := mirrorChainLSystem(t)
	got := ls.Draw(ls.Expand([]Cmd{{'A', 1}}), ls.Span)
	assertSamePoints(t, "A", got, ls.Polygon)
}

// A rule leaves the turtle exactly as a plain segment would, so substitution is consistent.
func TestRulesPreserveTheTurtleFrame(t *testing.T) {
	ls := mirrorChainLSystem(t)
	for name, rule := range map[string][]Cmd{"A": ls.RuleA, "B": ls.RuleB} {
		f := ls.Frame
		for _, c := range rule {
			switch c.Op {
			case '\\':
				f = f.roll(c.Val)
			case '+':
				f = f.yaw(c.Val)
			}
		}
		if f.H.dist(ls.Frame.H) > 1e-9 || f.U.dist(ls.Frame.U) > 1e-9 {
			t.Errorf("rule %s changes the frame: %+v", name, f)
		}
	}
}

// B draws the mirror image of A through the turtle's H-U plane.
func TestRuleBIsTheMirrorImage(t *testing.T) {
	ls := mirrorChainLSystem(t)
	a := ls.Draw(ls.Expand([]Cmd{{'A', 1}}), ls.Span)
	b := ls.Draw(ls.Expand([]Cmd{{'B', 1}}), ls.Span)
	want := make([]vec3, len(a))
	for i, p := range a {
		d := p.sub(ls.Start)
		want[i] = ls.Start.add(d.sub(ls.Frame.L.scale(2 * d.dot(ls.Frame.L))))
	}
	assertSamePoints(t, "B", b, want)
}

// The axiom, rewritten once, draws the path, then sigma(path)+T, then path+T+sigma(T).
func TestAxiomDrawsTheMirrorChain(t *testing.T) {
	ls := mirrorChainLSystem(t)
	got := ls.Draw(ls.Expand(ls.Axiom), ls.Span)

	sigma := func(v vec3) vec3 {
		return toVec3(ls.Mirror.Apply(tetra3d.Vector3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}))
	}
	n := len(ls.Polygon)
	want := append([]vec3(nil), ls.Polygon...)
	for _, p := range ls.Polygon[1:] {
		want = append(want, sigma(p).add(ls.Shift))
	}
	for _, p := range ls.Polygon[1:] {
		want = append(want, p.add(ls.Shift).add(sigma(ls.Shift)))
	}
	if len(want) != 3*n-2 {
		t.Fatalf("bad expectation length %d", len(want))
	}
	assertSamePoints(t, "axiom", got, want)
}

func TestStepsAlternateAAndB(t *testing.T) {
	ls := mirrorChainLSystem(t)
	if len(ls.Hands) != 48 {
		t.Fatalf("got %d steps, want 48", len(ls.Hands))
	}
	for i, h := range ls.Hands {
		if h != (i%2 == 0) {
			t.Fatalf("step %d: expected alternating A/B starting with A", i)
		}
	}
	if lvl2 := ls.Expand(ls.Expand([]Cmd{{'A', 1}})); countDraws(lvl2) != 48*48 {
		t.Errorf("level 2 has %d segments, want %d", countDraws(lvl2), 48*48)
	}
}

func countDraws(cmds []Cmd) int {
	n := 0
	for _, c := range cmds {
		if c.Op == 'A' || c.Op == 'B' {
			n++
		}
	}
	return n
}

func TestSegmentDistance(t *testing.T) {
	cases := []struct {
		p1, q1, p2, q2 vec3
		want           float64
	}{
		{vec3{0, 0, 0}, vec3{1, 0, 0}, vec3{0, 1, 0}, vec3{1, 1, 0}, 1},          // parallel
		{vec3{0, 0, 0}, vec3{2, 0, 0}, vec3{1, -1, 1}, vec3{1, 1, 1}, 1},         // skew, crossing over
		{vec3{0, 0, 0}, vec3{2, 0, 0}, vec3{1, -1, 0}, vec3{1, 1, 0}, 0},         // crossing
		{vec3{0, 0, 0}, vec3{1, 0, 0}, vec3{3, 0, 0}, vec3{4, 0, 0}, 2},          // collinear, apart
		{vec3{0, 0, 0}, vec3{1, 0, 0}, vec3{2, 1, 0}, vec3{2, 1, 0}, math.Sqrt2}, // point
	}
	for i, c := range cases {
		if got := segmentDistance(c.p1, c.q1, c.p2, c.q2); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("case %d: got %v, want %v", i, got, c.want)
		}
	}
}

// The solved path itself (level 1) and its three-solid chain must not touch themselves.
func TestLevelOneIsSelfAvoiding(t *testing.T) {
	ls := mirrorChainLSystem(t)
	if r := CheckSelfIntersection(ls.Level(1), 1e-6); !r.Clean() || r.Outside != 0 {
		t.Errorf("level 1: %v", r)
	}
	if r := CheckSelfIntersection(ls.ChainLevel(1), 1e-6); !r.Clean() {
		t.Errorf("level 1 chain: %v", r)
	}
}

// The grid scan must agree with comparing every pair (checked on level 2).
func TestGridScanMatchesBruteForce(t *testing.T) {
	ls := mirrorChainLSystem(t)
	pts := ls.Level(2)
	r := CheckSelfIntersection(pts, 1e-6)

	n := len(pts) - 1
	best, pair, touching := math.Inf(1), [2]int{}, 0
	for i := 0; i < n; i++ {
		for j := i + 2; j < n; j++ {
			d := segmentDistance(pts[i], pts[i+1], pts[j], pts[j+1])
			if d < best {
				best, pair = d, [2]int{i, j}
			}
			if d < 1e-6 {
				touching++
			}
		}
	}
	if math.Abs(r.MinGap-best) > 1e-12 || r.MinGapPair != pair || r.Touching != touching {
		t.Errorf("grid: gap %v pair %v touching %d; brute force: gap %v pair %v touching %d",
			r.MinGap, r.MinGapPair, r.Touching, best, pair, touching)
	}
}
