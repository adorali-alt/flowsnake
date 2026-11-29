package main

import (
	"fmt"
	"math"
	"time"
)

// Curves that define their own island (GOSPER_ISLAND_PLAN.md, phase 2,
// option 1). Each piece is f_i(x) = A⁻¹(g_i·x + d_i) with g_i any usable
// orientation (t.Orientations()) and d_i any lattice point, as long as the 27
// digits fall in 27 different classes modulo A·L. The island Y is the curve's
// image, the attractor of the f_i.
//
// The search is still finite: at each junction E, a choice of orientation and
// direction forces the next digit, d = A·E − g·(p or q), which must be a
// lattice point in an unused class.
//
// Tiling: every g_i preserves the lattice, so each level's approximation is a
// union of lattice cells forming a fundamental domain (by induction), and the
// copies Y + L cover space. They don't overlap iff the intersections between
// pieces and between neighboring tiles have no volume, which is decided by a
// neighbor graph over relative positions (h, v): orientation h and lattice
// shift v of one piece relative to another.

// FreeSearchStats summarizes a free-digit search.
type FreeSearchStats struct {
	Candidates, HitLimit, MaxDepth int
	TimedOut                       bool
}

// SolveFreeCurves searches curves with free digits within radius (Cartesian)
// of the origin. It stops at maxSolutions, or at the deadline.
func SolveFreeCurves(t *DigitTile, orient [][][]int, radius float64, maxSolutions, nodeLimit int, deadline time.Time) ([]*IslandCurve, FreeSearchStats) {
	var st FreeSearchStats
	syms := t.toCart(orient)
	n := t.n
	// lattice points within the radius
	var pts [][]int
	k := int(math.Ceil(radius*opNorm(t.bmInv))) + 1
	var rec func(prefix []int)
	rec = func(prefix []int) {
		if len(prefix) == n {
			l := append([]int(nil), prefix...)
			if normF(t.cart(l)) <= radius+1e-9 {
				pts = append(pts, l)
			}
			return
		}
		for c := -k; c <= k; c++ {
			rec(append(prefix, c))
		}
	}
	rec(nil)

	type pq struct{ p, q []float64 }
	var cands []pq
	seen := map[[2]pkey]bool{}
	for _, d1 := range pts {
		for g1 := range syms {
			for _, r1 := range []bool{false, true} {
				for _, d2 := range pts {
					if t.digitOfClass(d1) == t.digitOfClass(d2) {
						continue
					}
					for g2 := range syms {
						for _, r2 := range []bool{false, true} {
							m := make([][]float64, 2*n)
							for i := range m {
								m[i] = make([]float64, 2*n)
							}
							for i := 0; i < n; i++ {
								for j := 0; j < n; j++ {
									m[i][j] += t.ac[i][j]
									m[n+i][n+j] += t.ac[i][j]
									if r1 {
										m[i][n+j] -= syms[g1][i][j]
									} else {
										m[i][j] -= syms[g1][i][j]
									}
									if r2 {
										m[n+i][j] -= syms[g2][i][j]
									} else {
										m[n+i][n+j] -= syms[g2][i][j]
									}
								}
							}
							if math.Abs(detF(m)) < 1e-9 {
								continue
							}
							z := matVecF(invert(m), append(t.cart(d1), t.cart(d2)...))
							p, q := z[:n], z[n:]
							if normF(subF(p, q)) < 1e-6 {
								continue
							}
							key := [2]pkey{pk(p), pk(q)}
							if !seen[key] {
								seen[key] = true
								cands = append(cands, pq{p, q})
							}
						}
					}
				}
			}
		}
	}
	st.Candidates = len(cands)

	nd := iabs(t.det)
	var sols []*IslandCurve
	for ci, e := range cands {
		if ci%1024 == 0 && time.Now().After(deadline) {
			st.TimedOut = true
			break
		}
		c := &IslandCurve{Tile: t, Syms: syms, P: e.p, Q: e.q}
		usedKey := map[int]bool{}
		var path []CurvePiece
		nodes := 0
		qk := pk(e.q)
		var dfs func(at []float64) bool
		dfs = func(at []float64) bool {
			nodes++
			if nodes > nodeLimit {
				return false
			}
			if len(path) > st.MaxDepth {
				st.MaxDepth = len(path)
			}
			if len(path) == nd {
				return pk(at) == qk
			}
			ae := matVecF(t.ac, at)
			for gi, g := range syms {
				for _, rev := range []bool{false, true} {
					from, to := e.p, e.q
					if rev {
						from, to = e.q, e.p
					}
					dc := subF(ae, matVecF(g, from))
					if normF(dc) > radius+1e-9 {
						continue
					}
					x := matVecF(t.bmInv, dc)
					dl := make([]int, n)
					ok := true
					for i, v := range x {
						r := math.Round(v)
						if math.Abs(v-r) > 1e-7 {
							ok = false
							break
						}
						dl[i] = int(r)
					}
					if !ok {
						continue
					}
					cls := t.digitOfClass(dl)
					if usedKey[cls] {
						continue
					}
					next := matVecF(t.acInv, addF(matVecF(g, to), dc))
					pc := CurvePiece{Digit: -1, Sym: gi, Rev: rev}
					copy(pc.Vec[:], dl)
					usedKey[cls] = true
					path = append(path, pc)
					if dfs(next) {
						return true
					}
					path = path[:len(path)-1]
					delete(usedKey, cls)
				}
			}
			return false
		}
		if dfs(e.p) {
			c.Pieces = append([]CurvePiece(nil), path...)
			sols = append(sols, c)
			if len(sols) >= maxSolutions {
				break
			}
		} else if nodes > nodeLimit {
			st.HitLimit++
		}
	}
	return sols, st
}

