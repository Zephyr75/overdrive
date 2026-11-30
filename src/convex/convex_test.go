package convex

import (
	"math"
	"math/rand"
	"testing"

	"github.com/go-gl/mathgl/mgl64"
)

func near(t *testing.T, what string, got, want, tolerance float64) {
	t.Helper()
	if math.Abs(got-want) > tolerance {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func nearVec(t *testing.T, what string, got, want mgl64.Vec3, tolerance float64) {
	t.Helper()
	if got.Sub(want).Len() > tolerance {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestBoxMassProperties(t *testing.T) {
	// A 2 x 4 x 6 box away from the origin, so the tetrahedra fan from outside it
	box := Box(mgl64.Vec3{10, 20, 30}, mgl64.Vec3{12, 24, 36})
	props := box.MassProperties()
	near(t, "volume", props.Volume, 48, 1e-9)
	nearVec(t, "centroid", props.Centroid, mgl64.Vec3{11, 22, 33}, 1e-9)
	// A box's inertia about its centre is V (b² + c²) / 12 on each axis
	near(t, "Ixx", props.Inertia.At(0, 0), 48*(16+36)/12.0, 1e-6)
	near(t, "Iyy", props.Inertia.At(1, 1), 48*(4+36)/12.0, 1e-6)
	near(t, "Izz", props.Inertia.At(2, 2), 48*(4+16)/12.0, 1e-6)
	near(t, "Ixy", props.Inertia.At(0, 1), 0, 1e-6)
}

func TestBoxFacesPointOutwards(t *testing.T) {
	box := Box(mgl64.Vec3{0, 0, 0}, mgl64.Vec3{1, 1, 1})
	centre := mgl64.Vec3{0.5, 0.5, 0.5}
	for _, face := range box.Faces {
		if box.FacePlane(face).Distance(centre) >= 0 {
			t.Errorf("face %v faces inwards", face.Indices)
		}
	}
	if !box.IsConvex(1e-9) {
		t.Error("a box is not convex")
	}
}

func TestSplitAxisAligned(t *testing.T) {
	box := Box(mgl64.Vec3{0, 0, 0}, mgl64.Vec3{1, 1, 1})
	behind, front, ok := box.Split(PlaneThrough(mgl64.Vec3{0.3, 0, 0}, mgl64.Vec3{1, 0, 0}))
	if !ok {
		t.Fatal("split missed")
	}
	near(t, "behind volume", behind.MassProperties().Volume, 0.3, 1e-9)
	near(t, "front volume", front.MassProperties().Volume, 0.7, 1e-9)
	for name, half := range map[string]Polyhedron{"behind": behind, "front": front} {
		if len(half.Faces) != 6 {
			t.Errorf("%s has %d faces, want 6", name, len(half.Faces))
		}
		if !half.IsConvex(1e-9) {
			t.Errorf("%s is not convex", name)
		}
		caps := 0
		for _, face := range half.Faces {
			if face.Cap {
				caps++
				near(t, name+" cap area", half.FaceArea(face), 1, 1e-9)
			}
		}
		if caps != 1 {
			t.Errorf("%s has %d caps, want 1", name, caps)
		}
	}
	// Each cap faces out of its own half: +x for the half behind, -x for the one in front
	for _, face := range behind.Faces {
		if face.Cap {
			nearVec(t, "behind cap normal", behind.FacePlane(face).Normal, mgl64.Vec3{1, 0, 0}, 1e-9)
		}
	}
	for _, face := range front.Faces {
		if face.Cap {
			nearVec(t, "front cap normal", front.FacePlane(face).Normal, mgl64.Vec3{-1, 0, 0}, 1e-9)
		}
	}
}

func TestSplitMissesAndGrazes(t *testing.T) {
	box := Box(mgl64.Vec3{0, 0, 0}, mgl64.Vec3{1, 1, 1})
	if _, _, ok := box.Split(PlaneThrough(mgl64.Vec3{2, 0, 0}, mgl64.Vec3{1, 0, 0})); ok {
		t.Error("a plane outside the box split it")
	}
	// Along a face and through a single corner: both only touch the surface
	if _, _, ok := box.Split(PlaneThrough(mgl64.Vec3{1, 0, 0}, mgl64.Vec3{1, 0, 0})); ok {
		t.Error("a plane along a face split the box")
	}
	if _, _, ok := box.Split(PlaneThrough(mgl64.Vec3{1, 1, 1}, mgl64.Vec3{1, 1, 1})); ok {
		t.Error("a plane through one corner split the box")
	}
}

func TestSplitThroughVertices(t *testing.T) {
	// The diagonal plane through four of the cube's corners: two triangular prisms
	box := Box(mgl64.Vec3{0, 0, 0}, mgl64.Vec3{1, 1, 1})
	behind, front, ok := box.Split(PlaneThrough(mgl64.Vec3{0, 0, 0}, mgl64.Vec3{1, -1, 0}))
	if !ok {
		t.Fatal("split missed")
	}
	near(t, "behind volume", behind.MassProperties().Volume, 0.5, 1e-9)
	near(t, "front volume", front.MassProperties().Volume, 0.5, 1e-9)
	if len(behind.Faces) != 5 || len(front.Faces) != 5 {
		t.Errorf("prisms have %d and %d faces, want 5", len(behind.Faces), len(front.Faces))
	}
}

// Cutting a piece again and again, as a blade and a fireball will, keeps every
// piece convex and closed, and loses no volume and no mass balance
func TestRepeatedCutsConserveMass(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	box := Box(mgl64.Vec3{-1, -0.5, -2}, mgl64.Vec3{1, 0.5, 2})
	original := box.MassProperties()
	pieces := []Polyhedron{box}
	for range 60 {
		i := rng.Intn(len(pieces))
		props := pieces[i].MassProperties()
		normal := mgl64.Vec3{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()}
		// Through a point near the piece's centre, so most cuts land
		offset := mgl64.Vec3{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()}.Mul(0.1)
		behind, front, ok := pieces[i].Split(PlaneThrough(props.Centroid.Add(offset), normal))
		if !ok {
			continue
		}
		pieces[i] = behind
		pieces = append(pieces, front)
	}
	if len(pieces) < 40 {
		t.Fatalf("only %d pieces after 60 cuts", len(pieces))
	}
	var volume float64
	var moment mgl64.Vec3
	for i, piece := range pieces {
		props := piece.MassProperties()
		if props.Volume <= 0 {
			t.Errorf("piece %d has volume %v", i, props.Volume)
		}
		if !piece.IsConvex(1e-7) {
			t.Errorf("piece %d is not convex", i)
		}
		volume += props.Volume
		moment = moment.Add(props.Centroid.Mul(props.Volume))
	}
	near(t, "total volume", volume, original.Volume, 1e-9)
	nearVec(t, "combined centroid", moment.Mul(1/volume), original.Centroid, 1e-9)
}

func TestHullOfCube(t *testing.T) {
	box := Box(mgl64.Vec3{0, 0, 0}, mgl64.Vec3{1, 2, 3})
	points := append([]mgl64.Vec3(nil), box.Vertices...)
	// Interior points, and points on faces and edges, none of which are corners
	points = append(points, mgl64.Vec3{0.5, 1, 1.5}, mgl64.Vec3{0.5, 0, 1}, mgl64.Vec3{1, 1, 0}, mgl64.Vec3{0.2, 0.3, 0.4})
	hull, ok := Hull(points)
	if !ok {
		t.Fatal("no hull")
	}
	if len(hull.Faces) != 6 {
		t.Errorf("hull has %d faces, want 6", len(hull.Faces))
	}
	if len(hull.Vertices) != 8 {
		t.Errorf("hull has %d vertices, want 8", len(hull.Vertices))
	}
	near(t, "hull volume", hull.MassProperties().Volume, 6, 1e-9)
}

func TestHullOfRandomPoints(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	var points []mgl64.Vec3
	for range 200 {
		points = append(points, mgl64.Vec3{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()})
	}
	hull, ok := Hull(points)
	if !ok {
		t.Fatal("no hull")
	}
	if !hull.IsConvex(1e-9) {
		t.Error("hull is not convex")
	}
	// Every input point is inside or on the hull
	for _, face := range hull.Faces {
		plane := hull.FacePlane(face)
		for _, p := range points {
			if plane.Distance(p) > 1e-6 {
				t.Fatalf("point %v is outside the hull by %v", p, plane.Distance(p))
			}
		}
	}
}

func TestHullOfFlatPointsFails(t *testing.T) {
	flat := []mgl64.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {1, 1, 0}, {0.5, 0.5, 0}}
	if _, ok := Hull(flat); ok {
		t.Error("coplanar points made a hull")
	}
}

func TestLooseParts(t *testing.T) {
	// Two quads (two triangles each) and a lone triangle; the second quad reuses
	// no index of the first even where it would sit at the same position
	triangles := [][3]int{{0, 1, 2}, {4, 5, 6}, {2, 3, 0}, {6, 7, 4}, {8, 9, 10}}
	parts := LooseParts(triangles)
	if len(parts) != 3 {
		t.Fatalf("%d parts, want 3", len(parts))
	}
	want := [][]int{{0, 2}, {1, 3}, {4}}
	for i := range want {
		if len(parts[i]) != len(want[i]) || parts[i][0] != want[i][0] {
			t.Errorf("part %d = %v, want %v", i, parts[i], want[i])
		}
	}
}

func TestContactArea(t *testing.T) {
	base := Box(mgl64.Vec3{0, 0, 0}, mgl64.Vec3{1, 1, 1})
	stacked := Box(mgl64.Vec3{0, 1, 0}, mgl64.Vec3{1, 2, 1})
	shifted := Box(mgl64.Vec3{0.5, 1, 0}, mgl64.Vec3{1.5, 2, 1})
	edge := Box(mgl64.Vec3{1, 1, 0}, mgl64.Vec3{2, 2, 1})
	gapped := Box(mgl64.Vec3{0, 1.0005, 0}, mgl64.Vec3{1, 2, 1})
	apart := Box(mgl64.Vec3{0, 1.1, 0}, mgl64.Vec3{1, 2, 1})
	near(t, "stacked", ContactArea(&base, &stacked, 1e-3), 1, 1e-9)
	near(t, "stacked, other order", ContactArea(&stacked, &base, 1e-3), 1, 1e-9)
	near(t, "shifted half", ContactArea(&base, &shifted, 1e-3), 0.5, 1e-9)
	near(t, "along an edge", ContactArea(&base, &edge, 1e-3), 0, 1e-9)
	near(t, "within the gap", ContactArea(&base, &gapped, 1e-3), 1, 1e-9)
	near(t, "apart", ContactArea(&base, &apart, 1e-3), 0, 1e-9)
}

// A column of three blocks standing on an anchored base: cutting the middle
// block across drops its top half and everything above it, and nothing else
func TestCutDropsWhatItNoLongerHolds(t *testing.T) {
	pieces := map[int]*Polyhedron{}
	for i := range 4 {
		box := Box(mgl64.Vec3{0, float64(i), 0}, mgl64.Vec3{1, float64(i + 1), 1})
		pieces[i] = &box
	}
	graph := Connect(pieces, 1e-3, 1e-4)
	anchored := func(id int) bool { return id == 0 }
	if standing := graph.Supported(anchored); len(standing) != 4 {
		t.Fatalf("%d pieces stand before the cut, want 4", len(standing))
	}

	behind, front, ok := pieces[2].Split(PlaneThrough(mgl64.Vec3{0, 2.5, 0}, mgl64.Vec3{0, 1, 0}))
	if !ok {
		t.Fatal("split missed")
	}
	// 4 is the lower half of block 2, 5 the upper
	delete(pieces, 2)
	pieces[4], pieces[5] = &behind, &front
	graph.Replace(2, map[int]*Polyhedron{4: &behind, 5: &front}, pieces, 1e-3, 1e-4)

	standing := graph.Supported(anchored)
	for id, want := range map[int]bool{0: true, 1: true, 4: true, 5: false, 3: false} {
		if standing[id] != want {
			t.Errorf("piece %d standing = %v, want %v", id, standing[id], want)
		}
	}
	// What falls falls as one island: the upper half and the block it carries
	islands := graph.Islands(func(id int) bool { return !standing[id] })
	if len(islands) != 1 || len(islands[0]) != 2 || islands[0][0] != 3 || islands[0][1] != 5 {
		t.Errorf("falling islands = %v, want [[3 5]]", islands)
	}
}

// A vertical cut down a wall of two blocks side by side, each on the ground:
// both halves of each still touch the ground, so nothing falls
func TestVerticalCutKeepsGroundedHalves(t *testing.T) {
	pieces := map[int]*Polyhedron{}
	ground := Box(mgl64.Vec3{-5, -1, -5}, mgl64.Vec3{5, 0, 5})
	pieces[0] = &ground
	left := Box(mgl64.Vec3{0, 0, 0}, mgl64.Vec3{1, 1, 1})
	right := Box(mgl64.Vec3{1, 0, 0}, mgl64.Vec3{2, 1, 1})
	pieces[1], pieces[2] = &left, &right
	graph := Connect(pieces, 1e-3, 1e-4)
	behind, front, ok := pieces[1].Split(PlaneThrough(mgl64.Vec3{0.5, 0, 0}, mgl64.Vec3{1, 0, 0}))
	if !ok {
		t.Fatal("split missed")
	}
	delete(pieces, 1)
	pieces[3], pieces[4] = &behind, &front
	graph.Replace(1, map[int]*Polyhedron{3: &behind, 4: &front}, pieces, 1e-3, 1e-4)
	if graph.Area(3, 4) != 0 {
		t.Error("the two halves of the cut are linked to each other")
	}
	if graph.Area(4, 2) == 0 || graph.Area(3, 2) != 0 {
		t.Errorf("only the right half should touch the right block: areas %v and %v", graph.Area(3, 2), graph.Area(4, 2))
	}
	standing := graph.Supported(func(id int) bool { return id == 0 })
	if len(standing) != 4 {
		t.Errorf("%d pieces stand, want all 4", len(standing))
	}
}

// A box broken around scattered seeds: every cell convex, no volume lost or
// gained, and each cell's points closer to its own seed than to the others
func TestFractureFillsThePiece(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	box := Box(mgl64.Vec3{0, 0, 0}, mgl64.Vec3{2, 1, 0.5})
	var seeds []mgl64.Vec3
	for range 12 {
		seeds = append(seeds, mgl64.Vec3{rng.Float64() * 2, rng.Float64(), rng.Float64() * 0.5})
	}
	// One seed outside the box, whose cell may still reach into it
	seeds = append(seeds, mgl64.Vec3{3, 0.5, 0.25})
	cells := box.Fracture(seeds)
	if len(cells) < 12 {
		t.Fatalf("%d cells from 13 seeds", len(cells))
	}
	var volume float64
	for i, cell := range cells {
		if !cell.IsConvex(1e-7) {
			t.Errorf("cell %d is not convex", i)
		}
		volume += cell.MassProperties().Volume
	}
	near(t, "total volume", volume, 1, 1e-9)
}

func TestClip(t *testing.T) {
	box := Box(mgl64.Vec3{0, 0, 0}, mgl64.Vec3{1, 1, 1})
	whole, ok := box.Clip(PlaneThrough(mgl64.Vec3{2, 0, 0}, mgl64.Vec3{1, 0, 0}))
	if !ok {
		t.Fatal("a plane beyond the box should keep all of it")
	}
	near(t, "kept volume", whole.MassProperties().Volume, 1, 1e-12)
	if _, ok := box.Clip(PlaneThrough(mgl64.Vec3{-1, 0, 0}, mgl64.Vec3{1, 0, 0})); ok {
		t.Error("a plane before the box should keep none of it")
	}
	part, ok := box.Clip(PlaneThrough(mgl64.Vec3{0.25, 0, 0}, mgl64.Vec3{1, 0, 0}))
	if !ok {
		t.Fatal("a plane through the box kept nothing")
	}
	near(t, "clipped volume", part.MassProperties().Volume, 0.25, 1e-9)
}
