// Package destruct turns a destructible mesh into convex pieces, cuts them
// with a blade, finds what lost its support, and mends it all back
//
// It sits between the geometry (convex) and the scene: every piece is a
// convex.Polyhedron for the maths and a scene.Mesh for the drawing. Motion is a
// placeholder until Jolt arrives: falling pieces drop as rigid islands and stop
// on whatever is under them, with no rotation and no collision between islands.
package destruct

import (
	"fmt"
	"math"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/go-gl/mathgl/mgl64"

	"github.com/Zephyr75/overdrive/convex"
	"github.com/Zephyr75/overdrive/scene"
)

const (
	// How far apart two faces may be and still touch: what Blender snapping leaves
	contactGap = 2e-3
	// Below this, in square metres, a touch is a corner or an edge, not support
	minContactArea = 1e-4
	// A piece whose hull exceeds its own volume by this much was not convex in Blender
	convexSlack = 1.05
)

// One convex piece of a destructible mesh
type Piece struct {
	ID int
	// In the frame of the mesh it came from, its ancestor's frame, never moved:
	// a cut keeps it, which is what makes the inside material and mend consistent
	Shape convex.Polyhedron
	// Centre of mass in that frame, the origin of Mesh's vertices
	Centroid mgl64.Vec3
	Volume   float64
	// The material of the faces the artist made; cap faces use its inside
	Material scene.Material
	// The piece it was cut from at load, whose pose mend returns it to
	Ancestor int
	Mesh     *scene.Mesh

	// Lost its support: out of the graph and moved by a dynamic body, until mend
	detached bool
	// Its velocity after the last step, which the next step's is compared with
	// to tell an impact
	velocity mgl32.Vec3
	// Steps left during which an impact cannot break it, so the fragments of one
	// impact are not broken again by the same impact
	unbreakable int
}

// The pieces of one destructible mesh and what holds them up
type Structure struct {
	Source *scene.Mesh
	Pieces map[int]*Piece
	Graph  *convex.Graph
	// Pieces as loaded, which mend brings back
	original map[int]*Piece
	// The lowest local y of the mesh: pieces reaching it stand on the ground
	groundY float64
	nextID  int
	// Problems found at load, one line each, for the caller to print
	Warnings []string
	// How many pieces have shattered on hitting something, for the HUD
	ImpactBreaks int
	// The scene's break speed per material name
	breakSpeed map[string]float32

	bodies bodies
	// Seconds into a mend, negative when none is running
	mendTime float32
	// Where each detached piece was when the mend began
	mendFrom map[int]pose
}

type pose struct {
	position mgl32.Vec3
	rotation mgl32.Quat
	velocity mgl32.Vec3
	// False for a body that is static or unknown, whose mesh stays where it is
	ok bool
}

// Splits the mesh into one piece per loose part, links touching pieces, and hides the mesh
//
// Each part's convex hull is its shape, so a part that was not convex comes out
// as its hull, and a warning says which one
func Shatter(sc *scene.Scene, source *scene.Mesh) (*Structure, error) {
	structure, err := split(source)
	if err != nil {
		return nil, err
	}
	structure.bodies = newBodies()
	structure.breakSpeed = sc.BreakSpeed
	structure.bodies.addGround(source.ToWorld(mgl32.Vec3{0, float32(structure.groundY), 0})[1])
	for _, id := range sortedIDs(structure.Pieces) {
		piece := structure.Pieces[id]
		piece.Mesh = sc.AddMesh(piece.buildMesh(source, nil))
		structure.bodies.addStatic(piece)
	}
	source.SetVisible(false)

	structure.original = map[int]*Piece{}
	for id, piece := range structure.Pieces {
		copy := *piece
		structure.original[id] = &copy
	}
	return structure, nil
}

