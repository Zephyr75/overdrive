package scene

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
	"github.com/go-gl/mathgl/mgl32"

	"github.com/Zephyr75/overdrive/renderer"
	"github.com/Zephyr75/overdrive/settings"
)

// A scene file as the Blender add-on writes it: [camera], [environment], and a
// [[mesh]] and [[light]] block per object, positions in Blender's z-up axes
type SceneToml struct {
	Camera      CameraToml         `toml:"camera"`
	Meshes      []MeshToml         `toml:"mesh"`
	Lights      []LightToml        `toml:"light"`
	Environment *EnvironmentToml   `toml:"environment"`
	BreakSpeed  map[string]float32 `toml:"breakSpeed"`
}

type Scene struct {
	// Pointers, so a *Mesh a body or a script holds stays valid when AddMesh
	// appends: a cut adds meshes while everything else keeps its own
	Meshes []*Mesh
	Lights []Light
	Skybox Skybox
	Cam    Camera
	// Per material name, the speed in metres per second a destructible piece must
	// lose in one impact to break; a material absent from it never breaks
	BreakSpeed map[string]float32

	// The one depth texture every shadow in the scene is a sub-rect of
	atlas shadowAtlas
	// The records describing the tiles handed out this frame
	shadowTiles []renderer.ShadowTile

	// This frame's bake work, as indices into Lights, and the tiles it drew into
	//
	// A light is queued whole: a point light's six faces bake together or not at
	// all, five of them leaving a lit wedge.
	staticQueue, dynamicQueue []int32
	staticBakes, dynamicBakes int

	// Meshes a move touched since the last shadow update, as indices into Meshes
	//
	// Filled by UpdateMeshes and consumed by UpdateShadows, rather than a second
	// mechanism watching the same thing.
	movedMeshes []int
	// A static caster changed this frame, so the whole static atlas re-bakes
	staticDirty bool

	backend renderer.Backend
}

// Loads a scene file and uploads its meshes, shadow maps and skybox through the backend
func NewScene(path string, backend renderer.Backend) (Scene, error) {
	// Parse the file first: everything below needs the mesh and light counts
	scene, err := LoadScene(path)
	if err != nil {
		return Scene{}, err
	}
	// Stored so later moves and uploads need no backend argument
	scene.backend = backend
	// Uploads each mesh's vertices, indices and material textures, all decoded
	// in parallel first, since the backend takes uploads from one thread only
	textures := decodeTextures(scene.Meshes)
	for i := range scene.Meshes {
		if err := scene.Meshes[i].setup(backend, textures); err != nil {
			return Scene{}, fmt.Errorf("mesh %s: %w", scene.Meshes[i].Name, err)
		}
	}
	// One atlas for every light, allocated here rather than per casting light.
	// Who gets a tile of it is a per-frame decision, not a load-time one
	scene.atlas.setup(backend)
	// Last because it owns the environment maps the main pass samples, and needs nothing above
	if err := scene.Skybox.setup(backend); err != nil {
		return Scene{}, err
	}
	return scene, nil
}

// Returns a scene with nothing in it, for running the app with UI only
func EmptyScene() Scene {
	var scene Scene
	scene.Meshes = make([]*Mesh, 0)
	scene.Lights = make([]Light, 0)
	scene.Skybox = Skybox{}
	scene.Cam = Camera{}
	return scene
}

// Records every mesh Place moved or SetVisible toggled this frame, for the shadow update to re-bake
func (scene *Scene) UpdateMeshes() {
	if scene == nil {
		return
	}
	for i := range scene.Meshes {
		if scene.Meshes[i].moved {
			scene.movedMeshes = append(scene.movedMeshes, i)
			scene.Meshes[i].moved = false
		}
		if scene.Meshes[i].staticChanged {
			scene.staticDirty = true
			scene.Meshes[i].staticChanged = false
		}
	}
}

