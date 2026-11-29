package main

import (
	"math"
	"runtime"
	"sort"
	"sync"
)

// Scoring rule tables for regularity.
//
// Every rule satisfies the OwnFace rule, so every table keeps zero repeated
// triangles and edge continuity; tables differ only in the curve's texture.
// That texture is self-similar, so it's measured per state: each of the 6
// states is refined `depth` times on its own and its cell-center curve scored.

// TableScore measures how orderly a rule table's curve is (averaged over states).
type TableScore struct {
	Index      int     // table index: digit i (base len(alts)) picks state i's rule, states in sorted key order
	Straight   float64 // fraction of steps continuing in the same direction (higher = more orderly)
	TurnKinds  float64 // distinct turn angles (lower = more orderly)
	Locality   float64 // mean distance between cells k apart, over k^(1/3), relative to cell size (lower = more compact)
	Repetition float64 // fraction of steps whose (turn angle, step length) repeats the step 8 earlier (higher = more regular)
}

// RuleTable lists, per usable state (sorted keys), all of its rules.
type RuleTable struct {
	Keys []string
	Alts [][]FaceRule
}

func (fs *FaceScheme) RuleTable() RuleTable {
	var rt RuleTable
	m := map[string]bool{}
	for k := range fs.Rules {
		m[k] = true
	}
	rt.Keys = sortedKeys(m)
	for _, k := range rt.Keys {
		rt.Alts = append(rt.Alts, fs.allRules(fs.reps[k], 1000))
	}
	return rt
}

func (rt RuleTable) Size() int {
	n := 1
	for _, a := range rt.Alts {
		n *= len(a)
	}
	return n
}

// Apply installs table index idx into a copy of fs.
func (rt RuleTable) Apply(fs *FaceScheme, idx int) *FaceScheme {
	out := &FaceScheme{MarkRule: fs.MarkRule, OwnFace: fs.OwnFace, Rules: map[string]FaceRule{}, reps: fs.reps}
	for i, k := range rt.Keys {
		out.Rules[k] = rt.Alts[i][idx%len(rt.Alts[i])]
		idx /= len(rt.Alts[i])
	}
	return out
}

func curveMetrics(pts []vec3, cell float64) (straight, turnKinds, locality, repetition float64) {
	n := len(pts)
	type step struct{ angle, length int64 }
	var steps []step
	turns := map[int64]bool{}
	for i := 0; i+2 < n; i++ {
		a, b := pts[i+1].sub(pts[i]), pts[i+2].sub(pts[i+1])
		cos := a.dot(b) / (a.length() * b.length())
		ang := math.Acos(math.Max(-1, math.Min(1, cos))) * 180 / math.Pi
		if ang < 0.5 {
			straight++
		}
		ka := int64(math.Round(ang * 10))
		turns[ka] = true
		steps = append(steps, step{ka, int64(math.Round(b.length() / cell * 1000))})
	}
	straight /= float64(len(steps))
	for i := 8; i < len(steps); i++ {
		if steps[i] == steps[i-8] {
			repetition++
		}
	}
	repetition /= float64(len(steps) - 8)
	samples := 0
	for k := 1; k < n; k *= 2 {
		sum := 0.0
		for i := 0; i+k < n; i++ {
			sum += pts[i].dist(pts[i+k])
		}
		locality += sum / float64(n-k) / math.Cbrt(float64(k)) / cell
		samples++
	}
	return straight, float64(len(turns)), locality / float64(samples), repetition
}

// ScoreTable refines each usable state depth times and averages its metrics.
func (rt RuleTable) ScoreTable(base *FaceScheme, idx, depth int) TableScore {
	fs := rt.Apply(base, idx)
	s := TableScore{Index: idx}
	for _, k := range rt.Keys {
		rep := base.reps[k]
		leaves := fs.Refine([]FState{rep}, depth)
		var pts []vec3
		for _, l := range leaves {
			pts = append(pts, SCell{V: l.V}.centroid())
		}
		cell := SCell{V: leaves[0].V}.diameter()
		st, tk, lo, re := curveMetrics(pts, cell)
		s.Straight += st
		s.TurnKinds += tk
		s.Locality += lo
		s.Repetition += re
	}
	n := float64(len(rt.Keys))
	s.Straight /= n
	s.TurnKinds /= n
	s.Locality /= n
	s.Repetition /= n
	return s
}

// ScoreAllTables scores every table in parallel.
func (rt RuleTable) ScoreAllTables(base *FaceScheme, depth int) []TableScore {
	out := make([]TableScore, rt.Size())
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				out[i] = rt.ScoreTable(base, i, depth)
			}
		}()
	}
	for i := range out {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out
}

// RankTables orders tables by the sum of their ranks on the four metrics
// (each metric's better direction), best first.
func RankTables(scores []TableScore) []TableScore {
	n := len(scores)
	rank := make([]float64, n)
	add := func(less func(a, b TableScore) bool) {
		idx := make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(a, b int) bool { return less(scores[idx[a]], scores[idx[b]]) })
		for r, i := range idx {
			rank[i] += float64(r)
		}
	}
	add(func(a, b TableScore) bool { return a.Straight > b.Straight })
	add(func(a, b TableScore) bool { return a.TurnKinds < b.TurnKinds })
	add(func(a, b TableScore) bool { return a.Locality < b.Locality })
	add(func(a, b TableScore) bool { return a.Repetition > b.Repetition })
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return rank[order[a]] < rank[order[b]] })
	out := make([]TableScore, n)
	for i, o := range order {
		out[i] = scores[o]
	}
	return out
}
