# Plan: a 3D Gosper island and curve

The curves in `gemini-assisted-rendering/` fill Escher's solid with simple rules,
but they aren't Gosper-like in the strongest sense: the Gosper curve is made of
smaller copies of *itself*, while ours recurse inside cells. This plan aims at
the faithful version. Run the island work with `./run island`; code is in
`gemini-assisted-rendering/island*.go`.

## Background

The Gosper curve doesn't fill a hexagon. It fills the **Gosper island**, a
shape with a fractal boundary made of 7 smaller copies of itself that tiles the
plane. Precisely, the island is a **digit tile**: for a lattice L, a similarity
A that maps L into itself, and digits D (one lattice point per class of L
modulo A·L), it's the unique shape with X = A⁻¹(X + D). The curve is made of
|D| pieces, each the whole curve (forwards or backwards), turned by a symmetry,
shifted by a digit and shrunk by A.

In 3D we use the body-centered cubic (BCC) lattice, which Escher's solid tiles,
so Escher's solid plays the hexagon's role.

## What we've learned (the constraints)

1. **The scale must be an integer.** A similarity that maps a 3D lattice into
   itself has an integer scale, so the number of pieces is a perfect cube:
   8, 27, 64, 125, … (In 2D, Gosper's scale √7 is allowed.)
2. **Twists don't commute with the solid's rotations.** Gosper works because
   planar rotations commute: the twist keeps all 6 orientations usable. In 3D a
   twist conjugates rotations out of the lattice's symmetry group, so only
   orientations near the twist's axis survive:

   | Twist | Usable orientations (of 48) |
   |---|---|
   | at a symmetry angle (90°, 120°) | 48 |
   | at a rational non-symmetry angle (60°, 180°) | at most 12 |
   | at an irrational angle, scale 3 | 2–4 |

3. **Too few orientations means no curve.** With the island fixed, chains
   reach 3, 12, 9 and 20 of 27 pieces for 2, 4, 6 and 12 orientations, and no
   curve exists (exhaustive). Freeing the digits gives complete chains, but
   their islands overlap themselves.
4. **The machinery is trustworthy.** It reproduces the Gosper island
   (dimension 1.1292) and the twindragon (1.5236), rediscovers the Gosper curve
   in every search mode, and rejects look-alikes whose islands overlap.

## The reframe

Gosper's curve has three properties at once: an **irrational twist**, a **rich
set of orientations**, and **few pieces** (7). On a 3D lattice at scale 3 you
can't have all three, so there are two venues, each giving one up.

### Venue A: a symmetry-angle twist (maps 18 and 19)

27 pieces at scale 3, with the sub-islands arranged by a 120° (map 18) or 90°
(map 19) turn about one of the solid's axes. All 48 orientations stay usable.
These maps share the **plain island** (proved to tile, 48 symmetries, 91%
overlap with Escher's solid), so only the curve needs searching. The result
would be a twisted Peano-type curve on an Escher-like fractal island. Most
likely to succeed, but the twist repeats after a few levels, unlike Gosper's.

### Venue B: an irrational twist on a high-symmetry axis (more faithful)

Scale-3 irrational twists starve because their axes aren't high-symmetry axes.
On a 4-fold axis, the quaternion q = 2 + k gives a scale-5 map (125 pieces)
with an irrational twist of about 53.13° that maps the BCC lattice to itself.
Twists about that axis should keep about 8 orientations (Gosper keeps 6).
Structurally closest to Gosper, at the cost of 125 pieces. First checks: the
island tiles, and how many orientations survive.

## A smarter search

Use what made Gosper's curve special as filters instead of brute force:
- **Endpoints chain:** q − p is a lattice vector, so curves on neighboring
  islands join end to start (true for Gosper).
- **Endpoints at high-symmetry points:** points fixed by some symmetry of the
  lattice, as Gosper's sit at hexagon corners.
- **Symmetry reduction:** curves related by a symmetry that commutes with the
  map count once.

These are heuristics: each must still find the Gosper curve in 2D before it's
trusted.

## Success criteria

A result counts if:
- the island tiles space and is connected;
- the drawing through the centers of the pieces, in curve order, is
  self-avoiding through level 3 (the standard drawing for 3D curves; see the
  Venue A results for why joining junction points is the wrong test in 3D);
- the endpoints chain by a lattice vector;
- and, as a rough elegance measure, it uses few piece types and keeps
  symmetry.

## Order

1. Add the filters and confirm they still find the Gosper curve in 2D.
2. Venue A: search maps 18 and 19 (and the untwisted map 23 as a control),
   check the criteria, render the best.
3. Venue B: check the scale-5 island and its orientations, then search.

## Status

- [x] Island machinery, validated on Gosper and the twindragon
- [x] All 24 scale-3 islands on the BCC lattice (all tile; see results)
- [x] Twisted scale-3 maps: no valid curve (constraints 2 and 3)
- [x] Filters, validated on Gosper
- [x] Venue A: curves meeting every criterion on the plain island, untwisted and with 120°/90° twists
- [x] Venue B: a 125-piece curve with an irrational twist, found with a SAT solver

## Results so far

### Scale-3 islands

There are 24 scale-3 similarities of the BCC lattice up to symmetry. With the
27 digits closest to Escher's solid, every one gives a connected island that
tiles space with a fractal boundary:

| Maps | Twist | Boundary dimension | Island symmetries | Overlap with Escher's solid |
|---|---|---|---|---|
| plain scaling and symmetry twists (0–4, 16–19, 23) | none / symmetry angle | 2.3347 | up to 48 | 0.91 |
| 60° and 180° (5, 9, 12, 14, 20, 22) | rational | 2.4231 | 4–12 | 0.79–0.80 |
| 70.53° and 109.47° (10, 13, 15, 21) | irrational | 2.4448 | 4 | 0.77–0.79 |
| 131.81° and 146.44° (6, 7, 8, 11) | irrational | 2.446–2.447 | 2 | 0.76–0.77 |

All the untwisted and symmetry-twisted maps give the same island (the plain
island): the island and its digits are symmetric under the solid's
symmetries, so combining scaling with one of them changes the map, not the
shape.

### Curves on twisted islands

| Search | Result |
|---|---|
| island fixed, pieces turned by island symmetries (all 14 twisted maps) | no curve, exhaustive; longest chains 3–20 of 27 |
| island fixed, 12 usable orientations (maps 5, 9, 14, 22) | no curve, exhaustive; longest chain 20 of 27 |
| free digits, map 12 | 22 complete curves, all with overlapping islands and crossing drawings (176 endpoint pairs hit the step limit) |

### Venue A (in progress)

Filters (`CurveFilters` in `islandcurve.go`): endpoints chain, endpoints at
high-symmetry points, symmetry reduction, and a self-avoiding level-1 drawing
built in during the search. On Gosper they cut 4,452 endpoint pairs to 3 and
still find the Gosper curve. The search treats choices with the same digit
and end point as one, remembers dead ends, and runs endpoint pairs in parallel.

Maps 18 and 19 use the plain island's digits, so their island is provably the
plain island, and pieces may use all 48 of its symmetries.

- **Valid curves exist** on the plain island (map 23) and with the 120° and 90°
  twists (maps 18, 19): 27 pieces, endpoints at high-symmetry points that
  chain, filling the proven plain island. These are genuine 3D Gosper-type
  curves, but their level-1 drawings revisit junction points.
- **With self-avoiding level-1 drawings:** at least 40 curves on the plain
  island (exhaustive at 20 per endpoint pair), but none stays self-avoiding at
  level 2; the best has 41 repeated points and 161 contacts, almost all
  between non-consecutive pieces.
- **Disproved idea:** "junctions other than p and q avoid the island's
  boundary" isn't what keeps Gosper's drawings clean: 3 of Gosper's 6 interior
  junctions lie on its boundary. (`InIsland` and `OnOuterBoundary` in
  `island.go` decide this exactly for rational points.)

**Correction: the drawing criterion.** Joining junction points works for
Gosper in 2D, but not for 3D curves: the classic 3D Peano curve, built
explicitly, revisits 12 corners in its level-1 junction drawing. 3D curves
(Peano, Hilbert) are drawn through the centers of their pieces, and the Peano
curve's center drawing is self-avoiding at every level checked (gaps 1/3, 1/9,
1/27). The junction-point self-avoidance filter had been excluding valid curves.

**Result: Venue A succeeds.** With the center-drawing criterion, each map has
curves meeting every success criterion:

| Map | Endpoints (chain by a lattice shift) | Reversed pieces | Center drawing |
|---|---|---|---|
| plain (23) | (0,2,0) → (−2,0,−2) | 9 | self-avoiding through level 3 |
| 120° twist (18) | (0,0,−2) → (−2,−2,0) | 15 or 19 | self-avoiding through level 3 |
| 90° twist (19) | (2,0,0) → (0,2,−2) | 9 | self-avoiding through level 3 |

Each is 27 turned, shrunken copies of itself filling the plain island (fractal
boundary, tiles space, 91% overlap with Escher's solid), so curves on
neighboring islands join end to start. They use 13–14 piece types (an
orientation plus a direction), more than Gosper's 2, so they're less economical
than the flowsnake. At level 3 the 120° twisted curve fills the Escher-like star in
compact regions, like the Sierpiński curve.

Open: the same short search didn't rediscover the Peano curve on the cube (two
endpoint pairs hit the step limit), though the hand-built Peano curve passes
every check; a search-budget gap, not a criterion problem.

### Next

- **Venue A, finish:** done. `./run gosper3d` (option `-twist none|120|90`,
  default 120) finds the curve, prints its L-system to
  `out/gosper3d_lsystem.txt` (axiom C, rule C → P1 … P27 with each piece's
  shift, turn and direction; a test parses it back and rebuilds the curve),
  saves `out/gosper3d.glb` and `out/gosper3d.png`, and opens the viewer with
  the center drawing inside Escher's solid.
- **Venue B:** see below.

### Venue B (first steps)

The map is x → q·x·q̄ for q = 2 + k: in Cartesian coordinates
[(3, −4, 0), (4, 3, 0), (0, 0, 5)], a rotation by about 53.13° (cos = 3/5, an
irrational angle) about the z axis, a 4-fold axis of Escher's solid, combined
with scaling by 5. It maps the BCC lattice to itself. With the 125 digits
closest to Escher's solid (`VenueBTile` in `island.go`; included in
`./run island`):

