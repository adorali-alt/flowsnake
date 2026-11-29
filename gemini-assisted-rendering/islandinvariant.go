package main

import "fmt"

// A potential-function invariant for island curves (GOSPER_ISLAND_PLAN.md,
// venue B).
//
// A curve is a trail through junction points: each piece is a step from its
// start junction to its end junction, consecutive steps share a junction, and
// each sub-island (digit) contributes exactly one step. Suppose φ assigns a
// value to every junction point such that, for each digit d, every possible
// piece of d (any orientation, either direction) changes φ by the same amount
// Δ_d. Along any curve the changes telescope, so
//
//	φ(q) − φ(p) = Σ_d Δ_d.
//
// If some such φ violates this, no curve exists for that (p, q). The valid φ
// form a linear space, so this is linear algebra: the curve condition L(φ) = 0
// holds for every valid φ exactly when L is a combination of the "equal Δ"
// equations. Here it's done mod 2 (bit vectors), which already generalizes
// two-coloring the junction points.

// NoCurveMod2 reports whether the mod-2 potential invariant proves that no
// curve runs from p to q using pieces turned by orient.
func (t *DigitTile) NoCurveMod2(orient [][][]int, p, q []float64) bool {
	syms := t.toCart(orient)
	c := &IslandCurve{Tile: t, Syms: syms, P: p, Q: q}
	idx := map[pkey]int{}
	id := func(x []float64) int {
		k := pk(x)
		if i, ok := idx[k]; ok {
			return i
		}
		idx[k] = len(idx)
		return idx[k]
	}
	type edge struct{ s, e int }
	byDigit := make([][]edge, len(t.D))
	for d := range t.D {
		for g := range syms {
			for _, r := range []bool{false, true} {
				pc := CurvePiece{Digit: d, Sym: g, Rev: r}
				copy(pc.Vec[:], t.D[d])
				s, e := c.ends(pc)
				byDigit[d] = append(byDigit[d], edge{id(s), id(e)})
			}
		}
	}
	pi, qi := id(p), id(q)
	words := (len(idx) + 63) / 64
	vec := func() []uint64 { return make([]uint64, words) }
	flip := func(v []uint64, i int) { v[i/64] ^= 1 << uint(i%64) }

	// equations: Δ(edge_k) = Δ(edge_0) for every digit, i.e. (e_k + s_k + e_0 + s_0) = 0 mod 2
	var rows [][]uint64
	for _, es := range byDigit {
		for _, ed := range es[1:] {
			v := vec()
			flip(v, ed.e)
			flip(v, ed.s)
			flip(v, es[0].e)
			flip(v, es[0].s)
			rows = append(rows, v)
		}
	}
	// the curve condition: φ(q) + φ(p) + Σ_d (φ(e_0^d) + φ(s_0^d)) = 0 mod 2
	l := vec()
	flip(l, qi)
	flip(l, pi)
	for _, es := range byDigit {
		flip(l, es[0].e)
		flip(l, es[0].s)
	}
	// Gaussian elimination mod 2; then reduce l. If l reduces to zero, it's
	// implied by the equations (no certificate); otherwise some valid φ breaks
	// the curve condition, so no curve exists.
	pivotRow := map[int][]uint64{}
	for _, r := range rows {
		for {
			col := firstBit(r)
			if col < 0 {
				break
			}
			pr, ok := pivotRow[col]
			if !ok {
				pivotRow[col] = r
				break
			}
			for w := range r {
				r[w] ^= pr[w]
			}
		}
	}
	for {
		col := firstBit(l)
		if col < 0 {
			return false
		}
		pr, ok := pivotRow[col]
		if !ok {
			return true
		}
		for w := range l {
			l[w] ^= pr[w]
		}
	}
}

func firstBit(v []uint64) int {
	for w, x := range v {
		if x != 0 {
			for b := 0; b < 64; b++ {
				if x&(1<<uint(b)) != 0 {
					return w*64 + b
				}
			}
		}
	}
	return -1
}

