package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

// Digit tiles ("islands"), the shapes behind Gosper-style curves.
//
// Given a lattice L, an integer matrix A (in lattice coordinates) that expands
// space, and a digit set D with one lattice point from each class of L modulo
// A·L, there is a unique compact set X with X = A⁻¹(X + D): X is |D| copies of
// itself, each shrunk by A and shifted by a digit. With the triangular lattice,
// A = multiplication by 3+ω and D = the center plus six neighbors, X is the
// Gosper island. See GOSPER_ISLAND_PLAN.md at the repo root.
//
// Everything that decides the island's properties is computed exactly from the
// "neighbor graph": the nonzero lattice vectors l whose shifted copy X+l
// touches X. X∩(X+l) is a union of shrunk copies of X∩(X+l') over the edges
// l -> l' = A·l + d' - d, so
//   - the copies X+l (l in L) fill space without overlap iff the graph's
//     growth rate ρ is below |det A| (otherwise the overlaps have volume);
//   - the boundary's fractal dimension is n·ln ρ / ln|det A|;
//   - X is connected iff its |D| pieces are linked by touching (piece d
//     touches piece d' iff d'-d is a neighbor).

// DigitTile is one candidate island.
type DigitTile struct {
	Name  string
	Basis [][]float64 // Basis[j] is lattice basis vector j in Cartesian coordinates
	A     [][]int     // the expanding map, in lattice coordinates
	D     [][]int     // digits, in lattice coordinates
	Sym   [][][]int   // the lattice's point group, in lattice coordinates
	// Gauge describes the starting shape F = {x : Gauge(x) <= 1} (the hexagon,
	// Escher's solid, ...), a fundamental domain of the lattice centered at 0.
	Gauge func(x []float64) float64

	n          int
	det        int
	adj        [][]int
	bm, bmInv  [][]float64 // basis matrix (columns = basis vectors) and inverse
	ac, acInv  [][]float64 // A in Cartesian coordinates, and inverse
	scale      float64
	neighbors  [][]int
	nbIndex    map[string]int
	rho        float64
	neighborOK bool
}

// Init validates the tile and precomputes what the analysis needs.
func (t *DigitTile) Init() error {
	t.n = len(t.Basis)
	t.det = detInt(t.A)
	if t.det == 0 {
		return fmt.Errorf("%s: A is singular", t.Name)
	}
	if abs(float64(t.det)) != float64(len(t.D)) {
		return fmt.Errorf("%s: |det A| = %d but there are %d digits", t.Name, iabs(t.det), len(t.D))
	}
	t.adj = adjugate(t.A)
	t.bm = make([][]float64, t.n)
	for i := range t.bm {
		t.bm[i] = make([]float64, t.n)
		for j := 0; j < t.n; j++ {
			t.bm[i][j] = t.Basis[j][i]
		}
	}
	t.bmInv = invert(t.bm)
	t.ac = matMulF(matMulF(t.bm, intToF(t.A)), t.bmInv)
	t.acInv = invert(t.ac)
	t.scale = math.Pow(abs(float64(t.det)), 1/float64(t.n))
	for i := range t.D {
		for j := i + 1; j < len(t.D); j++ {
			if t.inAL(subI(t.D[i], t.D[j])) {
				return fmt.Errorf("%s: digits %v and %v are in the same class", t.Name, t.D[i], t.D[j])
			}
		}
	}
	return nil
}

// inAL reports whether l is in A·L.
func (t *DigitTile) inAL(l []int) bool {
	for _, w := range matVecI(t.adj, l) {
		if w%t.det != 0 {
			return false
		}
	}
	return true
}

// digitOf returns the index of the digit in l's class.
func (t *DigitTile) digitOf(l []int) int {
	for i, d := range t.D {
		if t.inAL(subI(l, d)) {
			return i
		}
	}
	panic("digit set is not a complete set of classes")
}

// divA returns A⁻¹·l for l in A·L.
func (t *DigitTile) divA(l []int) []int {
	w := matVecI(t.adj, l)
	for i := range w {
		w[i] /= t.det
	}
	return w
}

func (t *DigitTile) cart(l []int) []float64 {
	out := make([]float64, t.n)
	for j, c := range l {
		for i := 0; i < t.n; i++ {
			out[i] += float64(c) * t.Basis[j][i]
		}
	}
	return out
}

func keyI(l []int) string { return fmt.Sprint(l) }

