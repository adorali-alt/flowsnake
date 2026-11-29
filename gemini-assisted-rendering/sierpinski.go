package main

import (
	"fmt"
	"math"
	"strings"
)

// The "sierpinski" model: a space-filling curve whose recursion stays inside
// each cell.
//
// It uses the 48 disphenoids of Escher's solid (BuildDisphenoids). This
// disphenoid is the classic tetrahedron behind 3D Sierpinski-type curves:
// bisecting a longest edge again and again produces only four shapes up to
// similarity (the disphenoid, then a cycle A -> B -> C -> A whose every lap
// halves the cell size), so every level refines the one before and cells
// shrink to points. The curve enters and leaves each cell at vertices:
//
//   - A cell traversed from vertex a to vertex b is split at the midpoint m of a
//     longest edge into two halves, each holding one end of that edge. The
//     curve crosses from the half containing a to the half containing b
//     through a vertex x the halves share, giving child traversals a->x, x->b.
//   - A traversal state (shape, a, b) is usable if it has a split whose two
//     children are usable states again. BuildSierpinskiScheme finds the largest
//     such closed set; every entry/exit pair of the disphenoid is in it.
//
// The top level is a path through all 48 disphenoids, consecutive cells
// sharing the junction vertex, that ends at a tiling translate (or mirrored
// translate) of its start vertex so solids chain together. Since the cells
// partition the solid and each one is filled by its own recursion, the limit
// curve passes through every point of the solid, center included.

// SCell is a cell traversal: the curve enters at V[0], leaves at V[1].
type SCell struct{ V [4]vec3 }

func (c SCell) centroid() vec3 {
	return c.V[0].add(c.V[1]).add(c.V[2]).add(c.V[3]).scale(0.25)
}

func (c SCell) diameter() float64 {
	d := 0.0
	for i := 0; i < 4; i++ {
		for j := i + 1; j < 4; j++ {
			d = math.Max(d, c.V[i].dist(c.V[j]))
		}
	}
	return d
}

func (c SCell) volume() float64 {
	a, b, d := c.V[1].sub(c.V[0]), c.V[2].sub(c.V[0]), c.V[3].sub(c.V[0])
	return math.Abs(a.dot(b.cross(d))) / 6
}

var edgePairs = [6][2]int{{0, 1}, {0, 2}, {0, 3}, {1, 2}, {1, 3}, {2, 3}}

// stateKey identifies a traversal up to similarity (reflections included):
// the six squared edge lengths, normalized, with entry and exit pinned.
func stateKey(c SCell) string {
	best := ""
	for _, v := range [][4]vec3{c.V, {c.V[0], c.V[1], c.V[3], c.V[2]}} {
		var e [6]float64
		m := 0.0
		for i, p := range edgePairs {
			e[i] = v[p[0]].sub(v[p[1]]).dot(v[p[0]].sub(v[p[1]]))
			m = math.Max(m, e[i])
		}
		var b strings.Builder
		for _, x := range e {
			fmt.Fprintf(&b, "%.9f,", x/m)
		}
		if k := b.String(); best == "" || k < best {
			best = k
		}
	}
	return best
}

func shapeKey(c SCell) string {
	var e []float64
	m := 0.0
	for _, p := range edgePairs {
		l := c.V[p[0]].sub(c.V[p[1]]).dot(c.V[p[0]].sub(c.V[p[1]]))
		e = append(e, l)
		m = math.Max(m, l)
	}
	for i := range e {
		e[i] /= m
	}
	// sort for a vertex-order-free signature
	for i := range e {
		for j := i + 1; j < len(e); j++ {
			if e[j] < e[i] {
				e[i], e[j] = e[j], e[i]
			}
		}
	}
	return fmt.Sprintf("%.9f", e)
}

func sameVec(a, b vec3) bool { return a.dist(b) < 1e-12 }

func containsVec(vs []vec3, x vec3) bool {
	for _, v := range vs {
		if sameVec(v, x) {
			return true
		}
	}
	return false
}

