package destruct

import (
	"github.com/go-gl/mathgl/mgl32"

	"github.com/Zephyr75/overdrive/convex"
	"github.com/Zephyr75/overdrive/scene"
)

// Seconds a mend takes to fly every piece home
const mendDuration = 1.5

// Advances the pieces by dt seconds: the bodies fall, or the mend flies them back
func (structure *Structure) Update(sc *scene.Scene, dt float32) {
	if structure.mendTime >= 0 {
		structure.mendStep(sc, dt)
		return
	}
	structure.bodies.step(dt)
	// One batch for every loose piece rather than a call each: with Jolt every
	// call crosses into C
	var loose []int
	for _, id := range sortedIDs(structure.Pieces) {
		if structure.Pieces[id].detached {
			loose = append(loose, id)
		}
	}
	poses := structure.bodies.poses(loose)
	for i, p := range poses {
		if p.ok {
			structure.Pieces[loose[i]].Mesh.Place(p.position, p.rotation)
		}
	}
	structure.breakOnImpact(sc, loose, poses, dt)
}

// Which physics moves the pieces in this build
func (structure *Structure) Physics() string { return structure.bodies.name() }

// Whether a mend is under way
func (structure *Structure) Mending() bool { return structure.mendTime >= 0 }

// Starts flying every piece back to where it stood at load
//
// Each piece, however many times it was cut, returns to its ancestor's pose:
// its shape never left the ancestor's frame, so that pose puts it exactly in
// place. Once there, the pieces are swapped for the originals, which also
// brings back any that had faded.
func (structure *Structure) Mend() {
	if structure.Mending() {
		return
	}
	structure.mendTime = 0
	structure.mendFrom = map[int]pose{}
	for id, piece := range structure.Pieces {
		structure.mendFrom[id] = pose{piece.Mesh.Position, piece.Mesh.Rotation, mgl32.Vec3{}, true}
		structure.bodies.remove(id)
	}
}

func (structure *Structure) mendStep(sc *scene.Scene, dt float32) {
	structure.mendTime += dt
	t := min(structure.mendTime/mendDuration, 1)
	// Ease in and out, so pieces lift off gently and settle into place
	t = t * t * (3 - 2*t)
	source := structure.Source
	for _, id := range sortedIDs(structure.Pieces) {
		piece := structure.Pieces[id]
		from := structure.mendFrom[id]
		home := pose{source.ToWorld(vec32(piece.Centroid)), source.Rotation, mgl32.Vec3{}, true}
		if from == home {
			continue
		}
		position := from.position.Add(home.position.Sub(from.position).Mul(t))
		rotation := mgl32.QuatSlerp(from.rotation, home.rotation, t)
		piece.Mesh.Place(position, rotation)
	}
	if structure.mendTime < mendDuration {
		return
	}

	// Home: the cut pieces give way to the originals they came from
	for _, piece := range structure.Pieces {
		if _, original := structure.original[piece.ID]; !original {
			piece.Mesh.SetVisible(false)
		}
	}
	structure.Pieces = map[int]*Piece{}
	for id, original := range structure.original {
		piece := *original
		structure.Pieces[id] = &piece
		piece.Mesh.Place(source.ToWorld(vec32(piece.Centroid)), source.Rotation)
		piece.Mesh.SetVisible(true)
		structure.bodies.addStatic(&piece)
	}
	structure.Graph = convex.Connect(structure.shapes(), contactGap, minContactArea)
	structure.mendTime = -1
	structure.mendFrom = nil
}