// computeNeighbors builds the neighbor graph and its growth rate ρ.
func (t *DigitTile) computeNeighbors() {
	if t.neighborOK {
		return
	}
	t.neighborOK = true
	maxD := 0.0
	for _, d := range t.D {
		maxD = math.Max(maxD, normF(t.cart(d)))
	}
	r := 2*maxD/(t.scale-1) + 1e-9 // X lies within maxD/(scale-1) of the origin
	k := int(math.Ceil(r*opNorm(t.bmInv))) + 1
	var cands [][]int
	var rec func(prefix []int)
	rec = func(prefix []int) {
		if len(prefix) == t.n {
			l := append([]int(nil), prefix...)
			if normF(t.cart(l)) <= r && !isZero(l) {
				cands = append(cands, l)
			}
			return
		}
		for c := -k; c <= k; c++ {
			rec(append(prefix, c))
		}
	}
	rec(nil)
	set := map[string]bool{}
	for _, l := range cands {
		set[keyI(l)] = true
	}
	// keep only vectors with a successor in the set (greatest fixed point)
	for changed := true; changed; {
		changed = false
		for _, l := range cands {
			if !set[keyI(l)] {
				continue
			}
			al := matVecI(t.A, l)
			ok := false
			for _, d := range t.D {
				for _, d2 := range t.D {
					if set[keyI(addI(al, subI(d2, d)))] {
						ok = true
						break
					}
				}
				if ok {
					break
				}
			}
			if !ok {
				delete(set, keyI(l))
				changed = true
			}
		}
	}
	t.nbIndex = map[string]int{}
	for _, l := range cands {
		if set[keyI(l)] {
			t.nbIndex[keyI(l)] = len(t.neighbors)
			t.neighbors = append(t.neighbors, l)
		}
	}
	// growth rate: spectral radius of the edge-count matrix (power iteration
	// on M + I, which avoids oscillation on periodic graphs)
	m := len(t.neighbors)
	if m == 0 {
		t.rho = 0
		return
	}
	// weighted successors (edge multiplicities merged)
	type wedge struct {
		j int
		w float64
	}
	edges := make([][]wedge, m)
	for i, l := range t.neighbors {
		al := matVecI(t.A, l)
		count := map[int]float64{}
		for _, d := range t.D {
			for _, d2 := range t.D {
				if j, ok := t.nbIndex[keyI(addI(al, subI(d2, d)))]; ok {
					count[j]++
				}
			}
		}
		for j, w := range count {
			edges[i] = append(edges[i], wedge{j, w})
		}
	}
	v := make([]float64, m)
	for i := range v {
		v[i] = 1
	}
	lambda, prev := 0.0, -1.0
	for it := 0; it < 20000; it++ {
		w := append([]float64(nil), v...)
		for i := range v {
			for _, e := range edges[i] {
				w[i] += e.w * v[e.j]
			}
		}
		s := 0.0
		for _, x := range w {
			s = math.Max(s, x)
		}
		for i := range w {
			w[i] /= s
		}
		v, lambda = w, s
		if it > 50 && math.Abs(lambda-prev) < 1e-13 {
			break
		}
		prev = lambda
	}
	t.rho = lambda - 1
}

// Neighbors returns the lattice vectors l with X ∩ (X+l) nonempty.
func (t *DigitTile) Neighbors() [][]int {
	t.computeNeighbors()
	return t.neighbors
}

// Rho is the growth rate of the neighbor graph.
func (t *DigitTile) Rho() float64 {
	t.computeNeighbors()
	return t.rho
}

// Tiles reports whether lattice-shifted copies fill space without overlap.
func (t *DigitTile) Tiles() bool {
	return t.Rho() < abs(float64(t.det))-1e-6
}

// BoundaryDim is the fractal dimension of the island's boundary.
func (t *DigitTile) BoundaryDim() float64 {
	return float64(t.n) * math.Log(t.Rho()) / math.Log(abs(float64(t.det)))
}

// Connected reports whether the |D| pieces of the island form one piece.
func (t *DigitTile) Connected() bool {
	t.computeNeighbors()
	seen := map[int]bool{0: true}
	queue := []int{0}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for j := range t.D {
			if !seen[j] {
				if _, ok := t.nbIndex[keyI(subI(t.D[j], t.D[i]))]; ok {
					seen[j] = true
					queue = append(queue, j)
				}
			}
		}
	}
	return len(seen) == len(t.D)
}

// Symmetries returns the lattice symmetries g with gA = Ag and g(D) = D,
// each of which maps the island onto itself.
func (t *DigitTile) Symmetries() [][][]int {
	dset := map[string]bool{}
	for _, d := range t.D {
		dset[keyI(d)] = true
	}
	var out [][][]int
	for _, g := range t.Sym {
		if fmt.Sprint(matMulI(g, t.A)) != fmt.Sprint(matMulI(t.A, g)) {
			continue
		}
		ok := true
		for _, d := range t.D {
			if !dset[keyI(matVecI(g, d))] {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, g)
		}
	}
	return out
}