| Property | Venue B | Compare |
|---|---|---|
| tiles space | yes | |
| connected | yes | |
| boundary dimension | 2.337 (ρ = 43) | scale-3 islands 2.33–2.45 |
| neighboring islands touched | 18 | 26 at scale 3 |
| overlap with Escher's solid (level 2) | 0.84 | plain island 0.91 |
| usable orientations | **8** | 2–4 for scale-3 irrational twists; Gosper 6 |

The prediction held: putting the irrational twist on a 4-fold axis keeps a
rich set of orientations, the structural setup closest to Gosper's.

**Next:** the curve search, lean first. With 125 pieces the chains are much
longer than at scale 3, so start with the filters that worked for venue A
(endpoints chain and sit at high-symmetry points, symmetry reduction, center
drawing checked on complete curves) and a short budget, and read what the
chain lengths say before scaling anything up.

### Venue B curve search (first runs)

Filters as in venue A (endpoints chain and sit at high-symmetry points,
symmetry reduction; center drawing checked on complete curves) leave **62
endpoint pairs** out of about 4 million combinations.

Two bugs found and fixed along the way (neither affected earlier results,
which had at most 27 digits):
- the dead-end memory stored used digits in a 64-bit mask, silently dropping
  digits 64–124; it now uses 128 bits;
