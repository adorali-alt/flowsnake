package main

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"
)

// Phase 2 of GOSPER_ISLAND_PLAN.md: a Gosper-style curve on an island.
//
// The curve runs from p to q and is made of |D| pieces. Piece i is the whole
// curve, run forwards or backwards, turned by a symmetry g_i of the island,
// shifted by digit d_i and shrunk by A:  piece_i = A⁻¹(g_i·curve + d_i).
// Consecutive pieces must meet (piece i ends where piece i+1 starts), the
// first starts at p and the last ends at q.
//
// Because every g_i maps the island onto itself, the curve's image satisfies
// the island's own equation X = A⁻¹(X + D), so the curve fills the island.
//
// The first and last pieces fix p and q through a small linear system, so the
// search enumerates (first piece, last piece) choices to get candidate
// endpoints, then chains all pieces through exact junction points.

// CurvePiece is one of the |D| pieces of the curve.
type CurvePiece struct {
	Digit int    // index into the tile's digits (-1 when digits are free)
	Sym   int    // index into the orientations searched
	Rev   bool   // traverse the shrunk curve backwards
	Vec   [3]int // the digit itself, in lattice coordinates
}

// IslandCurve is a solved Gosper-style curve on an island.
type IslandCurve struct {
	Tile   *DigitTile
	Syms   [][][]float64 // the island's symmetries, Cartesian
	P, Q   []float64
	Pieces []CurvePiece
}

func (t *DigitTile) cartSyms() [][][]float64 { return t.toCart(t.Symmetries()) }

func (t *DigitTile) toCart(gs [][][]int) [][][]float64 {
	var out [][][]float64
	for _, g := range gs {
		out = append(out, matMulF(matMulF(t.bm, intToF(g)), t.bmInv))
	}
	return out
}

type pkey [3]int64

func pk(x []float64) pkey {
	var k pkey
	for i, c := range x {
		k[i] = int64(math.Round(c * 1e7))
	}
	return k
}

func pointKey(x []float64) string {
	// round to a 1e-7 grid (and fold -0 into 0) so the same junction point
	// reached through different pieces gets the same key
	var b []byte
	for _, c := range x {
		v := math.Round(c*1e7) / 1e7
		if v == 0 {
			v = 0
		}
		b = append(b, []byte(fmt.Sprintf("%.7f,", v))...)
	}
	return string(b)
}

// pieceMap applies x -> A⁻¹(g·x + d).
func (c *IslandCurve) pieceMap(pc CurvePiece, x []float64) []float64 {
	y := matVecF(c.Syms[pc.Sym], x)
	d := c.Tile.cart(pc.Vec[:c.Tile.n])
	for i := range y {
		y[i] += d[i]
	}
	return matVecF(c.Tile.acInv, y)
}

// ends returns a piece's start and end points.
func (c *IslandCurve) ends(pc CurvePiece) ([]float64, []float64) {
	a, b := c.pieceMap(pc, c.P), c.pieceMap(pc, c.Q)
	if pc.Rev {
		return b, a
	}
	return a, b
}

// Points returns the level-k drawing: the junction points in curve order
// (level 1 has |D|+1 points: p, the 26 junctions, q).
func (c *IslandCurve) Points(k int) [][]float64 {
	pts := [][]float64{c.P, c.Q}
	for level := 0; level < k; level++ {
		var next [][]float64
		for i, pc := range c.Pieces {
			seq := pts
			if pc.Rev {
				seq = make([][]float64, len(pts))
				for j := range pts {
					seq[j] = pts[len(pts)-1-j]
				}
			}
			for j, x := range seq {
				if i > 0 && j == 0 {
					continue // shared junction with the previous piece
				}
				next = append(next, c.pieceMap(pc, x))
			}
		}
		pts = next
	}
	return pts
}

// SolveIslandCurves searches for curves on t, returning up to maxSolutions
// (distinct endpoint pairs are searched in a fixed order). nodeLimit bounds
// the chaining search per endpoint pair.
// CurveSearchStats records how far chaining got for each endpoint pair.
type CurveSearchStats struct {
	Candidates int
	DepthHist  map[int]int // longest chain reached -> number of endpoint pairs
	MaxDepth   int
	HitLimit   int // endpoint pairs whose search hit the node limit
}

func SolveIslandCurves(t *DigitTile, maxSolutions, nodeLimit int) ([]*IslandCurve, int) {
	sols, st := SolveIslandCurvesStats(t, maxSolutions, nodeLimit)
	return sols, st.Candidates
}

