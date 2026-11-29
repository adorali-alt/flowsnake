package main

import (
	"fmt"
	"math"
	"strconv"
	"testing"
	"time"
)

// Phase 0: the machinery must reproduce known 2D islands exactly.
func TestGosperIsland(t *testing.T) {
	g := GosperTile()
	if err := g.Init(); err != nil {
		t.Fatal(err)
	}
	r := g.Report(4, 4000)
	t.Log(r)
	want := 2 * math.Log(3) / math.Log(7) // known boundary dimension of the Gosper island
	if !r.Tiles || !r.Connected || math.Abs(r.Dim-want) > 1e-6 {
		t.Errorf("Gosper: tiles=%v connected=%v dim=%.6f, want true true %.6f", r.Tiles, r.Connected, r.Dim, want)
	}
	if r.Symmetries != 6 || r.NeighborCount != 6 {
		t.Errorf("Gosper: %d symmetries and %d neighbors, want 6 (rotations only) and 6", r.Symmetries, r.NeighborCount)
	}
}

func TestTwindragon(t *testing.T) {
	d := TwindragonTile()
	if err := d.Init(); err != nil {
		t.Fatal(err)
	}
	r := d.Report(8, 4000)
	t.Log(r)
	// boundary dimension 2·ln λ / ln 2 with λ³ = λ² + 2 (λ ≈ 1.6956)
	lambda := 1.6956207695598621
	want := 2 * math.Log(lambda) / math.Log(2)
	if !r.Tiles || !r.Connected || math.Abs(r.Dim-want) > 1e-6 {
		t.Errorf("twindragon: tiles=%v connected=%v dim=%.6f, want true true %.6f", r.Tiles, r.Connected, r.Dim, want)
	}
}

// A valid digit set whose copies overlap must be detected: in 1D with A = 3
// and digits {0, 4, 8} (one per class mod 3), the island is the interval
// [0, 4], so its integer shifts overlap.
func TestNonTilingDetected(t *testing.T) {
	tile := &DigitTile{Name: "overlapping (1D)", Basis: [][]float64{{1}}, A: [][]int{{3}},
		D: [][]int{{0}, {4}, {8}}, Sym: [][][]int{{{1}}, {{-1}}},
		Gauge: func(x []float64) float64 { return 2 * math.Abs(x[0]) }}
	if err := tile.Init(); err != nil {
		t.Fatal(err)
	}
	if r := tile.Report(0, 0); r.Tiles {
		t.Errorf("expected overlap to be detected: %v", r)
	} else {
		t.Log(r)
	}
}

// Sanity: the level-0 approximation is the starting shape itself, and the
// BCC lattice keeps its 48 symmetries.
func TestIslandBasics(t *testing.T) {
	if n := len(bccSymmetries()); n != 48 {
		t.Errorf("BCC lattice has %d symmetries, want 48", n)
	}
	if n := len(triSymmetries()); n != 12 {
		t.Errorf("triangular lattice has %d symmetries, want 12", n)
	}
	cands := BCCCandidates(1)
	if len(cands) == 0 {
		t.Fatal("no 3D candidates")
	}
	c := cands[0]
	if err := c.Init(); err != nil {
		t.Fatal(err)
	}
	if f := c.StartOverlap(0, 2000, 1); f != 1 {
		t.Errorf("level-0 approximation covers %.3f of Escher's solid, want 1", f)
	}
}

// Phase 1: every scale-3 similarity class of the BCC lattice, with digits
// closest to Escher's solid, gives a connected island that tiles space.
func TestBCCIslands(t *testing.T) {
	maps := BCCSimilarities()
	if len(maps) != 24 {
		t.Errorf("%d similarity classes, want 24", len(maps))
	}
	dims := map[string]bool{}
	for i, c := range BCCCandidates(1) {
		if err := c.Init(); err != nil {
			t.Fatal(err)
		}
		r := c.Report(0, 0)
		if !r.Tiles || !r.Connected {
			t.Errorf("%s: tiles=%v connected=%v", r.Name, r.Tiles, r.Connected)
		}
		if r.Dim <= 2 || r.Dim >= 3 {
			t.Errorf("%s: boundary dimension %.4f, want fractal (between 2 and 3)", r.Name, r.Dim)
		}
		dims[fmtDim(r.Dim)] = true
		if i == 23 && r.Symmetries != 48 { // plain scaling by 3
			t.Errorf("plain scaling: %d symmetries, want 48", r.Symmetries)
		}
	}
	// untwisted maps share one island (dimension 2.3347); twisted ones differ
	if !dims["2.3347"] || len(dims) < 4 {
		t.Errorf("boundary dimensions found: %v", dims)
	}
}