- the island's neighbor list is computed lazily and was being computed by
  several search threads at once; it's now computed before the parallel search.

Two cheap additions to the search: prune when the unused sub-islands stop
being connected to the current piece or none of them can hold the final piece
(ending at q), and try the most constrained sub-islands first (Warnsdorff's
rule). Neither excludes any curve.

| Run | Longest chain | Pairs out of budget | Time |
|---|---|---|---|
| 1M steps per pair | 124 / 125 | 6 | 9 s |
| 10M steps per pair | 124 / 125 | 4 | 62 s |

**Why it stalls one short:** the pruning ensures some unused sub-island can
hold the final piece, but not that the last one left has a piece starting at
the exact junction the chain arrives at. More budget doesn't help; foresight
does.

**Next (structural, not more compute):** search from both ends. Grow chains
backward from q as well as forward from p, and join a forward half and a
backward half that meet at the same junction using disjoint sub-islands. This
is the standard remedy for long-path searches that keep missing the final
connection.

### Venue B: the two-ended search

`CurveFilters.BackwardTable` lists every chain of the last pieces into q
(keyed by start junction and the sub-islands used, level by level up to a size
cap), and the forward search joins one as soon as the remaining sub-islands
match. It still finds the Gosper curve and the venue A curve.

On venue B (200,000-entry table, 1M steps per endpoint pair, 11 s):

