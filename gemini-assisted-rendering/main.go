package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/solarlune/tetra3d"
)

const (
	screenWidth  = 640
	screenHeight = 480
)

type Game struct {
	Scene  *tetra3d.Scene
	Camera *tetra3d.Camera
	Solid  *tetra3d.Model    // wireframe of the 48 tetrahedra
	Path   []tetra3d.Vector3 // curve through the tetrahedra, in the Solid's local space
	Faces  [][3]vec3         // filled triangles in curve order (faces model), in the Solid's local space
	Style  FaceStyle
	// FaceColors, if set, colors each face directly (e.g. by sub-island)
	// instead of the rainbow along the curve.
	FaceColors [][3]float64

	white *ebiten.Image
	tris  []screenTri

	autoRotate   bool // spin on its own until the user drags
	dragging     bool
	lastX, lastY int
	verts        []ebiten.Vertex
	idx          []uint32
}

type screenTri struct {
	p     [3]tetra3d.Vector3 // screen x, y and depth
	color [3]float64
	depth float32
}

// NewGame builds a scene holding all tetrahedra and the solved path.
func NewGame(tetras []Tetrahedron, path []tetra3d.Vector3, faces [][3]vec3, style FaceStyle) *Game {
	scene := tetra3d.NewScene("Escher")

	verts := make([]tetra3d.VertexInfo, 0, len(tetras)*4)
	indices := make([]int, 0, len(tetras)*12)
	for i, t := range tetras {
		for _, v := range t.Vertices {
			verts = append(verts, tetra3d.NewVertex(v.X, v.Y, v.Z, 0, 0))
		}
		b := i * 4
		indices = append(indices, b, b+1, b+2, b, b+1, b+3, b, b+2, b+3, b+1, b+2, b+3)
	}

	mesh := tetra3d.NewMesh("Tetras", verts...)
	mat := tetra3d.NewMaterial("Tetras")
	mat.Shadeless = true        // Don't need lights to see it
	mat.BackfaceCulling = false // See through to the back edges
	mesh.AddMeshPart(mat, indices...)

	solid := tetra3d.NewModel("Solid", mesh)
	scene.Root.AddChildren(solid)

	camera := tetra3d.NewCamera(screenWidth, screenHeight)
	camera.SetLocalPosition(0, 0, 12)
	scene.Root.AddChildren(camera)

	white := ebiten.NewImage(3, 3)
	white.Fill(color.White)
	return &Game{
		Scene:      scene,
		Camera:     camera,
		Solid:      solid,
		Path:       path,
		Faces:      faces,
		Style:      style,
		white:      white.SubImage(image.Rect(1, 1, 2, 2)).(*ebiten.Image),
		autoRotate: true,
	}
}

// coordinate system: (+X = Right, +Y = Up, +Z = Backward [towards the camera])
func (g *Game) Update() error {
	// space toggles spinning on its own
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.autoRotate = !g.autoRotate
	}

	// drag with the left mouse button to turn the object (spinning stops)
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		x, y := ebiten.CursorPosition()
		if g.dragging {
			g.Solid.SetLocalRotation(dragRotation(g.Solid.LocalRotation(), float32(x-g.lastX), float32(y-g.lastY)))
		}
		g.dragging, g.lastX, g.lastY = true, x, y
		g.autoRotate = false
	} else {
		g.dragging = false
	}

	if g.autoRotate {
		// Rotate(x, y, z, angle) - 1.0 marks the axis to rotate around
		g.Solid.Rotate(0, 1, 0, 0.01)
		g.Solid.Rotate(1, 0, 0, 0.005)
	}

	// Zooming logic
	_, wheelY := ebiten.Wheel()
	if wheelY != 0 {
		pos := g.Camera.LocalPosition()
		// Cast float64 wheel input to float32 for 3D math
		pos.Z -= float32(wheelY) * 0.5
		g.Camera.SetLocalPositionVec(pos)
	}

	return nil
}