func fmtDim(d float64) string { return strconv.FormatFloat(d, 'f', 4, 64) }

// Phase 2 validation: on the Gosper island the curve search finds exactly the
// Gosper curve (6 rotations x 2 directions), with 3 reversed pieces like the
// flowsnake L-system, self-avoiding drawings, and endpoints that chain.
func TestGosperCurveFound(t *testing.T) {
	g := GosperTile()
	if err := g.Init(); err != nil {
		t.Fatal(err)
	}
	sols, st := SolveIslandCurvesStats(g, 100, 1000000)
	if len(sols) != 12 || st.HitLimit != 0 {
		t.Fatalf("found %d Gosper curves (limit hits %d), want 12", len(sols), st.HitLimit)
	}
	for _, c := range sols {
		revs := 0
		for _, pc := range c.Pieces {
			if pc.Rev {
				revs++
			}
		}
		if revs != 3 || !c.EndpointsChain() {
			t.Errorf("curve %v: %d reversed pieces, want 3", c, revs)
		}
		for k := 1; k <= 3; k++ {
			if r := c.Check(k); !r.Clean() {
				t.Errorf("level %d drawing not self-avoiding: %v", k, r)
			}
		}
	}
}

// Phase 2 result: on the twisted island of map 15 (the q = 1+i+j rotation)
// the exhaustive search finds no curve; chains reach at most 12 of 27 pieces.
func TestTwistedIslandHasNoCurve(t *testing.T) {
	tile := BCCCandidates(1)[15]
	if err := tile.Init(); err != nil {
		t.Fatal(err)
	}
	sols, st := SolveIslandCurvesStats(tile, 1, 200000)
	if len(sols) != 0 || st.HitLimit != 0 || st.MaxDepth != 12 {
		t.Errorf("map 15: %d curves, %d limit hits, longest chain %d (want 0, 0, 12)", len(sols), st.HitLimit, st.MaxDepth)
	}
}

// Option 1 machinery: the free-digit search must rediscover the Gosper curve,
// and the orientation-aware tiling check must accept its island while
// rejecting the look-alikes whose islands overlap.
func TestFreeSearchFindsGosper(t *testing.T) {
	g := GosperTile()
	if err := g.Init(); err != nil {
		t.Fatal(err)
	}
	or := g.Orientations()
	sols, st := SolveFreeCurves(g, or, 2.0, 1000, 1000000, time.Now().Add(time.Minute))
	if st.HitLimit != 0 || st.TimedOut {
		t.Fatalf("search incomplete: %+v", st)
	}
	gosperLike, rejected := 0, 0
	for _, c := range sols {
		r := c.CheckIslandTiling(or)
		if r.Tiles && math.Abs(r.Dim-2*math.Log(3)/math.Log(7)) < 1e-6 && c.Check(3).Clean() {
			gosperLike++
		} else if !r.Tiles {
			rejected++
		}
	}
	if gosperLike == 0 || rejected == 0 {
		t.Errorf("found %d Gosper curves and rejected %d overlapping islands among %d", gosperLike, rejected, len(sols))
	}
}

// Twisted maps keep at most 12 orientations aligned with the lattice;
// untwisted maps keep all 48.
func TestUsableOrientations(t *testing.T) {
	for i, c := range BCCCandidates(1) {
		if err := c.Init(); err != nil {
			t.Fatal(err)
		}
		n := len(c.Orientations())
		if n != 48 && n > 12 {
			t.Errorf("map %d: %d usable orientations", i, n)
		}
		if i == 23 && n != 48 {
			t.Errorf("plain scaling: %d orientations, want 48", n)
		}
	}
}

