package destruct

import (
	"math"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/go-gl/mathgl/mgl64"

	"github.com/Zephyr75/overdrive/convex"
)

// The piece's shape in the world as if its mesh stood at position
func (piece *Piece) worldShape(position mgl32.Vec3) convex.Polyhedron {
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

// The nearest piece a ray from origin along dir hits, and how far along it
func (structure *Structure) Raycast(origin, dir mgl32.Vec3) (*Piece, float32, bool) {
	var best *Piece
	bestT := math.Inf(1)
	for _, id := range sortedIDs(structure.Pieces) {
		piece := structure.Pieces[id]
		world := piece.worldShape(piece.Mesh.Position)
		if t, hit := rayHit(&world, vec64(origin), vec64(dir)); hit && t < bestT {
			best, bestT = piece, t
		}
	}
	return best, float32(bestT), best != nil
}
