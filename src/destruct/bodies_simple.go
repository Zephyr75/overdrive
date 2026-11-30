//go:build !jolt

package destruct

import (
	"math"
	"sort"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/go-gl/mathgl/mgl64"
)

// The placeholder physics: loose pieces drop straight down and stop on the
// ground or on the first standing piece under them
//
// No rotation, no sliding and no collision between loose pieces, so a piece
// cut on a slant rests on its slope rather than sliding off it. Jolt replaces
// all of this; it is here so the default build needs no C++ toolchain.
type simpleBodies struct {
	statics map[int]*Piece
	dynamic map[int]*simpleBody
	groundY float32
}

type simpleBody struct {
	piece    *Piece
	velocity mgl32.Vec3
	resting  bool
}

func newBodies() bodies {
	return &simpleBodies{statics: map[int]*Piece{}, dynamic: map[int]*simpleBody{}, groundY: float32(math.Inf(-1))}
}

func (b *simpleBodies) name() string { return "placeholder physics" }

// Nothing to reset: every structure has bodies of its own
func resetPhysics() {}

func (b *simpleBodies) addStatic(piece *Piece) { b.statics[piece.ID] = piece }

func (b *simpleBodies) addDynamic(piece *Piece, velocity, _ mgl32.Vec3) {
	b.dynamic[piece.ID] = &simpleBody{piece: piece, velocity: velocity}
}

func (b *simpleBodies) addGround(y float32) { b.groundY = y }

func (b *simpleBodies) remove(id int) {
	delete(b.statics, id)
	delete(b.dynamic, id)
}

func (b *simpleBodies) step(dt float32) {
	for _, id := range sortedBodyIDs(b.dynamic) {
		body := b.dynamic[id]
		if body.resting {
			continue
		}
		body.velocity = body.velocity.Add(gravity.Mul(dt))
		move := body.velocity.Mul(dt)
		// Only the fall can be blocked: a sideways push carries on through
		position := body.piece.Mesh.Position.Add(mgl32.Vec3{move[0], 0, move[2]})
		drop := -move[1]
		if limit := b.room(body.piece, position); drop >= limit {
			drop = max(limit, 0)
			body.resting = true
			body.velocity = mgl32.Vec3{}
		}
		body.piece.Mesh.Place(position.Sub(mgl32.Vec3{0, drop, 0}), body.piece.Mesh.Rotation)
	}
}

// How far the piece can drop from position before it meets the ground or a standing piece
func (b *simpleBodies) room(piece *Piece, position mgl32.Vec3) float32 {
	world := piece.worldShape(position)
	lo, _ := world.Bounds()
	room := float64(float32(lo[1]) - b.groundY)
	down := mgl64.Vec3{0, -1, 0}
	for _, id := range sortedPieceIDs(b.statics) {
		other := b.statics[id]
		obstacle := other.worldShape(other.Mesh.Position)
		// Straight down from its corners onto the obstacle, and up from the obstacle's onto it
		for _, v := range world.Vertices {
			if t, hit := rayHit(&obstacle, v, down); hit && t > 1e-4 {
				room = math.Min(room, t)
			}
		}
		for _, v := range obstacle.Vertices {
			if t, hit := rayHit(&world, v, down.Mul(-1)); hit && t > 1e-4 {
				room = math.Min(room, t)
			}
		}
	}
	return float32(room)
}

func (b *simpleBodies) pose(id int) (mgl32.Vec3, mgl32.Quat, bool) {
	body, ok := b.dynamic[id]
	if !ok {
		return mgl32.Vec3{}, mgl32.Quat{}, false
	}
	return body.piece.Mesh.Position, body.piece.Mesh.Rotation, true
}

func (b *simpleBodies) poses(ids []int) []pose {
	out := make([]pose, len(ids))
	for i, id := range ids {
		out[i].position, out[i].rotation, out[i].ok = b.pose(id)
		out[i].velocity, _ = b.velocity(id)
	}
	return out
}

func (b *simpleBodies) velocity(id int) (mgl32.Vec3, mgl32.Vec3) {
	if body, ok := b.dynamic[id]; ok {
		return body.velocity, mgl32.Vec3{}
	}
	return mgl32.Vec3{}, mgl32.Vec3{}
}

func (b *simpleBodies) asleep() bool {
	for _, body := range b.dynamic {
		if !body.resting {
			return false
		}
	}
	return true
}

func sortedBodyIDs(m map[int]*simpleBody) []int {
	ids := make([]int, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func sortedPieceIDs(m map[int]*Piece) []int {
	ids := make([]int, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}
