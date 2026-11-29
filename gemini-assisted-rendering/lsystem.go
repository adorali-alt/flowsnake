package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/solarlune/tetra3d"
)

// L-system output for the mirror-chain path (the 3D analog of
// GameStateManager.produce_l_system in gosper-finder/api).
//
// The path's steps come in three lengths and its turns in four angles, so this
// is a parametric 3D turtle L-system rather than a fixed-angle one:
//
//	A(s)   the curve, scaled so its start-to-end distance is s
//	B(s)   its mirror image
//	\(a)   roll a degrees about the heading H (right-handed)
//	+(a)   yaw a degrees about the up vector U (right-handed: H turns toward L)
//
// The turtle frame is right-handed, H x L = U. Drawing A(s) or B(s) as a plain
// segment moves the turtle s along H and leaves the frame unchanged. Each rule
// is built to do the same, so a rewrite can drop a copy of the curve in place
// of any segment: the copy starts at the segment's start, ends at its end, and
// leaves the turtle facing the same way.
//
// Step k of the generator lies inside cell k of the path. It is an A if that
// cell has the same handedness as the start cell and a B otherwise; since
// face-adjacent cells alternate handedness, the generator alternates A and B.
// That's the same rule the chain uses between neighboring solids.
//
// The B rule is the A rule with every angle negated and A and B swapped, which
// draws the exact mirror image (reflection through the turtle's H-U plane).
//
// The axiom chains solids: A, then a frame change J that applies the chain's
// mirror symmetry, then B, then J' back, then A again, and so on. After one
// rewrite this reproduces the solved path followed by its mirrored, translated
// copy in the next solid. Rewriting further is formal, like the 2D version:
// nothing here shows the deeper levels fill space.

type vec3 [3]float64

func toVec3(v tetra3d.Vector3) vec3 { return vec3{float64(v.X), float64(v.Y), float64(v.Z)} }

