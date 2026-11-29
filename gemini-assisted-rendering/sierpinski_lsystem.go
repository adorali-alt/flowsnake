package main

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// L-system output for the Sierpinski model.
//
// Each symbol S(a,b,c,d) is a tetrahedral cell that the curve crosses from
// corner a to corner b (c and d are its other corners). Every rule bisects one
// edge at its midpoint m and replaces the cell with its two halves, in curve
// order. Midpoints commute with every similarity, reflections included, so
// each rule holds exactly for every cell of its kind in any position. The
// axiom is the 48 top-level cells with their integer corners.

// orderKey is stateKey for one fixed vertex order.
func orderKey(v [4]vec3) string {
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
	return b.String()
}

// canonical orders the two non-entry/exit corners so that cells of the same
// kind are labeled alike (ties are symmetric, so either order is fine).
func canonical(c SCell) SCell {
	sw := SCell{V: [4]vec3{c.V[0], c.V[1], c.V[3], c.V[2]}}
	if orderKey(sw.V) < orderKey(c.V) {
		return sw
	}
	return c
}

// splitRule bisects edge Edge of a canonically labeled cell; Kids lists each
// half's corners as labels: 0-3 the parent's corners, 4 the midpoint.
type splitRule struct {
	Edge [2]int
	Kids [2][4]int
}

func (r splitRule) apply(c SCell) [2]SCell {
	p := [5]vec3{c.V[0], c.V[1], c.V[2], c.V[3], c.V[r.Edge[0]].add(c.V[r.Edge[1]]).scale(0.5)}
	var out [2]SCell
	for k := 0; k < 2; k++ {
		for i, lbl := range r.Kids[k] {
			out[k].V[i] = p[lbl]
		}
	}
	return out
}

// buildRules fixes one split per usable state: the first option (on the
// canonically labeled representative) whose halves are usable, with each half
// labeled canonically.
func (s *SierpinskiScheme) buildRules() {
	s.rules = map[string]splitRule{}
	for _, k := range sortedKeys(s.usable) {
		rep := canonical(s.reps[k])
		for _, opt := range splitOptions(rep) {
			if !s.Usable(opt[0]) || !s.Usable(opt[1]) {
				continue
			}
			var r splitRule
			// the midpoint is the half's corner that isn't a parent corner
			var m vec3
			for _, v := range opt[0].V {
				if !containsVec(rep.V[:], v) {
					m = v
				}
			}
			for i := 0; i < 4; i++ {
				for j := i + 1; j < 4; j++ {
					if sameVec(rep.V[i].add(rep.V[j]).scale(0.5), m) {
						r.Edge = [2]int{i, j}
					}
				}
			}
			labels := append(append([]vec3(nil), rep.V[:]...), m)
			for h := 0; h < 2; h++ {
				kid := canonical(opt[h])
				for i, v := range kid.V {
					for l, w := range labels {
						if sameVec(v, w) {
							r.Kids[h][i] = l
						}
					}
				}
			}
			s.rules[k] = r
			break
		}
	}
}

// SierpinskiLSystem is the printable grammar for a top-level path.
type SierpinskiLSystem struct {
	Names map[string]string // state key -> symbol name
	Order []string          // state keys in symbol order
	Axiom []SCell           // canonical top-level cells
	Path  *SierpinskiPath
	rules map[string]splitRule
}

// LSystem names the states reachable from the path's 48 cells, in order of
// first appearance (breadth-first from the axiom).
func (s *SierpinskiScheme) LSystem(sp *SierpinskiPath) *SierpinskiLSystem {
	ls := &SierpinskiLSystem{Names: map[string]string{}, Path: sp, rules: s.rules}
	queue := []SCell{}
	for _, c := range sp.Cells {
		c = canonical(c)
		ls.Axiom = append(ls.Axiom, c)
		queue = append(queue, c)
	}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		k := stateKey(c)
		if _, ok := ls.Names[k]; ok {
			continue
		}
		ls.Names[k] = fmt.Sprintf("S%d", len(ls.Order)+1)
		ls.Order = append(ls.Order, k)
		for _, kid := range s.rules[k].apply(c) {
			queue = append(queue, canonical(kid))
		}
	}
	return ls
}

func fmtPoint(v vec3) string {
	return fmt.Sprintf("(%g,%g,%g)", v[0], v[1], v[2])
}