// Adds a mesh built in code, a cut piece for instance, drawn from the next frame
//
// The caller fills Name, Vertices, NormalCoords, TextureCoords and Faces in the
// OBJ's convention (1-based pos/tex/norm triples), Materials, and the transform.
// Only the geometry is uploaded: a material's textures must be ones a loaded
// mesh already uploaded, its handles and slots copied, or none at all. Every
// atlas the mesh can reach re-bakes, as for a mesh that was just shown.
func (scene *Scene) AddMesh(mesh *Mesh) *Mesh {
	if mesh.Scale == (mgl32.Vec3{}) {
		mesh.Scale = mgl32.Vec3{1, 1, 1}
	}
	if mesh.Rotation == (mgl32.Quat{}) {
		mesh.Rotation = mgl32.QuatIdent()
	}
	mesh.fillVertices()
	mesh.updateModel()
	mesh.prevCenter = mesh.boundsCenter
	mesh.uploadGeometry(scene.backend)
	mesh.moved = true
	if !mesh.Movable {
		mesh.staticChanged = true
	}
	scene.Meshes = append(scene.Meshes, mesh)
	return mesh
}

// Finds a mesh by name, returning nil when the scene has none
func (scene *Scene) FindMesh(name string) *Mesh {
	for _, mesh := range scene.Meshes {
		if mesh.Name == name {
			return mesh
		}
	}
	return nil
}

// Finds a light by name, returning nil when the scene has none
func (scene *Scene) Light(name string) *Light {
	for i, light := range scene.Lights {
		if light.Name == name {
			return &scene.Lights[i]
		}
	}
	return nil
}

// Returns the scene's camera
func (scene *Scene) Camera() *Camera {
	return &scene.Cam
}

// Parses a scene file into meshes, lights and a camera, with no GPU work
func LoadScene(path string) (Scene, error) {
	var file SceneToml
	meta, err := toml.DecodeFile(path, &file)
	if err != nil {
		return Scene{}, fmt.Errorf("scene %s: %w", path, err)
	}
	// A misspelt key would otherwise be dropped and its default used in silence
	if undecoded := meta.Undecoded(); len(undecoded) > 0 {
		return Scene{}, fmt.Errorf("scene %s: unknown key %q", path, undecoded[0].String())
	}

	var scene Scene

	scene.Meshes = make([]*Mesh, len(file.Meshes))
	scene.Lights = make([]Light, len(file.Lights))

	scene.Cam = file.Camera.toCamera()
	scene.BreakSpeed = file.BreakSpeed

	for i, entry := range file.Meshes {
		mesh, err := entry.toMesh(filepath.Dir(path))
		if err != nil {
			return Scene{}, fmt.Errorf("mesh %s: %w", entry.Name, err)
		}
		scene.Meshes[i] = &mesh
	}

	for i, entry := range file.Lights {
		scene.Lights[i] = entry.toLight()
	}

	// Without an [environment] the sky is a flat grey, which Skybox.setup builds
	scene.Skybox.Strength = 1
	if env := file.Environment; env != nil {
		if env.File != "" {
			scene.Skybox.path = filepath.Join(filepath.Dir(path), "textures", env.File)
		}
		if env.Strength != 0 {
			scene.Skybox.Strength = env.Strength
		}
		scene.Skybox.Rotation = mgl32.DegToRad(env.Rotation)
	}

	return scene, nil
}

// Writes the per-frame values into u: camera matrices, the light array, and the scene-wide texture handles
func (scene *Scene) FillFrameUniforms(uniforms *renderer.FrameUniforms) {
	uniforms.View = mgl32.LookAtV(scene.Cam.Pos, scene.Cam.Pos.Add(scene.Cam.Front), scene.Cam.Up)
	uniforms.Projection = mgl32.Perspective(mgl32.DegToRad(scene.Cam.Fov),
		float32(settings.Current.Window.Width)/float32(settings.Current.Window.Height), 0.1, 100.0)
	uniforms.InvProjection = uniforms.Projection.Inv()
	uniforms.ViewPos = scene.Cam.Pos

	count := len(scene.Lights)
	if count > renderer.MaxLights {
		count = renderer.MaxLights
	}
	uniforms.LightCount = int32(count)
	for i := 0; i < count; i++ {
		light := &scene.Lights[i]
		uniforms.Lights[i] = renderer.LightData{
			Type:        int32(light.Type),
			Constant:    lightConstant,
			Color:       light.Color,
			Intensity:   light.Intensity,
			Diffuse:     light.Diffuse,
			Position:    light.Pos,
			Direction:   light.Dir,
			Cutoff:      light.Cutoff,
			OuterCutoff: light.OuterCutoff,
			Radius:      light.Radius,
			// Set by UpdateShadows, which must therefore run first
			ShadowIndex: light.shadowIndex,
			ShadowCount: light.shadowCount,
		}
		// Read here rather than cached at init: settings.Load runs after this
		// package's variables are initialised, so a snapshot would be the default
		if settings.Current.Debug.NoShadows {
			uniforms.Lights[i].ShadowIndex, uniforms.Lights[i].ShadowCount = -1, 0
		}
	}

	uniforms.TexSky = scene.Skybox.SkySlot
	uniforms.TexSpecular = scene.Skybox.SpecularSlot
	uniforms.TexIrradiance = scene.Skybox.IrradianceSlot
	uniforms.EnvStrength = scene.Skybox.Strength
	uniforms.EnvRotation = scene.Skybox.Rotation

	// The two atlases are dedicated descriptors the shader reaches by a literal
	// index, so nothing about them travels in this block: which of the two a
	// record samples is its Flags bit 0
	uniforms.ShadowNormalScale = settings.ShadowNormalScale()
}

