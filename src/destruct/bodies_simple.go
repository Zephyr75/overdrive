//go:build !jolt

package destruct

import (
	"math"
	"sort"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/go-gl/mathgl/mgl64"

	"github.com/Zephyr75/overdrive/convex"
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
	world := b.worldShape(piece, position)
	lo, _ := world.Bounds()
	room := float64(float32(lo[1]) - b.groundY)
	down := mgl64.Vec3{0, -1, 0}
	for _, id := range sortedPieceIDs(b.statics) {
		other := b.statics[id]
		obstacle := b.worldShape(other, other.Mesh.Position)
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

// The piece's shape in the world as if its mesh stood at position
func (b *simpleBodies) worldShape(piece *Piece, position mgl32.Vec3) convex.Polyhedron {
	shape := piece.Shape.Clone()
	mesh := *piece.Mesh
	mesh.Place(position, piece.Mesh.Rotation)
	for i, v := range shape.Vertices {
		shape.Vertices[i] = vec64(mesh.ToWorld(vec32(v.Sub(piece.Centroid))))
	}
	return shape
}

// Where a ray from origin first enters the convex shape, as a distance along dir
func rayHit(shape *convex.Polyhedron, origin, dir mgl64.Vec3) (float64, bool) {
	enter, exit := 0.0, math.Inf(1)
	for _, face := range shape.Faces {
		plane := shape.FacePlane(face)
		facing := plane.Normal.Dot(dir)
		distance := plane.Distance(origin)
		if math.Abs(facing) < 1e-12 {
			if distance > 0 {
				return 0, false
			}
			continue
		}
		t := -distance / facing
		if facing < 0 {
			enter = math.Max(enter, t)
		} else {
			exit = math.Min(exit, t)
		}
	}
	return enter, enter <= exit
}

func (b *simpleBodies) pose(id int) (mgl32.Vec3, mgl32.Quat, bool) {
	body, ok := b.dynamic[id]
	if !ok {
		return mgl32.Vec3{}, mgl32.Quat{}, false
	}
	return body.piece.Mesh.Position, body.piece.Mesh.Rotation, true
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
