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
// the exhaustive search finds no curve (chains die well short of 27 pieces;
// how short depends on how sharp the pruning is).
func TestTwistedIslandHasNoCurve(t *testing.T) {
	tile := BCCCandidates(1)[15]
	if err := tile.Init(); err != nil {
		t.Fatal(err)
	}
	sols, st := SolveIslandCurvesStats(tile, 1, 200000)
	if len(sols) != 0 || st.HitLimit != 0 || st.MaxDepth > 12 {
		t.Errorf("map 15: %d curves, %d limit hits, longest chain %d (want 0, 0, at most 12)", len(sols), st.HitLimit, st.MaxDepth)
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

// Venue B: the scale-5 island with the irrational twist q = 2 + k tiles space,
// is connected, has a fractal boundary, and keeps 8 usable orientations
// (versus 2-4 for the irrational twists at scale 3, and Gosper's 6).
func TestVenueBIsland(t *testing.T) {
	b, err := VenueBTile()
	if err != nil {
		t.Fatal(err)
	}
	r := b.Report(0, 0)
	if !r.Tiles || !r.Connected || math.Abs(r.Dim-2.3370) > 1e-3 || len(b.D) != 125 {
		t.Errorf("venue B island: %v", r)
	}
	if n := len(b.Orientations()); n != 8 {
		t.Errorf("%d usable orientations, want 8", n)
	}
}

// Venue B search (short budget): with the 128-digit state, the neighbor list
// computed before the parallel search, finishability pruning and Warnsdorff
// ordering, chains get within a piece or two of a full 125-piece curve.
func TestVenueBSearchReachesDeep(t *testing.T) {
	if testing.Short() {
		t.Skip("search")
	}
	b, err := VenueBTile()
	if err != nil {
		t.Fatal(err)
	}
	_, st := SolveCurvesFiltered(b, b.Symmetries(),
		CurveFilters{RequireChain: true, SpecialEndpoints: true, Canonical: b.Centralizer(), PerPair: 1}, 1, 1000000)
	if st.Candidates != 62 || st.MaxDepth < 120 {
		t.Errorf("venue B: %d endpoint pairs, longest chain %d (want 62 and at least 120)", st.Candidates, st.MaxDepth)
	}
}

// The two-ended search (backward table of chain endings) still finds the
// Gosper curve.
func TestTwoEndedFindsGosper(t *testing.T) {
	g := GosperTile()
	if err := g.Init(); err != nil {
		t.Fatal(err)
	}
	sols, st := SolveCurvesFiltered(g, g.Symmetries(),
		CurveFilters{RequireChain: true, SpecialEndpoints: true, Canonical: g.Centralizer(), BackwardTable: 1000}, 10, 1000000)
	if len(sols) != 2 || st.TailDepth == 0 {
		t.Errorf("two-ended search: %d Gosper curves (want 2), backward depth %d", len(sols), st.TailDepth)
	}
}

// Parity and connectivity settle 41 of venue B's 62 endpoint pairs: 22 have a
// disconnected can-follow graph and 19 are two-colorable but unbalanced, so no
// path can cover all 125 sub-islands. Their chains die at the first piece.
func TestVenueBParity(t *testing.T) {
	if testing.Short() {
		t.Skip("search")
	}
	b, err := VenueBTile()
	if err != nil {
		t.Fatal(err)
	}
	_, st := SolveCurvesFiltered(b, b.Symmetries(),
		CurveFilters{RequireChain: true, SpecialEndpoints: true, Canonical: b.Centralizer(), PerPair: 1}, 1, 200000)
	if st.Candidates != 62 || st.Disconnected != 22 || st.ParityPairs != 19 || st.ParityMaxDepth > 1 {
		t.Errorf("venue B: %d pairs, %d disconnected, %d two-colorable (longest chain %d)", st.Candidates, st.Disconnected, st.ParityPairs, st.ParityMaxDepth)
	}
}

// The potential invariant (islandinvariant.go) is sound on known curves, its
// two implementations agree, and on venue B it rules out 60 of the 62
// endpoint pairs; the 2 survivors are one pair in both directions, which no
// modulus (2, 3, 5, 7, or a large prime) rules out.
func TestPotentialInvariant(t *testing.T) {
	g := GosperTile()
	if err := g.Init(); err != nil {
		t.Fatal(err)
	}
	gs, _ := SolveCurvesFiltered(g, g.Symmetries(), CurveFilters{}, 100, 1000000)
	for _, c := range gs {
		for _, m := range []int{2, 3, 1000003} {
			if g.NoCurveModP(g.Symmetries(), c.P, c.Q, m) {
				t.Fatalf("known Gosper curve flagged impossible mod %d", m)
			}
		}
	}
	b, err := VenueBTile()
	if err != nil {
		t.Fatal(err)
	}
	pairs := endpointPairs(b, b.Symmetries(), CurveFilters{RequireChain: true, SpecialEndpoints: true, Canonical: b.Centralizer()})
	var survivors [][2][]float64
	for _, e := range pairs {
		m2 := b.NoCurveMod2(b.Symmetries(), e[0], e[1])
		if m2 != b.NoCurveModP(b.Symmetries(), e[0], e[1], 2) {
			t.Fatal("mod-2 implementations disagree")
		}
		if !m2 {
			survivors = append(survivors, e)
		}
	}
	if len(pairs) != 62 || len(survivors) != 2 {
		t.Fatalf("%d pairs, %d survivors (want 62, 2)", len(pairs), len(survivors))
	}
	if pk(survivors[0][0]) != pk(survivors[1][1]) || pk(survivors[0][1]) != pk(survivors[1][0]) {
		t.Error("survivors should be one endpoint pair in both directions")
	}
	for _, m := range []int{3, 5, 7, 1000003} {
		if b.NoCurveModP(b.Symmetries(), survivors[0][0], survivors[0][1], m) {
			t.Errorf("survivor ruled out mod %d (update the plan)", m)
		}
	}
}

// Venue B: the curve found by the SAT solver (saved in venueB_curve.txt) is a
// valid 125-piece Gosper-type curve on the scale-5 island with the irrational
// twist: it joins up, uses each digit once, fills the island, its endpoints
// chain, and its center drawing is self-avoiding (checked through level 2).
func TestVenueBCurve(t *testing.T) {
	c, _, err := VenueBCurve()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Pieces) != 125 || !c.EndpointsChain() {
		t.Errorf("venue B curve: %v", c)
	}
	for k := 1; k <= 2; k++ {
		if r := c.CheckCenters(k); !r.Clean() {
			t.Errorf("level %d center drawing: %v", k, r)
		}
	}
	if r := c.Tile.Report(0, 0); !r.Tiles || !r.Connected {
		t.Errorf("island: %v", r)
	}
}

// Face view of island curves: one triangle per piece (entry, center, exit),
// consecutive triangles meeting at the junction between their pieces.
func TestIslandCurveFaces(t *testing.T) {
	c, _, err := VenueBCurve()
	if err != nil {
		t.Fatal(err)
	}
	faces := c.Faces(1)
	if len(faces) != 125 {
		t.Fatalf("%d faces, want 125", len(faces))
	}
	for i := 0; i+1 < len(faces); i++ {
		if faces[i][2].dist(faces[i+1][0]) > 1e-9 {
			t.Fatalf("faces %d and %d don't meet at their junction", i, i+1)
		}
	}
	if err := RenderFacesPNG(faces, DefaultFaceStyle, t.TempDir()+"/f.png", 64); err != nil {
		t.Fatal(err)
	}
}

// Island surfaces: copies of Escher's solid meet face to face, so the
// extracted surface is closed; membership agrees with the copies' centers;
// and the exports and views produce files.
func TestIslandSurface(t *testing.T) {
	b, err := VenueBTile()
	if err != nil {
		t.Fatal(err)
	}
	tris, tops, st := b.Surface(1)
	if !st.Closed || st.Cells != 125 || st.Boundary != 2064 || len(tops) != len(tris) {
		t.Errorf("venue B level 1 surface: %+v", st)
	}
	member := b.MemberFunc(1)
	pts, top := b.Points(1)
	for i, p := range pts {
		if got := member(asVec3(p)); got != top[i] {
			t.Fatalf("center of piece %d classified as %d", top[i], got)
		}
	}
	if member(vec3{50, 0, 0}) != -1 {
		t.Error("a far point should be outside")
	}
	dir := t.TempDir()
	colors := make([][3]float64, len(tris))
	if err := SaveSTL(tris, dir+"/s.stl"); err != nil {
		t.Fatal(err)
	}
	if err := SaveFacesGLBColored(tris, colors, dir+"/s.glb"); err != nil {
		t.Fatal(err)
	}
	if err := RenderSurfacePNG(tris, colors, vec3{0, 0, -1}, dir+"/v.png", 64); err != nil {
		t.Fatal(err)
	}
	if img, h := b.SliceGrid(1, 2, 16); img == nil || len(h) != 4 {
		t.Error("slice grid")
	}
}

// The ribbon is edge-continuous: each triangle shares two vertices with the
// next, and no triangle repeats.
func TestIslandCurveRibbon(t *testing.T) {
	c, _, err := VenueBCurve()
	if err != nil {
		t.Fatal(err)
	}
	for k := 1; k <= 2; k++ {
		r := c.Ribbon(k)
		n := len(c.CenterPoints(k))
		if len(r) != 2*n-1 {
			t.Fatalf("level %d: %d triangles, want %d", k, len(r), 2*n-1)
		}
		seen := map[[3]vec3]bool{}
		for i, f := range r {
			if seen[f] {
				t.Fatalf("level %d: triangle %d repeats", k, i)
			}
			seen[f] = true
			if i == 0 {
				continue
			}
			shared := 0
			for _, a := range r[i-1] {
				for _, b := range f {
					if a == b {
						shared++
					}
				}
			}
			if shared != 2 {
				t.Fatalf("level %d: triangles %d and %d share %d vertices", k, i-1, i, shared)
			}
		}
	}
}

// Escher's solid's surface is closed: 48 triangles, every edge shared by two.
func TestEscherSurfaceClosed(t *testing.T) {
	faces := EscherSurface()
	if len(faces) != 48 {
		t.Fatalf("%d surface triangles, want 48", len(faces))
	}
	edges := map[[2]vec3]int{}
	for _, f := range faces {
		for i := 0; i < 3; i++ {
			a, b := f[i], f[(i+1)%3]
			if b[0] < a[0] || (b[0] == a[0] && (b[1] < a[1] || (b[1] == a[1] && b[2] < a[2]))) {
				a, b = b, a
			}
			edges[[2]vec3{a, b}]++
		}
	}
	for e, n := range edges {
		if n != 2 {
			t.Fatalf("edge %v used %d times", e, n)
		}
	}
}

// Each level-1 piece of the venue B curve lives in its own small copy of
// Escher's solid: it enters and leaves at vertices of that copy.
func TestVenueBHostCells(t *testing.T) {
	c, _, err := VenueBCurve()
	if err != nil {
		t.Fatal(err)
	}
	pts := c.Points(1)
	near := func(a vec3, set []vec3) bool {
		for _, b := range set {
			if math.Abs(a[0]-b[0])+math.Abs(a[1]-b[1])+math.Abs(a[2]-b[2]) < 1e-9 {
				return true
			}
		}
		return false
	}
	for i := range c.Pieces {
		cell := c.HostCell(i)
		if !near(asVec3(pts[i]), cell) || !near(asVec3(pts[i+1]), cell) {
			t.Fatalf("piece %d: entry %v / exit %v not vertices of its cell", i, pts[i], pts[i+1])
		}
	}
	fill, edges := c.Host(1)
	if len(fill) == 0 || len(edges) == 0 {
		t.Fatalf("empty host: %d fill, %d edges", len(fill), len(edges))
	}
}

// The venue B center path keeps clear of itself, so its pipe never touches
// itself; the clearance shrinks by the scale (5) per level.
func TestVenueBPipeClearance(t *testing.T) {
	c, _, err := VenueBCurve()
	if err != nil {
		t.Fatal(err)
	}
	var prev float64
	for k := 1; k <= 2; k++ {
		var pts []vec3
		for _, p := range c.CenterPoints(k) {
			pts = append(pts, asVec3(p))
		}
		cl := PathClearance(pts)
		if cl <= 0 {
			t.Fatalf("level %d: center path touches itself", k)
		}
		if k > 1 && math.Abs(prev/cl-5) > 1e-6 {
			t.Errorf("level %d: clearance %v, level %d: %v (want ratio 5)", k, cl, k-1, prev)
		}
		prev = cl
	}
}

// Self-similarity used by the viewer's level-3 zoom: piece i's level-3 path
// is its map applied to the level-2 path (reversed when the piece runs
// backwards).
func TestVenueBPieceMaps(t *testing.T) {
	c, _, err := VenueBCurve()
	if err != nil {
		t.Fatal(err)
	}
	l2 := c.CenterPoints(2)
	l3 := c.CenterPoints(3)
	n := len(l2)
	maps := c.PieceMaps()
	for _, i := range []int{0, 1, 7, 62, 124} {
		for j := 0; j < n; j += 97 {
			src := l2[j]
			if maps[i].Rev {
				src = l2[n-1-j]
			}
			got, want := maps[i].Apply(asVec3(src)), asVec3(l3[i*n+j])
			if math.Abs(got[0]-want[0])+math.Abs(got[1]-want[1])+math.Abs(got[2]-want[2]) > 1e-9 {
				t.Fatalf("piece %d point %d: map gives %v, level 3 has %v", i, j, got, want)
			}
		}
	}
}
