package main

import (
	"fmt"
	"math"
	"sort"

	"github.com/solarlune/tetra3d"
)

// The "flags" model is the 3D analog of the 2D flag game in gosper-finder/api.
//
// Escher's solid splits into 48 congruent tetragonal disphenoids (four edges of
// length sqrt(3), two opposite edges of length 2) from the body-centered cubic
// disphenoid honeycomb. Each of the 12 rhombic faces of the inner rhombic
// dodecahedron is the base of two pyramids (one to the body center, one to the
// stellation apex), and each pyramid splits along the rhombus's short diagonal
// into two disphenoids.
//
// Face-adjacent disphenoids form a 2-colorable graph. Like the up-pointing '<|'
// triangles in 2D, the flags are one color class: 24 cells that share no faces
// and fill exactly half the solid. Lattice translations preserve the coloring,
// so neighboring solids agree on which cells are flags. (This matches the 24
// cells built by CoordsAndSegmentsGraph(…, generate_3D=True), mapped from its
// skewed coordinates into these.)
//
// A flag path visits 25 distinct vertices along 24 edges, every edge assigned
// to a different flag containing it, so each flag contributes exactly one edge.
// It runs from a vertex S to S+T for a tiling vector T, and the next solid's
// copy of the path may touch this one only at the shared joint.

type Vec3i [3]int

func (v Vec3i) Add(o Vec3i) Vec3i { return Vec3i{v[0] + o[0], v[1] + o[1], v[2] + o[2]} }
func (v Vec3i) Sub(o Vec3i) Vec3i { return Vec3i{v[0] - o[0], v[1] - o[1], v[2] - o[2]} }
func (v Vec3i) Dist2(o Vec3i) int {
	d := v.Sub(o)
	return d[0]*d[0] + d[1]*d[1] + d[2]*d[2]
}
func (v Vec3i) Vector3() tetra3d.Vector3 {
	return tetra3d.Vector3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

// IsTilingVector is isValidTilingVector on integer vectors.
func (v Vec3i) IsTilingVector() bool { return isValidTilingVector(v.Vector3()) }

type Flag struct {
	ID       int
	Vertices [4]Vec3i
}

// BuildDisphenoids returns all 48 disphenoids of Escher's solid.
func BuildDisphenoids() []Flag {
	var cube []Vec3i
	for _, x := range []int{-1, 1} {
		for _, y := range []int{-1, 1} {
			for _, z := range []int{-1, 1} {
				cube = append(cube, Vec3i{x, y, z})
			}
		}
	}
	octa := []Vec3i{{2, 0, 0}, {-2, 0, 0}, {0, 2, 0}, {0, -2, 0}, {0, 0, 2}, {0, 0, -2}}
	center := Vec3i{}

	var cells []Flag
	for a := 0; a < len(octa); a++ {
		for b := a + 1; b < len(octa); b++ {
			o1, o2 := octa[a], octa[b]
			if o1.Dist2(o2) != 8 { // perpendicular tips span a rhombic face
				continue
			}
			apex := o1.Add(o2)
			var short []Vec3i // the rhombus's short diagonal: cube corners next to both tips
			for _, c := range cube {
				if c.Dist2(o1) == 3 && c.Dist2(o2) == 3 {
					short = append(short, c)
				}
			}
			for _, top := range []Vec3i{center, apex} {
				for _, tip := range []Vec3i{o1, o2} {
					cells = append(cells, Flag{ID: len(cells), Vertices: [4]Vec3i{top, short[0], short[1], tip}})
				}
			}
		}
	}
	return cells
}

func sharedCount(a, b Flag) int {
	n := 0
	for _, u := range a.Vertices {
		for _, v := range b.Vertices {
			if u == v {
				n++
			}
		}
	}
	return n
}

// BuildFlags 2-colors the disphenoids by face adjacency and returns the color
// class containing the first one, renumbered 0..23. A symmetry of the solid
// (e.g. swapping y and z) exchanges the two classes, so the choice is arbitrary.
func BuildFlags() []Flag {
	all := BuildDisphenoids()
	color := make([]int, len(all))
	for i := range color {
		color[i] = -1
	}
	color[0] = 0
	queue := []int{0}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for j := range all {
			if j != i && color[j] < 0 && sharedCount(all[i], all[j]) == 3 {
				color[j] = 1 - color[i]
				queue = append(queue, j)
			}
		}
	}
	var flags []Flag
	for i, c := range all {
		if color[i] == 0 {
			c.ID = len(flags)
			flags = append(flags, c)
		}
	}
	return flags
}

