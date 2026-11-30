package destruct

import (
	"math"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/go-gl/mathgl/mgl64"

	"github.com/Zephyr75/overdrive/scene"
)

// Breaking on impact: a loose piece that runs into something faster than its
// material's break speed shatters, from the point that hit

const (
	// A velocity change in one step above this, in metres per second, is a
	// contact starting rather than gravity or friction at work
	contactSign = 1.0
	// Steps a launched piece cannot break: a quarter second at 120 steps a second,
	// so fragments born touching are not broken again by the impact that made them
	unbreakableSteps = 30
	// How much further out than the leading point a corner can be and still count
	// as touching, in metres: a piece that lands flat touches with a whole face
	contactTolerance = 0.02
	// Most pieces one step breaks; the rest of a big collapse breaks on later impacts
	maxBreaksPerStep = 8
	// Speed the fragments of an impact spread from it at, in metres per second, so
	// the break shows rather than leaving the pieces lying where they were
	impactScatter = 1.0
)

// Starts a piece moving on a dynamic body of its own
func (structure *Structure) launch(piece *Piece, velocity, spin mgl32.Vec3) {
	structure.bodies.addDynamic(piece, velocity, spin)
	piece.velocity = velocity
	piece.unbreakable = unbreakableSteps
}

// Breaks every loose piece that, in the step just taken, ran into something
// faster than its material's break speed, from the point where it hit
func (structure *Structure) breakOnImpact(sc *scene.Scene, ids []int, poses []pose, dt float32) {
	broken := 0
	for i, id := range ids {
		piece := structure.Pieces[id]
		if piece == nil || !poses[i].ok {
			continue
		}
		before := piece.velocity
		piece.velocity = poses[i].velocity
		// What the step did to its velocity beyond what gravity alone would have:
		// a sudden change means it started touching something
		change := piece.velocity.Sub(before).Sub(gravity.Mul(dt))
		if piece.unbreakable > 0 {
			piece.unbreakable--
			continue
		}
		if change.Len() < contactSign {
			continue
		}
		// How fast it was moving into what it hit. The change itself is no measure:
		// Jolt spreads a hard stop over several steps, and a wall landing on its
		// edge turns some of it into a topple
		speed := -before.Dot(change.Normalize())
		limit := structure.breakSpeed[piece.Material.Name]
		if limit <= 0 || speed < limit || piece.Volume < minFractureVolume || broken == maxBreaksPerStep {
			continue
		}
		if structure.shatterAt(sc, piece, impactPoint(piece, change), speed/limit) {
			broken++
			structure.ImpactBreaks++
		}
	}
}

// Breaks a loose piece into fragments crowded around point, a world position
// on its surface; severity is how many times its break speed the impact was.
// False when the seeds made a single cell, which leaves the piece whole
func (structure *Structure) shatterAt(sc *scene.Scene, piece *Piece, point mgl32.Vec3, severity float32) bool {
	velocity, spin := structure.bodies.velocity(piece.ID)
	// Just over the break speed gives the fewest fragments, twice it the most
	seeds := piece.seedsToward(point, min(1, severity-1), impactPull)
	cells := piece.Shape.Fracture(seeds)
	if len(cells) < 2 {
		return false
	}
	for _, fragment := range structure.replace(sc, piece, cells) {
		away := fragment.Mesh.Position.Sub(point)
		if away.Len() > 1e-3 {
			away = away.Normalize().Mul(impactScatter)
		}
		structure.launch(fragment, velocity.Add(away), spin)
	}
	return true
}

// Where a piece most likely touched what it hit: its outermost corners against
// the push the impact gave it, averaged, so a flat landing gives the middle of
// the face it landed on and a falling corner gives that corner
//
// An estimate from the velocity alone, which needs nothing from the physics
// beyond what every step already reads. Jolt's contact points would be exact,
// but arrive through callbacks on its worker threads
func impactPoint(piece *Piece, change mgl32.Vec3) mgl32.Vec3 {
	towards := vec64(change.Normalize().Mul(-1))
	world := piece.worldShape(piece.Mesh.Position)
	reach := math.Inf(-1)
	for _, v := range world.Vertices {
		reach = math.Max(reach, v.Dot(towards))
	}
	var sum mgl64.Vec3
	touching := 0
	for _, v := range world.Vertices {
		if v.Dot(towards) > reach-contactTolerance {
			sum = sum.Add(v)
			touching++
		}
	}
	return vec32(sum.Mul(1 / float64(touching)))
}
