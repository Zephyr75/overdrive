package convex

import (
	"math"
	"sort"

	"github.com/go-gl/mathgl/mgl64"
)

// Splits the polyhedron along the plane into the part behind it and the part in front
//
// Both halves are convex, since a convex solid cut by a plane always gives two.
// Each gets a cap face on the plane, marked Cap. ok is false when the plane
// misses the solid or only grazes it, and the halves are then empty.
func (poly *Polyhedron) Split(plane Plane) (behind, front Polyhedron, ok bool) {
	distances := make([]float64, len(poly.Vertices))
	var anyBehind, anyFront bool
	for i, v := range poly.Vertices {
		d := plane.Distance(v)
		// Snapped, so a vertex on the plane is on it for every face that shares it
		if math.Abs(d) < Epsilon {
			d = 0
		}
		distances[i] = d
		anyBehind = anyBehind || d < 0
		anyFront = anyFront || d > 0
	}
	if !anyBehind || !anyFront {
		return Polyhedron{}, Polyhedron{}, false
	}
	// One intersection point per crossed edge, computed once so both halves share it exactly
	crossings := map[[2]int]mgl64.Vec3{}
	cross := func(a, b int) mgl64.Vec3 {
		key := [2]int{min(a, b), max(a, b)}
		if p, seen := crossings[key]; seen {
			return p
		}
		// From the lower index, so the result never depends on which face asked
		lo, hi := key[0], key[1]
		t := distances[lo] / (distances[lo] - distances[hi])
		p := poly.Vertices[lo].Add(poly.Vertices[hi].Sub(poly.Vertices[lo]).Mul(t))
		crossings[key] = p
		return p
	}
	behind = poly.keep(plane, distances, -1, cross)
	front = poly.keep(plane.Flip(), distances, 1, cross)
	return behind, front, len(behind.Faces) >= 4 && len(front.Faces) >= 4
}

// The part on one side (side -1 behind, 1 in front), its cap facing out of that part along outward's normal
func (poly *Polyhedron) keep(outward Plane, distances []float64, side float64, cross func(a, b int) mgl64.Vec3) Polyhedron {
	var out Polyhedron
	// Old vertex index to new, and crossing point to new index, so faces share vertices
	fromOld := map[int]int{}
	fromPoint := map[mgl64.Vec3]int{}
	addOld := func(i int) int {
		if n, seen := fromOld[i]; seen {
			return n
		}
		out.Vertices = append(out.Vertices, poly.Vertices[i])
		fromOld[i] = len(out.Vertices) - 1
		return fromOld[i]
	}
	addPoint := func(p mgl64.Vec3) int {
		if n, seen := fromPoint[p]; seen {
			return n
		}
		out.Vertices = append(out.Vertices, p)
		fromPoint[p] = len(out.Vertices) - 1
		return fromPoint[p]
	}
	kept := func(i int) bool { return distances[i]*side >= 0 }

	// Sutherland-Hodgman on each face: walk its edges, keep the vertices on this
	// side, and insert a point wherever an edge crosses the plane
	var onPlane []int
	for _, face := range poly.Faces {
		var polygon []int
		count := len(face.Indices)
		for k, a := range face.Indices {
			b := face.Indices[(k+1)%count]
			if kept(a) {
				polygon = append(polygon, addOld(a))
				if distances[a] == 0 {
					onPlane = append(onPlane, fromOld[a])
				}
			}
			if distances[a]*distances[b] < 0 {
				n := addPoint(cross(a, b))
				polygon = append(polygon, n)
				onPlane = append(onPlane, n)
			}
		}
		if len(polygon) >= 3 {
			out.Faces = append(out.Faces, Face{Indices: polygon, Cap: face.Cap})
		}
	}
	if capFace, ok := capPolygon(out.Vertices, onPlane, outward.Normal); ok {
		out.Faces = append(out.Faces, capFace)
	}
	return out.compact()
}

// Orders the points on the cutting plane into a convex polygon facing along normal
func capPolygon(vertices []mgl64.Vec3, onPlane []int, normal mgl64.Vec3) (Face, bool) {
	unique := map[int]bool{}
	var points []int
	for _, i := range onPlane {
		if !unique[i] {
			unique[i] = true
			points = append(points, i)
		}
	}
	if len(points) < 3 {
		return Face{}, false
	}
	var centre mgl64.Vec3
	for _, i := range points {
		centre = centre.Add(vertices[i])
	}
	centre = centre.Mul(1 / float64(len(points)))
	// Any two axes in the plane, then each point's angle about the centre
	u := perpendicular(normal)
	v := normal.Cross(u)
	angle := func(i int) float64 {
		d := vertices[i].Sub(centre)
		return math.Atan2(d.Dot(v), d.Dot(u))
	}
	// Counter-clockwise about normal, which is outward for this half
	sort.Slice(points, func(a, b int) bool { return angle(points[a]) < angle(points[b]) })
	return Face{Indices: points, Cap: true}, true
}

// Some unit vector at right angles to n
func perpendicular(n mgl64.Vec3) mgl64.Vec3 {
	if math.Abs(n[0]) < 0.9 {
		return n.Cross(mgl64.Vec3{1, 0, 0}).Normalize()
	}
	return n.Cross(mgl64.Vec3{0, 1, 0}).Normalize()
}

// Drops repeated consecutive vertices and faces too thin to have an area
//
// Repeated cuts leave both: a crossing a hair from a corner, and slivers of faces
func (poly Polyhedron) compact() Polyhedron {
	faces := poly.Faces[:0]
	for _, face := range poly.Faces {
		var indices []int
		for k, i := range face.Indices {
			prev := face.Indices[(k+len(face.Indices)-1)%len(face.Indices)]
			if poly.Vertices[i].Sub(poly.Vertices[prev]).Len() > Epsilon {
				indices = append(indices, i)
			}
		}
		face.Indices = indices
		if len(indices) >= 3 && poly.FaceArea(face) > Epsilon*Epsilon {
			faces = append(faces, face)
		}
	}
	poly.Faces = faces
	return poly
}