// FlagGraph is the vertex/edge structure the flag path walks on.
type FlagGraph struct {
	Flags     []Flag
	Vertices  []Vec3i
	index     map[Vec3i]int
	adj       [][]int
	edgeFlags map[[2]int][]int // vertex pair (low, high) -> flags containing that edge
}

func edgeKey(a, b int) [2]int {
	if a > b {
		a, b = b, a
	}
	return [2]int{a, b}
}

func NewFlagGraph(flags []Flag) *FlagGraph {
	g := &FlagGraph{Flags: flags, index: map[Vec3i]int{}, edgeFlags: map[[2]int][]int{}}
	for _, f := range flags {
		for _, v := range f.Vertices {
			if _, ok := g.index[v]; !ok {
				g.index[v] = len(g.Vertices)
				g.Vertices = append(g.Vertices, v)
			}
		}
	}
	g.adj = make([][]int, len(g.Vertices))
	for _, f := range flags {
		for i := 0; i < 4; i++ {
			for j := i + 1; j < 4; j++ {
				a, b := g.index[f.Vertices[i]], g.index[f.Vertices[j]]
				k := edgeKey(a, b)
				if len(g.edgeFlags[k]) == 0 {
					g.adj[a] = append(g.adj[a], b)
					g.adj[b] = append(g.adj[b], a)
				}
				g.edgeFlags[k] = append(g.edgeFlags[k], f.ID)
			}
		}
	}
	for _, n := range g.adj {
		sort.Ints(n)
	}
	return g
}

type FlagPath struct {
	Vertices    []Vec3i // 25 vertices, start to end
	EdgeFlags   []int   // which flag contributes each of the 24 edges
	Translation Vec3i   // end - start, a tiling vector
}

// SingleFlagVertices returns the vertices that lie in exactly one flag. A path
// can't pass through such a vertex: both edges at it would come from the same
// flag, which may contribute only one edge. So each one must be an endpoint or
// be skipped.
func (g *FlagGraph) SingleFlagVertices() []int {
	count := make([]int, len(g.Vertices))
	for _, f := range g.Flags {
		for _, v := range f.Vertices {
			count[g.index[v]]++
		}
	}
	var out []int
	for v, c := range count {
		if c == 1 {
			out = append(out, v)
		}
	}
	return out
}

// Obstruction returns a reason no flag path can exist, or "" if the counting
// argument doesn't rule it out. A path has len(Flags)+1 distinct vertices, so
// at most len(Vertices)-len(Flags)-1 are skipped, plus 2 endpoints.
func (g *FlagGraph) Obstruction() string {
	single := len(g.SingleFlagVertices())
	slack := len(g.Vertices) - len(g.Flags) - 1
	if slack < 0 {
		return fmt.Sprintf("a %d-edge path needs %d distinct vertices but there are only %d",
			len(g.Flags), len(g.Flags)+1, len(g.Vertices))
	}
	if single > slack+2 {
		return fmt.Sprintf("%d vertices lie in only one flag, so each must be an endpoint or skipped, "+
			"but the path has 2 endpoints and can skip only %d of the %d vertices",
			single, slack, len(g.Vertices))
	}
	return ""
}

// SolveFlags tries every start/end pair related by a tiling vector, in a fixed
// order, and returns the first valid flag path found. If none exists it
// returns nil and, when known, the reason.
func SolveFlags(g *FlagGraph) (*FlagPath, string) {
	if reason := g.Obstruction(); reason != "" {
		return nil, reason
	}
	for s := range g.Vertices {
		for e := range g.Vertices {
			t := g.Vertices[e].Sub(g.Vertices[s])
			if !t.IsTilingVector() {
				continue
			}
			if p := g.SolveFlagsBetween(s, e); p != nil {
				return p, ""
			}
		}
	}
	return nil, "exhaustive search found none"
}