// Points returns the level-k approximation's cell centers in Cartesian
// coordinates, A⁻ᵏ(D + A·D + … + A^(k-1)·D), with each point's top-level
// piece (which of the |D| sub-islands it belongs to).
func (t *DigitTile) Points(k int) ([][]float64, []int) {
	lat := make([][]int, len(t.D))
	top := make([]int, len(t.D))
	for i, d := range t.D {
		lat[i], top[i] = d, i
	}
	for step := 1; step < k; step++ {
		var nl [][]int
		var nt []int
		for i, x := range lat {
			ax := matVecI(t.A, x)
			for _, d := range t.D {
				nl = append(nl, addI(ax, d))
				nt = append(nt, top[i])
			}
		}
		lat, top = nl, nt
	}
	pts := make([][]float64, len(lat))
	for i, l := range lat {
		p := t.cart(l)
		for s := 0; s < k; s++ {
			p = matVecF(t.acInv, p)
		}
		pts[i] = p
	}
	return pts, top
}

// cellOf returns the lattice point l with y in F + l.
func (t *DigitTile) cellOf(y []float64) []int {
	x := matVecF(t.bmInv, y)
	base := make([]int, t.n)
	for i := range x {
		base[i] = int(math.Round(x[i]))
	}
	var best []int
	bestG := math.Inf(1)
	var rec func(i int, cur []int)
	rec = func(i int, cur []int) {
		if i == t.n {
			l := addI(base, cur)
			c := t.cart(l)
			g := t.Gauge(subF(y, c))
			if g < bestG {
				bestG, best = g, l
			}
			return
		}
		for o := -2; o <= 2; o++ {
			rec(i+1, append(cur, o))
		}
	}
	rec(0, nil)
	return best
}

// InApprox reports whether p lies in the level-k approximation A⁻ᵏ(F + D_k).
func (t *DigitTile) InApprox(p []float64, k int) bool {
	y := append([]float64(nil), p...)
	for s := 0; s < k; s++ {
		y = matVecF(t.ac, y)
	}
	l := t.cellOf(y)
	for s := 0; s < k; s++ {
		i := t.digitOf(l)
		l = t.divA(subI(l, t.D[i]))
	}
	return isZero(l)
}

// StartOverlap is the fraction of the starting shape F covered by the
// level-k approximation (1 = identical; same volume either way).
func (t *DigitTile) StartOverlap(k, samples int, seed int64) float64 {
	rng := rand.New(rand.NewSource(seed))
	ext := 0.0
	for _, b := range t.Basis {
		ext += normF(b)
	}
	in, total := 0, 0
	for total < samples {
		p := make([]float64, t.n)
		for i := range p {
			p[i] = (rng.Float64()*2 - 1) * ext
		}
		if t.Gauge(p) > 1 {
			continue
		}
		total++
		if t.InApprox(p, k) {
			in++
		}
	}
	return float64(in) / float64(total)
}

// IslandReport summarizes a candidate.
type IslandReport struct {
	Name          string
	Tiles         bool
	Rho, Dim      float64
	Connected     bool
	Symmetries    int
	StartOverlap  float64
	NeighborCount int
}

func (t *DigitTile) Report(overlapLevel, samples int) IslandReport {
	r := IslandReport{Name: t.Name, Tiles: t.Tiles(), Rho: t.Rho(), Connected: t.Connected(),
		Symmetries: len(t.Symmetries()), NeighborCount: len(t.Neighbors())}
	if r.Rho > 0 {
		r.Dim = t.BoundaryDim()
	}
	if samples > 0 {
		r.StartOverlap = t.StartOverlap(overlapLevel, samples, 1)
	}
	return r
}

func (r IslandReport) String() string {
	return fmt.Sprintf("%-34s tiles=%-5v boundary dim %.4f (ρ=%.4f), %d neighbors, connected=%-5v symmetries %2d, overlap with start %.2f",
		r.Name, r.Tiles, r.Dim, r.Rho, r.NeighborCount, r.Connected, r.Symmetries, r.StartOverlap)
}

// --- the lattices -------------------------------------------------------

