package convex

import (
	"math"
	"sort"

	"github.com/go-gl/mathgl/mgl64"
)

// The convex hull of the points, its coplanar triangles merged into polygon faces
//
// Incremental: start from a tetrahedron, then add each point outside the hull
// by removing the faces it sees and fanning new ones from the horizon. Quadratic,
// which is fine for a piece's few dozen vertices. ok is false when the points are
// all on a plane or a line and have no volume.
func Hull(points []mgl64.Vec3) (Polyhedron, bool) {
	lo, hi := boundsOf(points)
	// Relative to the piece's size, so a beam in millimetres and a wall in metres behave alike
	eps := Epsilon * math.Max(1, hi.Sub(lo).Len())

	start, ok := tetrahedron(points, eps)
	if !ok {
		return Polyhedron{}, false
	}
	type triangle struct {
		v     [3]int
		plane Plane
	}
	make3 := func(a, b, c int) triangle {
		n := points[b].Sub(points[a]).Cross(points[c].Sub(points[a]))
		return triangle{v: [3]int{a, b, c}, plane: PlaneThrough(points[a], n)}
	}
	// Wound so the fourth point is behind each face, which makes every face outward
	var faces []triangle
	for _, tri := range [4][4]int{{0, 1, 2, 3}, {0, 3, 1, 2}, {0, 2, 3, 1}, {1, 3, 2, 0}} {
		a, b, c, other := start[tri[0]], start[tri[1]], start[tri[2]], start[tri[3]]
		face := make3(a, b, c)
		if face.plane.Distance(points[other]) > 0 {
			face = make3(a, c, b)
		}
		faces = append(faces, face)
	}

	for p := range points {
		if p == start[0] || p == start[1] || p == start[2] || p == start[3] {
			continue
		}
		var visible, hidden []triangle
		for _, face := range faces {
			if face.plane.Distance(points[p]) > eps {
				visible = append(visible, face)
			} else {
				hidden = append(hidden, face)
			}
		}
		if len(visible) == 0 {
			continue // inside, or on the surface
		}
		// The horizon: edges of the seen faces whose neighbour across them is unseen
		seen := map[[2]int]bool{}
		for _, face := range visible {
			for k := range 3 {
				seen[[2]int{face.v[k], face.v[(k+1)%3]}] = true
			}
		}
		faces = hidden
		for _, face := range visible {
			for k := range 3 {
				a, b := face.v[k], face.v[(k+1)%3]
				if !seen[[2]int{b, a}] {
					faces = append(faces, make3(a, b, p))
				}
			}
		}
	}

	// Coplanar triangles become one polygon: on a convex hull a plane holds one face at most
	var groups [][]triangle
	for _, face := range faces {
		placed := false
		for g, group := range groups {
			plane := group[0].plane
			if plane.Normal.Dot(face.plane.Normal) > 1-1e-9 && math.Abs(plane.Offset-face.plane.Offset) < eps {
				groups[g] = append(group, face)
				placed = true
				break
			}
		}
		if !placed {
			groups = append(groups, []triangle{face})
		}
	}
	var out Polyhedron
	used := map[int]int{}
	index := func(i int) int {
		if n, seen := used[i]; seen {
			return n
		}
		out.Vertices = append(out.Vertices, points[i])
		used[i] = len(out.Vertices) - 1
		return used[i]
	}
	for _, group := range groups {
		var corners []int
		member := map[int]bool{}
		for _, face := range group {
			for _, v := range face.v {
				if !member[v] {
					member[v] = true
					corners = append(corners, v)
				}
			}
		}
		corners = convexOrder(points, corners, group[0].plane.Normal, eps)
		if len(corners) < 3 {
			continue
		}
		face := Face{Indices: make([]int, len(corners))}
		for k, v := range corners {
			face.Indices[k] = index(v)
		}
		out.Faces = append(out.Faces, face)
	}
	return out, len(out.Faces) >= 4
}

// The polygon's corners counter-clockwise about normal, dropping points that lie on an edge
func convexOrder(points []mgl64.Vec3, indices []int, normal mgl64.Vec3, eps float64) []int {
	var centre mgl64.Vec3
	for _, i := range indices {
		centre = centre.Add(points[i])
	}
	centre = centre.Mul(1 / float64(len(indices)))
	u := perpendicular(normal)
	v := normal.Cross(u)
	angle := func(i int) float64 {
		d := points[i].Sub(centre)
		return math.Atan2(d.Dot(v), d.Dot(u))
	}
	sort.Slice(indices, func(a, b int) bool { return angle(indices[a]) < angle(indices[b]) })
	// A corner where the boundary does not turn is not a corner
	var corners []int
	for k, i := range indices {
		prev := points[indices[(k+len(indices)-1)%len(indices)]]
		next := points[indices[(k+1)%len(indices)]]
		turn := points[i].Sub(prev).Cross(next.Sub(points[i])).Dot(normal)
		if turn > eps*eps {
			corners = append(corners, i)
		}
	}
	return corners
}

// Four points spanning a volume, as indices, or ok false when there are none
func tetrahedron(points []mgl64.Vec3, eps float64) (start [4]int, ok bool) {
	if len(points) < 4 {
		return start, false
	}
	// The lowest x, then the farthest from it, the farthest from that line, and from that plane
	for i, p := range points {
		if p[0] < points[start[0]][0] {
			start[0] = i
		}
	}
	far := func(distance func(p mgl64.Vec3) float64) (int, float64) {
		best, bestDistance := -1, eps
		for i, p := range points {
			if d := distance(p); d > bestDistance {
				best, bestDistance = i, d
			}
		}
		return best, bestDistance
	}
	a := points[start[0]]
	start[1], _ = far(func(p mgl64.Vec3) float64 { return p.Sub(a).Len() })
	if start[1] < 0 {
		return start, false
	}
	axis := points[start[1]].Sub(a).Normalize()
	start[2], _ = far(func(p mgl64.Vec3) float64 { return p.Sub(a).Cross(axis).Len() })
	if start[2] < 0 {
		return start, false
	}
	plane := PlaneThrough(a, points[start[1]].Sub(a).Cross(points[start[2]].Sub(a)))
	start[3], _ = far(func(p mgl64.Vec3) float64 { return math.Abs(plane.Distance(p)) })
	return start, start[3] >= 0
}

func boundsOf(points []mgl64.Vec3) (lo, hi mgl64.Vec3) {
	poly := Polyhedron{Vertices: points}
	return poly.Bounds()
}
