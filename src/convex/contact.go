package convex

import (
	"math"

	"github.com/go-gl/mathgl/mgl64"
)

// The area over which two convex pieces touch face to face
//
// Two faces touch when they lie on one plane, facing each other, within gap of
// it: gap absorbs what an artist's snapping leaves between two stacked pieces.
// The area is that of the two polygons' overlap. Pieces touching only along an
// edge or at a corner have zero area, which is what lets a cut separate the two
// halves of a wall even though their pieces still meet at the cut.
func ContactArea(a, b *Polyhedron, gap float64) float64 {
	if !boundsOverlap(a, b, gap) {
		return 0
	}
	var area float64
	for _, faceA := range a.Faces {
		planeA := a.FacePlane(faceA)
		for _, faceB := range b.Faces {
			planeB := b.FacePlane(faceB)
			if planeA.Normal.Dot(planeB.Normal) > -1+1e-6 {
				continue // not facing each other
			}
			if math.Abs(planeA.Offset+planeB.Offset) > gap {
				continue // parallel but apart
			}
			area += overlapArea(a, faceA, b, faceB, planeA.Normal)
		}
	}
	return area
}

// The area of two facing polygons' overlap, measured in the first one's plane
func overlapArea(a *Polyhedron, faceA Face, b *Polyhedron, faceB Face, normal mgl64.Vec3) float64 {
	u := perpendicular(normal)
	v := normal.Cross(u)
	flat := func(p mgl64.Vec3) mgl64.Vec2 { return mgl64.Vec2{p.Dot(u), p.Dot(v)} }
	// Counter-clockwise about normal: faceA already is, faceB is about -normal so it turns the other way
	subject := make([]mgl64.Vec2, len(faceA.Indices))
	for k, i := range faceA.Indices {
		subject[k] = flat(a.Vertices[i])
	}
	count := len(faceB.Indices)
	clip := make([]mgl64.Vec2, count)
	for k, i := range faceB.Indices {
		clip[count-1-k] = flat(b.Vertices[i])
	}
	return polygonArea(clipPolygon(subject, clip))
}

// The part of subject inside clip, both convex and counter-clockwise (Sutherland-Hodgman)
func clipPolygon(subject, clip []mgl64.Vec2) []mgl64.Vec2 {
	out := subject
	for k := range clip {
		if len(out) == 0 {
			break
		}
		edgeA, edgeB := clip[k], clip[(k+1)%len(clip)]
		// Positive on the left of the edge, which is inside for a counter-clockwise polygon
		side := func(p mgl64.Vec2) float64 {
			return (edgeB[0]-edgeA[0])*(p[1]-edgeA[1]) - (edgeB[1]-edgeA[1])*(p[0]-edgeA[0])
		}
		in := out
		out = nil
		for i := range in {
			p, q := in[i], in[(i+1)%len(in)]
			sp, sq := side(p), side(q)
			if sp >= 0 {
				out = append(out, p)
			}
			if sp*sq < 0 {
				t := sp / (sp - sq)
				out = append(out, p.Add(q.Sub(p).Mul(t)))
			}
		}
	}
	return out
}

// Shoelace area, positive for a counter-clockwise polygon
func polygonArea(polygon []mgl64.Vec2) float64 {
	var twice float64
	for i := range polygon {
		p, q := polygon[i], polygon[(i+1)%len(polygon)]
		twice += p[0]*q[1] - q[0]*p[1]
	}
	return math.Max(0, twice/2)
}

func boundsOverlap(a, b *Polyhedron, gap float64) bool {
	loA, hiA := a.Bounds()
	loB, hiB := b.Bounds()
	for k := range 3 {
		if loA[k] > hiB[k]+gap || loB[k] > hiA[k]+gap {
			return false
		}
	}
	return true
}

// The area two convex counter-clockwise polygons share, 0 when they are apart
func OverlapArea(a, b []mgl64.Vec2) float64 {
	return polygonArea(clipPolygon(a, b))
}
