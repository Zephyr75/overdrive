package convex

import "github.com/go-gl/mathgl/mgl64"

// The part of the polyhedron behind the plane: all of it, a cut piece of it, or nothing
//
// Unlike Split it always answers, which is what intersecting many half-spaces
// needs: most of them miss the piece entirely
func (poly *Polyhedron) Clip(plane Plane) (Polyhedron, bool) {
	var anyBehind, anyFront bool
	for _, v := range poly.Vertices {
		d := plane.Distance(v)
		anyBehind = anyBehind || d < -Epsilon
		anyFront = anyFront || d > Epsilon
	}
	switch {
	case !anyFront:
		return poly.Clone(), true
	case !anyBehind:
		return Polyhedron{}, false
	}
	behind, _, ok := poly.Split(plane)
	return behind, ok
}

// Breaks the polyhedron into the Voronoi cells of the seeds: each cell is the
// part closer to its seed than to any other
//
// A cell is the piece clipped by one plane per other seed, the plane halfway
// between the two, so every fragment is convex and comes from the same clipper
// as a blade cut. Seeds whose cell misses the piece give nothing; the cells
// returned fill the piece exactly. Their cut faces are marked Cap.
func (poly *Polyhedron) Fracture(seeds []mgl64.Vec3) []Polyhedron {
	var cells []Polyhedron
	for i, seed := range seeds {
		cell := poly.Clone()
		alive := true
		for j, other := range seeds {
			if i == j || other == seed {
				continue
			}
			// Normal from seed towards other, through their midpoint: seed is behind it
			bisector := PlaneThrough(seed.Add(other).Mul(0.5), other.Sub(seed))
			cell, alive = cell.Clip(bisector)
			if !alive {
				break
			}
		}
		if alive && len(cell.Faces) >= 4 && cell.MassProperties().Volume > Epsilon {
			cells = append(cells, cell)
		}
	}
	return cells
}
