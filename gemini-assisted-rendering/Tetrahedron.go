package main

import (
	"fmt"
	"math"
	"sort"

	"github.com/solarlune/tetra3d"
)

// https://www.researchgate.net/publication/236966236_New_Gosper_Space_Filling_Curves

// Escher's solid (the stellated rhombic dodecahedron) decomposes into 48
// congruent tetrahedra that meet at the body center (see BuildTetrahedra).

// To find your path, you need to define the Adjacency Graph of these tetrahedra:

// Two tetrahedra are "neighbors" if they share a triangular face.

// Your path must enter one tetrahedron, visit all 48 exactly once, and exit through a face that aligns with the "entry" face of the next translated solid in the honeycomb.

// Find a Hamiltonian Path through the 48-node adjacency graph.

// Start Node: A tetrahedron with a face on the "outside" of the solid (every cell has exactly one).

// End Node: A tetrahedron with a face on the "opposite" side of the solid that maps to the next cell.

// GenerateHexPath walks a straight diagonal through the BCC lattice and exports it as sticks.
func GenerateHexPath(steps int, filename string) error {
	var points []tetra3d.Vector3
	var connections [][2]int

	curr := HexCell{0, 0, 0}

	for i := 0; i < steps; i++ {
		// 1. Calculate World Position
		p := curr.ToWorld(1.0)
		points = append(points, p)

		if i > 0 {
			connections = append(connections, [2]int{i - 1, i})
		}

		// 2. Move to a neighbor in the BCC lattice
		// Neighbors in this tiling are typically (±1, ±1, ±1)
		// which moves from one "cell center" to another
		curr.Q += 1
		curr.R += 1
		curr.S += 1
	}

	return SaveToGLB(points, connections, filename)
}

type PathResult struct {
	Order       []int
	Translation tetra3d.Vector3 // lattice vector from this solid to the next one in the chain
	Mirror      *Symmetry       // nil for a pure translation; otherwise the next solid holds this mirror image of the curve
	EntryFace   [3]tetra3d.Vector3
	ExitFace    [3]tetra3d.Vector3
}

// Symmetry is an element of the octahedral group: v -> (Sign[i] * v[Perm[i]])_i.
// These are exactly the symmetries of Escher's solid that fix the body center.
type Symmetry struct {
	Perm [3]int
	Sign [3]float32
}

func (s Symmetry) Apply(v tetra3d.Vector3) tetra3d.Vector3 {
	c := [3]float32{v.X, v.Y, v.Z}
	return tetra3d.Vector3{X: s.Sign[0] * c[s.Perm[0]], Y: s.Sign[1] * c[s.Perm[1]], Z: s.Sign[2] * c[s.Perm[2]]}
}

// Improper reports whether s reverses handedness (a reflection, the point
// inversion, or a rotary reflection).
func (s Symmetry) Improper() bool {
	// parity of the permutation times the product of signs
	parity := float32(1)
	p := s.Perm
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 3; j++ {
			if p[i] > p[j] {
				parity = -parity
			}
		}
	}
	return parity*s.Sign[0]*s.Sign[1]*s.Sign[2] < 0
}

func (s Symmetry) String() string {
	axes := "xyz"
	out := "("
	for i := 0; i < 3; i++ {
		if i > 0 {
			out += ", "
		}
		if s.Sign[i] < 0 {
			out += "-"
		}
		out += string(axes[s.Perm[i]])
	}
	return out + ")"
}