// dragRotation turns rot by a mouse drag of (dx, dy) pixels about the
// screen's axes: horizontal drags turn about the vertical axis, vertical
// drags tilt about the horizontal axis. tetra3d applies matrices to row
// vectors (v·M), so multiplying on the right turns in world (screen) space
// rather than about the object's own axes.
func dragRotation(rot tetra3d.Matrix4, dx, dy float32) tetra3d.Matrix4 {
	const perPixel = 0.01 // radians
	return rot.Mult(tetra3d.NewMatrix4Rotate(0, 1, 0, dx*perPixel)).Mult(tetra3d.NewMatrix4Rotate(1, 0, 0, dy*perPixel))
}

func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(color.RGBA{20, 20, 25, 255})

	// All 48 tetrahedra in a light gray wireframe.
	g.Camera.DrawDebugWireframe(screen, g.Scene.Root, tetra3d.NewColor(0.4, 0.4, 0.45, 1))

	if len(g.Faces) > 0 {
		g.drawFaces(screen)
	}
	defer ebitenutil.DebugPrint(screen, "drag: rotate   scroll: zoom   space: spin on/off")

	// The path in glowing color, shading from white (entry) to orange (exit).
	transform := g.Solid.Transform()
	for i := 0; i < len(g.Path)-1; i++ {
		a := g.Camera.WorldToScreenPixels(transform.MultVec(g.Path[i]))
		b := g.Camera.WorldToScreenPixels(transform.MultVec(g.Path[i+1]))
		t := float64(i) / float64(len(g.Path)-1)
		c := color.RGBA{255, uint8(255 - 100*t), uint8(255 - 255*t), 255}
		vector.StrokeLine(screen, a.X, a.Y, b.X, b.Y, 2, c, true)
	}
}

