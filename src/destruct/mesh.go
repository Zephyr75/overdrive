package destruct

import (
	"math"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/go-gl/mathgl/mgl64"

	"github.com/Zephyr75/overdrive/scene"
)

// The scene mesh drawing a piece: its vertices about its centroid, placed where
// that centroid is now
//
// parent is the mesh of the piece this one was cut from, nil at load, when the
// piece stands where its source mesh puts it. Two face groups: the artist's
// faces in the piece's material, cap faces in its inside colour.
func (piece *Piece) buildMesh(source *scene.Mesh, parent *Piece) *scene.Mesh {
	mesh := &scene.Mesh{
		Name:      source.Name,
		Materials: []scene.Material{piece.Material, insideOf(piece.Material)},
		Faces:     make([][]uint32, 2),
		// Debris casts nothing, so the shadow re-bakes go on what is big enough to see
		CastsShadow: source.CastsShadow && piece.Volume >= minShadowVolume,
		// In the dynamic atlas from the start: pieces are what spells move
		Movable:  true,
		Rotation: source.Rotation,
		Scale:    source.Scale,
	}
	centroid := vec32(piece.Centroid)
	if parent == nil {
		mesh.Position = source.ToWorld(centroid)
	} else {
		// Where this centroid is inside the parent as the parent stands now
		mesh.Position = parent.Mesh.ToWorld(centroid.Sub(vec32(parent.Centroid)))
		mesh.Rotation = parent.Mesh.Rotation
	}

	for _, face := range piece.Shape.Faces {
		normal := vec32(piece.Shape.FacePlane(face).Normal)
		mesh.NormalCoords = append(mesh.NormalCoords, normal)
		n := uint32(len(mesh.NormalCoords))
		group := 0
		if face.Cap {
			group = 1
		}
		// A fan from the first corner: the face is convex, so every triangle is inside it
		corner := func(i int) []uint32 {
			p := piece.Shape.Vertices[face.Indices[i]]
			mesh.Vertices = append(mesh.Vertices, vec32(p.Sub(piece.Centroid)))
			mesh.TextureCoords = append(mesh.TextureCoords, boxProject(p, normal))
			return []uint32{uint32(len(mesh.Vertices)), uint32(len(mesh.TextureCoords)), n}
		}
		for i := 1; i+1 < len(face.Indices); i++ {
			for _, k := range []int{0, i, i + 1} {
				mesh.Faces[group] = append(mesh.Faces[group], corner(k)...)
			}
		}
	}
	return mesh
}

// Below this, in cubic metres, a piece casts no shadow: a fist-sized fragment
// moving re-bakes every tile it is in, for a shadow nobody would miss
const minShadowVolume = 2e-3

// UVs projected along the face's main axis, from the ancestor's frame, so a
// texture stays put on a piece as it moves and lines up across a cut
func boxProject(p mgl64.Vec3, normal mgl32.Vec3) mgl32.Vec2 {
	ax, ay, az := math.Abs(float64(normal[0])), math.Abs(float64(normal[1])), math.Abs(float64(normal[2]))
	switch {
	case ax >= ay && ax >= az:
		return mgl32.Vec2{float32(p[2]), float32(p[1])}
	case ay >= az:
		return mgl32.Vec2{float32(p[0]), float32(p[2])}
	default:
		return mgl32.Vec2{float32(p[0]), float32(p[1])}
	}
}

// The colour a cut reveals: paler and rougher than the outside, by material name
//
// A stand-in for the solid textures the plan calls for (rings for wood, layers
// for plaster), which need a shader of their own
func insideOf(outside scene.Material) scene.Material {
	inside := outside
	tint := mgl32.Vec3{1.25, 1.2, 1.1}
	switch outside.Name {
	case "wood":
		tint = mgl32.Vec3{1.6, 1.45, 1.2}
	case "stone":
		tint = mgl32.Vec3{1.15, 1.15, 1.15}
	case "plaster":
		// Brick behind the plaster
		inside.Diffuse = mgl32.Vec3{0.55, 0.22, 0.14}
		tint = mgl32.Vec3{1, 1, 1}
	}
	inside.Diffuse = mgl32.Vec3{
		min(1, inside.Diffuse[0]*tint[0]), min(1, inside.Diffuse[1]*tint[1]), min(1, inside.Diffuse[2]*tint[2])}
	inside.Roughness = 1
	inside.Name = outside.Name + " inside"
	return inside
}

func vec32(v mgl64.Vec3) mgl32.Vec3 { return mgl32.Vec3{float32(v[0]), float32(v[1]), float32(v[2])} }

func vec64(v mgl32.Vec3) mgl64.Vec3 {
	return mgl64.Vec3{float64(v[0]), float64(v[1]), float64(v[2])}
}
