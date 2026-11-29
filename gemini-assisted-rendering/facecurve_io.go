package main

import (
	"math"

	"github.com/qmuntal/gltf"
	"github.com/qmuntal/gltf/modeler"
)

// FaceCurveCenters is the line view through cell centers, like the
// Sierpinski view: the start of the curve, every cell's centroid in order,
// and the end.
func FaceCurveCenters(states []FState) []vec3 {
	e := states[0].inEdge()
	pts := []vec3{e[0].add(e[1]).scale(0.5)}
	for _, s := range states {
		pts = append(pts, SCell{V: s.V}.centroid())
	}
	e = states[len(states)-1].outEdge()
	return append(pts, e[0].add(e[1]).scale(0.5))
}

// JunctionPoints is the line view of a face strip: the start of the curve,
// the midpoint of every junction edge, and the end.
func JunctionPoints(states []FState) []vec3 {
	var pts []vec3
	for _, s := range states {
		e := s.inEdge()
		pts = append(pts, e[0].add(e[1]).scale(0.5))
	}
	e := states[len(states)-1].outEdge()
	return append(pts, e[0].add(e[1]).scale(0.5))
}

// FaceStyle controls how faces are colored and blended.
type FaceStyle struct {
	Opacity float64 // 0-1; lower lets the ribbon be followed through itself
	Cycles  float64 // how many times the rainbow repeats along the curve
}

var DefaultFaceStyle = FaceStyle{Opacity: 0.35, Cycles: 1}

// FaceColor gives face i of n its rainbow color: red at the start of the curve
// through orange, yellow, green and blue to violet at the end (repeating
// Cycles times).
func (st FaceStyle) FaceColor(i, n int) [3]float64 {
	t := float64(i) / float64(max(1, n-1))
	if st.Cycles > 0 {
		t = math.Mod(t*st.Cycles, 1)
		if t == 0 && i == n-1 && i > 0 {
			t = 1 // the last face ends on violet rather than wrapping to red
		}
	}
	return hsv(280*t, 0.85, 1) // hue 0 = red ... 280 = violet
}

func hsv(h, s, v float64) [3]float64 {
	c := v * s
	hp := math.Mod(h/60, 6)
	x := c * (1 - math.Abs(math.Mod(hp, 2)-1))
	var r, g, b float64
	switch int(hp) {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	m := v - c
	return [3]float64{r + m, g + m, b + m}
}

// SaveFacesGLB writes the faces as rainbow-colored, double-sided,
// semi-transparent triangles.
func SaveFacesGLB(faces [][3]vec3, style FaceStyle, filename string) error {
	var pos [][3]float32
	var col [][4]uint8
	for i, f := range faces {
		c := style.FaceColor(i, len(faces))
		for _, v := range f {
			pos = append(pos, [3]float32{float32(v[0]), float32(v[1]), float32(v[2])})
			col = append(col, [4]uint8{uint8(255 * c[0]), uint8(255 * c[1]), uint8(255 * c[2]), uint8(math.Round(255 * style.Opacity))})
		}
	}
	doc := gltf.NewDocument()
	posIdx := modeler.WritePosition(doc, pos)
	colIdx := modeler.WriteColor(doc, col)
	doc.Materials = []*gltf.Material{{Name: "faces", DoubleSided: true, AlphaMode: gltf.AlphaBlend}}
	doc.Meshes = []*gltf.Mesh{{
		Name: "FaceStrip",
		Primitives: []*gltf.Primitive{{
			Attributes: gltf.PrimitiveAttributes{gltf.POSITION: posIdx, gltf.COLOR_0: colIdx},
			Material:   gltf.Index(0),
			Mode:       gltf.PrimitiveTriangles,
		}},
	}}
	doc.Nodes = []*gltf.Node{{Name: "Root", Mesh: gltf.Index(0)}}
	doc.Scenes[0].Nodes = []int{0}
	return gltf.SaveBinary(doc, filename)
}

// SavePointsGLB writes a colored point cloud.
func SavePointsGLB(pts [][]float64, colors [][3]float64, filename string) error {
	pos := make([][3]float32, len(pts))
	col := make([][4]uint8, len(pts))
	for i, p := range pts {
		pos[i] = [3]float32{float32(p[0]), float32(p[1]), float32(p[2])}
		c := colors[i]
		col[i] = [4]uint8{uint8(255 * c[0]), uint8(255 * c[1]), uint8(255 * c[2]), 255}
	}
	doc := gltf.NewDocument()
	posIdx := modeler.WritePosition(doc, pos)
	colIdx := modeler.WriteColor(doc, col)
	doc.Meshes = []*gltf.Mesh{{
		Name: "Island",
		Primitives: []*gltf.Primitive{{
			Attributes: gltf.PrimitiveAttributes{gltf.POSITION: posIdx, gltf.COLOR_0: colIdx},
			Mode:       gltf.PrimitivePoints,
		}},
	}}
	doc.Nodes = []*gltf.Node{{Name: "Root", Mesh: gltf.Index(0)}}
	doc.Scenes[0].Nodes = []int{0}
	return gltf.SaveBinary(doc, filename)
}

// SaveFacesGLBColored writes opaque, double-sided triangles with one color each.
func SaveFacesGLBColored(faces [][3]vec3, colors [][3]float64, filename string) error {
	var pos [][3]float32
	var col [][4]uint8
	for i, f := range faces {
		c := colors[i]
		for _, v := range f {
			pos = append(pos, [3]float32{float32(v[0]), float32(v[1]), float32(v[2])})
			col = append(col, [4]uint8{uint8(255 * c[0]), uint8(255 * c[1]), uint8(255 * c[2]), 255})
		}
	}
	doc := gltf.NewDocument()
	posIdx := modeler.WritePosition(doc, pos)
	colIdx := modeler.WriteColor(doc, col)
	doc.Materials = []*gltf.Material{{Name: "surface", DoubleSided: true}}
	doc.Meshes = []*gltf.Mesh{{
		Name: "IslandSurface",
		Primitives: []*gltf.Primitive{{
			Attributes: gltf.PrimitiveAttributes{gltf.POSITION: posIdx, gltf.COLOR_0: colIdx},
			Material:   gltf.Index(0),
			Mode:       gltf.PrimitiveTriangles,
		}},
	}}
	doc.Nodes = []*gltf.Node{{Name: "Root", Mesh: gltf.Index(0)}}
	doc.Scenes[0].Nodes = []int{0}
	return gltf.SaveBinary(doc, filename)
}