// Draws every mesh of the scene depth-only, inside the depth prepass
func (scene *Scene) RenderDepth(frame renderer.Frame, pass renderer.Pass, pipes Pipelines,
	frameAddr renderer.Address) {

	ctx := &drawContext{frame: frame, pass: pass, pipeline: pipes.Prepass, cutout: pipes.PrepassCutout}
	ctx.push.frame = frameAddr

	// Each mesh writes its own model matrix, the same one the forward pass gets
	var uniforms renderer.DrawUniforms
	for i := range scene.Meshes {
		scene.Meshes[i].draw(ctx, &uniforms)
	}
}

// Draws every mesh of the scene with the forward pipeline, inside the main pass
func (scene *Scene) RenderScene(frame renderer.Frame, pass renderer.Pass, pipes Pipelines,
	frameAddr, recordAddr renderer.Address) {

	// With the prepass, EQUAL already rejects what it cut, so the cutout groups
	// keep the forward pipeline and its early depth test
	ctx := &drawContext{frame: frame, pass: pass, pipeline: pipes.Forward, cutout: pipes.Forward}
	if settings.Current.Debug.NoPrepass {
		ctx.cutout = pipes.ForwardCutout
	}
	ctx.push.frame = frameAddr
	ctx.push.records = recordAddr

	// Each mesh writes its model matrix and material fields
	var uniforms renderer.DrawUniforms
	for i := range scene.Meshes {
		scene.Meshes[i].draw(ctx, &uniforms)
	}
}

// Draws the translucent fragments of every face group that has some with the
// transparent pipeline, far to near, inside the main pass after everything opaque
//
// Sorted per mesh by its bounding sphere's centre, not per triangle, so two
// meshes that interpenetrate can still blend in the wrong order
func (scene *Scene) RenderTransparent(frame renderer.Frame, pass renderer.Pass, pipes Pipelines,
	frameAddr, recordAddr renderer.Address) {

	type blended struct {
		mesh     *Mesh
		group    int
		distance float32
	}
	var draws []blended
	for i := range scene.Meshes {
		mesh := scene.Meshes[i]
		if mesh.hidden {
			continue
		}
		distance := mesh.boundsCenter.Sub(scene.Cam.Pos).LenSqr()
		for group := range mesh.indexGroups {
			if mesh.Materials[group].translucentPart() && len(mesh.indexGroups[group]) > 0 {
				draws = append(draws, blended{mesh, group, distance})
			}
		}
	}
	if len(draws) == 0 {
		return
	}
	// Stable, so a mesh's groups keep their file order
	slices.SortStableFunc(draws, func(a, b blended) int { return cmp.Compare(b.distance, a.distance) })

	ctx := &drawContext{frame: frame, pass: pass, pipeline: pipes.Transparent, cutout: pipes.Transparent}
	ctx.push.frame = frameAddr
	ctx.push.records = recordAddr
	var uniforms renderer.DrawUniforms
	for _, draw := range draws {
		draw.mesh.drawGroup(ctx, ctx.pipeline, &uniforms, draw.group)
	}
}

// The images the main pass samples, which it must declare so they are
// transitioned out of the layout the bake left them in
func (scene *Scene) ShadowImages() []renderer.Handle {
	return []renderer.Handle{scene.atlas.staticImage, scene.atlas.dynamicImage}
}
