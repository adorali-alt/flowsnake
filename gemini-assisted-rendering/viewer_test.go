package main

import (
	"testing"

	"github.com/solarlune/tetra3d"
)

// A horizontal drag turns about the screen's vertical axis: whatever part of
// the object currently points straight up must still point straight up,
// however the object is already turned. A vertical drag likewise keeps the
// screen's horizontal axis fixed.
func TestDragRotatesAboutScreenAxes(t *testing.T) {
	start := tetra3d.NewMatrix4Rotate(1, 2, 3, 0.7) // an arbitrary orientation
	up, right := tetra3d.Vector3{Y: 1}, tetra3d.Vector3{X: 1}
	// the object direction that the screen currently shows as "up"
	objUp := start.Transposed().MultVec(up) // inverse of a rotation is its transpose
	after := dragRotation(start, 40, 0)
	if got := after.MultVec(objUp); got.DistanceTo(up) > 1e-5 {
		t.Errorf("horizontal drag moved the vertical axis: %v", got)
	}
	objRight := start.Transposed().MultVec(right)
	after = dragRotation(start, 0, 40)
	if got := after.MultVec(objRight); got.DistanceTo(right) > 1e-5 {
		t.Errorf("vertical drag moved the horizontal axis: %v", got)
	}
	if after.MultVec(objUp).DistanceTo(up) < 1e-3 {
		t.Error("vertical drag should tilt the vertical axis")
	}
}
