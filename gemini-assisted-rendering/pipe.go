package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
)

// A pipe is the curve's center path drawn as a lit tube: easier to follow
// than flat triangles, which vanish when seen edge-on. The tube can be as
// thick as half the path's clearance without touching itself.

// segDist is the shortest distance between segments ab and cd.
func segDist(a, b, c, d vec3) float64 {
	sub := func(x, y vec3) vec3 { return vec3{x[0] - y[0], x[1] - y[1], x[2] - y[2]} }
	dot := func(x, y vec3) float64 { return x[0]*y[0] + x[1]*y[1] + x[2]*y[2] }
	clamp := func(x float64) float64 { return math.Max(0, math.Min(1, x)) }
	u, v, w := sub(b, a), sub(d, c), sub(a, c)
	A, B, C, D, E := dot(u, u), dot(u, v), dot(v, v), dot(u, w), dot(v, w)
	den := A*C - B*B
	var s, t float64
	if den > 1e-12 {
		s = clamp((B*E - C*D) / den)
	}
	t = clamp((B*s + E) / C)
	s = clamp((B*t - D) / A)
	p := vec3{a[0] + s*u[0], a[1] + s*u[1], a[2] + s*u[2]}
	q := vec3{c[0] + t*v[0], c[1] + t*v[1], c[2] + t*v[2]}
	return math.Sqrt(dot(sub(p, q), sub(p, q)))
}

// PathClearance is the smallest distance between two segments of the path
// that share no point (segments i and j with |i-j| >= 2).
func PathClearance(pts []vec3) float64 {
	if len(pts) < 4 {
		return math.Inf(1)
	}
	maxLen := 0.0
	for i := 1; i < len(pts); i++ {
		maxLen = math.Max(maxLen, math.Sqrt(sq(pts[i], pts[i-1])))
	}
	cell := maxLen
	type key [3]int
	grid := map[key][]int{}
	cellOf := func(p vec3) key {
		return key{int(math.Floor(p[0] / cell)), int(math.Floor(p[1] / cell)), int(math.Floor(p[2] / cell))}
	}
	for i := 0; i+1 < len(pts); i++ {
		k := cellOf(pts[i])
		grid[k] = append(grid[k], i)
	}
	best := math.Inf(1)
	for i := 0; i+1 < len(pts); i++ {
		k := cellOf(pts[i])
		for dx := -2; dx <= 2; dx++ {
			for dy := -2; dy <= 2; dy++ {
				for dz := -2; dz <= 2; dz++ {
					for _, j := range grid[key{k[0] + dx, k[1] + dy, k[2] + dz}] {
						if j < i+2 {
							continue
						}
						best = math.Min(best, segDist(pts[i], pts[i+1], pts[j], pts[j+1]))
					}
				}
			}
		}
	}
	return best
}

func sq(a, b vec3) float64 {
	return (a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2])
}

// SavePipeJSON writes the center path for the web viewer, with the radius
// the tube can safely have (40% of the clearance, so tubes never touch).
func SavePipeJSON(pts []vec3, filename string) error {
	cl := PathClearance(pts)
	round := func(x float64) float64 { return math.Round(x*1e5) / 1e5 }
	out := struct {
		Clearance float64      `json:"clearance"`
		Radius    float64      `json:"radius"`
		Points    [][3]float64 `json:"points"`
	}{Clearance: round(cl), Radius: round(0.4 * cl)}
	for _, p := range pts {
		out.Points = append(out.Points, [3]float64{round(p[0]), round(p[1]), round(p[2])})
	}
	b, err := json.Marshal(out)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filename, b, 0o644); err != nil {
		return err
	}
	if cl <= 1e-9 {
		fmt.Println("warning: the path touches or crosses itself, so no tube radius keeps it apart")
	}
	fmt.Printf("Saved %s (pipe: %d points, clearance %.4f, radius %.4f)\n", filename, len(pts), cl, 0.4*cl)
	return nil
}

// PieceMap is the similarity taking the whole curve onto one level-1 piece:
// x -> M x + T, traversed backwards when Rev. A piece's level-k path is its
// map applied to the whole level-(k-1) path (reversed when Rev).
type PieceMap struct {
	M   [3][3]float64 `json:"m"`
	T   [3]float64    `json:"t"`
	Rev bool          `json:"rev"`
}

func (c *IslandCurve) PieceMaps() []PieceMap {
	var out []PieceMap
	for _, pc := range c.Pieces {
		s := c.Syms[pc.Sym]
		var pm PieceMap
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				for k := 0; k < 3; k++ {
					pm.M[i][j] += c.Tile.acInv[i][k] * s[k][j]
				}
			}
		}
		t := matVecF(c.Tile.acInv, c.Tile.cart(pc.Vec[:c.Tile.n]))
		pm.T = [3]float64{t[0], t[1], t[2]}
		pm.Rev = pc.Rev
		out = append(out, pm)
	}
	return out
}

func (pm PieceMap) Apply(x vec3) vec3 {
	var y vec3
	for i := 0; i < 3; i++ {
		y[i] = pm.T[i]
		for j := 0; j < 3; j++ {
			y[i] += pm.M[i][j] * x[j]
		}
	}
	return y
}

// SavePieceMapsJSON writes the piece maps for the web viewer's zoom view.
func SavePieceMapsJSON(c *IslandCurve, filename string) error {
	b, err := json.Marshal(struct {
		Pieces []PieceMap `json:"pieces"`
	}{c.PieceMaps()})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filename, b, 0o644); err != nil {
		return err
	}
	fmt.Printf("Saved %s (%d piece maps)\n", filename, len(c.Pieces))
	return nil
}