// MirrorSymmetries returns the 24 handedness-reversing symmetries of the solid.
func MirrorSymmetries() []Symmetry {
	var out []Symmetry
	perms := [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	for _, p := range perms {
		for mask := 0; mask < 8; mask++ {
			s := Symmetry{Perm: p, Sign: [3]float32{1, 1, 1}}
			for i := 0; i < 3; i++ {
				if mask&(1<<i) != 0 {
					s.Sign[i] = -1
				}
			}
			if s.Improper() {
				out = append(out, s)
			}
		}
	}
	return out
}

// BuildStringPath converts a tetra sequence into the curve's polyline:
// the entry face centroid, then every shared face centroid, then the exit face centroid.
func BuildStringPath(sequence []int, tetras []Tetrahedron) []tetra3d.Vector3 {
	if len(sequence) == 0 {
		return nil
	}
	return buildFacePath(sequence, tetras, tetras[sequence[0]].ExteriorFace(), tetras[sequence[len(sequence)-1]].ExteriorFace())
}

// BuildPathFromResult is BuildStringPath using the entry and exit faces the
// solver chose (needed when a cell has more than one exterior face).
func BuildPathFromResult(res *PathResult, tetras []Tetrahedron) []tetra3d.Vector3 {
	return buildFacePath(res.Order, tetras, res.EntryFace, res.ExitFace)
}

func buildFacePath(sequence []int, tetras []Tetrahedron, entry, exit [3]tetra3d.Vector3) []tetra3d.Vector3 {
	path := []tetra3d.Vector3{centroid(entry)}

	for i := 0; i < len(sequence)-1; i++ {
		// Find the SHARED face between these two tetrahedra
		path = append(path, findSharedFaceCentroid(tetras[sequence[i]], tetras[sequence[i+1]]))
	}

	// Add the final exit face centroid to complete the curve
	return append(path, centroid(exit))
}

func findSharedFaceCentroid(t1, t2 Tetrahedron) tetra3d.Vector3 {
	common := sharedVertices(t1, t2)
	if len(common) == 3 {
		return centroid([3]tetra3d.Vector3{common[0], common[1], common[2]})
	}
	panic(fmt.Sprintf("tetras %d and %d do not share a face", t1.ID, t2.ID))
}

// Solve searches for a Hamiltonian path through all cells that enters through
// start's exterior face and exits through a face that is a lattice translation
// of it. The octahedral symmetry group (order 48) acts transitively on the
// cells, so any start cell is as good as any other.
//
// With mirror set, the next solid in the chain holds a mirror image of the
// curve instead of a translated copy: the exit face must equal σ(entry face)+T
// for some handedness-reversing symmetry σ and tiling vector T. Applying the
// same σ again restores the original, so solids alternate between the curve
// and its mirror image.
func Solve(tetras []Tetrahedron, start int, mirror bool) *PathResult {
	return SolveFrom(tetras, start, tetras[start].ExteriorFaces()[0], mirror)
}

// SolveFrom is Solve with an explicit entry face, for cells with several
// exterior faces. Any exterior face of a cell may serve as the exit.
func SolveFrom(tetras []Tetrahedron, start int, entry [3]tetra3d.Vector3, mirror bool) *PathResult {
	s := &solver{
		tetras:      tetras,
		entry:       entry,
		exitVectors: make([]tetra3d.Vector3, len(tetras)),
		exitMirrors: make([]*Symmetry, len(tetras)),
		exitFaces:   make([][3]tetra3d.Vector3, len(tetras)),
		exitOK:      make([]bool, len(tetras)),
	}
	for id := range tetras {
		for _, face := range tetras[id].ExteriorFaces() {
			var ok bool
			if mirror {
				s.exitMirrors[id], s.exitVectors[id], ok = faceMirrorTranslation(face, entry)
			} else {
				s.exitVectors[id], ok = faceTranslation(face, entry)
			}
			if ok {
				s.exitOK[id], s.exitFaces[id] = true, face
				break
			}
		}
	}
	return s.findGosperPath(start, 0, make([]int, 0, len(tetras)))
}

type solver struct {
	tetras      []Tetrahedron
	entry       [3]tetra3d.Vector3
	exitFaces   [][3]tetra3d.Vector3 // per cell: the exterior face it would exit through
	exitVectors []tetra3d.Vector3    // per cell: translation taking the entry face to its exterior face
	exitMirrors []*Symmetry          // per cell: mirror applied before the translation (nil if none)
	exitOK      []bool               // per cell: whether that translation is a tiling vector
	nodesTried  int
}

func (s *solver) findGosperPath(current int, visited uint64, path []int) *PathResult {
	s.nodesTried++
	visited |= 1 << uint(current)
	path = append(path, current)

	// BASE CASE: All 48 visited
	if len(path) == len(s.tetras) {
		if s.exitOK[current] {
			return &PathResult{
				Order:       append([]int(nil), path...),
				Translation: s.exitVectors[current],
				Mirror:      s.exitMirrors[current],
				EntryFace:   s.entry,
				ExitFace:    s.exitFaces[current],
			}
		}
		return nil // Dead end: visited all, but can't exit to the next cell
	}

	if !s.canStillFinish(current, visited, len(s.tetras)-len(path)) {
		return nil
	}

	// OPTIMIZATION: Sort neighbors by Warnsdorff's Rule
	// (Move to the "most constrained" neighbor first)
	for _, next := range s.getSortedNeighbors(current, visited) {
		if res := s.findGosperPath(next, visited, path); res != nil {
			return res
		}
	}

	return nil
}

// canStillFinish prunes branches where the unvisited cells are no longer all
// reachable from current, or where no valid exit cell remains among them.
func (s *solver) canStillFinish(current int, visited uint64, remaining int) bool {
	seen := visited
	queue := []int{current}
	reached, exitReachable := 0, false
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, m := range s.tetras[n].Neighbors {
			if seen&(1<<uint(m)) != 0 {
				continue
			}
			seen |= 1 << uint(m)
			reached++
			exitReachable = exitReachable || s.exitOK[m]
			queue = append(queue, m)
		}
	}
	return reached == remaining && exitReachable
}

