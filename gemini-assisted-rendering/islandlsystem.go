package main

import (
	_ "embed"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// L-system text for a Gosper-type curve on an island: the axiom is the curve
// C, and the single rule replaces C by its pieces, each the whole curve turned
// by g_i, shifted by d_i and shrunk by A, run forwards or backwards. This is
// Gosper's own rule shape (the flowsnake's is A → A B B A A A B, where B is A
// run backwards); here the turns are 3D symmetries.

// turnString writes a signed permutation matrix as the image of (x, y, z),
// e.g. "(x, -z, y)".
func turnString(g [][]float64) string {
	names := []string{"x", "y", "z"}
	var parts []string
	for i := range g {
		s := ""
		for j := range g[i] {
			switch v := math.Round(g[i][j]); v {
			case 1:
				s = names[j]
			case -1:
				s = "-" + names[j]
			}
		}
		parts = append(parts, s)
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

func intVecString(x []float64) string {
	var parts []string
	for _, v := range x {
		parts = append(parts, strconv.FormatFloat(math.Round(v*1e6)/1e6, 'f', -1, 64))
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// LSystemText renders the curve's rule. title describes the map.
func (c *IslandCurve) LSystemText(title string) string {
	t := c.Tile
	var b strings.Builder
	fmt.Fprintf(&b, "3D Gosper-type curve: %s\n", title)
	fmt.Fprintf(&b, "  Axiom: C. Rule: C → P1 P2 … P%d, where piece Pi is C turned by g_i, shifted by d_i and shrunk by A:\n", len(c.Pieces))
	fmt.Fprintf(&b, "  Pi = A⁻¹·(g_i·C + d_i), run backwards when marked \"backward\".\n")
	fmt.Fprintf(&b, "  C runs from p = %s to q = %s; q − p = %s is a lattice vector, so copies on neighboring islands join end to start.\n",
		intVecString(c.P), intVecString(c.Q), intVecString(subF(c.Q, c.P)))
	fmt.Fprintf(&b, "  Draw level n by joining the centers of the %d^n pieces in order.\n\n", len(c.Pieces))
	fmt.Fprintf(&b, "A = %s\n\n", matString(t.ac))
	fmt.Fprintf(&b, "%-6s %-18s %-14s %s\n", "piece", "d_i", "g_i", "direction")
	for i, pc := range c.Pieces {
		dir := "forward"
		if pc.Rev {
			dir = "backward"
		}
		fmt.Fprintf(&b, "P%-5d %-18s %-14s %s\n", i+1, intVecString(t.cart(pc.Vec[:t.n])), turnString(c.Syms[pc.Sym]), dir)
	}
	return b.String()
}

func matString(m [][]float64) string {
	var rows []string
	for _, r := range m {
		rows = append(rows, intVecString(r))
	}
	return "[" + strings.Join(rows, ", ") + "]"
}

// ParseIslandLSystem reads the piece table back into a curve on tile t (used
// to check that the printed rule reproduces the curve exactly).
func ParseIslandLSystem(text string, t *DigitTile) (*IslandCurve, error) {
	num := `-?[0-9.]+`
	vec := `\((` + num + `), (` + num + `), (` + num + `)\)`
	turn := `\((-?[xyz]), (-?[xyz]), (-?[xyz])\)`
	rowRe := regexp.MustCompile(`^P\d+\s+` + vec + `\s+` + turn + `\s+(forward|backward)\s*$`)
	endRe := regexp.MustCompile(`from p = ` + vec + ` to q = ` + vec)
	c := &IslandCurve{Tile: t}
	symIdx := map[string]int{}
	for _, line := range strings.Split(text, "\n") {
		if m := endRe.FindStringSubmatch(line); m != nil {
			for i := 0; i < 3; i++ {
				p, _ := strconv.ParseFloat(m[1+i], 64)
				q, _ := strconv.ParseFloat(m[4+i], 64)
				c.P, c.Q = append(c.P, p), append(c.Q, q)
			}
			continue
		}
		m := rowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		d := make([]float64, 3)
		for i := 0; i < 3; i++ {
			d[i], _ = strconv.ParseFloat(m[1+i], 64)
		}
		g := [][]float64{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}}
		for i := 0; i < 3; i++ {
			s := m[4+i]
			sign := 1.0
			if strings.HasPrefix(s, "-") {
				sign, s = -1, s[1:]
			}
			g[i][strings.Index("xyz", s)] = sign
		}
		key := fmt.Sprint(g)
		si, ok := symIdx[key]
		if !ok {
			si = len(c.Syms)
			symIdx[key] = si
			c.Syms = append(c.Syms, g)
		}
		lat := matVecF(t.bmInv, d)
		pc := CurvePiece{Digit: -1, Sym: si, Rev: m[7] == "backward"}
		for i := range lat {
			pc.Vec[i] = int(math.Round(lat[i]))
		}
		c.Pieces = append(c.Pieces, pc)
	}
	if len(c.Pieces) == 0 || len(c.P) == 0 {
		return nil, fmt.Errorf("no pieces or endpoints found")
	}
	return c, nil
}

// SolveVenueA finds the venue-A curve on the plain island for twist
// "none" (map 23), "120" (map 18) or "90" (map 19): endpoints at
// high-symmetry points that chain, and a center drawing self-avoiding at
// levels 1 and 2. The result is the same every run.
func SolveVenueA(twist string) (*IslandCurve, string, error) {
	names := map[string]string{"none": "plain (map 23)", "120": "120° twist (map 18)", "90": "90° twist (map 19)"}
	name, ok := names[twist]
	if !ok {
		return nil, "", fmt.Errorf("unknown twist %q (want none, 120 or 90)", twist)
	}
	tiles := VenueATiles()
	plain, tile := tiles["plain (map 23)"], tiles[name]
	for _, x := range []*DigitTile{plain, tile} {
		if err := x.Init(); err != nil {
			return nil, "", err
		}
	}
	accept := func(cv *IslandCurve) bool { return cv.CheckCenters(1).Clean() && cv.CheckCenters(2).Clean() }
	sols, _ := SolveCurvesFiltered(tile, plain.Symmetries(),
		CurveFilters{RequireChain: true, SpecialEndpoints: true, Canonical: tile.Centralizer(), PerPair: 1, Accept: accept}, 1, 5000000)
	if len(sols) == 0 {
		return nil, "", fmt.Errorf("no curve found for %s", name)
	}
	return sols[0], name + " on the plain island", nil
}

//go:embed venueB_curve.txt
var venueBCurveText string

// VenueBCurve loads the venue-B curve (scale 5, 53.13° irrational twist, 125
// pieces), found by the SAT solver in tools/euler_sat.py and saved as its
// L-system in venueB_curve.txt.
func VenueBCurve() (*IslandCurve, string, error) {
	b, err := VenueBTile()
	if err != nil {
		return nil, "", err
	}
	c, err := ParseIslandLSystem(venueBCurveText, b)
	if err != nil {
		return nil, "", err
	}
	if err := c.Validate(); err != nil {
		return nil, "", err
	}
	return c, "scale 5, 53.13° irrational twist (q = 2 + k), venue B", nil
}

// Validate checks that a curve is well formed: it starts at p, every piece
// starts where the previous one ended, it ends at q, its digits are exactly
// the island's digits (one per class), and every orientation maps the island
// to itself, so the curve fills the island.
func (c *IslandCurve) Validate() error {
	t := c.Tile
	at := c.P
	for i, pc := range c.Pieces {
		s, e := c.ends(pc)
		if pk(s) != pk(at) {
			return fmt.Errorf("piece %d doesn't start where piece %d ends", i+1, i)
		}
		at = e
	}
	if pk(at) != pk(c.Q) {
		return fmt.Errorf("the curve doesn't end at q")
	}
	digits := map[string]bool{}
	for _, d := range t.D {
		digits[keyI(d)] = true
	}
	seen := map[string]bool{}
	for i, pc := range c.Pieces {
		k := keyI(pc.Vec[:t.n])
		if !digits[k] || seen[k] {
			return fmt.Errorf("piece %d's digit %v isn't an unused island digit", i+1, pc.Vec[:t.n])
		}
		seen[k] = true
	}
	if len(seen) != len(t.D) {
		return fmt.Errorf("%d digits used, island has %d", len(seen), len(t.D))
	}
	islandSyms := map[string]bool{}
	for _, g := range t.toCart(t.Symmetries()) {
		islandSyms[fmt.Sprint(roundMat(g))] = true
	}
	for i, pc := range c.Pieces {
		if !islandSyms[fmt.Sprint(roundMat(c.Syms[pc.Sym]))] {
			return fmt.Errorf("piece %d's turn isn't a symmetry of the island", i+1)
		}
	}
	return nil
}

func roundMat(m [][]float64) [][]float64 {
	out := make([][]float64, len(m))
	for i := range m {
		out[i] = make([]float64, len(m[i]))
		for j := range m[i] {
			out[i][j] = math.Round(m[i][j])
		}
	}
	return out
}
