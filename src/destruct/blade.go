package destruct

import (
	"sort"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/go-gl/mathgl/mgl64"

	"github.com/Zephyr75/overdrive/convex"
	"github.com/Zephyr75/overdrive/scene"
)

// A finite cutting blade: the wedge between two rays from one origin, out to Reach
//
// A mouse stroke makes one: the origin is the camera, and the two rays go
// through the stroke's two ends on the screen, so the blade covers exactly
// what the stroke covered, and a piece far behind it is not cut
type Blade struct {
	Origin mgl32.Vec3
	// Unit directions to the stroke's start and end
	From, To mgl32.Vec3
	Reach    float32
}

// The blade a stroke between two screen points draws, in normalised device
// coordinates (-1 to 1, y up), seen from the camera
func BladeFromStroke(cam *scene.Camera, aspect float32, from, to mgl32.Vec2, reach float32) Blade {
	return Blade{Origin: cam.Pos, From: cam.Ray(aspect, from), To: cam.Ray(aspect, to), Reach: reach}
}

// The blade's plane, its normal following the stroke's turn
func (blade Blade) plane() (point, normal mgl32.Vec3) {
	return blade.Origin, blade.From.Cross(blade.To).Normalize()
}

// Cuts every piece the blade crosses, then drops whatever lost its support
//
// A piece the blade enters at all is cut across its whole width, even where the
// stroke ends partway through it. Returns how many pieces were cut.
func (structure *Structure) Cut(sc *scene.Scene, blade Blade) int {
	point, normal := blade.plane()
	cut := 0
	for _, id := range sortedIDs(structure.Pieces) {
		piece := structure.Pieces[id]
		// The blade's plane in the piece's ancestor frame, through its mesh as it stands now
		localPoint := vec64(piece.Mesh.ToLocal(point)).Add(piece.Centroid)
		s := piece.Mesh.Scale
		turned := piece.Mesh.Rotation.Inverse().Rotate(normal)
		// Normals take the inverse transpose: the scale, not its inverse
		localNormal := vec64(mgl32.Vec3{turned[0] * s[0], turned[1] * s[1], turned[2] * s[2]})
		plane := convex.PlaneThrough(localPoint, localNormal)
		behind, front, ok := piece.Shape.Split(plane)
		if !ok || !blade.covers(piece, &behind, plane) {
			continue
		}
		// A loose piece's halves fly on as it did, pushed apart along the blade
		velocity, spin := structure.bodies.velocity(piece.ID)
		halves := structure.replace(sc, piece, []convex.Polyhedron{behind, front})
		if piece.detached {
			for i, half := range halves {
				push := normal.Mul(float32(2*i-1) * separationSpeed)
				structure.bodies.addDynamic(half, velocity.Add(push), spin)
			}
		}
		cut++
	}
	if cut > 0 {
		// Thrown along the stroke, so what the blade frees topples off its cut
		// rather than resting on it: a level cut would otherwise hold its top up
		structure.settle(blade.To.Sub(blade.From).Normalize().Mul(bladePush))
	}
	return cut
}

// Whether the cut's face on the piece meets the blade's wedge rather than the
// plane beyond the stroke's ends or past its reach
func (blade Blade) covers(piece *Piece, half *convex.Polyhedron, plane convex.Plane) bool {
	var capFace *convex.Face
	for i, face := range half.Faces {
		if face.Cap && half.FacePlane(face).Normal.Dot(plane.Normal) > 1-1e-6 {
			capFace = &half.Faces[i]
		}
	}
	if capFace == nil {
		return false
	}
	_, normal := blade.plane()
	u := blade.From
	v := normal.Cross(u)
	flat := func(p mgl32.Vec3) mgl64.Vec2 {
		d := p.Sub(blade.Origin)
		return mgl64.Vec2{float64(d.Dot(u)), float64(d.Dot(v))}
	}
	// The cap's corners in the world, counter-clockwise about the blade's normal
	// as the half behind the plane faces it out along that normal
	var capPolygon []mgl64.Vec2
	for _, i := range capFace.Indices {
		local := vec32(half.Vertices[i].Sub(piece.Centroid))
		capPolygon = append(capPolygon, flat(piece.Mesh.ToWorld(local)))
	}
	if piece.Mesh.Scale[0]*piece.Mesh.Scale[1]*piece.Mesh.Scale[2] < 0 {
		reverse(capPolygon)
	}
	wedge := []mgl64.Vec2{
		flat(blade.Origin),
		flat(blade.Origin.Add(blade.From.Mul(blade.Reach))),
		flat(blade.Origin.Add(blade.To.Mul(blade.Reach))),
	}
	return convex.OverlapArea(wedge, capPolygon) > 0 || convex.OverlapArea(capPolygon, wedge) > 0
}

func reverse(polygon []mgl64.Vec2) {
	for i, j := 0, len(polygon)-1; i < j; i, j = i+1, j-1 {
		polygon[i], polygon[j] = polygon[j], polygon[i]
	}
}

// Swaps a piece for the pieces it was cut into, in the scene, the graph and the bodies
//
// A standing piece's parts stand, static, relinked to its neighbours. A
// detached piece's parts are detached too, and get no body: the caller gives
// each one the velocity it leaves at
func (structure *Structure) replace(sc *scene.Scene, old *Piece, shapes []convex.Polyhedron) []*Piece {
	halves := map[int]*convex.Polyhedron{}
	var parts []*Piece
	for i := range shapes {
		props := shapes[i].MassProperties()
		half := &Piece{ID: structure.nextID, Shape: shapes[i], Centroid: props.Centroid, Volume: props.Volume,
			Material: old.Material, Ancestor: old.Ancestor, detached: old.detached}
		structure.nextID++
		half.Mesh = sc.AddMesh(half.buildMesh(structure.Source, old))
		structure.Pieces[half.ID] = half
		halves[half.ID] = &half.Shape
		if !old.detached {
			structure.bodies.addStatic(half)
		}
		parts = append(parts, half)
	}
	structure.bodies.remove(old.ID)
	old.Mesh.SetVisible(false)
	delete(structure.Pieces, old.ID)
	if !old.detached {
		structure.Graph.Replace(old.ID, halves, structure.shapes(), contactGap, minContactArea)
	}
	return parts
}

// Detaches every piece no chain of links joins to the ground, as rigid islands
// starting at the given velocity
func (structure *Structure) settle(push mgl32.Vec3) {
	standing := structure.Graph.Supported(structure.anchored)
	islands := structure.Graph.Islands(func(id int) bool {
		piece := structure.Pieces[id]
		return piece != nil && !piece.detached && !standing[id]
	})
	for _, island := range islands {
		for _, id := range island {
			piece := structure.Pieces[id]
			piece.detached = true
			structure.Graph.RemovePiece(id)
			structure.bodies.remove(id)
			structure.bodies.addDynamic(piece, push, mgl32.Vec3{})
		}
	}
}

const (
	// Speed the two halves of a loose piece leave the blade at, in metres per second
	separationSpeed = 0.6
	// Speed the blade throws what it frees at, along the stroke, in metres per second
	bladePush = 2.5
)

func sortedIDs(pieces map[int]*Piece) []int {
	ids := make([]int, 0, len(pieces))
	for id := range pieces {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}
