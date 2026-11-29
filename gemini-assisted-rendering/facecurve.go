package main

import (
	"fmt"
	"math/rand"
	"runtime"
	"sort"
	"sync"
)

// The "faces" model: an edge-continuous recursion where every cell contributes
// one face, the 3D analog of each 2D flag contributing one edge.
//
// Every cell is a disphenoid; the disphenoid splits into 8 half-size copies
// (the honeycomb at half scale nests inside it). A traversal state is a cell
// with an entry edge and an exit edge that share one corner; the triangle they
// span is the cell's face. Consecutive cells share their junction edge, so
// consecutive faces share an edge, as consecutive 2D segments share an endpoint.
//
// When a level is refined, each junction edge is split at its midpoint and the
// curve must pass through the same half on both sides. A junction edge carries
// a mark on one endpoint saying which half the next level uses; the half
// inherits a mark by one global rule (the marked end, or the midpoint), so both
// neighbors agree without coordinating.
//
// A rule for a state orders its 8 children so consecutive children share an
// edge, the first enters through the marked half of the entry edge, the last
// leaves through the marked half of the exit edge, every child's state is
// usable, and no two children use the same face.

// Labels 0-3 are a cell's corners (canonical disphenoid order: long edges 0-3
// and 1-2); 4-9 are the midpoints of edgePairs[0..5].
var canonDisph = [4]vec3{{0, 0, 0}, {1, 1, 1}, {1, 1, -1}, {2, 0, 0}}

func midLabel(a, b int) int {
	for i, p := range edgePairs {
		if (p[0] == a && p[1] == b) || (p[0] == b && p[1] == a) {
			return 4 + i
		}
	}
	panic("not an edge")
}

func tenPoints(v [4]vec3) [10]vec3 {
	var p [10]vec3
	copy(p[:4], v[:])
	for i, e := range edgePairs {
		p[4+i] = v[e[0]].add(v[e[1]]).scale(0.5)
	}
	return p
}

