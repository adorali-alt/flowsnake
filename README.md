# flowsnake

Just for fun. Finds and renders a 3D version of the Gosper curve (the "flowsnake"): a
curve that fills [Escher's solid](https://mathworld.wolfram.com/EschersSolid.html)
the way the Gosper curve fills its hexagon-like island.

The 3D work is in Go, in `gemini-assisted-rendering/`. It searches for the curves,
shows them in a 3D viewer, and exports `.glb` models and L-system rules. The
original 2D/3D Python solver lives in `gosper-finder/`.

<img width="355" height="270" alt="Screenshot 2026-11-29 at 7 09 00 PM" src="https://github.com/user-attachments/assets/cffbf369-5cbf-4a1e-9e5b-f23b3d0d8813" />

<img width="355" height="332" alt="Screenshot 2026-11-29 at 7 10 11 PM" src="https://github.com/user-attachments/assets/974bf321-7466-4b8f-b38b-188996c9c8e2" />

<img width="369" height="330" alt="Screenshot 2026-11-29 at 7 10 48 PM" src="https://github.com/user-attachments/assets/154fefb5-8b3c-41f1-a836-9b924d1ccfa3" />


## Requirements

- Go 1.26 or newer: `brew install go`
- A display for the viewer (`-headless` runs without one)

## Running

Use the `./run` script from the repo root. It builds the program and then runs it.

```sh
./run help                          # list commands and common flags
./run faces                         # face ribbon (the 3D take on the 2D flag game)
./run faces -render lines -level 4  # same curve drawn through cell centers, finer
./run sierpinski -level 4           # space-filling line curve
./run test                          # run the test suite
```

In the viewer, drag with the mouse to rotate the object, scroll to zoom, and press space to turn spinning on or off (it spins on its own until you drag). Close the window to quit.

Each run writes its outputs to `out/`: a `.glb` model you can open in Blender or
any glTF viewer, and the L-system rules as text where the model has them.

### Commands

| Command | What it shows |
|---|---|
| `faces` | Edge-continuous ribbon: each cell contributes one triangle, colored in rainbow order along the curve. No triangle is ever used twice. |
| `sierpinski` | Space-filling line curve that fills the solid, center included, without crossing itself. |
| `cells` | Face path through all 48 cells, chained to the next solid by mirror images, plus its L-system. |
| `disphenoids` | Face path through the 48 disphenoids (mirror chain). |
| `flags` | The vertex/edge flag path; prints why it can't exist. |
| `island` | 3D Gosper islands: checks the method on 2D, then analyzes and renders all 24 candidate islands (see `GOSPER_ISLAND_PLAN.md`). |
| `surface` | An island's shape as a solid surface (`.glb` for Blender, `.stl` for ParaView or MeshLab), a grid of cross-sections through it, and straight-on views along its symmetry axes. `-island venueB\|plain`. |
| `gosper3d` | A 3D Gosper-type curve on the Escher-like fractal island, made of 27 turned copies of itself; prints its L-system. `-twist none\|120\|90`, or `-twist venueB` for the 125-piece curve with an irrational twist. |
| `raw` | Passes flags straight to the program (`./run raw -h` lists them all). |

### Useful flags

Add these after the command. They override the command's defaults.

| Flag | Meaning |
|---|---|
| `-level N` | Refinement level. Level 3 is a good start; 5 gets slow in the viewer. |
| `-render faces\|lines\|junctions\|ribbon` | `faces` and `gosper3d`: triangles or a line through cell/piece centers; `faces` also a line through junction edges; `gosper3d` also `ribbon`, one edge-continuous band through every piece (each piece's triangle plus a bridge to the next). |
| `-opacity X` | `faces` only: triangle opacity from 0 to 1 (default 0.35). |
| `-cycles N` | `faces` only: repeat the rainbow N times along the curve. |
| `-table N` | `faces` only: which rule table to use (0 by default; 1262 ranks most regular). |
| `-check` | Print continuity, repeat and self-intersection checks for each level. |
| `-png FILE` | Also save a snapshot of the line view as an image (for `faces`, add `-render lines`). |
| `-headless` | Compute and export without opening a window. |
| `-ghost FILE` | `faces` and `gosper3d`: also save the curve's host as a `.glb` (outer surface plus every cell's edges): the face model's tetrahedra at its level, or the island curve's 125 (or 27) level-1 copies of Escher's solid. |
| `-pipe FILE` | `faces` and `gosper3d`: also save the center path as JSON with a safe tube radius (40% of its clearance), for the web viewer's pipe; `gosper3d` also writes `<name>_pieces.json`, the 125 piece maps the viewer uses to draw any piece at the next level. The face model's center path crosses itself, so its clearance is 0. |
| `-solid FILE` | Also save Escher's solid's surface (48 triangles, same coordinates as every model) as a `.glb`. |

### Without the runner

```sh
go build -o gemini-assisted-rendering/main ./gemini-assisted-rendering
./gemini-assisted-rendering/main -model faces -level 3
go test ./gemini-assisted-rendering
```