// NoCurveModP is the same invariant with φ taking values mod a prime m
// (m = 2 matches NoCurveMod2; a large prime stands in for rational values).
// Rows are sparse (each equation touches at most 4 junction points).
func (t *DigitTile) NoCurveModP(orient [][][]int, p, q []float64, m int) bool {
	syms := t.toCart(orient)
	c := &IslandCurve{Tile: t, Syms: syms, P: p, Q: q}
	idx := map[pkey]int{}
	id := func(x []float64) int {
		k := pk(x)
		if i, ok := idx[k]; ok {
			return i
		}
		idx[k] = len(idx)
		return idx[k]
	}
	type edge struct{ s, e int }
	byDigit := make([][]edge, len(t.D))
	for d := range t.D {
		for g := range syms {
			for _, r := range []bool{false, true} {
				pc := CurvePiece{Digit: d, Sym: g, Rev: r}
				copy(pc.Vec[:], t.D[d])
				s, e := c.ends(pc)
				byDigit[d] = append(byDigit[d], edge{id(s), id(e)})
			}
		}
	}
	mod := func(x int) int { return ((x % m) + m) % m }
	add := func(v map[int]int, i, x int) {
		v[i] = mod(v[i] + x)
		if v[i] == 0 {
			delete(v, i)
		}
	}
	// Δ(edge_k) − Δ(edge_0) = 0, with Δ(s→e) = φ(e) − φ(s)
	var rows []map[int]int
	for _, es := range byDigit {
		for _, ed := range es[1:] {
			v := map[int]int{}
			add(v, ed.e, 1)
			add(v, ed.s, -1)
			add(v, es[0].e, -1)
			add(v, es[0].s, 1)
			if len(v) > 0 {
				rows = append(rows, v)
			}
		}
	}
	// curve condition: φ(q) − φ(p) − Σ_d Δ(edge_0^d) = 0
	l := map[int]int{}
	add(l, id(q), 1)
	add(l, id(p), -1)
	for _, es := range byDigit {
		add(l, es[0].e, -1)
		add(l, es[0].s, 1)
	}
	inv := func(a int) int { // modular inverse by Fermat (m prime)
		r, b, e := 1, mod(a), m-2
		for e > 0 {
			if e&1 == 1 {
				r = r * b % m
			}
			b = b * b % m
			e >>= 1
		}
		return r
	}
	minCol := func(v map[int]int) int {
		best := -1
		for k := range v {
			if best < 0 || k < best {
				best = k
			}
		}
		return best
	}
	pivot := map[int]map[int]int{} // column -> row normalized to 1 at that column
	reduce := func(v map[int]int) {
		for {
			col := minCol(v)
			if col < 0 {
				return
			}
			pr, ok := pivot[col]
			if !ok {
				f := inv(v[col])
				for k := range v {
					v[k] = v[k] * f % m
				}
				pivot[col] = v
				return
			}
			f := v[col]
			for k, x := range pr {
				add(v, k, -f*x%m)
			}
		}
	}
	for _, r := range rows {
		reduce(r)
	}
	// reduce l without adding it as a pivot
	for {
		col := minCol(l)
		if col < 0 {
			return false
		}
		pr, ok := pivot[col]
		if !ok {
			return true
		}
		f := l[col]
		for k, x := range pr {
			add(l, k, -f*x%m)
		}
	}
}

// EulerProblem is the exact "is there a curve from p to q?" question as an
// Euler-trail problem: choose one step (start junction -> end junction) per
// sub-island so that the chosen steps form a trail from p to q using each step
// once. Steps of a sub-island with the same start and end are merged (any of
// their pieces will do). Exported as JSON for an external SAT solver.
type EulerProblem struct {
	P, Q   int         // junction ids of p and q
	Points int         // number of junction ids
	Steps  []EulerStep // all candidate steps
}

// EulerStep is one candidate step, with a representative piece.
type EulerStep struct {
	Digit, From, To int
	Sym             int
	Rev             bool
}

// EulerProblemFor builds the problem for endpoints p, q with pieces turned by orient.
func (t *DigitTile) EulerProblemFor(orient [][][]int, p, q []float64) (*EulerProblem, *IslandCurve) {
	syms := t.toCart(orient)
	c := &IslandCurve{Tile: t, Syms: syms, P: p, Q: q}
	idx := map[pkey]int{}
	id := func(x []float64) int {
		k := pk(x)
		if i, ok := idx[k]; ok {
			return i
		}
		idx[k] = len(idx)
		return idx[k]
	}
	pr := &EulerProblem{P: id(p), Q: id(q)}
	seen := map[[3]int]bool{}
	for d := range t.D {
		for g := range syms {
			for _, r := range []bool{false, true} {
				pc := CurvePiece{Digit: d, Sym: g, Rev: r}
				copy(pc.Vec[:], t.D[d])
				s, e := c.ends(pc)
				k := [3]int{d, id(s), id(e)}
				if !seen[k] {
					seen[k] = true
					pr.Steps = append(pr.Steps, EulerStep{Digit: d, From: k[1], To: k[2], Sym: g, Rev: r})
				}
			}
		}
	}
	pr.Points = len(idx)
	return pr, c
}

// CurveFromSteps turns an ordered list of step indices (a trail from p to q)
// into a curve, checking that consecutive steps join and each sub-island is
// used once.
func (pr *EulerProblem) CurveFromSteps(base *IslandCurve, order []int) (*IslandCurve, error) {
	t := base.Tile
	at := pr.P
	used := map[int]bool{}
	c := &IslandCurve{Tile: t, Syms: base.Syms, P: base.P, Q: base.Q}
	for _, si := range order {
		st := pr.Steps[si]
		if st.From != at {
			return nil, fmt.Errorf("step %d starts at %d, expected %d", si, st.From, at)
		}
		if used[st.Digit] {
			return nil, fmt.Errorf("sub-island %d used twice", st.Digit)
		}
		used[st.Digit] = true
		pc := CurvePiece{Digit: st.Digit, Sym: st.Sym, Rev: st.Rev}
		copy(pc.Vec[:], t.D[st.Digit])
		c.Pieces = append(c.Pieces, pc)
		at = st.To
	}
	if at != pr.Q || len(used) != len(t.D) {
		return nil, fmt.Errorf("trail ends at %d (q is %d) after %d sub-islands", at, pr.Q, len(used))
	}
	return c, nil
}