// splitOptions lists every way to bisect a longest edge of c and route the
// curve through both halves, as ordered child pairs.
func splitOptions(c SCell) [][2]SCell {
	a, b := c.V[0], c.V[1]
	longest := 0.0
	for _, p := range edgePairs {
		longest = math.Max(longest, c.V[p[0]].dist(c.V[p[1]]))
	}
	var out [][2]SCell
	for _, p := range edgePairs {
		if c.V[p[0]].dist(c.V[p[1]]) < longest-1e-12 {
			continue
		}
		pv, qv := c.V[p[0]], c.V[p[1]]
		m := pv.add(qv).scale(0.5)
		var others []vec3
		for k := 0; k < 4; k++ {
			if k != p[0] && k != p[1] {
				others = append(others, c.V[k])
			}
		}
		half1 := []vec3{pv, others[0], others[1], m}
		half2 := []vec3{qv, others[0], others[1], m}
		for _, order := range [][2][]vec3{{half1, half2}, {half2, half1}} {
			first, second := order[0], order[1]
			if !containsVec(first, a) || !containsVec(second, b) {
				continue
			}
			for _, x := range first {
				if !containsVec(second, x) || sameVec(x, a) || sameVec(x, b) {
					continue
				}
				out = append(out, [2]SCell{traversal(first, a, x), traversal(second, x, b)})
			}
		}
	}
	return out
}

func traversal(vs []vec3, in, out vec3) SCell {
	c := SCell{V: [4]vec3{in, out}}
	k := 2
	for _, v := range vs {
		if !sameVec(v, in) && !sameVec(v, out) {
			c.V[k] = v
			k++
		}
	}
	return c
}

// SierpinskiScheme is the closed set of usable traversal states.
type SierpinskiScheme struct {
	usable map[string]bool
	Shapes int
	reps   map[string]SCell     // one representative per traversal state
	rules  map[string]splitRule // the chosen split for each usable state
}

func (s *SierpinskiScheme) Usable(c SCell) bool { return s.usable[stateKey(c)] }

// BuildSierpinskiScheme explores every traversal reachable from the
// disphenoid's 12 entry/exit pairs and keeps the largest closed subset.
func BuildSierpinskiScheme() *SierpinskiScheme {
	d := [4]vec3{{0, 0, 0}, {1, 1, 1}, {1, 1, -1}, {2, 0, 0}}
	var queue []SCell
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			if i != j {
				queue = append(queue, traversal(d[:], d[i], d[j]))
			}
		}
	}
	children := map[string][][2]string{}
	reps := map[string]SCell{}
	shapes := map[string]bool{}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		k := stateKey(c)
		if _, done := children[k]; done {
			continue
		}
		shapes[shapeKey(c)] = true
		children[k] = nil
		reps[k] = c
		for _, opt := range splitOptions(c) {
			children[k] = append(children[k], [2]string{stateKey(opt[0]), stateKey(opt[1])})
			for _, ch := range opt {
				if _, done := children[stateKey(ch)]; !done {
					queue = append(queue, ch)
				}
			}
		}
	}
	usable := map[string]bool{}
	for k := range children {
		usable[k] = true
	}
	for changed := true; changed; {
		changed = false
		for k := range usable {
			ok := false
			for _, opt := range children[k] {
				if usable[opt[0]] && usable[opt[1]] {
					ok = true
					break
				}
			}
			if !ok {
				delete(usable, k)
				changed = true
			}
		}
	}
	scheme := &SierpinskiScheme{usable: usable, Shapes: len(shapes), reps: reps}
	scheme.buildRules()
	return scheme
}

// Split applies the state's rule (see buildRules) to c.
func (s *SierpinskiScheme) Split(c SCell) [2]SCell {
	c = canonical(c)
	r, ok := s.rules[stateKey(c)]
	if !ok {
		panic("traversal state outside the closed scheme")
	}
	return r.apply(c)
}