// SolveIslandCurvesStats is SolveIslandCurves with search statistics. Pieces
// are turned only by symmetries of the island (the island is fixed first).
func SolveIslandCurvesStats(t *DigitTile, maxSolutions, nodeLimit int) ([]*IslandCurve, CurveSearchStats) {
	return SolveCurvesWith(t, t.Symmetries(), maxSolutions, nodeLimit)
}

// SolveCurvesWith searches with pieces turned by the given orientations (in
// lattice coordinates). With t.Orientations() the curve defines its own
// island (option 1 of the plan's phase 2): the attractor of the pieces, which
// must then be checked to tile space.
func SolveCurvesWith(t *DigitTile, orient [][][]int, maxSolutions, nodeLimit int) ([]*IslandCurve, CurveSearchStats) {
	return SolveCurvesFiltered(t, orient, CurveFilters{}, maxSolutions, nodeLimit)
}

// CurveFilters narrow the endpoint candidates using what made the Gosper
// curve special (GOSPER_ISLAND_PLAN.md, "A smarter search").
type CurveFilters struct {
	RequireChain     bool                    // q - p must be a lattice vector
	SpecialEndpoints bool                    // p and q must be fixed by some lattice symmetry (up to a lattice shift)
	Canonical        [][][]int               // symmetries of the whole setup: endpoint pairs related by one count once
	SelfAvoid        bool                    // level-1 drawing must be self-avoiding: new junction points, no touching segments
	PerPair          int                     // curves to collect per endpoint pair (default 1)
	Accept           func(*IslandCurve) bool // extra check on complete curves (e.g. the level-2 drawing)
}