// Helper to calculate "degree" of neighbors for Warnsdorff's Rule:
//
//	Always move to the neighbor that has the fewest unvisited neighbors.
//
// Returns a fresh slice of unvisited neighbors so the shared adjacency lists
// are never reordered mid-recursion.
func (s *solver) getSortedNeighbors(current int, visited uint64) []int {
	var nList []int
	for _, n := range s.tetras[current].Neighbors {
		if visited&(1<<uint(n)) == 0 {
			nList = append(nList, n)
		}
	}

	sort.SliceStable(nList, func(i, j int) bool {
		return s.countUnvisited(nList[i], visited) < s.countUnvisited(nList[j], visited)
	})

	return nList
}

func (s *solver) countUnvisited(id int, visited uint64) int {
	count := 0
	for _, n := range s.tetras[id].Neighbors {
		if visited&(1<<uint(n)) == 0 {
			count++
		}
	}
	return count
}

// For the path to be "space-filling" and "tileable," the exit face of the 48th tetrahedron must satisfy:
// It must be a surface face- It points outside.
// It must map to the entry face of the next cell. If Entry Face is at relative position E, & the honeycomb tiles
//
//	along a translation vector T, Exit Face must be at E+T.
//
// exitTranslation returns T = exit centroid - entry centroid, and whether the
// exit face is exactly the entry face translated by a nonzero tiling vector T.
func exitTranslation(last, first Tetrahedron) (tetra3d.Vector3, bool) {
	// The exterior face (the one without the origin {0,0,0}) is always vertices[1], [2], and [3]
	return faceTranslation(last.ExteriorFace(), first.ExteriorFace())
}

// exitMirrorTranslation is exitTranslation for a mirrored next solid: it looks
// for a handedness-reversing symmetry σ with exit face = σ(entry face) + T.
func exitMirrorTranslation(last, first Tetrahedron) (*Symmetry, tetra3d.Vector3, bool) {
	return faceMirrorTranslation(last.ExteriorFace(), first.ExteriorFace())
}

func faceMirrorTranslation(exit, entry [3]tetra3d.Vector3) (*Symmetry, tetra3d.Vector3, bool) {
	for _, sym := range MirrorSymmetries() {
		mirrored := [3]tetra3d.Vector3{sym.Apply(entry[0]), sym.Apply(entry[1]), sym.Apply(entry[2])}
		if t, ok := faceTranslation(exit, mirrored); ok {
			sym := sym
			return &sym, t, true
		}
	}
	return nil, tetra3d.Vector3{}, false
}

// faceTranslation reports whether exitFace is exactly entryFace shifted by a
// nonzero tiling vector, and returns that vector.
func faceTranslation(exitFace, entryFace [3]tetra3d.Vector3) (tetra3d.Vector3, bool) {
	// checking for tilability via translation:
	// Does (ExitPos - EntryPos) equal a valid BCC Lattice Vector?
	translation := centroid(exitFace).Sub(centroid(entryFace))
	if !isValidTilingVector(translation) {
		return translation, false
	}

	// Centroids matching is not enough: every exit vertex must be an entry vertex shifted by T.
	for _, v := range exitFace {
		found := false
		for _, w := range entryFace {
			if v.DistanceTo(w.Add(translation)) < epsilon {
				found = true
				break
			}
		}
		if !found {
			return translation, false
		}
	}
	return translation, true
}

// isValidTilingVector reports whether v is a nonzero vector of the lattice that
// Escher's solid tiles by in these coordinates: the body-centered cubic lattice
// generated by (4,0,0), (0,4,0), (2,2,2), i.e. 4Z^3 ∪ (4Z^3 + (2,2,2)).
// (Verified numerically: translates by this lattice cover space with no gaps or overlaps.)
func isValidTilingVector(v tetra3d.Vector3) bool {
	var halves [3]int
	for i, c := range []float32{v.X, v.Y, v.Z} {
		h := float64(c) / 2
		r := math.Round(h)
		if math.Abs(h-r) > epsilon {
			return false // component is not an even integer
		}
		halves[i] = int(r)
	}
	if halves == [3]int{} {
		return false // zero translation: the exit would be the entry face itself
	}
	// All halves even (a 4Z^3 point) or all odd (a body-center point).
	p := halves[0] & 1
	return halves[1]&1 == p && halves[2]&1 == p
}

// Entry Face: A triangle on the surface of Solid A.
// Exit Face: A triangle on the surface of Solid A that is exactly one Lattice Vector away from the Entry Face.

// Because the Escher Solid tiles space in a Body-Centered Cubic (BCC) honeycomb, your "Translation Vector" will
// be of the form (±4,0,0) or (±2,±2,±2) in this coordinate system.