// pointGroup converts Cartesian symmetry matrices to lattice coordinates,
// keeping those that are integral (i.e. preserve the lattice).
func pointGroup(basis [][]float64, cartesian [][][]float64) [][][]int {
	n := len(basis)
	bm := make([][]float64, n)
	for i := range bm {
		bm[i] = make([]float64, n)
		for j := 0; j < n; j++ {
			bm[i][j] = basis[j][i]
		}
	}
	bmInv := invert(bm)
	var out [][][]int
	for _, g := range cartesian {
		m := matMulF(matMulF(bmInv, g), bm)
		gi := make([][]int, n)
		ok := true
		for i := range m {
			gi[i] = make([]int, n)
			for j := range m[i] {
				r := math.Round(m[i][j])
				if abs(m[i][j]-r) > 1e-9 {
					ok = false
				}
				gi[i][j] = int(r)
			}
		}
		if ok {
			out = append(out, gi)
		}
	}
	return out
}

// Triangular lattice (unit spacing, basis 1 and ω) with its hexagonal cells.
var triBasis = [][]float64{{1, 0}, {-0.5, math.Sqrt(3) / 2}}

func triSymmetries() [][][]int {
	var gs [][][]float64
	for k := 0; k < 6; k++ {
		c, s := math.Cos(float64(k)*math.Pi/3), math.Sin(float64(k)*math.Pi/3)
		gs = append(gs, [][]float64{{c, -s}, {s, c}}, [][]float64{{c, s}, {s, -c}})
	}
	return pointGroup(triBasis, gs)
}

// hexGauge: the Voronoi hexagon of the unit triangular lattice.
func hexGauge(x []float64) float64 {
	g := 0.0
	for k := 0; k < 6; k++ {
		a := float64(k) * math.Pi / 3
		g = math.Max(g, 2*(x[0]*math.Cos(a)+x[1]*math.Sin(a)))
	}
	return g
}

// Square lattice with its square cells.
var squareBasis = [][]float64{{1, 0}, {0, 1}}

func squareSymmetries() [][][]int {
	var gs [][][]float64
	for _, p := range [][2]int{{0, 1}, {1, 0}} {
		for _, sx := range []float64{1, -1} {
			for _, sy := range []float64{1, -1} {
				g := [][]float64{{0, 0}, {0, 0}}
				g[0][p[0]], g[1][p[1]] = sx, sy
				gs = append(gs, g)
			}
		}
	}
	return pointGroup(squareBasis, gs)
}

func squareGauge(x []float64) float64 { return 2 * math.Max(math.Abs(x[0]), math.Abs(x[1])) }

// BCC lattice that Escher's solid tiles: generated by (4,0,0), (0,4,0), (2,2,2).
var bccBasis = [][]float64{{4, 0, 0}, {0, 4, 0}, {2, 2, 2}}

func bccSymmetries() [][][]int {
	var gs [][][]float64
	for _, s := range append(MirrorSymmetries(), properSymmetries()...) {
		g := [][]float64{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}}
		for i := 0; i < 3; i++ {
			g[i][s.Perm[i]] = float64(s.Sign[i])
		}
		gs = append(gs, g)
	}
	return pointGroup(bccBasis, gs)
}

func properSymmetries() []Symmetry {
	var out []Symmetry
	for _, p := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		for mask := 0; mask < 8; mask++ {
			s := Symmetry{Perm: p, Sign: [3]float32{1, 1, 1}}
			for i := 0; i < 3; i++ {
				if mask&(1<<i) != 0 {
					s.Sign[i] = -1
				}
			}
			if !s.Improper() {
				out = append(out, s)
			}
		}
	}
	return out
}

// escherGauge: Escher's solid (union of three octahedra max(|a|,|b|)+|c| <= 2).
func escherGauge(x []float64) float64 {
	a, b, c := math.Abs(x[0]), math.Abs(x[1]), math.Abs(x[2])
	return math.Min(math.Max(a, b)+c, math.Min(math.Max(b, c)+a, math.Max(a, c)+b)) / 2
}

// --- Phase 0: known 2D tiles ---------------------------------------------

// GosperTile is the Gosper island: A = multiplication by 3+ω on the triangular
// lattice, digits = 0 and the six units.
func GosperTile() *DigitTile {
	a, b := 3, 1 // α = a + bω; multiplication matrix in basis (1, ω), using ω² = -1-ω
	return &DigitTile{
		Name:  "Gosper island (2D)",
		Basis: triBasis,
		A:     [][]int{{a, -b}, {b, a - b}},
		D:     [][]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {-1, -1}},
		Sym:   triSymmetries(),
		Gauge: hexGauge,
	}
}

// TwindragonTile is the twindragon: A = 1+i on the square lattice, digits 0 and 1.
func TwindragonTile() *DigitTile {
	return &DigitTile{
		Name:  "twindragon (2D)",
		Basis: squareBasis,
		A:     [][]int{{1, -1}, {1, 1}},
		D:     [][]int{{0, 0}, {1, 0}},
		Sym:   squareSymmetries(),
		Gauge: squareGauge,
	}
}