func (a vec3) add(b vec3) vec3      { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec3) sub(b vec3) vec3      { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec3) scale(s float64) vec3 { return vec3{a[0] * s, a[1] * s, a[2] * s} }
func (a vec3) dot(b vec3) float64   { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec3) length() float64      { return math.Sqrt(a.dot(a)) }
func (a vec3) normalized() vec3     { return a.scale(1 / a.length()) }
func (a vec3) dist(b vec3) float64  { return a.sub(b).length() }
func (a vec3) cross(b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// Frame is the turtle's orientation: heading, left, up (H x L = U).
type Frame struct{ H, L, U vec3 }

func newFrame(h, upHint vec3) Frame {
	h = h.normalized()
	u := upHint.sub(h.scale(upHint.dot(h)))
	if u.length() < 1e-9 {
		u = vec3{1, 0, 0}.sub(h.scale(h[0]))
	}
	u = u.normalized()
	return Frame{H: h, L: u.cross(h), U: u}
}

func (f Frame) roll(deg float64) Frame {
	c, s := math.Cos(deg*math.Pi/180), math.Sin(deg*math.Pi/180)
	return Frame{H: f.H, L: f.L.scale(c).add(f.U.scale(s)), U: f.U.scale(c).sub(f.L.scale(s))}
}

func (f Frame) yaw(deg float64) Frame {
	c, s := math.Cos(deg*math.Pi/180), math.Sin(deg*math.Pi/180)
	return Frame{H: f.H.scale(c).add(f.L.scale(s)), L: f.L.scale(c).sub(f.H.scale(s)), U: f.U}
}

// Cmd is one L-system symbol with its parameter.
type Cmd struct {
	Op  byte    // 'A', 'B' (draw, Val = fraction of s), '\\' (roll, degrees), '+' (yaw, degrees)
	Val float64 //
}

const angleEpsilon = 1e-6 // degrees; smaller turns are float noise and are dropped

// turnTo emits roll-then-yaw commands that point the heading along dir.
func turnTo(f Frame, dir vec3, out []Cmd) (Frame, []Cmd) {
	dir = dir.normalized()
	l, u := dir.dot(f.L), dir.dot(f.U)
	if math.Hypot(l, u) > angleEpsilon {
		phi := math.Atan2(u, l) * 180 / math.Pi
		if math.Abs(phi) > angleEpsilon {
			f = f.roll(phi)
			out = append(out, Cmd{'\\', phi})
		}
	}
	theta := math.Atan2(dir.dot(f.L), dir.dot(f.H)) * 180 / math.Pi
	if math.Abs(theta) > angleEpsilon {
		f = f.yaw(theta)
		out = append(out, Cmd{'+', theta})
	}
	return f, out
}

// frameTo emits commands that take frame f to frame target (same handedness).
func frameTo(f, target Frame, out []Cmd) (Frame, []Cmd) {
	f, out = turnTo(f, target.H, out)
	psi := math.Atan2(target.U.dot(f.L.scale(-1)), target.U.dot(f.U)) * 180 / math.Pi
	if math.Abs(psi) > angleEpsilon {
		f = f.roll(psi)
		out = append(out, Cmd{'\\', psi})
	}
	return f, out
}

type LSystem struct {
	Axiom   []Cmd // A J B J' A: three solids of the chain, parameter = Span
	RuleA   []Cmd // A(s) -> RuleA with draw lengths multiplied by s
	RuleB   []Cmd
	Span    float64  // start-to-end distance of the generator
	Start   vec3     // where the turtle starts
	Frame   Frame    // and its initial frame
	Polygon []vec3   // the solved path the rules encode (for checking)
	Mirror  Symmetry // the chain's mirror symmetry
	Shift   vec3     // the chain's translation
	Hands   []bool   // per step: same handedness as the start cell
}

// Handedness returns +1 or -1 by the sign of the cell's volume.
func (t Tetrahedron) Handedness() int {
	a := toVec3(t.Vertices[1]).sub(toVec3(t.Vertices[0]))
	b := toVec3(t.Vertices[2]).sub(toVec3(t.Vertices[0]))
	c := toVec3(t.Vertices[3]).sub(toVec3(t.Vertices[0]))
	if a.dot(b.cross(c)) > 0 {
		return 1
	}
	return -1
}

// BuildLSystem encodes a mirror-chain path as L-system rules.
func BuildLSystem(tetras []Tetrahedron, res *PathResult) (*LSystem, error) {
	if res == nil || res.Mirror == nil {
		return nil, fmt.Errorf("L-system output needs a mirror-chain path (-model cells -mirror)")
	}
	var pts []vec3
	for _, p := range BuildStringPath(res.Order, tetras) {
		// Face centroids of integer vertices are exact multiples of 1/3; snap
		// away float32 noise so the angles come out clean.
		v := toVec3(p)
		for i := range v {
			v[i] = math.Round(v[i]*3) / 3
		}
		pts = append(pts, v)
	}
	span := pts[len(pts)-1].sub(pts[0])
	ls := &LSystem{
		Span:    span.length(),
		Start:   pts[0],
		Frame:   newFrame(span, vec3{0, 0, 1}),
		Polygon: pts,
		Mirror:  *res.Mirror,
		Shift:   toVec3(res.Translation),
	}

	startHand := tetras[res.Order[0]].Handedness()
	f := ls.Frame
	var body []Cmd
	for k := 0; k+1 < len(pts); k++ {
		seg := pts[k+1].sub(pts[k])
		f, body = turnTo(f, seg, body)
		op := byte('A')
		same := tetras[res.Order[k]].Handedness() == startHand
		if !same {
			op = 'B'
		}
		ls.Hands = append(ls.Hands, same)
		body = append(body, Cmd{op, seg.length() / ls.Span})
	}
	_, body = frameTo(f, ls.Frame, body) // leave the turtle as a plain segment would
	ls.RuleA = body
	ls.RuleB = mirrorCmds(body)

	// Axiom: A, then turn to the mirrored solid's frame (sigma*H, sigma*U), B, back, A.
	sigma := func(v vec3) vec3 {
		r := ls.Mirror.Apply(tetra3d.Vector3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
		return toVec3(r)
	}
	mirrored := Frame{H: sigma(ls.Frame.H), U: sigma(ls.Frame.U)}
	mirrored.L = mirrored.U.cross(mirrored.H)
	axiom := []Cmd{{'A', 1}}
	g, axiom := frameTo(ls.Frame, mirrored, axiom)
	axiom = append(axiom, Cmd{'B', 1})
	_, axiom = frameTo(g, ls.Frame, axiom)
	ls.Axiom = append(axiom, Cmd{'A', 1})
	return ls, nil
}

func mirrorCmds(cmds []Cmd) []Cmd {
	out := make([]Cmd, len(cmds))
	for i, c := range cmds {
		switch c.Op {
		case 'A':
			out[i] = Cmd{'B', c.Val}
		case 'B':
			out[i] = Cmd{'A', c.Val}
		default:
			out[i] = Cmd{c.Op, -c.Val}
		}
	}
	return out
}

// Expand rewrites every A and B once; draw lengths are fractions of the parent.
func (ls *LSystem) Expand(cmds []Cmd) []Cmd {
	var out []Cmd
	for _, c := range cmds {
		var rule []Cmd
		switch c.Op {
		case 'A':
			rule = ls.RuleA
		case 'B':
			rule = ls.RuleB
		default:
			out = append(out, c)
			continue
		}
		for _, r := range rule {
			if r.Op == 'A' || r.Op == 'B' {
				r.Val *= c.Val
			}
			out = append(out, r)
		}
	}
	return out
}

// Draw interprets commands as a turtle path; draw lengths are multiplied by span.
func (ls *LSystem) Draw(cmds []Cmd, span float64) []vec3 {
	pos, f := ls.Start, ls.Frame
	pts := []vec3{pos}
	for _, c := range cmds {
		switch c.Op {
		case 'A', 'B':
			pos = pos.add(f.H.scale(c.Val * span))
			pts = append(pts, pos)
		case '\\':
			f = f.roll(c.Val)
		case '+':
			f = f.yaw(c.Val)
		}
	}
	return pts
}

func formatCmds(cmds []Cmd, scaled bool) string {
	var b strings.Builder
	for _, c := range cmds {
		switch c.Op {
		case 'A', 'B':
			if scaled {
				fmt.Fprintf(&b, "%c(%.6f*s) ", c.Op, c.Val)
			} else {
				fmt.Fprintf(&b, "%c(%.6f) ", c.Op, c.Val)
			}
		default:
			fmt.Fprintf(&b, "%c(%.4f) ", c.Op, c.Val)
		}
	}
	return strings.TrimSpace(b.String())
}

// String renders the L-system as text.
func (ls *LSystem) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Parametric 3D turtle L-system for the mirror-chain path\n")
	fmt.Fprintf(&b, "  A(s) = the curve, B(s) = its mirror image; \\(a) = roll about H, +(a) = yaw about U (degrees, right-handed)\n")
	fmt.Fprintf(&b, "  start position %.4f, heading H %.4f, up U %.4f\n", ls.Start, ls.Frame.H, ls.Frame.U)
	fmt.Fprintf(&b, "  chain: next solid translated by %v and mirrored by (x, y, z) -> %v\n", ls.Shift, ls.Mirror)
	pattern := make([]byte, len(ls.Hands))
	for i, h := range ls.Hands {
		pattern[i] = 'B'
		if h {
			pattern[i] = 'A'
		}
	}
	fmt.Fprintf(&b, "  step pattern: %s\n\n", pattern)
	fmt.Fprintf(&b, "axiom: %s\n", formatCmds(ls.Axiom, false))
	fmt.Fprintf(&b, "       (draw lengths are multiples of the span %.6f)\n\n", ls.Span)
	fmt.Fprintf(&b, "A(s) -> %s\n\n", formatCmds(ls.RuleA, true))
	fmt.Fprintf(&b, "B(s) -> %s\n", formatCmds(ls.RuleB, true))
	return b.String()
}

// Level returns the curve after n rewrites of A (level 1 is the solved path).
func (ls *LSystem) Level(n int) []vec3 {
	return ls.Draw(ls.expandN([]Cmd{{'A', 1}}, n), ls.Span)
}

// ChainLevel returns the three-solid chain (the axiom) after n rewrites.
func (ls *LSystem) ChainLevel(n int) []vec3 {
	return ls.Draw(ls.expandN(ls.Axiom, n), ls.Span)
}

func (ls *LSystem) expandN(cmds []Cmd, n int) []Cmd {
	for i := 0; i < n; i++ {
		cmds = ls.Expand(cmds)
	}
	return cmds
}

// IntersectionReport summarizes how a polyline touches itself.
type IntersectionReport struct {
	Segments         int
	RepeatedVertices int     // vertex positions visited more than once
	Touching         int     // non-adjacent segment pairs closer than the tolerance
	Backtracks       int     // consecutive segments that fold straight back onto each other
	MinGap           float64 // smallest distance between non-adjacent segments
	MinGapPair       [2]int
	Reach            float64 // MinGap is exact when below this (the longest segment); otherwise it is at least Reach
	Outside          int     // vertices outside Escher's solid (centered at the origin)
}

func (r IntersectionReport) Clean() bool {
	return r.RepeatedVertices == 0 && r.Touching == 0 && r.Backtracks == 0
}

func (r IntersectionReport) String() string {
	if math.IsInf(r.MinGap, 1) {
		return fmt.Sprintf("%d segments: %d repeated vertices, %d touching/crossing segment pairs, %d fold-backs, "+
			"no non-adjacent segments closer than %.6f, %d vertices outside the solid",
			r.Segments, r.RepeatedVertices, r.Touching, r.Backtracks, r.Reach, r.Outside)
	}
	return fmt.Sprintf("%d segments: %d repeated vertices, %d touching/crossing segment pairs, %d fold-backs, "+
		"smallest gap between non-adjacent segments %.6f (segments %d and %d), %d vertices outside the solid",
		r.Segments, r.RepeatedVertices, r.Touching, r.Backtracks, r.MinGap, r.MinGapPair[0], r.MinGapPair[1], r.Outside)
}

// CheckSelfIntersection reports repeated vertices, fold-backs, and the closest
// approach between non-adjacent segments (exact below the longest segment length).
func CheckSelfIntersection(pts []vec3, tol float64) IntersectionReport {
	n := len(pts) - 1
	r := IntersectionReport{Segments: n, MinGap: math.Inf(1)}

	seen := map[[3]int64]bool{}
	for _, p := range pts {
		k := [3]int64{int64(math.Round(p[0] / tol)), int64(math.Round(p[1] / tol)), int64(math.Round(p[2] / tol))}
		if seen[k] {
			r.RepeatedVertices++
		}
		seen[k] = true
		if !insideEscher(p, tol) {
			r.Outside++
		}
	}
	for i := 0; i+1 < n; i++ {
		a, b := pts[i+1].sub(pts[i]), pts[i+2].sub(pts[i+1])
		if a.dot(b) < -(1-1e-9)*a.length()*b.length() {
			r.Backtracks++
		}
	}
	r.Reach = 0
	for i := 0; i < n; i++ {
		r.Reach = math.Max(r.Reach, pts[i].dist(pts[i+1]))
	}
	scanNearbyPairs(pts, r.Reach, func(i, j int, d float64) {
		if d < r.MinGap || (d == r.MinGap && [2]int{i, j} != r.MinGapPair && i < r.MinGapPair[0]) {
			r.MinGap, r.MinGapPair = d, [2]int{i, j}
		}
		if d < tol {
			r.Touching++
		}
	})
	return r
}

// scanNearbyPairs calls visit(i, j, d) for every pair of non-adjacent segments
// i < j whose distance d is below reach, using a uniform grid so long curves
// don't need every pair compared.
func scanNearbyPairs(pts []vec3, reach float64, visit func(i, j int, d float64)) {
	n := len(pts) - 1
	if n < 3 || reach <= 0 {
		return
	}
	cell := reach
	key := func(p vec3) [3]int64 {
		return [3]int64{int64(math.Floor(p[0] / cell)), int64(math.Floor(p[1] / cell)), int64(math.Floor(p[2] / cell))}
	}
	grid := map[[3]int64][]int{}
	box := func(i int) (lo, hi [3]int64) {
		a, b := key(pts[i]), key(pts[i+1])
		for k := 0; k < 3; k++ {
			lo[k], hi[k] = min(a[k], b[k]), max(a[k], b[k])
		}
		return
	}
	for i := 0; i < n; i++ {
		lo, hi := box(i)
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				for z := lo[2]; z <= hi[2]; z++ {
					c := [3]int64{x, y, z}
					grid[c] = append(grid[c], i)
				}
			}
		}
	}
	// A segment within reach of segment i lies in a cell touching i's box
	// widened by one cell on every side.
	stamp := make([]int, n)
	for i := range stamp {
		stamp[i] = -1
	}
	for i := 0; i < n; i++ {
		lo, hi := box(i)
		for x := lo[0] - 1; x <= hi[0]+1; x++ {
			for y := lo[1] - 1; y <= hi[1]+1; y++ {
				for z := lo[2] - 1; z <= hi[2]+1; z++ {
					for _, j := range grid[[3]int64{x, y, z}] {
						if j < i+2 || stamp[j] == i {
							continue
						}
						stamp[j] = i
						if d := segmentDistance(pts[i], pts[i+1], pts[j], pts[j+1]); d < reach {
							visit(i, j, d)
						}
					}
				}
			}
		}
	}
}

