//go:build jolt

package destruct

import (
	"github.com/go-gl/mathgl/mgl32"

	"github.com/Zephyr75/overdrive/jolt"
)

// Rigid bodies on Jolt: standing pieces are static hulls, loose ones dynamic
// hulls that tumble, slide off their cuts and pile up on each other
type joltBodies struct {
	ids     map[int]jolt.Body
	dynamic map[int]bool
	awake   int
}

// Jolt has one world per process, started by the first structure
var joltStarted bool

func newBodies() bodies {
	if !joltStarted {
		jolt.Init(gravity)
		joltStarted = true
	}
	return &joltBodies{ids: map[int]jolt.Body{}, dynamic: map[int]bool{}}
}

// Starts Jolt's world afresh, every body in it gone: for tests, which build
// many villages in one process and would otherwise stack them in one world
func resetPhysics() {
	if joltStarted {
		jolt.Shutdown()
		joltStarted = false
	}
}

func (b *joltBodies) name() string { return "Jolt" }

// The piece's corners about its centroid, scaled into the world: Jolt has no scale
func hullPoints(piece *Piece) []mgl32.Vec3 {
	s := piece.Mesh.Scale
	points := make([]mgl32.Vec3, len(piece.Shape.Vertices))
	for i, v := range piece.Shape.Vertices {
		local := vec32(v.Sub(piece.Centroid))
		points[i] = mgl32.Vec3{local[0] * s[0], local[1] * s[1], local[2] * s[2]}
	}
	return points
}

func (b *joltBodies) add(piece *Piece, dynamic bool) bool {
	body, ok := jolt.AddHull(hullPoints(piece), piece.Mesh.Position, piece.Mesh.Rotation, dynamic)
	if ok {
		b.ids[piece.ID] = body
		b.dynamic[piece.ID] = dynamic
	}
	return ok
}

func (b *joltBodies) addStatic(piece *Piece) { b.add(piece, false) }

func (b *joltBodies) addDynamic(piece *Piece, velocity, spin mgl32.Vec3) {
	if b.add(piece, true) {
		jolt.SetVelocity(b.ids[piece.ID], velocity, spin)
		b.awake++
	}
}

func (b *joltBodies) addGround(y float32) {
	jolt.AddBox(mgl32.Vec3{200, 1, 200}, mgl32.Vec3{0, y - 1, 0})
}

func (b *joltBodies) remove(id int) {
	if body, ok := b.ids[id]; ok {
		jolt.Remove(body)
		delete(b.ids, id)
		delete(b.dynamic, id)
	}
}

func (b *joltBodies) step(dt float32) {
	jolt.Step(dt, 1)
}

func (b *joltBodies) pose(id int) (mgl32.Vec3, mgl32.Quat, bool) {
	body, ok := b.ids[id]
	if !ok || !b.dynamic[id] {
		return mgl32.Vec3{}, mgl32.Quat{}, false
	}
	poses, _ := jolt.Poses([]jolt.Body{body})
	return poses[0].Position, poses[0].Rotation, true
}

func (b *joltBodies) poses(ids []int) []pose {
	out := make([]pose, len(ids))
	var bodies []jolt.Body
	var slots []int
	for i, id := range ids {
		if body, ok := b.ids[id]; ok && b.dynamic[id] {
			bodies = append(bodies, body)
			slots = append(slots, i)
		}
	}
	read, _ := jolt.Poses(bodies)
	for k, p := range read {
		out[slots[k]] = pose{p.Position, p.Rotation, p.Velocity, true}
	}
	return out
}

func (b *joltBodies) velocity(id int) (mgl32.Vec3, mgl32.Vec3) {
	body, ok := b.ids[id]
	if !ok || !b.dynamic[id] {
		return mgl32.Vec3{}, mgl32.Vec3{}
	}
	return jolt.Velocity(body)
}

func (b *joltBodies) asleep() bool {
	var moving []jolt.Body
	for id, body := range b.ids {
		if b.dynamic[id] {
			moving = append(moving, body)
		}
	}
	_, awake := jolt.Poses(moving)
	return awake == 0
}
