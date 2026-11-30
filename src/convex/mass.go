package convex

import "github.com/go-gl/mathgl/mgl64"

// What a rigid body needs from its shape, at a density of 1
type MassProperties struct {
	Volume float64
	// Centre of mass, in the polyhedron's own frame
	Centroid mgl64.Vec3
	// Inertia tensor about Centroid, per unit density
	Inertia mgl64.Mat3
}

// Volume, centre of mass and inertia, exact for the polyhedron's faces
//
// Each face is fanned into triangles, and each triangle and the origin form a
// signed tetrahedron: the signs cancel outside the solid, so the origin need not
// be inside it. The inertia sums each tetrahedron's covariance (Blow and
// Binstock, "How to find the inertia tensor (or other mass properties) of a 3D
// solid body represented by a triangle mesh")
func (poly *Polyhedron) MassProperties() MassProperties {
	// The covariance of the canonical tetrahedron (0, x, y, z) at unit density
	canonical := mgl64.Mat3{2, 1, 1, 1, 2, 1, 1, 1, 2}.Mul(1.0 / 120)
	var volume float64
	var moment mgl64.Vec3
	var covariance mgl64.Mat3
	for _, face := range poly.Faces {
		a := poly.Vertices[face.Indices[0]]
		for i := 1; i+1 < len(face.Indices); i++ {
			b := poly.Vertices[face.Indices[i]]
			c := poly.Vertices[face.Indices[i+1]]
			// Columns a, b, c: the linear map taking the canonical tetrahedron to this one
			transform := mgl64.Mat3FromCols(a, b, c)
			det := transform.Det()
			volume += det / 6
			moment = moment.Add(a.Add(b).Add(c).Mul(det / 24))
			covariance = covariance.Add(transform.Mul3(canonical).Mul3(transform.Transpose()).Mul(det))
		}
	}
	if volume <= 0 {
		return MassProperties{}
	}
	centroid := moment.Mul(1 / volume)
	// Moved from the origin to the centroid by the parallel axis theorem, in covariance form
	covariance = covariance.Sub(outer(centroid, centroid).Mul(volume))
	trace := covariance.Trace()
	return MassProperties{
		Volume:   volume,
		Centroid: centroid,
		Inertia:  mgl64.Ident3().Mul(trace).Sub(covariance),
	}
}

func outer(a, b mgl64.Vec3) mgl64.Mat3 {
	return mgl64.Mat3{
		a[0] * b[0], a[1] * b[0], a[2] * b[0],
		a[0] * b[1], a[1] * b[1], a[2] * b[1],
		a[0] * b[2], a[1] * b[2], a[2] * b[2],
	}
}