// --- Phase 1: 3D candidates on the BCC lattice ----------------------------

// BCCSimilarities lists the scale-3 similarities (as Cartesian integer
// matrices 3Q, Q orthogonal) that map the BCC lattice to itself, one per
// class up to conjugation by the lattice's symmetries.
func BCCSimilarities() [][][]int {
	var rows [][3]int
	for x := -3; x <= 3; x++ {
		for y := -3; y <= 3; y++ {
			for z := -3; z <= 3; z++ {
				if x*x+y*y+z*z == 9 {
					rows = append(rows, [3]int{x, y, z})
				}
			}
		}
	}
	dot := func(a, b [3]int) int { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	sym := bccSymmetries()
	seen := map[string]bool{}
	var out [][][]int
	for _, r0 := range rows {
		for _, r1 := range rows {
			if dot(r0, r1) != 0 {
				continue
			}
			for _, r2 := range rows {
				if dot(r0, r2) != 0 || dot(r1, r2) != 0 {
					continue
				}
				ac := [][]int{r0[:], r1[:], r2[:]}
				lat, ok := cartToLattice(bccBasis, ac)
				if !ok {
					continue
				}
				// canonical form under conjugation g A g⁻¹
				canon := ""
				for _, g := range sym {
					k := fmt.Sprint(matMulI(matMulI(g, lat), intInverseUnimodular(g)))
					if canon == "" || k < canon {
						canon = k
					}
				}
				if !seen[canon] {
					seen[canon] = true
					out = append(out, [][]int{append([]int(nil), r0[:]...), append([]int(nil), r1[:]...), append([]int(nil), r2[:]...)})
				}
			}
		}
	}
	return out
}

// cartToLattice converts a Cartesian integer matrix to lattice coordinates,
// reporting whether the result is integral (the map preserves the lattice).
func cartToLattice(basis [][]float64, ac [][]int) ([][]int, bool) {
	n := len(basis)
	bm := make([][]float64, n)
	for i := range bm {
		bm[i] = make([]float64, n)
		for j := 0; j < n; j++ {
			bm[i][j] = basis[j][i]
		}
	}
	m := matMulF(matMulF(invert(bm), intToF(ac)), bm)
	out := make([][]int, n)
	for i := range m {
		out[i] = make([]int, n)
		for j := range m[i] {
			r := math.Round(m[i][j])
			if abs(m[i][j]-r) > 1e-9 {
				return nil, false
			}
			out[i][j] = int(r)
		}
	}
	return out, true
}

// GaugeDigitSets picks, for each class of L modulo A·L, the representatives
// closest to the shape A·F (smallest gauge of A⁻¹·l), like Gosper's center
// plus six neighbors filling the enlarged hexagon. Ties give several digit
// sets; up to maxSets are returned.
func GaugeDigitSets(t *DigitTile, maxSets int) [][][]int {
	k := 3 * int(math.Ceil(t.scale))
	classes := map[int][][]int{}
	best := map[int]float64{}
	var rec func(prefix []int)
	rec = func(prefix []int) {
		if len(prefix) == t.n {
			l := append([]int(nil), prefix...)
			c := t.digitOfClass(l)
			g := t.Gauge(matVecF(t.acInv, t.cart(l)))
			if b, ok := best[c]; !ok || g < b-1e-9 {
				best[c] = g
				classes[c] = [][]int{l}
			} else if abs(g-b) <= 1e-9 {
				classes[c] = append(classes[c], l)
			}
			return
		}
		for c := -k; c <= k; c++ {
			rec(append(prefix, c))
		}
	}
	rec(nil)
	var keys []int
	for c := range classes {
		keys = append(keys, c)
	}
	sort.Ints(keys)
	sets := [][][]int{nil}
	for _, c := range keys {
		var next [][][]int
		for _, s := range sets {
			for _, l := range classes[c] {
				if len(next) >= maxSets {
					break
				}
				next = append(next, append(append([][]int(nil), s...), l))
			}
		}
		sets = next
	}
	return sets
}

// digitOfClass numbers l's class modulo A·L without needing a digit set:
// the class is determined by adj(A)·l modulo det.
func (t *DigitTile) digitOfClass(l []int) int {
	w := matVecI(t.adj, l)
	key := 0
	for _, x := range w {
		m := ((x % t.det) + iabs(t.det)) % iabs(t.det)
		key = key*iabs(t.det) + m
	}
	return key
}

// BCCCandidates builds every (similarity, digit set) candidate.
func BCCCandidates(maxSetsPerMap int) []*DigitTile {
	sym := bccSymmetries()
	var out []*DigitTile
	for i, ac := range BCCSimilarities() {
		lat, _ := cartToLattice(bccBasis, ac)
		probe := &DigitTile{Basis: bccBasis, A: lat, D: make([][]int, iabs(detInt(lat))), Gauge: escherGauge}
		probe.n = 3
		probe.det = detInt(lat)
		probe.adj = adjugate(lat)
		probe.bm = [][]float64{{4, 0, 2}, {0, 4, 2}, {0, 0, 2}}
		probe.bmInv = invert(probe.bm)
		probe.ac = intToF(ac)
		probe.acInv = invert(probe.ac)
		probe.scale = 3
		for j, ds := range GaugeDigitSets(probe, maxSetsPerMap) {
			out = append(out, &DigitTile{
				Name:  fmt.Sprintf("map %d %s, digits %d", i, describeMap(ac), j),
				Basis: bccBasis, A: lat, D: ds, Sym: sym, Gauge: escherGauge,
			})
		}
	}
	return out
}

// describeMap labels a scale-3 map by its rotation: angle, and whether it
// includes a reflection.
func describeMap(ac [][]int) string {
	tr := float64(ac[0][0]+ac[1][1]+ac[2][2]) / 3
	d := detInt(ac)
	kind := "rotation"
	if d < 0 {
		kind = "rotoreflection"
		tr = -tr
	}
	ang := math.Acos(math.Max(-1, math.Min(1, (tr-1)/2))) * 180 / math.Pi
	return fmt.Sprintf("(x3, %s %.2f°)", kind, ang)
}

// --- small integer / float linear algebra ------------------------------

func iabs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func isZero(l []int) bool {
	for _, x := range l {
		if x != 0 {
			return false
		}
	}
	return true
}

func addI(a, b []int) []int {
	out := make([]int, len(a))
	for i := range a {
		out[i] = a[i] + b[i]
	}
	return out
}

func subI(a, b []int) []int {
	out := make([]int, len(a))
	for i := range a {
		out[i] = a[i] - b[i]
	}
	return out
}

func subF(a, b []float64) []float64 {
	out := make([]float64, len(a))
	for i := range a {
		out[i] = a[i] - b[i]
	}
	return out
}

func normF(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x * x
	}
	return math.Sqrt(s)
}