func (g *FlagGraph) SolveFlagsBetween(start, end int) *FlagPath {
	fs := &flagSearch{
		g:      g,
		end:    end,
		owner:  make([]int, len(g.Flags)),
		path:   []int{start},
		single: map[int]bool{},
	}
	for _, v := range g.SingleFlagVertices() {
		fs.single[v] = true
	}
	for i := range fs.owner {
		fs.owner[i] = -1
	}
	fs.visited = 1 << uint(start)
	if !fs.dfs() {
		return nil
	}
	res := &FlagPath{
		EdgeFlags:   make([]int, len(fs.edges)),
		Translation: g.Vertices[end].Sub(g.Vertices[start]),
	}
	for _, v := range fs.path {
		res.Vertices = append(res.Vertices, g.Vertices[v])
	}
	for f, e := range fs.owner {
		res.EdgeFlags[e] = f
	}
	return res
}

type flagSearch struct {
	g       *FlagGraph
	end     int
	path    []int    // vertex indices
	edges   [][2]int // edge keys, one per step
	owner   []int    // flag -> index into edges, or -1
	visited uint32
	single  map[int]bool // vertices in only one flag: never pass through them
}

func (fs *flagSearch) dfs() bool {
	nFlags := len(fs.g.Flags)
	cur := fs.path[len(fs.path)-1]
	if len(fs.edges) == nFlags {
		return cur == fs.end && fs.copiesOnlyTouchAtJoint()
	}
	if !fs.canStillFinish(cur) {
		return false
	}
	for _, next := range fs.g.adj[cur] {
		if fs.visited&(1<<uint(next)) != 0 {
			continue
		}
		if next == fs.end && len(fs.edges) != nFlags-1 {
			continue // only arrive at the end on the last step
		}
		if fs.single[next] && next != fs.end {
			continue // see SingleFlagVertices
		}
		saved := append([]int(nil), fs.owner...)
		fs.edges = append(fs.edges, edgeKey(cur, next))
		if fs.assign(len(fs.edges)-1, make([]bool, nFlags)) {
			fs.path = append(fs.path, next)
			fs.visited |= 1 << uint(next)
			if fs.dfs() {
				return true
			}
			fs.visited &^= 1 << uint(next)
			fs.path = fs.path[:len(fs.path)-1]
		}
		fs.edges = fs.edges[:len(fs.edges)-1]
		copy(fs.owner, saved)
	}
	return false
}

// assign finds a flag for edge i, re-assigning earlier edges along an
// augmenting path if needed (Kuhn's bipartite matching step).
func (fs *flagSearch) assign(i int, seen []bool) bool {
	for _, f := range fs.g.edgeFlags[fs.edges[i]] {
		if seen[f] {
			continue
		}
		seen[f] = true
		if fs.owner[f] < 0 || fs.assign(fs.owner[f], seen) {
			fs.owner[f] = i
			return true
		}
	}
	return false
}

// canStillFinish prunes when the end or enough unvisited vertices are no
// longer reachable, or when some unused flag has no edge left to contribute.
func (fs *flagSearch) canStillFinish(cur int) bool {
	remaining := len(fs.g.Flags) - len(fs.edges)
	seen := fs.visited
	queue := []int{cur}
	reached, endReached := 0, false
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, m := range fs.g.adj[n] {
			if seen&(1<<uint(m)) != 0 {
				continue
			}
			seen |= 1 << uint(m)
			reached++
			endReached = endReached || m == fs.end
			queue = append(queue, m)
		}
	}
	if !endReached || reached < remaining {
		return false
	}

	return fs.allFlagsStillMatchable(cur)
}