// Refine returns the leaf traversals after depth rounds of bisection, in curve order.
func (s *SierpinskiScheme) Refine(cells []SCell, depth int) []SCell {
	for d := 0; d < depth; d++ {
		next := make([]SCell, 0, 2*len(cells))
		for _, c := range cells {
			kids := s.Split(c)
			next = append(next, kids[0], kids[1])
		}
		cells = next
	}
	return cells
}

// SierpinskiPath is a top-level traversal of all 48 disphenoids.
type SierpinskiPath struct {
	Cells       []SCell // in order; Cells[k].V[1] == Cells[k+1].V[0]
	Translation Vec3i
	Mirror      *Symmetry // nil for a pure translation
}

// SolveSierpinski searches for a top-level path through all 48 disphenoids,
// entering and leaving each at vertices, consecutive cells sharing the
// junction vertex, ending at T + (sigma of) its start vertex.
func SolveSierpinski(scheme *SierpinskiScheme, mirror bool) *SierpinskiPath {
	p, _ := solveSierpinski(scheme, mirror, nil, 0, nil)
	return p
}

// SolveSierpinskiWhere keeps searching until accept approves a complete path
// (nil accepts the first). It gives up after maxCandidates complete paths
// (0 = no limit) and reports how many it examined.
func SolveSierpinskiWhere(scheme *SierpinskiScheme, mirror bool, accept func(*SierpinskiPath) bool, maxCandidates int) (*SierpinskiPath, int) {
	return solveSierpinski(scheme, mirror, accept, maxCandidates, nil)
}

// SolveSierpinskiNonCrossing finds a top-level path whose drawn curve has no
// crossings at the given bisection depths, pruning partial paths as soon as
// their drawing crosses (each cell's refinement depends only on that cell, so
// a prefix's drawing is final), then applying accept to complete paths.
func SolveSierpinskiNonCrossing(scheme *SierpinskiScheme, mirror bool, depths []int, accept func(*SierpinskiPath) bool, maxCandidates int) (*SierpinskiPath, int) {
	return solveSierpinski(scheme, mirror, accept, maxCandidates, depths)
}

func solveSierpinski(scheme *SierpinskiScheme, mirror bool, accept func(*SierpinskiPath) bool, maxCandidates int, pruneDepths []int) (*SierpinskiPath, int) {
	examined := 0
	cells := BuildDisphenoids()
	byVertex := map[Vec3i][]int{}
	for i, c := range cells {
		for _, v := range c.Vertices {
			byVertex[v] = append(byVertex[v], i)
		}
	}
	syms := []*Symmetry{nil}
	if mirror {
		syms = nil
		for _, s := range MirrorSymmetries() {
			s := s
			syms = append(syms, &s)
		}
	}
	var starts []Vec3i
	seen := map[Vec3i]bool{}
	for _, c := range cells {
		for _, v := range c.Vertices {
			if !seen[v] {
				seen[v] = true
				starts = append(starts, v)
			}
		}
	}

	for _, start := range starts {
		for _, sym := range syms {
			image := start
			if sym != nil {
				f := sym.Apply(start.Vector3())
				image = Vec3i{int(math.Round(float64(f.X))), int(math.Round(float64(f.Y))), int(math.Round(float64(f.Z)))}
			}
			for end := range byVertex {
				t := end.Sub(image)
				if !t.IsTilingVector() {
					continue
				}
				ss := &sierpinskiSearch{scheme: scheme, cells: cells, byVertex: byVertex, end: end, max: maxCandidates, examined: examined}
				if pruneDepths != nil {
					ss.draw = newPrefixChecker(scheme, ivec(start), pruneDepths)
				}
				ss.accept = func(cells []SCell) bool {
					if accept == nil {
						return true
					}
					return accept(&SierpinskiPath{Cells: cells, Translation: t, Mirror: sym})
				}
				found := ss.dfs(start, 0)
				examined = ss.examined
				if found {
					return &SierpinskiPath{Cells: ss.path, Translation: t, Mirror: sym}, examined
				}
				if maxCandidates > 0 && examined >= maxCandidates {
					return nil, examined
				}
			}
		}
	}
	return nil, examined
}