func (ls *SierpinskiLSystem) String() string {
	var b strings.Builder
	sp := ls.Path
	fmt.Fprintf(&b, "Sierpinski L-system for Escher's solid (in-cell recursion)\n")
	fmt.Fprintf(&b, "  S(a,b,c,d): the curve crosses this tetrahedron from corner a to corner b; c and d are its other corners.\n")
	fmt.Fprintf(&b, "  Each rule bisects one edge at its midpoint m and replaces the cell with its two halves, in curve order.\n")
	fmt.Fprintf(&b, "  Level n of the curve is 3(n-1) rewrites; draw it through the start corner, every cell's centroid in order, and the end corner.\n")
	fmt.Fprintf(&b, "  Chain: the curve runs from %s to %s; the next solid is a copy translated by %v.\n",
		fmtPoint(sp.Cells[0].V[0]), fmtPoint(sp.Cells[len(sp.Cells)-1].V[1]), sp.Translation)
	fmt.Fprintf(&b, "  %d symbols (cell kinds the curve uses).\n\n", len(ls.Order))
	fmt.Fprintf(&b, "axiom:\n")
	for _, c := range ls.Axiom {
		fmt.Fprintf(&b, "  %s(%s,%s,%s,%s)\n", ls.Names[stateKey(c)], fmtPoint(c.V[0]), fmtPoint(c.V[1]), fmtPoint(c.V[2]), fmtPoint(c.V[3]))
	}
	fmt.Fprintf(&b, "\nrules:\n")
	letters := []string{"a", "b", "c", "d", "m"}
	for _, k := range ls.Order {
		r := ls.rules[k]
		var kids []string
		for h := 0; h < 2; h++ {
			kidKey := stateKey(canonical(r.apply(canonical(ls.repFor(k)))[h]))
			args := make([]string, 4)
			for i, l := range r.Kids[h] {
				args[i] = letters[l]
			}
			kids = append(kids, fmt.Sprintf("%s(%s)", ls.Names[kidKey], strings.Join(args, ",")))
		}
		fmt.Fprintf(&b, "  %s(a,b,c,d) -> %s   m = (%s+%s)/2\n", ls.Names[k], strings.Join(kids, " "),
			letters[r.Edge[0]], letters[r.Edge[1]])
	}
	return b.String()
}

// repFor finds an axiom-reachable cell of state k (any member works).
func (ls *SierpinskiLSystem) repFor(k string) SCell {
	queue := append([]SCell(nil), ls.Axiom...)
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if stateKey(c) == k {
			return c
		}
		for _, kid := range ls.rules[stateKey(c)].apply(c) {
			queue = append(queue, canonical(kid))
		}
	}
	panic("state not reachable")
}

// ParseSierpinskiLSystem reads the text form back (used to verify the output).
func ParseSierpinskiLSystem(text string) (axiom []parsedSym, rules map[string]parsedRule, err error) {
	num := `-?[0-9.]+(?:e-?[0-9]+)?`
	pt := `\((` + num + `),(` + num + `),(` + num + `)\)`
	axRe := regexp.MustCompile(`^\s*(S\d+)\(` + pt + `,` + pt + `,` + pt + `,` + pt + `\)\s*$`)
	ruleRe := regexp.MustCompile(`^\s*(S\d+)\(a,b,c,d\) -> (S\d+)\(([a-dm]),([a-dm]),([a-dm]),([a-dm])\) (S\d+)\(([a-dm]),([a-dm]),([a-dm]),([a-dm])\)\s+m = \(([a-d])\+([a-d])\)/2\s*$`)
	idx := map[string]int{"a": 0, "b": 1, "c": 2, "d": 3, "m": 4}
	rules = map[string]parsedRule{}
	for _, line := range strings.Split(text, "\n") {
		if m := axRe.FindStringSubmatch(line); m != nil {
			var s parsedSym
			s.Name = m[1]
			for i := 0; i < 12; i++ {
				f, _ := strconv.ParseFloat(m[2+i], 64)
				s.Cell.V[i/3][i%3] = f
			}
			axiom = append(axiom, s)
		} else if m := ruleRe.FindStringSubmatch(line); m != nil {
			var r parsedRule
			r.Kids[0].Name, r.Kids[1].Name = m[2], m[7]
			for i := 0; i < 4; i++ {
				r.Kids[0].Args[i] = idx[m[3+i]]
				r.Kids[1].Args[i] = idx[m[8+i]]
			}
			r.Edge = [2]int{idx[m[12]], idx[m[13]]}
			rules[m[1]] = r
		}
	}
	if len(axiom) == 0 || len(rules) == 0 {
		return nil, nil, fmt.Errorf("parsed %d axiom cells and %d rules", len(axiom), len(rules))
	}
	return axiom, rules, nil
}

type parsedSym struct {
	Name string
	Cell SCell
}

type parsedRule struct {
	Edge [2]int
	Kids [2]struct {
		Name string
		Args [4]int
	}
}

// ExpandParsed rewrites a parsed axiom depth times using the parsed rules.
func ExpandParsed(axiom []parsedSym, rules map[string]parsedRule, depth int) ([]SCell, error) {
	cur := axiom
	for d := 0; d < depth; d++ {
		var next []parsedSym
		for _, s := range cur {
			r, ok := rules[s.Name]
			if !ok {
				return nil, fmt.Errorf("no rule for %s", s.Name)
			}
			p := [5]vec3{s.Cell.V[0], s.Cell.V[1], s.Cell.V[2], s.Cell.V[3], s.Cell.V[r.Edge[0]].add(s.Cell.V[r.Edge[1]]).scale(0.5)}
			for _, kid := range r.Kids {
				var c SCell
				for i, a := range kid.Args {
					c.V[i] = p[a]
				}
				next = append(next, parsedSym{Name: kid.Name, Cell: c})
			}
		}
		cur = next
	}
	out := make([]SCell, len(cur))
	for i, s := range cur {
		out[i] = s.Cell
	}
	return out, nil
}

// sortedKeys is a small helper for deterministic iteration.
func sortedKeys(m map[string]bool) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
