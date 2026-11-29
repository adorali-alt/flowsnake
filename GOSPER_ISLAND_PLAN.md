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
- [ ] Venue B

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
- **Venue B:** the scale-5 irrational twist (q = 2 + k, 125 pieces): check its
  island and orientations first, then search with the center criterion.