// The pieces and their links, with no GPU and no physics: what Shatter builds on
func split(source *scene.Mesh) (*Structure, error) {
	structure := &Structure{Source: source, Pieces: map[int]*Piece{}, mendTime: -1}

	// Triangles by position index, each with the face group it came from
	var triangles [][3]int
	var groups []int
	for g, face := range source.Faces {
		for t := 0; t+8 < len(face); t += 9 {
			triangles = append(triangles, [3]int{int(face[t]) - 1, int(face[t+3]) - 1, int(face[t+6]) - 1})
			groups = append(groups, g)
		}
	}
	parts := convex.LooseParts(triangles)
	if len(parts) == 0 {
		return nil, fmt.Errorf("%s: no triangles", source.Name)
	}

	structure.groundY = math.Inf(1)
	for _, v := range source.Vertices {
		structure.groundY = math.Min(structure.groundY, float64(v[1]))
	}

	for n, part := range parts {
		var soup convex.Polyhedron
		seen := map[int]int{}
		votes := map[int]int{}
		for _, t := range part {
			var face convex.Face
			for _, v := range triangles[t] {
				if _, ok := seen[v]; !ok {
					seen[v] = len(soup.Vertices)
					soup.Vertices = append(soup.Vertices, vec64(source.Vertices[v]))
				}
				face.Indices = append(face.Indices, seen[v])
			}
			soup.Faces = append(soup.Faces, face)
			votes[groups[t]]++
		}
		shape, ok := convex.Hull(soup.Vertices)
		if !ok {
			structure.Warnings = append(structure.Warnings, fmt.Sprintf("%s: part %d is flat, skipped", source.Name, n))
			continue
		}
		props := shape.MassProperties()
		// The artist's own mesh measured the same way: no volume means faces turned
		// inwards or a hole, a hull much bigger means dents
		meshVolume := signedVolume(&soup)
		switch {
		case meshVolume <= props.Volume*(1-convexSlack):
			structure.Warnings = append(structure.Warnings, fmt.Sprintf(
				"%s: part %d has inward faces or a hole (volume %.4f m³); recalculate its normals in Blender", source.Name, n, meshVolume))
		case props.Volume > meshVolume*convexSlack:
			structure.Warnings = append(structure.Warnings, fmt.Sprintf(
				"%s: part %d is not convex (hull %.4f m³, mesh %.4f m³); split it in Blender", source.Name, n, props.Volume, meshVolume))
		}
		// The face group most of its triangles came from
		group, best := 0, -1
		for g, count := range votes {
			if count > best || (count == best && g < group) {
				group, best = g, count
			}
		}
		piece := &Piece{ID: structure.nextID, Shape: shape, Centroid: props.Centroid, Volume: props.Volume,
			Material: source.Materials[group], Ancestor: structure.nextID}
		structure.nextID++
		structure.Pieces[piece.ID] = piece
	}

	structure.Graph = convex.Connect(structure.shapes(), contactGap, minContactArea)
	standing := structure.Graph.Supported(structure.anchored)
	for _, id := range sortedIDs(structure.Pieces) {
		if !standing[id] {
			structure.Warnings = append(structure.Warnings, fmt.Sprintf(
				"%s: part %d is held up by nothing and will fall; check it meets its neighbours face to face", source.Name, id))
		}
	}
	return structure, nil
}

// Every current piece's shape by id, what the graph functions take
func (structure *Structure) shapes() map[int]*convex.Polyhedron {
	out := make(map[int]*convex.Polyhedron, len(structure.Pieces))
	for id, piece := range structure.Pieces {
		out[id] = &piece.Shape
	}
	return out
}

// Whether the piece reaches the bottom of the mesh, where the ground holds it
func (structure *Structure) anchored(id int) bool {
	piece, ok := structure.Pieces[id]
	if !ok || piece.detached {
		return false
	}
	lo, _ := piece.Shape.Bounds()
	return lo[1] <= structure.groundY+contactGap
}

// How many pieces stand and how many are falling or have fallen
func (structure *Structure) Counts() (standing, fallen int) {
	for _, piece := range structure.Pieces {
		if piece.detached {
			fallen++
		} else {
			standing++
		}
	}
	return standing, fallen
}

// The volume a closed mesh encloses, negative when its faces point inwards
//
// MassProperties reports 0 for a negative volume, which would hide which of the
// two mistakes a part has
func signedVolume(poly *convex.Polyhedron) float64 {
	var volume float64
	for _, face := range poly.Faces {
		a := poly.Vertices[face.Indices[0]]
		for i := 1; i+1 < len(face.Indices); i++ {
			volume += a.Dot(poly.Vertices[face.Indices[i]].Cross(poly.Vertices[face.Indices[i+1]])) / 6
		}
	}
	return volume
}
