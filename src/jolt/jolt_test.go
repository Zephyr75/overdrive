//go:build jolt

package jolt

import (
	"testing"
	"time"

	"github.com/go-gl/mathgl/mgl32"
)

// The plan's first milestone: 2,000 boxes fall onto the ground and settle
//
// The time per step is logged against the plan's 4 ms budget rather than
// asserted, since it depends on the machine: run with -v to read it
func TestBoxesSettle(t *testing.T) {
	Init(mgl32.Vec3{0, -9.8, 0})
	defer Shutdown()
	AddBox(mgl32.Vec3{100, 1, 100}, mgl32.Vec3{0, -1, 0})

	cube := []mgl32.Vec3{}
	for i := range 8 {
		cube = append(cube, mgl32.Vec3{float32(i&1) - 0.5, float32(i>>1&1) - 0.5, float32(i>>2&1) - 0.5}.Mul(0.5))
	}
	var bodies []Body
	for i := range 2000 {
		x, z, y := i%20, i/20%10, i/200
		position := mgl32.Vec3{float32(x)*0.6 - 6, 0.5 + float32(y)*0.6, float32(z)*0.6 - 3}
		body, ok := AddHull(cube, position, mgl32.QuatRotate(float32(i)*0.1, mgl32.Vec3{0, 1, 0}), true)
		if !ok {
			t.Fatal("hull rejected")
		}
		bodies = append(bodies, body)
	}

	start := time.Now()
	steps := 0
	awake := len(bodies)
	for steps < 60*20 && awake > 0 {
		Step(1.0/60, 1)
		steps++
		if steps%30 == 0 {
			_, awake = Poses(bodies)
		}
	}
	perStep := time.Since(start) / time.Duration(steps)
	t.Logf("%d boxes: %d steps to sleep, %v per step", len(bodies), steps, perStep)
	if awake > 0 {
		t.Errorf("%d boxes still awake after %d steps", awake, steps)
	}
	poses, _ := Poses(bodies)
	for i, pose := range poses {
		if pose.Position[1] < 0 {
			t.Fatalf("box %d fell through the ground: y = %v", i, pose.Position[1])
		}
	}
	if perStep > 4*time.Millisecond {
		t.Logf("over the plan's 4 ms budget on this machine")
	}
}