type sierpinskiSearch struct {
	draw     *prefixChecker // optional: prune prefixes whose drawn curve crosses itself
	accept   func([]SCell) bool
	max      int
	examined int
	scheme   *SierpinskiScheme
	cells    []Flag
	byVertex map[Vec3i][]int
	end      Vec3i
	path     []SCell
}

func ivec(v Vec3i) vec3 { return vec3{float64(v[0]), float64(v[1]), float64(v[2])} }

func (ss *sierpinskiSearch) dfs(cur Vec3i, visited uint64) bool {
	if len(ss.path) == len(ss.cells) {
		if cur != ss.end {
			return false
		}
		ss.examined++
		return ss.accept(ss.path)
	}
	if ss.max > 0 && ss.examined >= ss.max {
		return false
	}
	if !ss.canFinish(cur, visited) {
		return false
	}
	for _, ci := range ss.byVertex[cur] {
		if visited&(1<<uint(ci)) != 0 {
			continue
		}
		last := len(ss.path) == len(ss.cells)-1
		for _, out := range ss.cells[ci].Vertices {
			if out == cur || (last && out != ss.end) {
				continue
			}
			vs := ss.cells[ci].Vertices
			c := traversal([]vec3{ivec(vs[0]), ivec(vs[1]), ivec(vs[2]), ivec(vs[3])}, ivec(cur), ivec(out))
			if !ss.scheme.Usable(c) {
				continue
			}
			if ss.draw != nil && !ss.draw.push(c, last, ivec(ss.end)) {
				continue
			}
			ss.path = append(ss.path, c)
			if ss.dfs(out, visited|1<<uint(ci)) {
				return true
			}
			ss.path = ss.path[:len(ss.path)-1]
			if ss.draw != nil {
				ss.draw.pop()
			}
		}
	}
	return false
}

// canFinish: every unvisited cell must be reachable from cur through unvisited
// cells sharing vertices, and so must a cell containing the end vertex.
func (ss *sierpinskiSearch) canFinish(cur Vec3i, visited uint64) bool {
	remaining := len(ss.cells) - len(ss.path)
	if remaining == 0 {
		return true
	}
	seenV := map[Vec3i]bool{cur: true}
	queue := []Vec3i{cur}
	reached, endOK := 0, false
	seenC := visited
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, ci := range ss.byVertex[v] {
			if seenC&(1<<uint(ci)) != 0 {
				continue
			}
			seenC |= 1 << uint(ci)
			reached++
			for _, w := range ss.cells[ci].Vertices {
				if w == ss.end {
					endOK = true
				}
				if !seenV[w] {
					seenV[w] = true
					queue = append(queue, w)
				}
			}
		}
	}
	return reached == remaining && endOK
}

// CurvePoints renders the level-depth curve as its start vertex, the leaf
// centroids in curve order, and its end vertex. Distinct leaves have distinct
// centroids, so this polyline doesn't revisit points the way the vertex
// junctions do.
func CurvePoints(leaves []SCell) []vec3 {
	pts := []vec3{leaves[0].V[0]}
	for _, l := range leaves {
		pts = append(pts, l.centroid())
	}
	return append(pts, leaves[len(leaves)-1].V[1])
}

// CrossingFree reports whether the drawn curve (through cell centroids) has
// no repeated points and no touching or crossing segments at levels 1..maxLevel.
func (s *SierpinskiScheme) CrossingFree(sp *SierpinskiPath, maxLevel int) bool {
	for n := 1; n <= maxLevel; n++ {
		r := CheckSelfIntersection(CurvePoints(s.Refine(sp.Cells, 3*(n-1))), 1e-9)
		if !r.Clean() {
			return false
		}
	}
	return true
}