// The 3D Peano curve, built explicitly, validates the drawing criterion: its
// junction drawing revisits corners (fine for 3D curves), while its center
// drawing is self-avoiding at every level, as 3D curves are usually drawn.
func TestPeanoCenterDrawing(t *testing.T) {
	c := CubeTile()
	if err := c.Init(); err != nil {
		t.Fatal(err)
	}
	syms := c.Symmetries()
	idx := map[string]int{}
	for i, g := range syms {
		idx[fmt.Sprint(g)] = i
	}
	p, q := []float64{-0.5, -0.5, -0.5}, []float64{0.5, 0.5, 0.5}
	cur := &IslandCurve{Tile: c, Syms: c.toCart(syms), P: p, Q: q}
	at := p
	for x := 0; x < 3; x++ {
		for yi := 0; yi < 3; yi++ {
			y := yi
			if x%2 == 1 {
				y = 2 - yi
			}
			for zi := 0; zi < 3; zi++ {
				z := zi
				if (x*3+yi)%2 == 1 {
					z = 2 - zi
				}
				placed := false
				for mask := 0; mask < 8 && !placed; mask++ {
					g := [][]int{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
					for a := 0; a < 3; a++ {
						if mask&(1<<a) != 0 {
							g[a][a] = -1
						}
					}
					pc := CurvePiece{Digit: -1, Sym: idx[fmt.Sprint(g)], Vec: [3]int{x - 1, y - 1, z - 1}}
					if s, e := cur.ends(pc); pk(s) == pk(at) {
						cur.Pieces, at, placed = append(cur.Pieces, pc), e, true
					}
				}
				if !placed {
					t.Fatalf("Peano piece (%d,%d,%d) doesn't join", x, y, z)
				}
			}
		}
	}
	if pk(at) != pk(q) {
		t.Fatal("Peano curve doesn't end at q")
	}
	if cur.Check(1).Clean() {
		t.Error("expected the junction drawing to revisit corners")
	}
	for k := 1; k <= 3; k++ {
		if r := cur.CheckCenters(k); !r.Clean() {
			t.Errorf("level %d center drawing: %v", k, r)
		}
	}
}

// Venue A: on the plain island with a 120° twist (map 18) there is a curve
// meeting every criterion: endpoints at high-symmetry points that chain, and
// a self-avoiding center drawing (checked through level 3).
func TestVenueATwistedCurve(t *testing.T) {
	if testing.Short() {
		t.Skip("search")
	}
	tiles := VenueATiles()
	plain, tile := tiles["plain (map 23)"], tiles["120° twist (map 18)"]
	for _, x := range []*DigitTile{plain, tile} {
		if err := x.Init(); err != nil {
			t.Fatal(err)
		}
	}
	accept := func(cv *IslandCurve) bool { return cv.CheckCenters(1).Clean() && cv.CheckCenters(2).Clean() }
	sols, _ := SolveCurvesFiltered(tile, plain.Symmetries(),
		CurveFilters{RequireChain: true, SpecialEndpoints: true, Canonical: tile.Centralizer(), PerPair: 1, Accept: accept}, 1, 5000000)
	if len(sols) == 0 {
		t.Fatal("no twisted curve found")
	}
	c := sols[0]
	if !c.EndpointsChain() || !c.CheckCenters(3).Clean() || len(c.Pieces) != 27 {
		t.Errorf("curve fails a criterion: %v, level 3 centers %v", c, c.CheckCenters(3))
	}
}

// The printed L-system for the venue-A curve, parsed back, rebuilds the same
// curve (same center drawing at level 2).
func TestGosper3DLSystemRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("search")
	}
	c, title, err := SolveVenueA("120")
	if err != nil {
		t.Fatal(err)
	}
	text := c.LSystemText(title)
	back, err := ParseIslandLSystem(text, c.Tile)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Pieces) != 27 {
		t.Fatalf("parsed %d pieces", len(back.Pieces))
	}
	a, b := c.CenterPoints(2), back.CenterPoints(2)
	for i := range a {
		if normF(subF(a[i], b[i])) > 1e-9 {
			t.Fatalf("center %d differs: %v vs %v", i, a[i], b[i])
		}
	}
}
