package main

import (
	"fmt"
	"math"
)

// Face rendering for the Sierpinski curve.
//
// In 2D each flag (a triangle) contributes one edge to the curve. The 3D
// analog of that is each cell (a tetrahedron) contributing one face. The curve
// crosses each cell from corner a to corner b, so its face is one of the two
// triangles containing edge ab: (a,b,c) or (a,b,d). Choosing between them is a
// two-way choice per cell, and both requirements below only ever involve two
// cells at a time, so they're 2-SAT: solvable exactly.
//
//   - Distinct: two cells may not pick the same triangle (cells share faces).
//   - Continuous: consecutive faces share an edge, like consecutive segments of
//     the 2D curve share an endpoint. Where two consecutive cells meet only at
//     their junction corner, no choice can do this; those breaks are counted
//     separately as forced.

// FaceStrip is the chosen face for every leaf cell, in curve order.
type FaceStrip struct {
	Faces        [][3]vec3
	Forced       int // consecutive pairs that can't share an edge (cells meet only at a corner)
	Breaks       int // consecutive pairs that don't share an edge in the chosen strip
	Duplicates   int // triangles chosen by two cells
	Satisfiable  bool
	Continuities int // consecutive pairs sharing an edge
}

func (f FaceStrip) String() string {
	return fmt.Sprintf("%d faces: %d of %d consecutive pairs share an edge (%d breaks, all forced: %v), %d faces chosen twice",
		len(f.Faces), f.Continuities, len(f.Faces)-1, f.Breaks, f.Breaks == f.Forced, f.Duplicates)
}

func leafFace(l SCell, k int) [3]vec3 { return [3]vec3{l.V[0], l.V[1], l.V[2+k]} }

func sharedCorners(f, g [3]vec3) int {
	n := 0
	for _, u := range f {
		for _, v := range g {
			if sameVec(u, v) {
				n++
			}
		}
	}
	return n
}

type faceKey [3][3]int64

func keyOfFace(f [3]vec3) faceKey {
	var k faceKey
	for i, v := range f {
		for j := 0; j < 3; j++ {
			k[i][j] = int64(math.Round(v[j] * (1 << 20)))
		}
	}
	// sort the three corners
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 3; j++ {
			if less(k[j], k[i]) {
				k[i], k[j] = k[j], k[i]
			}
		}
	}
	return k
}

func less(a, b [3]int64) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// ChooseFaces picks a face per leaf. It requires distinct faces and an edge
// shared between every consecutive pair that can share one; if that's
// impossible it keeps distinctness and drops continuity.
func ChooseFaces(leaves []SCell) FaceStrip {
	n := len(leaves)
	forced := 0
	canShare := make([]bool, n)
	for i := 0; i+1 < n; i++ {
		for j := 0; j < 2 && !canShare[i]; j++ {
			for k := 0; k < 2; k++ {
				if sharedCorners(leafFace(leaves[i], j), leafFace(leaves[i+1], k)) >= 2 {
					canShare[i] = true
				}
			}
		}
		if !canShare[i] {
			forced++
		}
	}

	solve := func(continuity bool) ([]int, bool) {
		ts := newTwoSat(n) // variable i true = face (a,b,d)
		// distinct faces
		owners := map[faceKey][][2]int{}
		for i, l := range leaves {
			for k := 0; k < 2; k++ {
				fk := keyOfFace(leafFace(l, k))
				owners[fk] = append(owners[fk], [2]int{i, k})
			}
		}
		for _, os := range owners {
			for x := 0; x < len(os); x++ {
				for y := x + 1; y < len(os); y++ {
					if os[x][0] != os[y][0] {
						ts.forbid(os[x][0], os[x][1] == 1, os[y][0], os[y][1] == 1)
					}
				}
			}
		}
		if continuity {
			for i := 0; i+1 < n; i++ {
				if !canShare[i] {
					continue
				}
				for j := 0; j < 2; j++ {
					for k := 0; k < 2; k++ {
						if sharedCorners(leafFace(leaves[i], j), leafFace(leaves[i+1], k)) < 2 {
							ts.forbid(i, j == 1, i+1, k == 1)
						}
					}
				}
			}
		}
		return ts.solve()
	}

	choice, ok := solve(true)
	strip := FaceStrip{Forced: forced, Satisfiable: ok}
	if !ok {
		choice, _ = solve(false)
	}
	seen := map[faceKey]bool{}
	for i, l := range leaves {
		k := 0
		if choice != nil {
			k = choice[i]
		}
		f := leafFace(l, k)
		strip.Faces = append(strip.Faces, f)
		if seen[keyOfFace(f)] {
			strip.Duplicates++
		}
		seen[keyOfFace(f)] = true
	}
	for i := 0; i+1 < n; i++ {
		if sharedCorners(strip.Faces[i], strip.Faces[i+1]) >= 2 {
			strip.Continuities++
		} else {
			strip.Breaks++
		}
	}
	return strip
}

// twoSat is a standard implication-graph 2-SAT solver (Kosaraju).
type twoSat struct {
	n   int
	adj [][]int
}

func newTwoSat(n int) *twoSat { return &twoSat{n: n, adj: make([][]int, 2*n)} }

func (t *twoSat) lit(v int, val bool) int {
	if val {
		return 2 * v
	}
	return 2*v + 1
}

// forbid adds the clause NOT(x=a AND y=b), i.e. (x!=a OR y!=b).
func (t *twoSat) forbid(x int, a bool, y int, b bool) {
	// x=a implies y!=b; y=b implies x!=a
	t.adj[t.lit(x, a)] = append(t.adj[t.lit(x, a)], t.lit(y, !b))
	t.adj[t.lit(y, b)] = append(t.adj[t.lit(y, b)], t.lit(x, !a))
}

func (t *twoSat) solve() ([]int, bool) {
	N := 2 * t.n
	radj := make([][]int, N)
	for u, vs := range t.adj {
		for _, v := range vs {
			radj[v] = append(radj[v], u)
		}
	}
	order := make([]int, 0, N)
	seen := make([]bool, N)
	for s := 0; s < N; s++ {
		if seen[s] {
			continue
		}
		// iterative DFS for finishing order
		type frame struct{ u, i int }
		stack := []frame{{s, 0}}
		seen[s] = true
		for len(stack) > 0 {
			f := &stack[len(stack)-1]
			if f.i < len(t.adj[f.u]) {
				v := t.adj[f.u][f.i]
				f.i++
				if !seen[v] {
					seen[v] = true
					stack = append(stack, frame{v, 0})
				}
				continue
			}
			order = append(order, f.u)
			stack = stack[:len(stack)-1]
		}
	}
	comp := make([]int, N)
	for i := range comp {
		comp[i] = -1
	}
	c := 0
	for i := N - 1; i >= 0; i-- {
		s := order[i]
		if comp[s] >= 0 {
			continue
		}
		stack := []int{s}
		comp[s] = c
		for len(stack) > 0 {
			u := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, v := range radj[u] {
				if comp[v] < 0 {
					comp[v] = c
					stack = append(stack, v)
				}
			}
		}
		c++
	}
	out := make([]int, t.n)
	for v := 0; v < t.n; v++ {
		if comp[2*v] == comp[2*v+1] {
			return nil, false
		}
		// components are numbered in topological order of the condensation;
		// pick the literal whose component comes later
		if comp[2*v] > comp[2*v+1] {
			out[v] = 1
		}
	}
	return out, true
}