func addF(a, b []float64) []float64 {
	out := make([]float64, len(a))
	for i := range a {
		out[i] = a[i] + b[i]
	}
	return out
}

// IslandTiling is the result of checking a curve's own island.
type IslandTiling struct {
	Tiles     bool
	Rho, Dim  float64
	Connected bool
	Overlap   bool // some intersection contains a whole copy (positive volume)
}

func (r IslandTiling) String() string {
	return fmt.Sprintf("tiles=%v boundary dim %.4f (ρ=%.4f) connected=%v", r.Tiles, r.Dim, r.Rho, r.Connected)
}

// CheckIslandTiling decides whether the curve's island tiles space by lattice
// translations, and whether it's connected, from the orientation-aware
// neighbor graph. orient must be closed under products and conjugation by A
// (t.Orientations() is).
func (c *IslandCurve) CheckIslandTiling(orient [][][]int) IslandTiling {
	t := c.Tile
	n := t.n
	nd := len(c.Pieces)
	gl := make([][][]int, nd)
	gInv := make([][][]int, nd)
	dl := make([][]int, nd)
	for i, pc := range c.Pieces {
		gl[i] = orient[pc.Sym]
		gInv[i] = intInverseUnimodular(gl[i])
		dl[i] = append([]int(nil), pc.Vec[:n]...)
	}
	ident := make([][]int, n)
	for i := range ident {
		ident[i] = make([]int, n)
		ident[i][i] = 1
	}
	type node struct {
		h [][]int
		v []int
	}
	nkey := func(h [][]int, v []int) string { return fmt.Sprint(h, v) }
	identKey := nkey(ident, make([]int, n))
	conjA := func(h [][]int) [][]int {
		m := matMulI(matMulI(t.A, h), t.adj)
		for i := range m {
			for j := range m[i] {
				m[i][j] /= t.det
			}
		}
		return m
	}
	maxD := 0.0
	for _, d := range dl {
		maxD = math.Max(maxD, normF(t.cart(d)))
	}
	bound := 2*maxD/(t.scale-1) + 1e-9
	succ := func(nd0 node) []node {
		hp := conjA(nd0.h)
		av := matVecI(t.A, nd0.v)
		var out []node
		for i := 0; i < nd; i++ {
			for j := 0; j < nd; j++ {
				h2 := matMulI(matMulI(gInv[i], hp), gl[j])
				v2 := matVecI(gInv[i], subI(addI(matVecI(hp, dl[j]), av), dl[i]))
				out = append(out, node{h2, v2})
			}
		}
		return out
	}
	// candidate nodes
	var vs [][]int
	k := int(math.Ceil(bound*opNorm(t.bmInv))) + 1
	var rec func(prefix []int)
	rec = func(prefix []int) {
		if len(prefix) == n {
			l := append([]int(nil), prefix...)
			if normF(t.cart(l)) <= bound {
				vs = append(vs, l)
			}
			return
		}
		for x := -k; x <= k; x++ {
			rec(append(prefix, x))
		}
	}
	rec(nil)
	alive := map[string]node{}
	for _, h := range orient {
		for _, v := range vs {
			key := nkey(h, v)
			if key != identKey {
				alive[key] = node{h, v}
			}
		}
	}
	edges := map[string][]string{}
	for key, nd0 := range alive {
		for _, s := range succ(nd0) {
			edges[key] = append(edges[key], nkey(s.h, s.v))
		}
	}
	for changed := true; changed; {
		changed = false
		for key := range alive {
			ok := false
			for _, s := range edges[key] {
				if _, in := alive[s]; in || s == identKey {
					ok = true
					break
				}
			}
			if !ok {
				delete(alive, key)
				changed = true
			}
		}
	}
	// roots: neighboring tiles (I, v) and pairs of pieces
	var roots []string
	for _, v := range vs {
		if key := nkey(ident, v); key != identKey {
			roots = append(roots, key)
		}
	}
	pieceTouch := make([][]bool, nd)
	for i := 0; i < nd; i++ {
		pieceTouch[i] = make([]bool, nd)
		for j := 0; j < nd; j++ {
			if i == j {
				continue
			}
			key := nkey(matMulI(gInv[i], gl[j]), matVecI(gInv[i], subI(dl[j], dl[i])))
			roots = append(roots, key)
			_, pieceTouch[i][j] = alive[key]
		}
	}
	reach := map[string]bool{}
	queue := []string{}
	for _, r := range roots {
		if _, in := alive[r]; in && !reach[r] {
			reach[r] = true
			queue = append(queue, r)
		}
	}
	res := IslandTiling{}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		for _, s := range edges[k] {
			if s == identKey {
				res.Overlap = true
				continue
			}
			if _, in := alive[s]; in && !reach[s] {
				reach[s] = true
				queue = append(queue, s)
			}
		}
	}
	// growth rate of the reachable part (power iteration on M + I)
	idx := map[string]int{}
	var keys []string
	for k := range reach {
		idx[k] = len(keys)
		keys = append(keys, k)
	}
	if len(keys) > 0 {
		v := make([]float64, len(keys))
		for i := range v {
			v[i] = 1
		}
		lambda := 0.0
		for it := 0; it < 3000; it++ {
			w := append([]float64(nil), v...)
			for i, k := range keys {
				for _, s := range edges[k] {
					if j, ok := idx[s]; ok {
						w[i] += v[j]
					}
				}
			}
			m := 0.0
			for _, x := range w {
				m = math.Max(m, x)
			}
			for i := range w {
				w[i] /= m
			}
			v, lambda = w, m
		}
		res.Rho = lambda - 1
		res.Dim = float64(n) * math.Log(res.Rho) / math.Log(float64(nd))
	}
	res.Tiles = !res.Overlap && res.Rho < float64(nd)-1e-6
	// connected: pieces linked by touching
	seenP := map[int]bool{0: true}
	q := []int{0}
	for len(q) > 0 {
		i := q[0]
		q = q[1:]
		for j := 0; j < nd; j++ {
			if !seenP[j] && pieceTouch[i][j] {
				seenP[j] = true
				q = append(q, j)
			}
		}
	}
	res.Connected = len(seenP) == nd
	return res
}