// childQuads returns the 8 half-size disphenoids of cell v (any corner order),
// as label quadruples into tenPoints(v), by matching the half-scale honeycomb.
func childQuads(v [4]vec3) [][4]int {
	pts := tenPoints(v)
	long := v[0].sub(v[3]).dot(v[0].sub(v[3]))
	var out [][4]int
	for a := 0; a < 10; a++ {
		for b := a + 1; b < 10; b++ {
			for c := b + 1; c < 10; c++ {
				for d := c + 1; d < 10; d++ {
					q := [4]vec3{pts[a], pts[b], pts[c], pts[d]}
					var l []float64
					for _, e := range edgePairs {
						l = append(l, q[e[0]].sub(q[e[1]]).dot(q[e[0]].sub(q[e[1]]))/long)
					}
					sort.Float64s(l)
					// half-size disphenoid: squared edges (3/16, x4) and (1/4, x2) of the parent's long edge squared
					ok := true
					for i, want := range []float64{0.1875, 0.1875, 0.1875, 0.1875, 0.25, 0.25} {
						if abs(l[i]-want) > 1e-9 {
							ok = false
						}
					}
					if ok && (SCell{V: q}).volume() > 1e-12 {
						out = append(out, [4]int{a, b, c, d})
					}
				}
			}
		}
	}
	if len(out) != 8 {
		panic(fmt.Sprintf("expected 8 children, found %d", len(out)))
	}
	return out
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// FState is a traversal: entry edge In (In[0] is its mark) and exit edge Out
// (Out[0] is its mark), as corner labels 0-3 of V in canonical order.
type FState struct {
	V   [4]vec3
	In  [2]int
	Out [2]int
}

func (s FState) Face() [3]vec3 {
	set := map[int]bool{s.In[0]: true, s.In[1]: true, s.Out[0]: true, s.Out[1]: true}
	var f [3]vec3
	k := 0
	for l := range [4]int{} {
		if set[l] {
			f[k] = s.V[l]
			k++
		}
	}
	return f
}

// relabel returns the state with corners permuted so a canonical disphenoid
// edge pattern holds (long edges at 0-3 and 1-2) and the (In, Out) labels are
// lexicographically smallest; that labeling is the state's key.
func canonicalFState(v [4]vec3, in, out [2]vec3) (FState, string) {
	var best FState
	bestKey := ""
	perms := permutations4()
	for _, p := range perms {
		w := [4]vec3{v[p[0]], v[p[1]], v[p[2]], v[p[3]]}
		if !isCanonDisphOrder(w) {
			continue
		}
		idx := func(x vec3) int {
			for i := range w {
				if sameVec(w[i], x) {
					return i
				}
			}
			return -1
		}
		s := FState{V: w, In: [2]int{idx(in[0]), idx(in[1])}, Out: [2]int{idx(out[0]), idx(out[1])}}
		k := fmt.Sprint(s.In, s.Out)
		if bestKey == "" || k < bestKey {
			best, bestKey = s, k
		}
	}
	return best, bestKey
}

func isCanonDisphOrder(w [4]vec3) bool {
	d := func(i, j int) float64 { return w[i].sub(w[j]).dot(w[i].sub(w[j])) }
	long := d(0, 3)
	return abs(d(1, 2)-long) < 1e-9 && d(0, 1) < long-1e-9 && d(0, 2) < long-1e-9 && d(1, 3) < long-1e-9 && d(2, 3) < long-1e-9
}

var perm4 [][4]int

func permutations4() [][4]int {
	if perm4 != nil {
		return perm4
	}
	var rec func(cur []int, used [4]bool)
	rec = func(cur []int, used [4]bool) {
		if len(cur) == 4 {
			perm4 = append(perm4, [4]int{cur[0], cur[1], cur[2], cur[3]})
			return
		}
		for i := 0; i < 4; i++ {
			if !used[i] {
				used[i] = true
				rec(append(cur, i), used)
				used[i] = false
			}
		}
	}
	rec(nil, [4]bool{})
	return perm4
}

// FaceRule orders the 8 children of a canonically labeled state. Each child is
// given by its corner labels (into tenPoints) and its in/out edges as labels.
type FaceRule struct {
	Children [8][4]int
	In, Out  [8][2]int // per child, in tenPoints labels; [0] is the mark
}

// FaceScheme is the closed set of usable states and a rule for each.
type FaceScheme struct {
	MarkRule string // "end": a half inherits the marked endpoint; "mid": it's marked at the midpoint
	// InteriorFaces requires every child's face to cut through the parent's
	// interior rather than lie on one of the parent's faces. Faces of different
	// parents then can't coincide, so below the top level no triangle is ever
	// used twice.
	InteriorFaces bool
	// OwnFace: a child's face may lie on the parent's surface only within the
	// parent's own face. Then every triangle on a cell's surface is used, if
	// at all, only by the cell whose own face it is; a neighbor across that
	// face has a different own face (no repeats one level up), so it never
	// uses it. By induction no triangle is ever used twice at any depth, given
	// a top level (and its chained translate) with no repeats.
	OwnFace bool
	Rules   map[string]FaceRule
	reps    map[string]FState
}

// halfMark returns the half of edge (mark, other) the next level uses, with its mark.
func (fs *FaceScheme) halfMark(mark, other int) [2]int {
	m := midLabel(mark, other)
	if fs.MarkRule == "end" {
		return [2]int{mark, m}
	}
	return [2]int{m, mark}
}

func adjacentEdges(e [2]int) [][2]int {
	var out [][2]int
	for _, p := range edgePairs {
		a, b := p[0], p[1]
		shared := 0
		for _, x := range []int{a, b} {
			if x == e[0] || x == e[1] {
				shared++
			}
		}
		if shared == 1 {
			out = append(out, [2]int{a, b}, [2]int{b, a})
		}
	}
	return out
}

// BuildFaceScheme finds the largest closed set of states under markRule.
func BuildFaceScheme(markRule string) *FaceScheme { return BuildFaceSchemeWith(markRule, false) }

// BuildOwnFaceScheme is the closed set under the OwnFace rule with junction
// halves keeping their marked endpoint. It has 6 usable states with 6 rules
// each; the first rule of each is used.
func BuildOwnFaceScheme() *FaceScheme {
	fs := &FaceScheme{MarkRule: "end", OwnFace: true, Rules: map[string]FaceRule{}, reps: map[string]FState{}}
	fs.close()
	return fs
}

// BuildFaceSchemeWith is BuildFaceScheme with the InteriorFaces option.
func BuildFaceSchemeWith(markRule string, interiorFaces bool) *FaceScheme {
	fs := &FaceScheme{MarkRule: markRule, InteriorFaces: interiorFaces, Rules: map[string]FaceRule{}, reps: map[string]FState{}}
	fs.close()
	return fs
}

// close finds the largest closed set of states and a rule for each.
func (fs *FaceScheme) close() {
	for _, p := range edgePairs {
		for _, in := range [][2]int{{p[0], p[1]}, {p[1], p[0]}} {
			for _, out := range adjacentEdges(in) {
				st, k := canonicalFState(canonDisph,
					[2]vec3{canonDisph[in[0]], canonDisph[in[1]]},
					[2]vec3{canonDisph[out[0]], canonDisph[out[1]]})
				fs.reps[k] = st
			}
		}
	}
	usable := map[string]bool{}
	for k := range fs.reps {
		usable[k] = true
	}
	for changed := true; changed; {
		changed = false
		for _, k := range sortedKeys(usable) {
			if _, ok := fs.findRule(fs.reps[k], usable); !ok {
				delete(usable, k)
				changed = true
			}
		}
	}
	fs.Rules = map[string]FaceRule{}
	for _, k := range sortedKeys(usable) {
		r, _ := fs.findRule(fs.reps[k], usable)
		fs.Rules[k] = r
	}
}

// childStateKey labels a child (given in tenPoints labels of a canonical parent) canonically.
func childStateKey(pts [10]vec3, ch [4]int, in, out [2]int) string {
	v := [4]vec3{pts[ch[0]], pts[ch[1]], pts[ch[2]], pts[ch[3]]}
	_, k := canonicalFState(v, [2]vec3{pts[in[0]], pts[in[1]]}, [2]vec3{pts[out[0]], pts[out[1]]})
	return k
}

func (fs *FaceScheme) findRule(st FState, usable map[string]bool) (FaceRule, bool) {
	var found FaceRule
	ok := false
	fs.enumRules(st, usable, func(r FaceRule) bool {
		found, ok = r, true
		return true
	})
	return found, ok
}

// enumRules calls yield for each valid rule; yield returns true to stop.
func (fs *FaceScheme) enumRules(st FState, usable map[string]bool, yield func(FaceRule) bool) {
	pts := tenPoints(st.V)
	firstIn := fs.halfMark(st.In[0], st.In[1])
	lastOut := fs.halfMark(st.Out[0], st.Out[1])
	has := func(ch [4]int, e [2]int) bool {
		n := 0
		for _, x := range ch {
			if x == e[0] || x == e[1] {
				n++
			}
		}
		return n == 2
	}
	childLabels := childQuads(st.V)
	// the parent's face T: its corners, and which parent face (by the corner it skips) it is
	tCorner := map[int]bool{st.In[0]: true, st.In[1]: true, st.Out[0]: true, st.Out[1]: true}
	tSkip := 0
	for c := 0; c < 4; c++ {
		if !tCorner[c] {
			tSkip = c
		}
	}
	inT := func(labels ...int) bool {
		for _, l := range labels {
			if !parentFaceLabels[tSkip][l] {
				return false
			}
		}
		return true
	}
	var r FaceRule
	used := [8]bool{}
	faces := map[[3]int]bool{}
	faceOf := func(in, out [2]int) [3]int {
		s := map[int]bool{in[0]: true, in[1]: true, out[0]: true, out[1]: true}
		var f []int
		for x := range s {
			f = append(f, x)
		}
		sort.Ints(f)
		return [3]int{f[0], f[1], f[2]}
	}
	var dfs func(step, ci int, in [2]int) bool
	dfs = func(step, ci int, in [2]int) bool {
		ch := childLabels[ci]
		// candidate out-edges: edges of this child sharing exactly one corner with in
		for i := 0; i < 4; i++ {
			for j := 0; j < 4; j++ {
				if i == j {
					continue
				}
				out := [2]int{ch[i], ch[j]}
				shared := 0
				for _, x := range out {
					if x == in[0] || x == in[1] {
						shared++
					}
				}
				if shared != 1 {
					continue
				}
				if step == 7 && out != lastOut {
					continue
				}
				f := faceOf(in, out)
				if faces[f] || (fs.InteriorFaces && onParentFace(f)) {
					continue
				}
				if fs.OwnFace && onParentFace(f) && !inT(f[0], f[1], f[2]) {
					continue
				}
				if !usable[childStateKey(pts, ch, in, out)] {
					continue
				}
				r.Children[step], r.In[step], r.Out[step] = ch, in, out
				if step == 7 {
					if yield(r) {
						return true
					}
					continue
				}
				faces[f] = true
				for nj, next := range childLabels {
					if used[nj] || !has(next, out) {
						continue
					}
					used[nj] = true
					if dfs(step+1, nj, out) {
						return true
					}
					used[nj] = false
				}
				delete(faces, f)
			}
		}
		return false
	}
	for ci, ch := range childLabels {
		if has(ch, firstIn) {
			used[ci] = true
			if dfs(0, ci, firstIn) {
				return
			}
			used[ci] = false
		}
	}
}

// Usable reports whether a concrete traversal is in the closed set.
func (fs *FaceScheme) Usable(v [4]vec3, in, out [2]vec3) bool {
	_, k := canonicalFState(v, in, out)
	_, ok := fs.Rules[k]
	return ok
}

// Refine splits each state into its 8 children, in curve order.
func (fs *FaceScheme) Refine(states []FState, depth int) []FState {
	for d := 0; d < depth; d++ {
		next := make([]FState, 0, 8*len(states))
		for _, s := range states {
			cs, k := canonicalFState(s.V, [2]vec3{s.V[s.In[0]], s.V[s.In[1]]}, [2]vec3{s.V[s.Out[0]], s.V[s.Out[1]]})
			r := fs.Rules[k]
			pts := tenPoints(cs.V)
			// cs is labeled like the rule's representative (same key), and any
			// label-preserving map between canonically ordered disphenoids is a
			// similarity, so the label-level rule applies directly.
			for i := 0; i < 8; i++ {
				ch := r.Children[i]
				v := [4]vec3{pts[ch[0]], pts[ch[1]], pts[ch[2]], pts[ch[3]]}
				c, _ := canonicalFState(v, [2]vec3{pts[r.In[i][0]], pts[r.In[i][1]]}, [2]vec3{pts[r.Out[i][0]], pts[r.Out[i][1]]})
				next = append(next, c)
			}
		}
		states = next
	}
	return states
}

func (s FState) inEdge() [2]vec3  { return [2]vec3{s.V[s.In[0]], s.V[s.In[1]]} }
func (s FState) outEdge() [2]vec3 { return [2]vec3{s.V[s.Out[0]], s.V[s.Out[1]]} }

// FacePath is a top-level traversal of the 48 disphenoids.
type FacePath struct {
	States      []FState
	Translation Vec3i
}

// SolveFacePath searches for a path through all 48 disphenoids, consecutive
// cells sharing their (marked) junction edge, every state usable, all faces
// distinct, ending on the start edge (with its mark) translated by a tiling
// vector. maxNodes bounds the search (0 = unbounded).
func SolveFacePath(fs *FaceScheme, maxNodes int) (*FacePath, int) {
	return solveFacePath(fs, faceSearchOpts{maxNodes: maxNodes})
}

// faceSearchOpts relaxes or randomizes the search (used to diagnose hardness).
type faceSearchOpts struct {
	maxNodes                          int
	ignoreUsable, ignoreFaces, anyEnd bool
	shuffle                           func(n int, swap func(i, j int))
	startFilter                       func(in [2]Vec3i) bool // only try start edges it accepts
	accept                            func(*FacePath) bool   // extra check on complete paths
}

func solveFacePath(fs *FaceScheme, o faceSearchOpts) (*FacePath, int) {
	maxNodes := o.maxNodes
	cells := BuildDisphenoids()
	n := len(cells)
	norm := func(a, b Vec3i) [2]Vec3i {
		if less3(b, a) {
			a, b = b, a
		}
		return [2]Vec3i{a, b}
	}
	byEdge := map[[2]Vec3i][]int{}
	for i, c := range cells {
		for _, p := range edgePairs {
			k := norm(c.Vertices[p[0]], c.Vertices[p[1]])
			byEdge[k] = append(byEdge[k], i)
		}
	}
	adjMask := make([]uint64, n)
	for _, cs := range byEdge {
		for _, a := range cs {
			for _, b := range cs {
				if a != b {
					adjMask[a] |= 1 << uint(b)
				}
			}
		}
	}
	// precompute every usable (cell, in, out) traversal
	type move struct {
		out   [2]Vec3i
		state FState
		face  faceKey
	}
	table := make([]map[[2]int][]move, n)
	for ci, c := range cells {
		table[ci] = map[[2]int][]move{}
		v := [4]vec3{ivec(c.Vertices[0]), ivec(c.Vertices[1]), ivec(c.Vertices[2]), ivec(c.Vertices[3])}
		for a := 0; a < 4; a++ {
			for b := 0; b < 4; b++ {
				if a == b {
					continue
				}
				for _, out := range adjacentEdges([2]int{a, b}) {
					inV := [2]vec3{v[a], v[b]}
					outV := [2]vec3{v[out[0]], v[out[1]]}
					st, k := canonicalFState(v, inV, outV)
					if _, ok := fs.Rules[k]; !ok && !o.ignoreUsable {
						continue
					}
					table[ci][[2]int{a, b}] = append(table[ci][[2]int{a, b}], move{
						out:   [2]Vec3i{c.Vertices[out[0]], c.Vertices[out[1]]},
						state: st,
						face:  keyOfFace(st.Face()),
					})
				}
			}
		}
	}
	local := func(ci int, x Vec3i) int {
		for i, v := range cells[ci].Vertices {
			if v == x {
				return i
			}
		}
		return -1
	}

	nodes := 0
	var path []FState
	faces := map[faceKey]bool{}
	var start [2]Vec3i
	var endCells uint64
	var t Vec3i
	var dfs func(ci int, in [2]Vec3i, visited uint64) bool
	dfs = func(ci int, in [2]Vec3i, visited uint64) bool {
		nodes++
		if maxNodes > 0 && nodes > maxNodes {
			return false
		}
		last := len(path) == n-1
		if !last {
			// every unvisited cell, and some cell able to end the chain, must stay reachable
			unvisited := ^visited & (1<<uint(n) - 1)
			reach := adjMask[ci] & unvisited
			for frontier := reach; frontier != 0; {
				var next uint64
				for f := frontier; f != 0; f &= f - 1 {
					b := trailingZeros(f)
					next |= adjMask[b] & unvisited &^ reach
				}
				reach |= next
				frontier = next
			}
			if reach != unvisited || (!o.anyEnd && reach&endCells == 0) {
				return false
			}
		}
		ms := table[ci][[2]int{local(ci, in[0]), local(ci, in[1])}]
		if o.shuffle != nil {
			ms = append([]move(nil), ms...)
			o.shuffle(len(ms), func(i, j int) { ms[i], ms[j] = ms[j], ms[i] })
		}
		for _, m := range ms {
			if faces[m.face] && !o.ignoreFaces {
				continue
			}
			if last && !o.anyEnd {
				tt := m.out[0].Sub(start[0])
				if m.out[1].Sub(start[1]) != tt || !tt.IsTilingVector() {
					continue
				}
				t = tt
			}
			faces[m.face] = true
			path = append(path, m.state)
			if last {
				if o.accept == nil || o.accept(&FacePath{States: append([]FState(nil), path...), Translation: t}) {
					return true
				}
				path = path[:len(path)-1]
				delete(faces, m.face)
				continue
			}
			nexts := byEdge[norm(m.out[0], m.out[1])]
			if o.shuffle != nil {
				nexts = append([]int(nil), nexts...)
				o.shuffle(len(nexts), func(i, j int) { nexts[i], nexts[j] = nexts[j], nexts[i] })
			}
			for _, nj := range nexts {
				if visited&(1<<uint(nj)) == 0 && dfs(nj, m.out, visited|1<<uint(nj)) {
					return true
				}
			}
			path = path[:len(path)-1]
			delete(faces, m.face)
		}
		return false
	}

	for ci, c := range cells {
		for _, p := range edgePairs {
			for _, in := range [][2]Vec3i{{c.Vertices[p[0]], c.Vertices[p[1]]}, {c.Vertices[p[1]], c.Vertices[p[0]]}} {
				if o.startFilter != nil && !o.startFilter(in) {
					continue
				}
				start = in
				// cells containing a tiling translate of the start edge can end the path
				endCells = 0
				for k, cs := range byEdge {
					d0, d1 := k[0].Sub(in[0]), k[1].Sub(in[1])
					e0, e1 := k[1].Sub(in[0]), k[0].Sub(in[1])
					if (d0 == d1 && d0.IsTilingVector()) || (e0 == e1 && e0.IsTilingVector()) {
						for _, x := range cs {
							endCells |= 1 << uint(x)
						}
					}
				}
				if endCells == 0 && !o.anyEnd {
					continue
				}
				path, faces = nil, map[faceKey]bool{}
				if dfs(ci, in, 1<<uint(ci)) {
					return &FacePath{States: path, Translation: t}, nodes
				}
				if maxNodes > 0 && nodes >= maxNodes {
					return nil, nodes
				}
			}
		}
	}
	return nil, nodes
}

func trailingZeros(x uint64) int {
	n := 0
	for x&1 == 0 {
		x >>= 1
		n++
	}
	return n
}

func less3(a, b Vec3i) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// FaceStripReport checks a refined face strip.
type FaceStripReport struct {
	Faces, Breaks, Duplicates int
	Volume                    float64
}

func (r FaceStripReport) String() string {
	return fmt.Sprintf("%d faces, %d breaks in edge continuity, %d triangles used twice, cells fill volume %.4f",
		r.Faces, r.Breaks, r.Duplicates, r.Volume)
}

func CheckFaceStrip(states []FState) FaceStripReport {
	r := FaceStripReport{Faces: len(states)}
	seen := map[faceKey]bool{}
	for i, s := range states {
		if i > 0 {
			a, b := states[i-1].outEdge(), s.inEdge()
			if !sameVec(a[0], b[0]) || !sameVec(a[1], b[1]) || sharedCorners(states[i-1].Face(), s.Face()) < 2 {
				r.Breaks++
			}
		}
		k := keyOfFace(s.Face())
		if seen[k] {
			r.Duplicates++
		}
		seen[k] = true
		r.Volume += SCell{V: s.V}.volume()
	}
	return r
}

// SolveFacePathParallel runs randomized searches from every start edge
// (seeds x nodes each) on all CPUs and returns the success with the lowest
// (start, seed) index, so the result is deterministic. accept is applied to
// complete paths (e.g. requiring distinct faces at deeper levels).
func SolveFacePathParallel(fs *FaceScheme, seeds, nodesPerTry int, accept func(*FacePath) bool) *FacePath {
	cells := BuildDisphenoids()
	var starts [][2]Vec3i
	seen := map[[2]Vec3i]bool{}
	for _, c := range cells {
		for _, p := range edgePairs {
			for _, e := range [][2]Vec3i{{c.Vertices[p[0]], c.Vertices[p[1]]}, {c.Vertices[p[1]], c.Vertices[p[0]]}} {
				if !seen[e] {
					seen[e] = true
					starts = append(starts, e)
				}
			}
		}
	}
	// Run the (start, seed) jobs in order, one batch per CPU count, and stop at
	// the first batch with a success; its lowest index wins, so the answer is
	// the same every run.
	type job struct{ start, seed int }
	var jobs []job
	for si := range starts {
		for seed := 0; seed < seeds; seed++ {
			jobs = append(jobs, job{si, seed})
		}
	}
	batch := runtime.NumCPU()
	for b := 0; b < len(jobs); b += batch {
		end := min(b+batch, len(jobs))
		results := make([]*FacePath, end-b)
		var wg sync.WaitGroup
		for i := b; i < end; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				st := starts[jobs[i].start]
				rng := rand.New(rand.NewSource(int64(i + 1)))
				o := faceSearchOpts{maxNodes: nodesPerTry, shuffle: rng.Shuffle, accept: accept,
					startFilter: func(in [2]Vec3i) bool { return in == st }}
				results[i-b], _ = solveFacePath(fs, o)
			}(i)
		}
		wg.Wait()
		for _, r := range results {
			if r != nil {
				return r
			}
		}
	}
	return nil
}

