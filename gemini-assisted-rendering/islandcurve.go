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
	// two-ended search diagnostics
	TailDepth     int // deepest backward table built
	JoinTries     int // forward states close enough to the end to try a join
	JunctionKnown int // ...of which the junction starts some backward chain
	// parity diagnostics
	ParityPairs    int // endpoint pairs whose can-follow graph is two-colorable
	ParityMaxDepth int // longest chain among those pairs
	Disconnected   int // endpoint pairs whose can-follow graph is disconnected (no curve possible)
	RuledOut       int // endpoint pairs skipped because the mod-2 invariant proves no curve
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
	// BackwardTable > 0 enables the two-ended search: chains of the last
	// pieces into q are listed first (by start junction and sub-islands
	// used, up to this many entries), and the forward search joins one as
	// soon as the remaining sub-islands match.
	BackwardTable int
	// Mod2Invariant skips endpoint pairs that the mod-2 potential invariant
	// (islandinvariant.go) proves have no curve.
	Mod2Invariant bool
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
	syms := t.toCart(orient)
	nd := len(t.D)
	// candidate endpoints from (first piece, last piece) choices
	type pq struct{ p, q []float64 }
	var cands []pq
	for _, e := range endpointPairs(t, orient, f) {
		if f.Mod2Invariant && t.NoCurveMod2(orient, e[0], e[1]) {
			stats.RuledOut++
			continue
		}
		cands = append(cands, pq{e[0], e[1]})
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
		sols                            []*IslandCurve
		MaxDepth                        int
		hitLimit                        bool
		tailDepth, tries, knownJunction int
		parity, disconnected            bool
	}
	t.Neighbors() // computed lazily; do it once before the parallel search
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
			used    [2]uint64 // digits used so far (up to 128 digits)
			visited uint64    // order-independent hash of visited junction points
		}
		perPair := max(1, f.PerPair)
		failed := map[state]bool{}
		var usedMask [2]uint64
		var visitHash uint64
		if nd > 128 {
			panic("curve search supports up to 128 digits")
		}
		// pruning data: the "can follow" graph (sub-island j can follow i when
		// a piece in i ends where a piece in j starts), used undirected for
		// connectivity, and its two-coloring when it has one (parity).
		touch := make([][]int, nd)
		{
			startDigits := map[pkey]map[int]bool{}
			for pc := range endOf {
				s0, _ := c.ends(pc)
				k := pk(s0)
				if startDigits[k] == nil {
					startDigits[k] = map[int]bool{}
				}
				startDigits[k][pc.Digit] = true
			}
			und := make([]map[int]bool, nd)
			for i := range und {
				und[i] = map[int]bool{}
			}
			for pc, en := range endOf {
				for j := range startDigits[pk(en)] {
					if j != pc.Digit {
						und[pc.Digit][j] = true
						und[j][pc.Digit] = true
					}
				}
			}
			for i := 0; i < nd; i++ {
				for j := range und[i] {
					touch[i] = append(touch[i], j)
				}
				sort.Ints(touch[i])
			}
		}
		color := make([]int, nd) // two-coloring of the can-follow graph, if any
		parity := true
		for i := range color {
			color[i] = -1
		}
		color[0] = 0
		cq := []int{0}
		colored := 1
		for len(cq) > 0 {
			i := cq[0]
			cq = cq[1:]
			for _, j := range touch[i] {
				if color[j] < 0 {
					color[j] = 1 - color[i]
					colored++
					cq = append(cq, j)
				} else if color[j] == color[i] {
					parity = false
				}
			}
		}
		disconnected := colored < nd
		if disconnected {
			parity = false // no curve; the connectivity check prunes it at once
		}
		// Two-ended search: list chains of the last pieces into q, keyed by
		// their start junction and the sub-islands they use, level by level
		// until the table reaches its size cap.
		type tailKey struct {
			at   pkey
			used [2]uint64
		}
		tails := map[tailKey][]CurvePiece{}
		tailPoints := map[pkey]bool{}
		tailDepth := 0
		if f.BackwardTable > 0 {
			byEnd := map[pkey][]CurvePiece{}
			startOf := map[CurvePiece][]float64{}
			for pc, en := range endOf {
				byEnd[pk(en)] = append(byEnd[pk(en)], pc)
			}
			for pcs := range byEnd {
				sort.Slice(byEnd[pcs], func(a, b int) bool {
					x, y := byEnd[pcs][a], byEnd[pcs][b]
					if x.Digit != y.Digit {
						return x.Digit < y.Digit
					}
					if x.Sym != y.Sym {
						return x.Sym < y.Sym
					}
					return !x.Rev && y.Rev
				})
			}
			for pc := range endOf {
				s0, _ := c.ends(pc)
				startOf[pc] = s0
			}
			type tail struct {
				at    pkey
				used  [2]uint64
				chain []CurvePiece // in forward order
			}
			level := []tail{{at: qKey}}
			for depth := 1; depth < nd; depth++ {
				var next []tail
				seenLevel := map[tailKey]bool{}
				for _, tl := range level {
					for _, pc := range byEnd[tl.at] {
						if tl.used[pc.Digit/64]&(1<<uint(pc.Digit%64)) != 0 {
							continue
						}
						u := tl.used
						u[pc.Digit/64] |= 1 << uint(pc.Digit%64)
						k := tailKey{pk(startOf[pc]), u}
						if seenLevel[k] {
							continue
						}
						seenLevel[k] = true
						chain := append([]CurvePiece{pc}, tl.chain...)
						next = append(next, tail{k.at, u, chain})
					}
				}
				if len(next) == 0 || len(tails)+len(next) > f.BackwardTable {
					break
				}
				for _, tl := range next {
					tails[tailKey{tl.at, tl.used}] = tl.chain
					tailPoints[tl.at] = true
				}
				level = next
				tailDepth = depth
			}
		}
		var fullMask [2]uint64
		for d := 0; d < nd; d++ {
			fullMask[d/64] |= 1 << uint(d%64)
		}

		canEnd := make([]bool, nd)
		for pc, en := range endOf {
			if pk(en) == qKey {
				canEnd[pc.Digit] = true
			}
		}
		// canFinish: the unused sub-islands must stay connected to the current
		// piece through touching sub-islands, and one of them must be able to
		// hold the final piece (ending at q).
		canFinish := func(cur int) bool {
			unused := 0
			endOK := false
			var cnt [2]int
			for d := 0; d < nd; d++ {
				if !used[d] {
					unused++
					endOK = endOK || canEnd[d]
					if parity {
						cnt[color[d]]++
					}
				}
			}
			if unused == 0 {
				return true
			}
			if !endOK {
				return false
			}
			if parity {
				// the rest of the path alternates colors, starting opposite to cur
				c1 := 1 - color[cur]
				if cnt[c1] != (unused+1)/2 || cnt[1-c1] != unused/2 {
					return false
				}
				lastColor := c1
				if unused%2 == 0 {
					lastColor = 1 - c1
				}
				ok := false
				for d := 0; d < nd && !ok; d++ {
					ok = !used[d] && canEnd[d] && color[d] == lastColor
				}
				if !ok {
					return false
				}
			}
			seen := make([]bool, nd)
			queue := []int{}
			for _, j := range touch[cur] {
				if !used[j] && !seen[j] {
					seen[j] = true
					queue = append(queue, j)
				}
			}
			reached := len(queue)
			for len(queue) > 0 {
				i := queue[0]
				queue = queue[1:]
				for _, j := range touch[i] {
					if !used[j] && !seen[j] {
						seen[j] = true
						reached++
						queue = append(queue, j)
					}
				}
			}
			return reached == unused
		}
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
			if tailDepth > 0 && nd-len(path) <= tailDepth {
				ps.tries++
				if tailPoints[at] {
					ps.knownJunction++
				}
				rest := [2]uint64{fullMask[0] &^ usedMask[0], fullMask[1] &^ usedMask[1]}
				if chain, ok := tails[tailKey{at, rest}]; ok {
					full := append(append([]CurvePiece(nil), path...), chain...)
					cand := &IslandCurve{Tile: t, Syms: syms, P: e.p, Q: e.q, Pieces: full}
					if f.Accept == nil || f.Accept(cand) {
						ps.sols = append(ps.sols, cand)
						found++
						if len(full) > ps.MaxDepth {
							ps.MaxDepth = len(full)
						}
						return found >= perPair || len(ps.sols) >= maxSolutions, true
					}
				}
			}
			if len(path) > 0 && !canFinish(path[len(path)-1].Digit) {
				return false, false
			}
			st := state{at, usedMask, visitHash}
			if failed[st] {
				return false, false
			}
			tried := map[[2]interface{}]bool{}
			anyBelow := false
			// Warnsdorff's rule: try sub-islands with the fewest unused
			// neighbors first (they're the likeliest to get stranded).
			opts := append([]CurvePiece(nil), byStart[at]...)
			freeNb := func(d int) int {
				n := 0
				for _, j := range touch[d] {
					if !used[j] {
						n++
					}
				}
				return n
			}
			sort.SliceStable(opts, func(a, b int) bool { return freeNb(opts[a].Digit) < freeNb(opts[b].Digit) })
			for _, pc := range opts {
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
				usedMask[pc.Digit/64] |= 1 << uint(pc.Digit%64)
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
				usedMask[pc.Digit/64] &^= 1 << uint(pc.Digit%64)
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
		ps.tailDepth = tailDepth
		ps.parity = parity
		ps.disconnected = disconnected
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
		stats.TailDepth = max(stats.TailDepth, r.tailDepth)
		stats.JoinTries += r.tries
		stats.JunctionKnown += r.knownJunction
		if r.disconnected {
			stats.Disconnected++
		}
		if r.parity {
			stats.ParityPairs++
			stats.ParityMaxDepth = max(stats.ParityMaxDepth, r.MaxDepth)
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

// endpointPairs lists candidate endpoint pairs (p, q) from every choice of
// first and last piece, after the filters, in a fixed order.
func endpointPairs(t *DigitTile, orient [][][]int, f CurveFilters) [][2][]float64 {
	canon := t.toCart(f.Canonical)
	syms := t.toCart(orient)
	n := t.n
	nd := len(t.D)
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
	sort.Slice(cands, func(a, b int) bool {
		ka, kb := [2]pkey{pk(cands[a].p), pk(cands[a].q)}, [2]pkey{pk(cands[b].p), pk(cands[b].q)}
		return lessPair(ka, kb)
	})
	out := make([][2][]float64, len(cands))
	for i, c := range cands {
		out[i] = [2][]float64{c.p, c.q}
	}
	return out
}

// Faces gives each level-k piece one triangle, the analog of the face model's
// triangle per cell: the piece's entry point, its center, and its exit point,
// in curve order (consecutive triangles meet at the junction between pieces).
func (c *IslandCurve) Faces(k int) [][3]vec3 {
	j := c.Points(k)
	ctr := c.CenterPoints(k)
	faces := make([][3]vec3, len(ctr))
	for i := range ctr {
		faces[i] = [3]vec3{asVec3(j[i]), asVec3(ctr[i]), asVec3(j[i+1])}
	}
	return faces
}

// Ribbon is the edge-continuous version of Faces, like the face model's
// strip: each piece's triangle (entry, center, exit) is followed by a bridge
// triangle (center, exit, next center), so every triangle shares an edge with
// the next and the whole curve reads as one unbroken band (2n-1 triangles for
// n pieces).
func (c *IslandCurve) Ribbon(k int) [][3]vec3 {
	j := c.Points(k)
	ctr := c.CenterPoints(k)
	faces := make([][3]vec3, 0, 2*len(ctr)-1)
	for i := range ctr {
		faces = append(faces, [3]vec3{asVec3(j[i]), asVec3(ctr[i]), asVec3(j[i+1])})
		if i+1 < len(ctr) {
			faces = append(faces, [3]vec3{asVec3(ctr[i]), asVec3(j[i+1]), asVec3(ctr[i+1])})
		}
	}
	return faces
}