// isSpecial reports whether x is fixed by a non-identity lattice symmetry up
// to a lattice shift: (I - g)·x is a lattice vector for some g.
func (t *DigitTile) isSpecial(x []float64) bool {
	xl := matVecF(t.bmInv, x)
	for _, g := range t.Sym {
		gx := matVecF(intToF(g), xl)
		trivial := true
		for i := range g {
			for j := range g[i] {
				if (i == j && g[i][j] != 1) || (i != j && g[i][j] != 0) {
					trivial = false
				}
			}
		}
		if trivial {
			continue
		}
		ok := true
		for i := range xl {
			d := xl[i] - gx[i]
			if math.Abs(d-math.Round(d)) > 1e-7 {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func (t *DigitTile) chains(p, q []float64) bool {
	x := matVecF(t.bmInv, subF(q, p))
	for _, v := range x {
		if math.Abs(v-math.Round(v)) > 1e-7 {
			return false
		}
	}
	return true
}

// SolveCurvesFiltered is SolveCurvesWith with endpoint filters.
func SolveCurvesFiltered(t *DigitTile, orient [][][]int, f CurveFilters, maxSolutions, nodeLimit int) ([]*IslandCurve, CurveSearchStats) {
	stats := CurveSearchStats{DepthHist: map[int]int{}}
	canon := t.toCart(f.Canonical)
	syms := t.toCart(orient)
	n := t.n
	nd := len(t.D)
	// candidate endpoints from (first piece, last piece) choices
	type pq struct{ p, q []float64 }
	var cands []pq
	seen := map[[2]pkey]bool{}
	ident := make([][]float64, n)
	for i := range ident {
		ident[i] = make([]float64, n)
		ident[i][i] = 1
	}
	for d1 := 0; d1 < nd; d1++ {
		for g1 := range syms {
			for _, r1 := range []bool{false, true} {
				for d2 := 0; d2 < nd; d2++ {
					if d2 == d1 {
						continue
					}
					for g2 := range syms {
						for _, r2 := range []bool{false, true} {
							// unknowns z = (p, q): A p - g1·e1 = d1, A q - g2·e2 = d2
							m := make([][]float64, 2*n)
							for i := range m {
								m[i] = make([]float64, 2*n)
							}
							for i := 0; i < n; i++ {
								for j := 0; j < n; j++ {
									m[i][j] += t.ac[i][j]
									m[n+i][n+j] += t.ac[i][j]
									if r1 { // first piece reversed: starts at A⁻¹(g1 q + d1)
										m[i][n+j] -= syms[g1][i][j]
									} else {
										m[i][j] -= syms[g1][i][j]
									}
									if r2 { // last piece reversed: ends at A⁻¹(g2 p + d2)
										m[n+i][j] -= syms[g2][i][j]
									} else {
										m[n+i][n+j] -= syms[g2][i][j]
									}
								}
							}
							rhs := append(t.cart(t.D[d1]), t.cart(t.D[d2])...)
							if math.Abs(detF(m)) < 1e-9 {
								continue
							}
							z := matVecF(invert(m), rhs)
							p, q := z[:n], z[n:]
							if normF(subF(p, q)) < 1e-6 {
								continue
							}
							if f.RequireChain && !t.chains(p, q) {
								continue
							}
							if f.SpecialEndpoints && !(t.isSpecial(p) && t.isSpecial(q)) {
								continue
							}
							k := [2]pkey{pk(p), pk(q)}
							for _, sc := range canon {
								k2 := [2]pkey{pk(matVecF(sc, p)), pk(matVecF(sc, q))}
								if lessPair(k2, k) {
									k = k2
								}
							}
							if !seen[k] {
								seen[k] = true
								cands = append(cands, pq{p, q})
							}
						}
					}
				}
			}
		}
	}
	stats.Candidates = len(cands)
	sort.Slice(cands, func(a, b int) bool {
		ka, kb := [2]pkey{pk(cands[a].p), pk(cands[a].q)}, [2]pkey{pk(cands[b].p), pk(cands[b].q)}
		for i := 0; i < 2; i++ {
			for j := 0; j < 3; j++ {
				if ka[i][j] != kb[i][j] {
					return ka[i][j] < kb[i][j]
				}
			}
		}
		return false
	})

	// Search each endpoint pair independently (in parallel); results are
	// collected in endpoint order, so the output is deterministic.
	type pairResult struct {
		sols     []*IslandCurve
		MaxDepth int
		hitLimit bool
	}
	searchPair := func(e pq) pairResult {
		var ps pairResult
		c := &IslandCurve{Tile: t, Syms: syms, P: e.p, Q: e.q}
		// index every piece choice by its start point
		byStart := map[pkey][]CurvePiece{}
		endOf := map[CurvePiece][]float64{}
		for d := 0; d < nd; d++ {
			for g := range syms {
				for _, r := range []bool{false, true} {
					pc := CurvePiece{Digit: d, Sym: g, Rev: r}
					copy(pc.Vec[:], t.D[d])
					s, en := c.ends(pc)
					byStart[pk(s)] = append(byStart[pk(s)], pc)
					endOf[pc] = en
				}
			}
		}
		used := make([]bool, nd)
		var path []CurvePiece
		nodes := 0
		qKey := pk(e.q)
		// Only the end point, the digits used so far (and, with SelfAvoid, the
		// junction points visited) matter for the rest of the search, so
		// choices with the same digit and end point are interchangeable, and a
		// state that failed after a complete search can be skipped.
		type state struct {
			at      pkey
			used    uint64
			visited uint64 // order-independent hash of visited junction points
		}
		perPair := max(1, f.PerPair)
		failed := map[state]bool{}
		var usedMask, visitHash uint64
		visited := map[pkey]bool{pk(e.p): true}
		pts := [][]float64{e.p}
		hashPt := func(k pkey) uint64 {
			h := uint64(1469598103934665603)
			for _, x := range k {
				h ^= uint64(x)
				h *= 1099511628211
			}
			return h | 1
		}
		if f.SelfAvoid {
			visitHash = hashPt(pk(e.p))
		}
		found := 0
		segOK := func(a, b []float64) bool {
			// new segment a-b against all earlier non-adjacent segments
			for i := 0; i+2 < len(pts); i++ {
				if segmentDistance(asVec3(pts[i]), asVec3(pts[i+1]), asVec3(a), asVec3(b)) < 1e-9 {
					return false
				}
			}
			if len(pts) >= 2 { // no folding straight back
				u, v := subF(pts[len(pts)-1], pts[len(pts)-2]), subF(b, a)
				dot, nu, nv := 0.0, normF(u), normF(v)
				for i := range u {
					dot += u[i] * v[i]
				}
				if dot < -(1-1e-9)*nu*nv {
					return false
				}
			}
			return true
		}
		var dfs func(at pkey, atPt []float64) (stop, any bool)
		dfs = func(at pkey, atPt []float64) (bool, bool) {
			nodes++
			if nodes > nodeLimit {
				return true, false
			}
			if len(path) > ps.MaxDepth {
				ps.MaxDepth = len(path)
			}
			if len(path) == nd {
				if at != qKey {
					return false, false
				}
				cand := &IslandCurve{Tile: t, Syms: syms, P: e.p, Q: e.q, Pieces: append([]CurvePiece(nil), path...)}
				if f.Accept != nil && !f.Accept(cand) {
					return false, false
				}
				ps.sols = append(ps.sols, cand)
				found++
				return found >= perPair || len(ps.sols) >= maxSolutions, true
			}
			st := state{at, usedMask, visitHash}
			if failed[st] {
				return false, false
			}
			tried := map[[2]interface{}]bool{}
			anyBelow := false
			for _, pc := range byStart[at] {
				if used[pc.Digit] {
					continue
				}
				nextPt := endOf[pc]
				next := pk(nextPt)
				k := [2]interface{}{pc.Digit, next}
				if tried[k] {
					continue
				}
				tried[k] = true
				last := len(path) == nd-1
				if f.SelfAvoid {
					if (visited[next] && !(last && next == qKey)) || (!last && next == qKey) || !segOK(atPt, nextPt) {
						continue
					}
				}

				used[pc.Digit] = true
				usedMask |= 1 << uint(pc.Digit)
				path = append(path, pc)
				if f.SelfAvoid {
					visited[next] = true
					visitHash ^= hashPt(next)
					pts = append(pts, nextPt)
				}
				stop, any := dfs(next, nextPt)
				if f.SelfAvoid {
					pts = pts[:len(pts)-1]
					visitHash ^= hashPt(next)
					delete(visited, next)
				}
				path = path[:len(path)-1]
				used[pc.Digit] = false
				usedMask &^= 1 << uint(pc.Digit)
				anyBelow = anyBelow || any
				if stop {
					return true, anyBelow
				}
			}
			if !anyBelow && nodes <= nodeLimit {
				failed[st] = true // searched completely without success
			}
			return false, anyBelow
		}
		dfs(pk(e.p), e.p)
		ps.hitLimit = nodes > nodeLimit
		return ps
	}
	results := make([]pairResult, len(cands))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = searchPair(cands[i])
			}
		}()
	}
	for i := range cands {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	var sols []*IslandCurve
	for _, r := range results {
		stats.DepthHist[r.MaxDepth]++
		stats.MaxDepth = max(stats.MaxDepth, r.MaxDepth)
		if r.hitLimit {
			stats.HitLimit++
		}
		for _, c := range r.sols {
			if len(sols) < maxSolutions {
				sols = append(sols, c)
			}
		}
	}
	return sols, stats
}

// Check reports the drawing's self-intersection at level k (2D tiles are
// lifted to z = 0).
func (c *IslandCurve) Check(k int) IntersectionReport {
	var pts []vec3
	for _, p := range c.Points(k) {
		var v vec3
		copy(v[:], p)
		pts = append(pts, v)
	}
	r := CheckSelfIntersection(pts, 1e-9)
	r.Outside = 0 // the Escher-solid test doesn't apply to islands
	return r
}

// EndpointsChain reports whether q - p is a lattice vector, so that curves on
// lattice-shifted copies of the island can join end to start.
func (c *IslandCurve) EndpointsChain() bool {
	x := matVecF(c.Tile.bmInv, subF(c.Q, c.P))
	for _, v := range x {
		if math.Abs(v-math.Round(v)) > 1e-7 {
			return false
		}
	}
	return true
}

func (c *IslandCurve) String() string {
	revs := 0
	usedSyms := map[int]bool{}
	for _, pc := range c.Pieces {
		if pc.Rev {
			revs++
		}
		usedSyms[pc.Sym] = true
	}
	return fmt.Sprintf("p=%s q=%s, %d pieces (%d reversed), %d distinct symmetries used, endpoints chain by a lattice shift: %v",
		fmtVecF(c.P), fmtVecF(c.Q), len(c.Pieces), revs, len(usedSyms), c.EndpointsChain())
}

func fmtVecF(x []float64) string {
	s := "("
	for i, v := range x {
		if i > 0 {
			s += ", "
		}
		s += fmt.Sprintf("%.4g", v)
	}
	return s + ")"
}

func detF(m [][]float64) float64 {
	n := len(m)
	a := make([][]float64, n)
	for i := range a {
		a[i] = append([]float64(nil), m[i]...)
	}
	d := 1.0
	for c := 0; c < n; c++ {
		p := c
		for r := c + 1; r < n; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		if math.Abs(a[p][c]) < 1e-15 {
			return 0
		}
		if p != c {
			a[c], a[p] = a[p], a[c]
			d = -d
		}
		d *= a[c][c]
		for r := c + 1; r < n; r++ {
			f := a[r][c] / a[c][c]
			for k := c; k < n; k++ {
				a[r][k] -= f * a[c][k]
			}
		}
	}
	return d
}

// Orientations returns the largest set H of the lattice's symmetries that
// conjugation by A maps into itself (g in H implies A·g·A⁻¹ in H). Pieces
// turned by elements of H keep every smaller piece, at every level, in an
// orientation from H, so the curve's island stays aligned with the lattice.
func (t *DigitTile) Orientations() [][][]int {
	key := func(g [][]int) string { return fmt.Sprint(g) }
	inSet := map[string][][]int{}
	for _, g := range t.Sym {
		inSet[key(g)] = g
	}
	conj := func(g [][]int) ([][]int, bool) {
		// A·g·A⁻¹ = A·g·adj(A)/det, which must be an integer matrix
		m := matMulI(matMulI(t.A, g), t.adj)
		for i := range m {
			for j := range m[i] {
				if m[i][j]%t.det != 0 {
					return nil, false
				}
				m[i][j] /= t.det
			}
		}
		return m, true
	}
	for changed := true; changed; {
		changed = false
		for k, g := range inSet {
			c, ok := conj(g)
			if !ok {
				delete(inSet, k)
				changed = true
				continue
			}
			if _, in := inSet[key(c)]; !in {
				delete(inSet, k)
				changed = true
			}
		}
	}
	var out [][][]int
	for _, g := range t.Sym {
		if _, ok := inSet[key(g)]; ok {
			out = append(out, g)
		}
	}
	return out
}

func lessPair(a, b [2]pkey) bool {
	for i := 0; i < 2; i++ {
		for j := 0; j < 3; j++ {
			if a[i][j] != b[i][j] {
				return a[i][j] < b[i][j]
			}
		}
	}
	return false
}

// Centralizer returns the lattice symmetries that commute with A.
func (t *DigitTile) Centralizer() [][][]int {
	var out [][][]int
	for _, g := range t.Sym {
		if fmt.Sprint(matMulI(g, t.A)) == fmt.Sprint(matMulI(t.A, g)) {
			out = append(out, g)
		}
	}
	return out
}

// PieceTypes counts the distinct (orientation, direction) combinations used.
func (c *IslandCurve) PieceTypes() int {
	m := map[[2]int]bool{}
	for _, pc := range c.Pieces {
		r := 0
		if pc.Rev {
			r = 1
		}
		m[[2]int{pc.Sym, r}] = true
	}
	return len(m)
}

// asVec3 lifts a 2D or 3D point to vec3 (2D points get z = 0).
func asVec3(x []float64) vec3 {
	var v vec3
	copy(v[:], x)
	return v
}

// CenterPoints is the standard drawing for 3D curves like Peano and Hilbert:
// the centers of the level-k pieces, in curve order (27^k points). The
// junction-point drawing (Points) suits Gosper in 2D, but 3D curves can pass
// through shared corners, so their junction drawings revisit points.
func (c *IslandCurve) CenterPoints(k int) [][]float64 {
	pts, _ := c.Tile.Points(3)
	center := make([]float64, c.Tile.n)
	for _, p := range pts {
		for i := range center {
			center[i] += p[i] / float64(len(pts))
		}
	}
	seq := [][]float64{center}
	for level := 0; level < k; level++ {
		var next [][]float64
		for _, pc := range c.Pieces {
			s := seq
			if pc.Rev {
				s = make([][]float64, len(seq))
				for j := range seq {
					s[j] = seq[len(seq)-1-j]
				}
			}
			for _, x := range s {
				next = append(next, c.pieceMap(pc, x))
			}
		}
		seq = next
	}
	return seq
}

// CheckCenters reports the center drawing's self-intersection at level k.
func (c *IslandCurve) CheckCenters(k int) IntersectionReport {
	var pts []vec3
	for _, p := range c.CenterPoints(k) {
		pts = append(pts, asVec3(p))
	}
	r := CheckSelfIntersection(pts, 1e-9)
	r.Outside = 0
	return r
}