| | |
|---|---|
| backward table depth | 20 pieces (complete to that depth) |
| forward states close enough to try a join | 11,462 |
| ...arriving at a junction some backward chain starts from | 9,689 |
| ...with exactly the right remaining sub-islands | **0** |

So the geometry matches but the remaining sets never do: for every forward
chain that got close, no way exists to finish with exactly its remaining
sub-islands. That points to an invariant, not bad luck.

**Parity and connectivity settle two-thirds of the endpoint pairs.** For
each pair, build the "can follow" graph on sub-islands (i → j when a piece in
i can end where a piece in j starts). A path through all 125 sub-islands needs
this graph connected, and if it's two-colorable, the path alternates colors,
so the two color classes can differ by at most one. (A first, offline version
of this check only compared start and end colors and wrongly counted some
pairs as allowed; the classes are badly unbalanced, e.g. 53 vs 72.)

| Endpoint pairs | Count | Status |
|---|---|---|
| can-follow graph disconnected | 22 | impossible |
| two-colorable but unbalanced | 19 | impossible |
| neither | 21 | open (where the 124-of-125 chains are) |

Both checks now run inside the search at every step: the connectivity check
uses the can-follow graph (sharper than "sub-islands touch"), and for
two-colorable graphs the unused sub-islands must stay balanced, with the
final piece on the right color. Neither excludes any curve.

### Options from here

1. **Use parity inside the search.** Done (above): it settles 41 of 62 pairs
   but doesn't change the open 21, whose graphs aren't two-colorable.
2. **Look for a finer invariant** for the 21 open pairs (e.g. a coloring by
   junction type, or by orientation class), since the failed joins there
   still point to one.
3. **Revisit the endpoint filter.** Gosper's endpoints are high-symmetry
   points, but at scale 5 the right endpoints might not be; relaxing that
   filter widens the 62 pairs.

### Venue B: a potential invariant

Code: `islandinvariant.go`. A curve is a trail through junction points: each
piece steps from its start junction to its end junction, and each sub-island
contributes one step. If a value φ on junction points makes every possible
piece of each sub-island d change φ by the same Δ_d, then along any curve the
changes telescope: **φ(q) − φ(p) = Σ_d Δ_d.** A φ that breaks this proves no
curve exists. The valid φ form a linear space, so checking is Gaussian
elimination (mod 2 with bit vectors, or mod any prime with sparse rows).

- **Sound:** never flags a known curve (12 Gosper curves, the venue A curves),
  mod 2, 3, 5, 7 or a large prime; the two mod-2 implementations agree.
- **Mod 2 rules out 60 of venue B's 62 endpoint pairs** in 85 ms, including
  most of the 21 that parity left open: the failed joins were an invariant.
- **The 2 survivors are one endpoint pair in both directions:**
  p = (0, 0, −2) ↔ q = (2, −2, 0). No modulus rules it out (2, 3, 5, 7, or a
  large prime standing in for rational values), so linear invariants of this
  kind are exhausted for it.
- **Search on that pair** (20M steps per direction, all pruning, two-ended):
  chains reach 124 of 125 with 54,690 join attempts (49,246 at known
  junctions), no curve. `CurveFilters.Mod2Invariant` skips the ruled-out
  pairs automatically.

