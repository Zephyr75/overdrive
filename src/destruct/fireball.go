package destruct

import (
	"math"
	"math/rand"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/go-gl/mathgl/mgl64"

	"github.com/Zephyr75/overdrive/scene"
)

const (
	// Speed a fragment at the blast's centre is thrown at, in metres per second,
	// falling off to nothing at its edge
	blastSpeed = 9
	// Upward speed every fragment gets on top, so the blast lifts rather than skids
	blastLift = 2.5
	// Fragments a piece breaks into at most, near the centre
	maxFragments = 7
	// Pieces smaller than this, in cubic metres, are thrown whole rather than broken
	minFractureVolume = 2e-3
	// How far towards the centre a seed may be drawn: a blast crushes the facing
	// side a little, an impact concentrates on the point that hit
	blastPull  = 0.25
	impactPull = 0.6
)

// Blows up everything within radius of centre: the pieces it reaches break into
// Voronoi fragments, thrown outwards, and whatever they held up falls
//
// Seeds crowd towards the centre, so fragments are small where the blast hit
// and large at its edge. The seeds come from a generator seeded by the piece,
// so the same blast breaks the same piece the same way on every run. Returns
// how many pieces it broke or threw.
func (structure *Structure) Explode(sc *scene.Scene, centre mgl32.Vec3, radius float32) int {
	hit := 0
	for _, id := range sortedIDs(structure.Pieces) {
		piece := structure.Pieces[id]
		distance := piece.Mesh.Position.Sub(centre).Len()
		if distance > radius {
			continue
		}
		hit++
		strength := 1 - distance/radius
		if !piece.detached {
			structure.Graph.RemovePiece(piece.ID)
			piece.detached = true
		}
		velocity, _ := structure.bodies.velocity(piece.ID)
		fragments := []*Piece{piece}
		if piece.Volume > minFractureVolume {
			seeds := piece.seedsToward(centre, strength, blastPull)
			if cells := piece.Shape.Fracture(seeds); len(cells) > 1 {
				fragments = structure.replace(sc, piece, cells)
			}
		}
		for _, fragment := range fragments {
			structure.bodies.remove(fragment.ID)
			structure.launch(fragment, velocity.Add(blastVelocity(fragment, centre, radius)), randomSpin(fragment.ID))
		}
	}
	if hit > 0 {
		structure.settle(mgl32.Vec3{})
	}
	return hit
}

// Seeds for a piece's fragments, in its ancestor frame: more of them the
// greater the strength (0 to 1), each drawn up to pull of the way to centre,
// so the piece breaks finest on the side facing it
func (piece *Piece) seedsToward(centre mgl32.Vec3, strength, pull float32) []mgl64.Vec3 {
	rng := rand.New(rand.NewSource(int64(piece.ID)*7919 + 17))
	count := 2 + int(math.Round(float64(strength)*(maxFragments-2)))
	lo, hi := piece.Shape.Bounds()
	toward := vec64(piece.Mesh.ToLocal(centre)).Add(piece.Centroid)
	seeds := make([]mgl64.Vec3, count)
	for i := range seeds {
		p := mgl64.Vec3{
			lo[0] + rng.Float64()*(hi[0]-lo[0]),
			lo[1] + rng.Float64()*(hi[1]-lo[1]),
			lo[2] + rng.Float64()*(hi[2]-lo[2]),
		}
		seeds[i] = p.Add(toward.Sub(p).Mul(float64(pull) * rng.Float64()))
	}
	return seeds
}

// Outwards from the centre, faster the closer it was, with a lift on top
func blastVelocity(piece *Piece, centre mgl32.Vec3, radius float32) mgl32.Vec3 {
	away := piece.Mesh.Position.Sub(centre)
	distance := away.Len()
	if distance < 1e-3 {
		away, distance = mgl32.Vec3{0, 1, 0}, 1
	}
	strength := max(0, 1-distance/radius)
	return away.Mul(blastSpeed * strength / distance).Add(mgl32.Vec3{0, blastLift * strength, 0})
}

// A tumble that differs from fragment to fragment but not from run to run
func randomSpin(id int) mgl32.Vec3 {
	rng := rand.New(rand.NewSource(int64(id)*104729 + 3))
	return mgl32.Vec3{float32(rng.NormFloat64()), float32(rng.NormFloat64()), float32(rng.NormFloat64())}.Mul(3)
}