func matVecI(m [][]int, v []int) []int {
	out := make([]int, len(m))
	for i := range m {
		for j := range v {
			out[i] += m[i][j] * v[j]
		}
	}
	return out
}

func matMulI(a, b [][]int) [][]int {
	out := make([][]int, len(a))
	for i := range a {
		out[i] = make([]int, len(b[0]))
		for j := range b[0] {
			for k := range b {
				out[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return out
}

func matVecF(m [][]float64, v []float64) []float64 {
	out := make([]float64, len(m))
	for i := range m {
		for j := range v {
			out[i] += m[i][j] * v[j]
		}
	}
	return out
}

func matMulF(a, b [][]float64) [][]float64 {
	out := make([][]float64, len(a))
	for i := range a {
		out[i] = make([]float64, len(b[0]))
		for j := range b[0] {
			for k := range b {
				out[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return out
}

func intToF(m [][]int) [][]float64 {
	out := make([][]float64, len(m))
	for i := range m {
		out[i] = make([]float64, len(m[i]))
		for j := range m[i] {
			out[i][j] = float64(m[i][j])
		}
	}
	return out
}

func minor(m [][]int, r, c int) [][]int {
	var out [][]int
	for i := range m {
		if i == r {
			continue
		}
		var row []int
		for j := range m[i] {
			if j != c {
				row = append(row, m[i][j])
			}
		}
		out = append(out, row)
	}
	return out
}

func detInt(m [][]int) int {
	if len(m) == 1 {
		return m[0][0]
	}
	d := 0
	for j := range m[0] {
		s := 1
		if j%2 == 1 {
			s = -1
		}
		d += s * m[0][j] * detInt(minor(m, 0, j))
	}
	return d
}

func adjugate(m [][]int) [][]int {
	n := len(m)
	out := make([][]int, n)
	for i := range out {
		out[i] = make([]int, n)
	}
	if n == 1 {
		out[0][0] = 1
		return out
	}
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			s := 1
			if (i+j)%2 == 1 {
				s = -1
			}
			out[j][i] = s * detInt(minor(m, i, j))
		}
	}
	return out
}

// intInverseUnimodular inverts an integer matrix with determinant ±1.
func intInverseUnimodular(m [][]int) [][]int {
	d := detInt(m)
	a := adjugate(m)
	for i := range a {
		for j := range a[i] {
			a[i][j] /= d
		}
	}
	return a
}

func invert(m [][]float64) [][]float64 {
	n := len(m)
	a := make([][]float64, n)
	for i := range a {
		a[i] = make([]float64, 2*n)
		copy(a[i], m[i])
		a[i][n+i] = 1
	}
	for c := 0; c < n; c++ {
		p := c
		for r := c + 1; r < n; r++ {
			if abs(a[r][c]) > abs(a[p][c]) {
				p = r
			}
		}
		a[c], a[p] = a[p], a[c]
		for r := 0; r < n; r++ {
			if r == c {
				continue
			}
			f := a[r][c] / a[c][c]
			for k := 0; k < 2*n; k++ {
				a[r][k] -= f * a[c][k]
			}
		}
	}
	out := make([][]float64, n)
	for i := range out {
		out[i] = make([]float64, n)
		for j := 0; j < n; j++ {
			out[i][j] = a[i][n+j] / a[i][i]
		}
	}
	return out
}

// opNorm bounds the operator norm (Frobenius norm).
func opNorm(m [][]float64) float64 {
	s := 0.0
	for _, r := range m {
		for _, x := range r {
			s += x * x
		}
	}
	return math.Sqrt(s)
}

func joinReports(rs []IslandReport) string {
	var b strings.Builder
	for _, r := range rs {
		b.WriteString(r.String())
		b.WriteString("\n")
	}
	return b.String()
}

// PieceColors gives each of the |D| top-level pieces its own color, ordered
// by the piece's direction from the center so neighbors differ.
func (t *DigitTile) PieceColors() [][3]float64 {
	type kv struct {
		i   int
		key float64
	}
	var ks []kv
	for i, d := range t.D {
		c := t.cart(d)
		ang := math.Atan2(c[1], c[0])
		if t.n > 2 {
			ang += 7 * math.Atan2(c[2], math.Hypot(c[0], c[1]))
		}
		ks = append(ks, kv{i, ang})
	}
	sort.Slice(ks, func(a, b int) bool { return ks[a].key < ks[b].key })
	out := make([][3]float64, len(t.D))
	for rank, k := range ks {
		light := 0.95
		if rank%2 == 1 {
			light = 0.7
		}
		out[k.i] = hsv(330*float64(rank)/float64(len(ks)), 0.75, light)
	}
	return out
}

// SaveIslandOutputs writes a point-cloud snapshot (.png) and model (.glb) of
// the level-k approximation, colored by top-level piece.
func (t *DigitTile) SaveIslandOutputs(k int, pngPath, glbPath string) error {
	pts, top := t.Points(k)
	pc := t.PieceColors()
	colors := make([][3]float64, len(pts))
	for i := range pts {
		colors[i] = pc[top[i]]
	}
	full := make([][]float64, len(pts))
	for i, p := range pts {
		full[i] = make([]float64, 3)
		copy(full[i], p)
	}
	yaw, pitch := 0.6, 0.45
	if t.n == 2 {
		yaw, pitch = 0, 0
	}
	if pngPath != "" {
		if err := RenderPointsPNG(full, colors, pngPath, 720, yaw, pitch); err != nil {
			return err
		}
	}
	if glbPath != "" {
		return SavePointsGLB(full, colors, glbPath)
	}
	return nil
}

// VenueATiles returns the plain island's maps for venue A of the plan:
// plain scaling (map 23, the control) and the symmetry-angle twists (map 18,
// 120°; map 19, 90°). All use the plain island's digits, which are invariant
// under the solid's 48 symmetries, so every one of them is the plain island.
func VenueATiles() map[string]*DigitTile {
	cands := BCCCandidates(1)
	plain := cands[23]
	out := map[string]*DigitTile{}
	for name, idx := range map[string]int{"plain (map 23)": 23, "120° twist (map 18)": 18, "90° twist (map 19)": 19} {
		c := cands[idx]
		out[name] = &DigitTile{Name: name, Basis: bccBasis, A: c.A, D: plain.D, Sym: plain.Sym, Gauge: escherGauge}
	}
	return out
}

// InIsland decides exactly whether a point with rational coordinates (small
// denominators) lies in the island X: x is in X iff some digit d gives
// A·x − d in X. Following these steps from x visits finitely many points
// inside X's bounding ball, and x is in X iff it starts an infinite path,
// i.e. survives removing points with no successor.
func (t *DigitTile) InIsland(x []float64) bool {
	maxD := 0.0
	for _, d := range t.D {
		maxD = math.Max(maxD, normF(t.cart(d)))
	}
	bound := maxD/(t.scale-1) + 1e-6
	if normF(x) > bound {
		return false
	}
	dc := make([][]float64, len(t.D))
	for i, d := range t.D {
		dc[i] = t.cart(d)
	}
	idx := map[pkey]int{}
	var pts [][]float64
	var succ [][]int
	queue := []int{}
	add := func(y []float64) int {
		k := pk(y)
		if i, ok := idx[k]; ok {
			return i
		}
		idx[k] = len(pts)
		pts = append(pts, y)
		succ = append(succ, nil)
		queue = append(queue, len(pts)-1)
		return len(pts) - 1
	}
	add(x)
	for len(queue) > 0 && len(pts) < 2000000 {
		i := queue[0]
		queue = queue[1:]
		ay := matVecF(t.ac, pts[i])
		for _, d := range dc {
			y := subF(ay, d)
			if normF(y) <= bound {
				j := add(y)
				succ[i] = append(succ[i], j)
			}
		}
	}
	alive := make([]bool, len(pts))
	for i := range alive {
		alive[i] = true
	}
	for changed := true; changed; {
		changed = false
		for i := range pts {
			if !alive[i] {
				continue
			}
			ok := false
			for _, j := range succ[i] {
				if alive[j] {
					ok = true
					break
				}
			}
			if !ok {
				alive[i] = false
				changed = true
			}
		}
	}
	return alive[0]
}

// OnOuterBoundary reports whether x (in X) also lies in a neighboring tile X + l.
func (t *DigitTile) OnOuterBoundary(x []float64) bool {
	for _, l := range t.Neighbors() {
		if t.InIsland(subF(x, t.cart(l))) {
			return true
		}
	}
	return false
}

// CubeTile is the 3D Peano setting, used to validate the curve search in 3D:
// the simple cubic lattice, A = 3, digits {-1,0,1}³, so the island is the cube
// [-1/2, 1/2]³ with all 48 symmetries, and the Peano curve is a known answer.
func CubeTile() *DigitTile {
	basis := [][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	var gs [][][]float64
	for _, s := range append(MirrorSymmetries(), properSymmetries()...) {
		g := [][]float64{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}}
		for i := 0; i < 3; i++ {
			g[i][s.Perm[i]] = float64(s.Sign[i])
		}
		gs = append(gs, g)
	}
	var d [][]int
	for x := -1; x <= 1; x++ {
		for y := -1; y <= 1; y++ {
			for z := -1; z <= 1; z++ {
				d = append(d, []int{x, y, z})
			}
		}
	}
	return &DigitTile{
		Name: "cube (Peano setting)", Basis: basis,
		A: [][]int{{3, 0, 0}, {0, 3, 0}, {0, 0, 3}},
		D: d, Sym: pointGroup(basis, gs),
		Gauge: func(x []float64) float64 {
			return 2 * math.Max(math.Abs(x[0]), math.Max(math.Abs(x[1]), math.Abs(x[2])))
		},
	}
}

// BCCTileFromMap builds the island for a Cartesian integer similarity ac of
// the BCC lattice, with the digits closest to Escher's solid.
func BCCTileFromMap(name string, ac [][]int) (*DigitTile, error) {
	lat, ok := cartToLattice(bccBasis, ac)
	if !ok {
		return nil, fmt.Errorf("%s: the map doesn't preserve the BCC lattice", name)
	}
	det := detInt(lat)
	probe := &DigitTile{Basis: bccBasis, A: lat, Gauge: escherGauge, n: 3, det: det, adj: adjugate(lat)}
	probe.bm = [][]float64{{4, 0, 2}, {0, 4, 2}, {0, 0, 2}}
	probe.bmInv = invert(probe.bm)
	probe.ac = intToF(ac)
	probe.acInv = invert(probe.ac)
	probe.scale = math.Cbrt(abs(float64(det)))
	sets := GaugeDigitSets(probe, 1)
	t := &DigitTile{Name: name, Basis: bccBasis, A: lat, D: sets[0], Sym: bccSymmetries(), Gauge: escherGauge}
	return t, t.Init()
}

// VenueBTile is the scale-5 island with an irrational twist: the quaternion
// q = 2 + k gives x -> q·x·q̄, a rotation by about 53.13° (cos = 3/5) about
// the z axis (a 4-fold axis of Escher's solid) combined with scaling by 5.
func VenueBTile() (*DigitTile, error) {
	return BCCTileFromMap("scale 5, 53.13° twist (q = 2 + k)", [][]int{{3, -4, 0}, {4, 3, 0}, {0, 0, 5}})
}