### Next for venue B

One endpoint pair is left. Options:
1. **Decide it exactly with a SAT/ILP solver.** "Choose one piece per
   sub-island so the steps form a trail from p to q" is a finite constraint
   problem; a solver settles yes or no definitively, which DFS can't.
2. **Relax the endpoint filter.** Every high-symmetry endpoint pair but one is
   now proven impossible; the right endpoints at scale 5 may not be
   high-symmetry points. The invariant makes screening a wider set cheap.

### Venue B: solved with a SAT solver

**Reformulation.** A curve is an Euler trail: each sub-island picks one step
(start junction → end junction), and the chosen steps must form a trail from
p to q that uses each step once. By Euler's theorem that holds exactly when
every junction is balanced (as many chosen steps leave as arrive, except one
extra leaving p and one extra arriving at q) and the chosen steps are
connected. So: one step per sub-island, plus a balance count at each
junction (cardinality constraints), with connectivity added lazily as cuts
("a chosen step inside a stranded component needs a step crossing its
boundary"). No positions are needed, unlike a direct path encoding. (The
potential invariant above is the linear shadow of these balance counts.)

`tools/euler_sat.py` (python-sat with CaDiCaL) solves it; Go exports the
problem (`EulerProblemFor`) and verifies answers independently
(`CurveFromSteps`, `Validate`).

**Result on the last open endpoint pair** p = (0, 0, −2) → q = (2, −2, 0):
238 junction points, 2,000 candidate steps, **SAT in 2.3 s after 27
connectivity cuts**. All 30 Euler trails extracted from the solution are
valid curves; 5 have center drawings self-avoiding through level 2, and the
saved one is clean **through level 3 (1,953,124 segments, none touching)**.
The Gosper case comes out SAT too, as a check.

The curve: 125 pieces (60 run backwards), each the whole curve turned by one
of the island's 8 symmetries, shifted and shrunk by A (scale 5, rotation
53.13°, an irrational angle); endpoints chain by the lattice vector (2, −2, 2);
it fills the scale-5 island (tiles space, fractal boundary of dimension
2.337, 84% overlap with Escher's solid). It's saved as its L-system in
`gemini-assisted-rendering/venueB_curve.txt`, built into the program, and
checked from scratch by `TestVenueBCurve`. View it with
`./run gosper3d -twist venueB`.

Both gosper3d curves render through faces by default, like the face model:
one triangle per piece (its entry point, center and exit point), rainbow
along the curve, semi-transparent (`-opacity`, `-cycles`); `-render lines`
gives the center drawing. The face view caps the level so the viewer stays
under about 200,000 triangles (venue B shows level 2).

**This is the closest analog to Gosper reached:** a self-similar curve made of
smaller turned copies of itself, filling a fractal island that tiles space and
starts from Escher's solid, with an irrational twist and a cyclic set of
orientations around an axis (8 here, 6 for Gosper). The price of 3D is the
piece count: 125 instead of 7.

### Seeing the islands' shapes

`./run surface` (`-island venueB` or `plain`) exports an island's surface and
views of it (code in `islandsurface.go`). The level-k island is a union of
small copies of Escher's solid, all in the same orientation, and neighboring
copies meet face to face, so the surface is exactly the triangles that occur
once; every extracted surface is closed. Outputs in `out/`:
- `surface_<island>_l<k>.glb` and `.stl`: the surface, colored by top-level
  sub-island (Blender, ParaView, MeshLab);
- `..._slices.png`: 3×3 cross-sections perpendicular to the twist axis,
  colored by sub-island, with Escher's solid's own cross-section in gray;
- `..._view_{z,111,x,oblique}.png`: opaque, lit, straight-on views.

Venue B at level 2 has 88,752 surface triangles; the plain island at level 3
has 105,456. In venue B's slices the twist shows plainly: near the ends a
few fringed sub-islands sit inside the cross-shaped tips of Escher's solid,
and toward the middle the sub-islands form grids at angles that rotate from
slice to slice, spilling past Escher's outline in places and falling short
in others.