// parentFaceLabels lists, for each of a cell's 4 faces, its 6 tenPoints labels
// (3 corners and 3 edge midpoints).
var parentFaceLabels = func() [4]map[int]bool {
	var out [4]map[int]bool
	for skip := 0; skip < 4; skip++ {
		m := map[int]bool{}
		var cs []int
		for c := 0; c < 4; c++ {
			if c != skip {
				cs = append(cs, c)
				m[c] = true
			}
		}
		for i := 0; i < 3; i++ {
			for j := i + 1; j < 3; j++ {
				m[midLabel(cs[i], cs[j])] = true
			}
		}
		out[skip] = m
	}
	return out
}()

func onParentFace(f [3]int) bool {
	for _, pf := range parentFaceLabels {
		if pf[f[0]] && pf[f[1]] && pf[f[2]] {
			return true
		}
	}
	return false
}

// allRules lists up to limit valid rules for st against the usable set.
func (fs *FaceScheme) allRules(st FState, limit int) []FaceRule {
	var out []FaceRule
	usable := map[string]bool{}
	for k := range fs.Rules {
		usable[k] = true
	}
	fs.enumRules(st, usable, func(r FaceRule) bool {
		out = append(out, r)
		return len(out) >= limit
	})
	return out
}

// ChainFacesDistinct reports whether no top-level face of the path coincides
// with a face of its translated copy in the next solid (the OwnFace guarantee
// needs the whole chain's top level free of repeats).
func ChainFacesDistinct(fp *FacePath) bool {
	t := ivec(fp.Translation)
	mine := map[faceKey]bool{}
	for _, s := range fp.States {
		mine[keyOfFace(s.Face())] = true
	}
	for _, s := range fp.States {
		f := s.Face()
		for _, sign := range []float64{1, -1} {
			g := [3]vec3{f[0].add(t.scale(sign)), f[1].add(t.scale(sign)), f[2].add(t.scale(sign))}
			if mine[keyOfFace(g)] {
				return false
			}
		}
	}
	return true
}
