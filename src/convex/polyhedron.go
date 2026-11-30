// Package convex holds the geometry of destruction: convex polyhedra, the
// plane cut, mass properties, hulls, and which pieces touch and hold each other up
//
// Plain Go with no graphics or physics calls, in float64 because a piece is
// cut again and again and every cut inherits the last one's rounding
package convex

import (
	"math"

	"github.com/go-gl/mathgl/mgl64"
)

// Below this a distance is zero: a vertex this close to a cutting plane is on it
const Epsilon = 1e-6

// The points p where Normal·p = Offset, Normal of unit length
type Plane struct {
	Normal mgl64.Vec3
	Offset float64
}

// The plane through point with the given normal, which need not be of unit length
func PlaneThrough(point, normal mgl64.Vec3) Plane {
	n := normal.Normalize()
	return Plane{Normal: n, Offset: n.Dot(point)}
}

// Signed distance from the plane, positive on the side Normal points to
func (plane Plane) Distance(point mgl64.Vec3) float64 {
	return plane.Normal.Dot(point) - plane.Offset
}

// The same plane facing the other way
func (plane Plane) Flip() Plane {
	return Plane{Normal: plane.Normal.Mul(-1), Offset: -plane.Offset}
}

// One polygon of a polyhedron, its vertices counter-clockwise seen from outside
type Face struct {
	// Indices into Polyhedron.Vertices
	Indices []int
	// Made by a cut rather than by the artist, so it shows the inside material
	Cap bool
}

// A closed convex solid: every face is convex and planar, and faces point outwards
type Polyhedron struct {
	Vertices []mgl64.Vec3
	Faces    []Face
}

// An axis-aligned box as a polyhedron, the shape most tests and most pieces start from
func Box(lo, hi mgl64.Vec3) Polyhedron {
	v := make([]mgl64.Vec3, 8)
	for i := range 8 {
		v[i] = mgl64.Vec3{pick(i&1, lo[0], hi[0]), pick(i&2, lo[1], hi[1]), pick(i&4, lo[2], hi[2])}
	}
	return Polyhedron{Vertices: v, Faces: []Face{
		{Indices: []int{0, 4, 6, 2}}, // -x
		{Indices: []int{1, 3, 7, 5}}, // +x
		{Indices: []int{0, 1, 5, 4}}, // -y
		{Indices: []int{2, 6, 7, 3}}, // +y
		{Indices: []int{0, 2, 3, 1}}, // -z
		{Indices: []int{4, 5, 7, 6}}, // +z
	}}
}

func pick(bit int, lo, hi float64) float64 {
	if bit != 0 {
		return hi
	}
	return lo
}

// The face's plane, from Newell's method so a slightly non-planar polygon still gets a fair normal
func (poly *Polyhedron) FacePlane(face Face) Plane {
	var n mgl64.Vec3
	var centroid mgl64.Vec3
	count := len(face.Indices)
	for i, index := range face.Indices {
		a := poly.Vertices[index]
		b := poly.Vertices[face.Indices[(i+1)%count]]
		n[0] += (a[1] - b[1]) * (a[2] + b[2])
		n[1] += (a[2] - b[2]) * (a[0] + b[0])
		n[2] += (a[0] - b[0]) * (a[1] + b[1])
		centroid = centroid.Add(a)
	}
	return PlaneThrough(centroid.Mul(1/float64(count)), n)
}

// The face's area, half the length of Newell's normal
func (poly *Polyhedron) FaceArea(face Face) float64 {
	var n mgl64.Vec3
	origin := poly.Vertices[face.Indices[0]]
	for i := 1; i+1 < len(face.Indices); i++ {
		a := poly.Vertices[face.Indices[i]].Sub(origin)
		b := poly.Vertices[face.Indices[i+1]].Sub(origin)
		n = n.Add(a.Cross(b))
	}
	return n.Len() / 2
}

// The box around the vertices
func (poly *Polyhedron) Bounds() (lo, hi mgl64.Vec3) {
	lo = mgl64.Vec3{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = lo.Mul(-1)
	for _, v := range poly.Vertices {
		for k := range 3 {
			lo[k] = math.Min(lo[k], v[k])
			hi[k] = math.Max(hi[k], v[k])
		}
	}
	return lo, hi
}

// Moves every vertex by offset, which is how a piece is recentred on its centre of mass
func (poly *Polyhedron) Translate(offset mgl64.Vec3) {
	for i := range poly.Vertices {
		poly.Vertices[i] = poly.Vertices[i].Add(offset)
	}
}

// A deep copy, so cutting one never changes the other
func (poly *Polyhedron) Clone() Polyhedron {
	out := Polyhedron{Vertices: append([]mgl64.Vec3(nil), poly.Vertices...), Faces: make([]Face, len(poly.Faces))}
	for i, face := range poly.Faces {
		out.Faces[i] = Face{Indices: append([]int(nil), face.Indices...), Cap: face.Cap}
	}
	return out
}

// Whether every vertex lies on or behind every face's plane, within tolerance
func (poly *Polyhedron) IsConvex(tolerance float64) bool {
	for _, face := range poly.Faces {
		plane := poly.FacePlane(face)
		for _, v := range poly.Vertices {
			if plane.Distance(v) > tolerance {
				return false
			}
		}
	}
	return true
}