func insideEscher(p vec3, tol float64) bool {
	x, y, z := math.Abs(p[0]), math.Abs(p[1]), math.Abs(p[2])
	return math.Max(x, y)+z <= 2+tol || math.Max(y, z)+x <= 2+tol || math.Max(x, z)+y <= 2+tol
}

// segmentDistance is the closest distance between segments p1q1 and p2q2
// (Ericson, Real-Time Collision Detection, 5.1.9).
func segmentDistance(p1, q1, p2, q2 vec3) float64 {
	d1, d2, r := q1.sub(p1), q2.sub(p2), p1.sub(p2)
	a, e, f := d1.dot(d1), d2.dot(d2), d2.dot(r)
	var s, t float64
	clamp := func(x float64) float64 { return math.Max(0, math.Min(1, x)) }
	switch {
	case a <= 1e-15 && e <= 1e-15:
		return r.length()
	case a <= 1e-15:
		t = clamp(f / e)
	default:
		c := d1.dot(r)
		if e <= 1e-15 {
			s = clamp(-c / a)
		} else {
			b := d1.dot(d2)
			denom := a*e - b*b
			if denom > 1e-15 {
				s = clamp((b*f - c*e) / denom)
			}
			t = (b*s + f) / e
			if t < 0 {
				t, s = 0, clamp(-c/a)
			} else if t > 1 {
				t, s = 1, clamp((b-c)/a)
			}
		}
	}
	return p1.add(d1.scale(s)).dist(p2.add(d2.scale(t)))
}