// drawFaces paints the triangles back to front (painter's algorithm, which is
// also the order alpha blending needs), in rainbow order along the curve,
// semi-transparent, and shaded by how squarely each faces the camera.
func (g *Game) drawFaces(screen *ebiten.Image) {
	transform := g.Solid.Transform()
	g.tris = g.tris[:0]
	n := len(g.Faces)
	for i, f := range g.Faces {
		var w [3]tetra3d.Vector3
		var tri screenTri
		for k, v := range f {
			w[k] = transform.MultVec(tetra3d.Vector3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
			tri.p[k] = g.Camera.WorldToScreenPixels(w[k])
			tri.depth += tri.p[k].Z
		}
		normal := w[1].Sub(w[0]).Cross(w[2].Sub(w[0])).Unit()
		toCam := g.Camera.WorldPosition().Sub(w[0]).Unit()
		light := 0.35 + 0.65*math.Abs(float64(normal.Dot(toCam)))
		c := g.Style.FaceColor(i, n)
		if g.FaceColors != nil {
			c = g.FaceColors[i]
		}
		tri.color = [3]float64{c[0] * light, c[1] * light, c[2] * light}
		g.tris = append(g.tris, tri)
	}
	sort.Slice(g.tris, func(a, b int) bool { return g.tris[a].depth > g.tris[b].depth })
	// ebiten blends with premultiplied alpha, so scale the color by the opacity
	a := float32(g.Style.Opacity)
	g.verts, g.idx = g.verts[:0], g.idx[:0]
	for _, t := range g.tris {
		base := uint32(len(g.verts))
		for _, p := range t.p {
			g.verts = append(g.verts, ebiten.Vertex{
				DstX: p.X, DstY: p.Y, SrcX: 1, SrcY: 1,
				ColorR: float32(t.color[0]) * a, ColorG: float32(t.color[1]) * a, ColorB: float32(t.color[2]) * a, ColorA: a,
			})
		}
		g.idx = append(g.idx, base, base+1, base+2)
	}
	screen.DrawTriangles32(g.verts, g.idx, g.white, nil)
}

func (g *Game) Layout(w, h int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	headless := flag.Bool("headless", false, "solve and export without opening a window")
	out := flag.String("out", "gosper_path.glb", "where to write the solved path as a .glb")
	model := flag.String("model", "flags", `"flags": vertex/edge path, one edge per flag (24 disphenoids, like the Python 3D game); "cells": face path through all 48 cone cells; "disphenoids": face path through all 48 disphenoids (24 core + 24 apex); "sierpinski": vertex-to-vertex path through the 48 disphenoids with in-cell recursion (space-filling); "faces": edge-continuous face strip, each cell contributing one triangle, 8-way recursion; "island": 3D Gosper islands (GOSPER_ISLAND_PLAN.md phases 0-1), headless; "gosper3d": the Gosper-type curves on the islands (GOSPER_ISLAND_PLAN.md); "surface": an island's surface, cross-sections and straight-on views`)
	mirror := flag.Bool("mirror", false, "cells and disphenoids models: chain alternating mirror-image solids instead of pure translates")
	level := flag.Int("level", 1, "cells -mirror, sierpinski, faces: rewrite the L-system this many times for the viewer and .glb (1 = the solved path)")
	check := flag.Bool("check", false, "cells -mirror, sierpinski, faces: check levels 1..level for self-intersection")
	noncrossing := flag.Bool("noncrossing", true, "sierpinski only: search for a top-level path whose drawn curve never crosses itself (pruned at levels 1-3, confirmed at level 4)")
	render := flag.String("render", "faces", `faces and gosper3d models: "faces" draws one triangle per piece, "lines" the curve through piece centers; gosper3d also "ribbon" (edge-continuous band through every piece); faces model also "junctions" (through junction-edge midpoints)`)
	table := flag.Int("table", 0, "faces model: which rule table to use (index into the 46,656 OwnFace tables; see facecurve_score.go)")
	twist := flag.String("twist", "120", `gosper3d only: "none", "120" or "90" (plain island, 27 pieces), or "venueB" (scale 5, irrational twist, 125 pieces)`)
	islandName := flag.String("island", "venueB", `surface only: "plain" (27 pieces, the venue-A island) or "venueB" (125 pieces, irrational twist)`)
	pngOut := flag.String("png", "", "also save an offscreen snapshot of the line view to this .png (any model with a line path)")
	opacity := flag.Float64("opacity", DefaultFaceStyle.Opacity, "faces and gosper3d models: face opacity, 0-1 (lower makes the ribbon easier to follow through itself)")
	cycles := flag.Float64("cycles", DefaultFaceStyle.Cycles, "faces and gosper3d models: how many times the rainbow (red to violet) repeats along the curve")
	lsysOut := flag.String("lsystem", "gosper_lsystem.txt", "cells -mirror and sierpinski: where to write the L-system rules")
	pipeOut := flag.String("pipe", "", "faces, gosper3d: also save the center path (and a safe tube radius) as JSON for the web viewer's pipe")
	ghostOut := flag.String("ghost", "", "faces, gosper3d: also save the curve's host (fill + every cell's edges) to this .glb: the face model's cells at its level, or an island curve's level-1 copies of Escher's solid")
	solidOut := flag.String("solid", "", "also save Escher's solid's surface (the reference shape, same coordinates as every model) to this .glb")
	flag.Parse()

	if *solidOut != "" {
		surf := EscherSurface()
		gray := make([][3]float64, len(surf))
		for i := range gray {
			gray[i] = [3]float64{0.85, 0.85, 0.9}
		}
		if err := SaveFacesGLBColored(surf, gray, *solidOut); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Saved", *solidOut)
	}

	var cells []Tetrahedron
	var path []tetra3d.Vector3
	var faces [][3]vec3
	var faceColors [][3]float64
	style := DefaultFaceStyle
	switch *model {
	case "gosper3d":
		style = FaceStyle{Opacity: math.Max(0, math.Min(1, *opacity)), Cycles: *cycles}
		cells, path, faces = runGosper3D(*level, *twist, *check, *lsysOut, *render, *out, *pngOut, *ghostOut, *pipeOut, style)
	case "surface":
		faces, faceColors = runSurface(*islandName, *level, filepath.Dir(*out))
		cells = BuildDisphenoidCells()
		style = FaceStyle{Opacity: 1, Cycles: 1}
	case "island":
		runIslands(*level, filepath.Dir(*out))
		return
	case "faces":
		style = FaceStyle{Opacity: math.Max(0, math.Min(1, *opacity)), Cycles: *cycles}
		cells, path, faces = runFaces(*level, *render, *check, *out, *ghostOut, *pipeOut, style, *table)
	case "flags":
		cells, path = runFlags()
	case "sierpinski":
		cells, path = runSierpinski(*mirror, *level, *check, *noncrossing, *lsysOut)
	case "disphenoids":
		cells, path = runDisphenoids(*mirror)
	case "cells":
		cells, path = runCells(*mirror, *lsysOut, *level, *check)
	default:
		log.Fatalf("unknown -model %q (want flags, cells, disphenoids, sierpinski, faces, island, gosper3d, or surface)", *model)
	}

	if faces != nil {
		// the face-drawing models save their own triangles
	} else if path != nil {
		sticks := make([][2]int, 0, len(path)-1)
		for i := 1; i < len(path); i++ {
			sticks = append(sticks, [2]int{i - 1, i})
		}
		if err := SaveToGLB(path, sticks, *out); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Saved", *out)
	} else if *headless {
		os.Exit(1)
	}

	if *pngOut != "" && path != nil {
		var pts []vec3
		for _, p := range path {
			pts = append(pts, toVec3(p))
		}
		if err := RenderPNG(pts, *pngOut, 640); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Saved", *pngOut)
	}

	if *headless {
		return
	}

	ebiten.SetWindowTitle("Tetra3D - Escher's Solid Gosper Path")
	game := NewGame(cells, path, faces, style)
	game.FaceColors = faceColors
	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}

// runGosper3D finds the venue-A curve (GOSPER_ISLAND_PLAN.md), writes its
// L-system, and returns its center drawing at the given level, shown inside
// Escher's solid for reference.
func runGosper3D(level int, twist string, check bool, lsysOut, render, out, pngOut, ghostOut, pipeOut string, style FaceStyle) ([]Tetrahedron, []tetra3d.Vector3, [][3]vec3) {
	if level < 1 {
		level = 3
	}
	t0 := time.Now()
	var c *IslandCurve
	var title string
	var err error
	if twist == "venueB" {
		c, title, err = VenueBCurve()
	} else {
		c, title, err = SolveVenueA(twist)
	}
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Found the curve (%s) in %v: %v\n", title, time.Since(t0).Round(time.Second), c)
	if check {
		for n := 1; n <= level; n++ {
			fmt.Printf("level %d center drawing: %v\n", n, c.CheckCenters(n))
		}
	}
	if err := os.WriteFile(lsysOut, []byte(c.LSystemText(title)), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Saved", lsysOut)
	if ghostOut != "" {
		fill, edges := c.Host(1)
		saveGhost(fill, edges, ghostOut)
	}
	if pipeOut != "" {
		var pts []vec3
		for _, p := range c.CenterPoints(level) {
			pts = append(pts, asVec3(p))
		}
		if err := SavePipeJSON(pts, pipeOut); err != nil {
			log.Fatal(err)
		}
		if err := SavePieceMapsJSON(c, strings.TrimSuffix(pipeOut, ".json")+"_pieces.json"); err != nil {
			log.Fatal(err)
		}
	}
	cells := BuildDisphenoidCells()

	if render == "lines" {
		var path []tetra3d.Vector3
		for _, p := range c.CenterPoints(level) {
			path = append(path, tetra3d.Vector3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		}
		fmt.Printf("Level %d: %d pieces\n", level, len(path))
		return cells, path, nil
	}

	// faces: one triangle per piece (entry point, center, exit point); keep
	// the count drawable by the viewer
	pieces := len(c.Pieces)
	for level > 1 && math.Pow(float64(pieces), float64(level)) > 200000 {
		level--
		fmt.Printf("Face view capped at level %d (%d^%d triangles); use -render lines for deeper levels\n", level, pieces, level+1)
	}
	faces := c.Faces(level)
	if render == "ribbon" {
		faces = c.Ribbon(level)
	}
	if err := SaveFacesGLB(faces, style, out); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Level %d: %d faces. Saved %s\n", level, len(faces), out)
	if pngOut != "" {
		if err := RenderFacesPNG(faces, style, pngOut, 720); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Saved", pngOut)
	}
	return cells, nil, faces
}

// runSurface exports an island's surface (.glb, .stl), a grid of
// cross-sections perpendicular to the twist axis, and straight-on views
// along the symmetry axes, and returns the surface for the viewer.
func runSurface(name string, level int, outDir string) ([][3]vec3, [][3]float64) {
	var tile *DigitTile
	var err error
	switch name {
	case "plain":
		tile = VenueATiles()["plain (map 23)"]
		err = tile.Init()
		if level < 2 {
			level = 3
		}
	case "venueB":
		tile, err = VenueBTile()
		if level < 2 {
			level = 2
		}
	default:
		log.Fatalf("unknown -island %q (want plain or venueB)", name)
	}
	if err != nil {
		log.Fatal(err)
	}
	t0 := time.Now()
	tris, tops, st := tile.Surface(level)
	fmt.Printf("%s island, level %d: %d copies of Escher's solid, %d surface triangles (closed: %v) (%v)\n",
		name, level, st.Cells, st.Boundary, st.Closed, time.Since(t0).Round(time.Millisecond))
	pc := tile.PieceColors()
	colors := make([][3]float64, len(tris))
	for i, tp := range tops {
		colors[i] = pc[tp]
	}
	base := filepath.Join(outDir, fmt.Sprintf("surface_%s_l%d", name, level))
	if err := SaveFacesGLBColored(tris, colors, base+".glb"); err != nil {
		log.Fatal(err)
	}
	if err := SaveSTL(tris, base+".stl"); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Saved", base+".glb and .stl")
	img, heights := tile.SliceGrid(level, 3, 280)
	if err := savePNG(img, base+"_slices.png"); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Saved %s_slices.png: cross-sections perpendicular to z at heights", base)
	for _, h := range heights {
		fmt.Printf(" %.2f", h)
	}
	fmt.Println(" (left to right, top to bottom)")
	for vname, dir := range map[string]vec3{"z": {0, 0, -1}, "111": {-1, -1, -1}, "x": {-1, 0, 0}, "oblique": {-0.55, -0.35, -0.75}} {
		if err := RenderSurfacePNG(tris, colors, dir, base+"_view_"+vname+".png", 720); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Println("Saved straight-on views", base+"_view_{z,111,x,oblique}.png")
	return tris, colors
}

// runIslands runs GOSPER_ISLAND_PLAN.md phases 0 and 1: validate the island
// machinery on known 2D tiles, then analyze every scale-3 island on the BCC
// lattice and render each one (level = refinement level of the renders).
func runIslands(level int, outDir string) {
	if level < 2 {
		level = 3
	}
	fmt.Println("Phase 0: known 2D islands")
	for _, t := range []*DigitTile{GosperTile(), TwindragonTile()} {
		if err := t.Init(); err != nil {
			log.Fatal(err)
		}
		fmt.Println(" ", t.Report(4, 4000))
	}
	g := GosperTile()
	_ = g.Init()
	name := filepath.Join(outDir, "island_gosper_2d.png")
	if err := g.SaveIslandOutputs(5, name, ""); err != nil {
		log.Fatal(err)
	}
	fmt.Println("  saved", name)

	fmt.Printf("\nPhase 1: scale-3 islands on the BCC lattice (overlap with Escher's solid at level %d)\n", level)
	for i, t := range BCCCandidates(1) {
		if err := t.Init(); err != nil {
			log.Fatal(err)
		}
		fmt.Println(" ", t.Report(level, 3000))
		base := filepath.Join(outDir, fmt.Sprintf("island_map%02d", i))
		if err := t.SaveIslandOutputs(level, base+".png", base+".glb"); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Printf("Saved island_mapNN.png and .glb renders (level %d) to %s\n", level, outDir)

	fmt.Println("\nVenue B: scale 5 with an irrational twist (overlap with Escher's solid at level 2)")
	b, err := VenueBTile()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(" ", b.Report(2, 3000), fmt.Sprintf("| usable orientations %d", len(b.Orientations())))
	vb := filepath.Join(outDir, "island_venueB")
	if err := b.SaveIslandOutputs(2, vb+".png", vb+".glb"); err != nil {
		log.Fatal(err)
	}
	fmt.Println("  saved", vb+".png and .glb")
}

// runFaces solves the face curve (OwnFace rule, deterministic) and renders it
// at a level (level n = n-1 rounds of 8-way splitting) as triangles or as the
// junction-midpoint line.
func runFaces(level int, render string, check bool, out, ghostOut, pipeOut string, style FaceStyle, table int) ([]Tetrahedron, []tetra3d.Vector3, [][3]vec3) {
	base := BuildOwnFaceScheme()
	fs := base.RuleTable().Apply(base, table)
	t0 := time.Now()
	fp := SolveFacePathParallel(fs, 6, 150000, ChainFacesDistinct)
	if fp == nil {
		log.Fatal("no top-level face path")
	}
	fmt.Printf("Face curve: %d states, top-level path found in %v from edge %v, next solid translated by %v\n",
		len(fs.Rules), time.Since(t0).Round(time.Millisecond), fp.States[0].inEdge(), fp.Translation)

	if check {
		for n := 1; n <= level; n++ {
			fmt.Printf("level %d: %v\n", n, CheckFaceStrip(fs.Refine(fp.States, n-1)))
		}
	}
	states := fs.Refine(fp.States, level-1)
	if ghostOut != "" {
		fill, edges := FaceHost(states)
		saveGhost(fill, edges, ghostOut)
	}
	if pipeOut != "" {
		if err := SavePipeJSON(FaceCurveCenters(states), pipeOut); err != nil {
			log.Fatal(err)
		}
	}
	var faces [][3]vec3
	for _, s := range states {
		faces = append(faces, s.Face())
	}
	if err := SaveFacesGLB(faces, style, out); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Level %d: %d faces. Saved %s\n", level, len(faces), out)

	cells := BuildDisphenoidCells()
	if render == "lines" || render == "junctions" {
		pts := JunctionPoints(states)
		if render == "lines" {
			pts = FaceCurveCenters(states)
		}
		var path []tetra3d.Vector3
		for _, p := range pts {
			path = append(path, tetra3d.Vector3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		}
		return cells, path, faces[:0:0]
	}
	return cells, nil, faces
}

// runFlags solves the flags model and returns the flags (as cells, for the
// viewer) and the path through their vertices, or a nil path if none exists.
func runFlags() ([]Tetrahedron, []tetra3d.Vector3) {
	flags := BuildFlags()
	g := NewFlagGraph(flags)
	fmt.Printf("Generated %d flags over %d vertices.\n", len(flags), len(g.Vertices))

	cells := make([]Tetrahedron, len(flags))
	for i, f := range flags {
		cells[i] = Tetrahedron{ID: i}
		for j, v := range f.Vertices {
			cells[i].Vertices[j] = v.Vector3()
		}
	}

	start := time.Now()
	res, reason := SolveFlags(g)
	if res == nil {
		fmt.Printf("No flag path exists (%v): %s.\n", time.Since(start).Round(time.Millisecond), reason)
		return cells, nil
	}
	fmt.Printf("Found flag path in %v: %v -> %v, next solid translated by %v\n",
		time.Since(start).Round(time.Millisecond), res.Vertices[0], res.Vertices[len(res.Vertices)-1], res.Translation)
	fmt.Println("Vertices:", res.Vertices)
	fmt.Println("Flag used by each edge:", res.EdgeFlags)

	path := make([]tetra3d.Vector3, len(res.Vertices))
	for i, v := range res.Vertices {
		path[i] = v.Vector3()
	}
	return cells, path
}

// runSierpinski solves the top-level vertex path and refines it in-cell.
// Level n is 3(n-1) bisection rounds: each level halves every cell's size.
func runSierpinski(mirror bool, level int, check bool, noncrossing bool, lsysOut string) ([]Tetrahedron, []tetra3d.Vector3) {
	scheme := BuildSierpinskiScheme()
	fmt.Printf("In-cell recursion: %d usable traversal states over %d cell shapes.\n", len(scheme.usable), scheme.Shapes)

	t0 := time.Now()
	var sp *SierpinskiPath
	if noncrossing {
		var examined int
		// Prune partial paths whose drawing crosses at levels 1-3, then
		// confirm complete ones at level 4.
		sp, examined = SolveSierpinskiNonCrossing(scheme, mirror, []int{0, 3, 6}, func(p *SierpinskiPath) bool {
			return scheme.CrossingFree(p, 4)
		}, 100000)
		fmt.Printf("Examined %d complete top-level paths for a non-crossing one.\n", examined)
	} else {
		sp = SolveSierpinski(scheme, mirror)
	}
	if sp == nil {
		fmt.Printf("No top-level vertex path through the 48 disphenoids (mirror=%v, %v).\n", mirror, time.Since(t0).Round(time.Millisecond))
		return BuildDisphenoidCells(), nil
	}
	fmt.Printf("Found top-level path in %v: start %v, end %v, next solid translated by %v\n",
		time.Since(t0).Round(time.Millisecond), sp.Cells[0].V[0], sp.Cells[len(sp.Cells)-1].V[1], sp.Translation)
	if sp.Mirror != nil {
		fmt.Println("and holds the mirror image of the curve under (x, y, z) ->", sp.Mirror)
	}
	lsys := scheme.LSystem(sp)
	if err := os.WriteFile(lsysOut, []byte(lsys.String()), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("L-system: %d symbols, axiom of %d cells. Saved %s\n", len(lsys.Order), len(lsys.Axiom), lsysOut)

	var junctions []vec3
	for _, c := range sp.Cells {
		junctions = append(junctions, c.V[0])
	}
	fmt.Printf("Junction vertices: %v\n", append(junctions, sp.Cells[len(sp.Cells)-1].V[1]))

	report := func(n int) []vec3 {
		leaves := scheme.Refine(sp.Cells, 3*(n-1))
		maxDiam, vol := 0.0, 0.0
		for _, l := range leaves {
			maxDiam = math.Max(maxDiam, l.diameter())
			vol += l.volume()
		}
		pts := CurvePoints(leaves)
		var tp []tetra3d.Vector3
		for _, p := range pts {
			tp = append(tp, tetra3d.Vector3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		}
		fmt.Printf("level %d: %d cells (total volume %.4f), every point of the solid within %.4f of the curve, closest approach to center %.4f\n",
			n, len(leaves), vol, maxDiam, ClosestApproachToCenter(tp))
		if check {
			fmt.Printf("level %d centroid polyline: %v\n", n, CheckSelfIntersection(pts, 1e-9))
		}
		return pts
	}
	var pts []vec3
	for n := 1; n <= level; n++ {
		pts = report(n)
	}
	var path []tetra3d.Vector3
	for _, p := range pts {
		path = append(path, tetra3d.Vector3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	}
	return BuildDisphenoidCells(), path
}

// runDisphenoids solves the face path through all 48 disphenoids.
func runDisphenoids(mirror bool) ([]Tetrahedron, []tetra3d.Vector3) {
	cells := BuildDisphenoidCells()
	core, surface := 0, 0
	for _, c := range cells {
		if IsCore(c) {
			core++
		}
		surface += len(c.ExteriorFaces())
	}
	fmt.Printf("Generated %d disphenoids (%d core, %d apex) with %d surface faces.\n", len(cells), core, len(cells)-core, surface)

	// Try every surface face as the entry (24 apex cells x 2 faces).
	t0 := time.Now()
	var res *PathResult
	tried := 0
	for i := 0; i < len(cells) && res == nil; i++ {
		for _, face := range cells[i].ExteriorFaces() {
			tried++
			if res = SolveFrom(cells, i, face, mirror); res != nil {
				break
			}
		}
	}
	if res == nil {
		fmt.Printf("No disphenoid face path from any of the %d entry faces (%v, mirror=%v).\n",
			tried, time.Since(t0).Round(time.Millisecond), mirror)
		return cells, nil
	}
	path := BuildPathFromResult(res, cells)
	fmt.Printf("Found disphenoid face path in %v: %v\n", time.Since(t0).Round(time.Millisecond), res.Order)
	fmt.Printf("Next solid is translated by (%g, %g, %g)\n", res.Translation.X, res.Translation.Y, res.Translation.Z)
	if res.Mirror != nil {
		fmt.Println("and holds the mirror image of the curve under (x, y, z) ->", res.Mirror)
	}
	pattern := make([]byte, len(res.Order))
	for i, id := range res.Order {
		pattern[i] = 'a'
		if IsCore(cells[id]) {
			pattern[i] = 'C'
		}
	}
	fmt.Printf("Cell sequence (C = core, a = apex): %s\n", pattern)
	fmt.Printf("Closest approach to the center: %.4f\n", ClosestApproachToCenter(path))
	var pts []vec3
	for _, p := range path {
		pts = append(pts, toVec3(p))
	}
	fmt.Println("Self-intersection:", CheckSelfIntersection(pts, 1e-6))
	return cells, path
}

// runCells solves the 48-cell face-path model.
func runCells(mirror bool, lsysOut string, level int, check bool) ([]Tetrahedron, []tetra3d.Vector3) {
	tetras := BuildTetrahedra()
	connections := BuildAdjacency(tetras)
	fmt.Printf("Generated %d tetrahedra with %d connections.\n", len(tetras), connections)

	result := Solve(tetras, 0, mirror)
	if result == nil && mirror {
		fmt.Println("No Hamiltonian path exits through a mirrored, translated copy of the entry face.")
		return tetras, nil
	} else if result == nil {
		// Face-adjacent cells are always mirror images, so the graph is bipartite
		// (24 + 24) and a 48-cell path must end on the opposite hand from where it
		// started; but the only cells whose exterior face is a lattice translate
		// of the entry face are the same hand as the start cell.
		fmt.Println("No tileable Hamiltonian path exists: the valid exit cells have the same handedness as the entry cell. Try -mirror.")
		return tetras, nil
	}

	fmt.Println("Found 3D Gosper Path!", result.Order)
	fmt.Printf("Next solid is translated by (%g, %g, %g)\n",
		result.Translation.X, result.Translation.Y, result.Translation.Z)
	if result.Mirror != nil {
		fmt.Println("and holds the mirror image of the curve under (x, y, z) ->", result.Mirror)

		ls, err := BuildLSystem(tetras, result)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println()
		fmt.Println(ls)
		if err := os.WriteFile(lsysOut, []byte(ls.String()), 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Saved", lsysOut)

		if check {
			for n := 1; n <= level; n++ {
				fmt.Printf("level %d curve: %v\n", n, CheckSelfIntersection(ls.Level(n), 1e-6))
				fmt.Printf("level %d three-solid chain: %v\n", n, CheckSelfIntersection(ls.ChainLevel(n), 1e-6))
			}
		}
		if level > 1 {
			var pts []tetra3d.Vector3
			for _, p := range ls.Level(level) {
				pts = append(pts, tetra3d.Vector3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			}
			fmt.Printf("Showing level %d (%d segments)\n", level, len(pts)-1)
			return tetras, pts
		}
	}
	return tetras, BuildStringPath(result.Order, tetras)
}

// How to use Tetra3D to visualize the search

// While your backtracking runs, you can actually use Tetra3D to "watch" the search.

//     Render all 48 tetrahedra in a light gray wireframe.

//     As the search explores a path, highlight the current "sticks" in glowing white.

//     If the search hits a dead end and backtracks, turn those sticks red before removing them

func saveGhost(fill [][3]vec3, edges [][2]vec3, out string) {
	if err := SaveGhostGLB(fill, edges, out); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Saved %s (host: %d fill triangles, %d cell edges)\n", out, len(fill), len(edges))
}