// allFlagsStillMatchable is a necessary condition for finishing: every flag
// must be matchable to a distinct edge that is either already on the path or
// could still be added (both endpoints unvisited, or one of them the current
// vertex). Edge ownership can be reshuffled later, so checking each unused flag
// on its own is not enough (and would wrongly prune).
func (fs *flagSearch) allFlagsStillMatchable(cur int) bool {
	onPath := make(map[[2]int]bool, len(fs.edges))
	for _, e := range fs.edges {
		onPath[e] = true
	}
	usable := func(v int) bool { return v == cur || fs.visited&(1<<uint(v)) == 0 }
	available := func(e [2]int) bool {
		return onPath[e] || (usable(e[0]) && usable(e[1]) && !(e[0] == cur && e[1] == cur))
	}

	candidates := make([][][2]int, len(fs.g.Flags))
	for f, flag := range fs.g.Flags {
		vs := flag.Vertices
		for i := 0; i < 4; i++ {
			for j := i + 1; j < 4; j++ {
				e := edgeKey(fs.g.index[vs[i]], fs.g.index[vs[j]])
				if available(e) {
					candidates[f] = append(candidates[f], e)
				}
			}
		}
		if len(candidates[f]) == 0 {
			return false
		}
	}

	edgeOwner := map[[2]int]int{}
	var try func(f int, seen map[[2]int]bool) bool
	try = func(f int, seen map[[2]int]bool) bool {
		for _, e := range candidates[f] {
			if seen[e] {
				continue
			}
			seen[e] = true
			if o, taken := edgeOwner[e]; !taken || try(o, seen) {
				edgeOwner[e] = f
				return true
			}
		}
		return false
	}
	for f := range fs.g.Flags {
		if !try(f, map[[2]int]bool{}) {
			return false
		}
	}
	return true
}

// copiesOnlyTouchAtJoint checks that the path and its copy in the next solid
// (shifted by T) share no vertex except end == start + T.
func (fs *flagSearch) copiesOnlyTouchAtJoint() bool {
	t := fs.g.Vertices[fs.end].Sub(fs.g.Vertices[fs.path[0]])
	for _, v := range fs.path {
		shifted, ok := fs.g.index[fs.g.Vertices[v].Add(t)]
		if !ok || shifted == fs.end {
			continue
		}
		if fs.visited&(1<<uint(shifted)) != 0 {
			return false
		}
	}
	return true
}

// BuildDisphenoidCells returns all 48 disphenoids as face-path cells with their
// surface faces filled in and adjacency built. The 24 core cells (touching the
// body center) have no surface faces; each of the 24 apex cells has two.
func BuildDisphenoidCells() []Tetrahedron {
	all := BuildDisphenoids()
	cells := make([]Tetrahedron, len(all))
	for i, d := range all {
		cells[i] = Tetrahedron{ID: i, Exterior: [][3]tetra3d.Vector3{}}
		for j, v := range d.Vertices {
			cells[i].Vertices[j] = v.Vector3()
		}
	}
	BuildAdjacency(cells)
	for i := range cells {
		v := cells[i].Vertices
		for skip := 0; skip < 4; skip++ {
			var face [3]tetra3d.Vector3
			k := 0
			for j := 0; j < 4; j++ {
				if j != skip {
					face[k] = v[j]
					k++
				}
			}
			shared := false
			for _, n := range cells[i].Neighbors {
				if faceInCell(face, cells[n]) {
					shared = true
					break
				}
			}
			if !shared {
				cells[i].Exterior = append(cells[i].Exterior, face)
			}
		}
	}
	return cells
}

func faceInCell(face [3]tetra3d.Vector3, t Tetrahedron) bool {
	for _, f := range face {
		found := false
		for _, v := range t.Vertices {
			if f.DistanceTo(v) < epsilon {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// IsCore reports whether a disphenoid cell touches the body center.
func IsCore(t Tetrahedron) bool {
	for _, v := range t.Vertices {
		if v == (tetra3d.Vector3{}) {
			return true
		}
	}
	return false
}

// ClosestApproachToCenter is the polyline's smallest distance to the origin.
func ClosestApproachToCenter(pts []tetra3d.Vector3) float64 {
	best := math.Inf(1)
	for i := 0; i+1 < len(pts); i++ {
		a, b := toVec3(pts[i]), toVec3(pts[i+1])
		d := b.sub(a)
		t := math.Max(0, math.Min(1, -a.dot(d)/d.dot(d)))
		best = math.Min(best, a.add(d.scale(t)).length())
	}
	return best
}
