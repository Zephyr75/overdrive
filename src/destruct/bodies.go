package destruct

import "github.com/go-gl/mathgl/mgl32"

// Gravity every loose piece falls under, in metres per second squared
var gravity = mgl32.Vec3{0, -9.8, 0}

// What moves the pieces: Jolt when built with -tags jolt, a placeholder otherwise
//
// A standing piece is a static body that loose pieces land on; a detached one
// is dynamic. Bodies are keyed by piece id, and a body's position is its
// piece's centroid in the world, its rotation the piece mesh's rotation.
type bodies interface {
	// A static body for a standing piece, so falling pieces have something to land on
	addStatic(piece *Piece)
	// A dynamic body for a loose piece, starting at its mesh's pose
	addDynamic(piece *Piece, velocity, spin mgl32.Vec3)
	// A static box for the ground the structure stands on, its top at y
	addGround(y float32)
	remove(id int)
	// Advances every dynamic body by dt seconds
	step(dt float32)
	// Where a dynamic body is now, ok false for a static one or an unknown id
	pose(id int) (position mgl32.Vec3, rotation mgl32.Quat, ok bool)
	// Where each of the dynamic bodies is now, in one call: what the frame uses
	poses(ids []int) []pose
	// The linear and angular velocity of a body, zero when it has none
	velocity(id int) (linear, angular mgl32.Vec3)
	// Whether every dynamic body has come to rest
	asleep() bool
	// Which physics this build runs, for the HUD
	name() string
}
