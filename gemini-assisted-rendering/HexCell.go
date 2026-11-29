package main

import "github.com/solarlune/tetra3d"

type HexCell struct {
	Q, R, S int // Grid coordinates
}

// ToWorld converts grid coordinates to 3D space
func (c HexCell) ToWorld(size float32) tetra3d.Vector3 {
	// The BCC lattice can be represented by coordinates where
	// x, y, z are integers and x+y+z is even.
	return tetra3d.Vector3{
		X: float32(c.Q) * size,
		Y: float32(c.R) * size,
		Z: float32(c.S) * size,
	}
}