// prefixChecker incrementally draws the curve (start vertex, leaf centroids,
// end vertex) at several bisection depths and rejects any new segment that
// touches an earlier, non-adjacent one.
type prefixChecker struct {
	levels []*drawLevel
}

type drawLevel struct {
	scheme *SierpinskiScheme
	depth  int
	cell   float64
	pts    []vec3
	grid   map[[3]int64][]int
	undo   []drawUndo
	cache  map[SCell][]vec3
}

// drawUndo records what one push added: grid keys (in order) and point count.
type drawUndo struct {
	keys [][3]int64
	pts  int
}

const drawTol = 1e-9

func newPrefixChecker(scheme *SierpinskiScheme, start vec3, depths []int) *prefixChecker {
	pc := &prefixChecker{}
	for _, d := range depths {
		pc.levels = append(pc.levels, &drawLevel{
			scheme: scheme, depth: d, cell: 2 / math.Pow(2, float64(d)/3),
			pts: []vec3{start}, grid: map[[3]int64][]int{}, cache: map[SCell][]vec3{},
		})
	}
	return pc
}

// push draws cell c (and, for the final cell, the closing segment to end).
func (pc *prefixChecker) push(c SCell, final bool, end vec3) bool {
	for i, l := range pc.levels {
		pts := l.centroids(c)
		if final {
			pts = append(append([]vec3(nil), pts...), end)
		}
		if !l.push(pts) {
			for j := i - 1; j >= 0; j-- {
				pc.levels[j].pop()
			}
			return false
		}
	}
	return true
}

func (pc *prefixChecker) pop() {
	for _, l := range pc.levels {
		l.pop()
	}
}

func (l *drawLevel) centroids(c SCell) []vec3 {
	if p, ok := l.cache[c]; ok {
		return p
	}
	var out []vec3
	for _, leaf := range l.scheme.Refine([]SCell{c}, l.depth) {
		out = append(out, leaf.centroid())
	}
	l.cache[c] = out
	return out
}

func (l *drawLevel) keys(a, b vec3) [][3]int64 {
	var lo, hi [3]int64
	for k := 0; k < 3; k++ {
		lo[k] = int64(math.Floor((math.Min(a[k], b[k]) - drawTol) / l.cell))
		hi[k] = int64(math.Floor((math.Max(a[k], b[k]) + drawTol) / l.cell))
	}
	var out [][3]int64
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for z := lo[2]; z <= hi[2]; z++ {
				out = append(out, [3]int64{x, y, z})
			}
		}
	}
	return out
}

func (l *drawLevel) push(newPts []vec3) bool {
	var added [][3]int64
	n0 := len(l.pts)
	fail := func() bool {
		for i := len(added) - 1; i >= 0; i-- {
			k := added[i]
			l.grid[k] = l.grid[k][:len(l.grid[k])-1]
		}
		l.pts = l.pts[:n0]
		return false
	}
	for _, p := range newPts {
		a := l.pts[len(l.pts)-1]
		idx := len(l.pts) - 1 // segment idx joins pts[idx] and pts[idx+1]
		ks := l.keys(a, p)
		for _, k := range ks {
			for _, j := range l.grid[k] {
				if j >= idx-1 {
					continue
				}
				if segmentDistance(a, p, l.pts[j], l.pts[j+1]) < drawTol {
					return fail()
				}
			}
		}
		for _, k := range ks {
			l.grid[k] = append(l.grid[k], idx)
			added = append(added, k)
		}
		l.pts = append(l.pts, p)
	}
	l.undo = append(l.undo, drawUndo{keys: added, pts: len(l.pts) - n0})
	return true
}

func (l *drawLevel) pop() {
	u := l.undo[len(l.undo)-1]
	l.undo = l.undo[:len(l.undo)-1]
	for i := len(u.keys) - 1; i >= 0; i-- {
		k := u.keys[i]
		l.grid[k] = l.grid[k][:len(l.grid[k])-1]
	}
	l.pts = l.pts[:len(l.pts)-u.pts]
}
