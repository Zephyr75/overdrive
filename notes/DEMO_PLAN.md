# Overdrive engine plan: destructible magic sandbox

2026-11-30 · Antoine · copied from the [plan doc](https://claude.ai/artifact/TAiZUXWG2zXBovgkb23NpE), which stays the editable original

## Purpose and constraints

Overdrive will run a magic sandbox where every destructive effect is computed live. A small village of simple houses with full interiors gets cut, blown up, flooded and blown away by spells, and nothing is pre-fractured or baked.

- **Scale:** one small village (about 20 simple houses with interiors) on terrain with overhangs, plus a lake or river and a sky with clouds. One blade must cut through several houses in a single stroke.
- **Nothing precomputed:** no pre-fractured meshes, no baked simulations, no authored debris. Data derived from the geometry at load time (for example which pieces touch) is allowed.
- **Performance:** desktop GPU, 60 fps. Cost must scale with what a spell disturbed, not with the size of the village.
- **Representation rule:** hard objects are convex triangle meshes cut by planes. Organic things (terrain, water, clouds, smoke, fire, magic effects) are SDFs and volumes. Particles sit on top of everything for spectacle.
- **Splittable organics:** the ground, water and clouds can all be cut. Ground stays cut. Water and clouds stay split for a moment, then their own simulation closes the gap.

Terms used throughout:

- **SDF (signed distance field):** for any point, the distance to the nearest surface, negative inside. It can be a formula (a sphere) or a grid of stored values.
- **Convex:** a shape with no dents or holes. Any straight line enters and leaves it at most once. Physics engines collide convex shapes fastest.
- **Plane cut:** splitting a shape along an infinite flat plane. A convex shape cut by a plane always gives two convex shapes.

## World representation at a glance

Each element picks the cheapest representation that still lets spells change it. Hard things become convex meshes, soft things become SDFs, volumes or particles.

| Element | Stored as | Simulated by | Rendered as | Physics shape |
|---|---|---|---|---|
| Houses, furniture, props | Kit of convex triangle meshes | Rigid bodies, static or asleep until disturbed | The meshes, instanced | One convex hull per piece |
| Cut pieces, explosion debris | Convex meshes from plane clipping | Rigid bodies | Meshes; tiny fragments become particles | Convex hull |
| Terrain (overhangs, splittable) | Sparse SDF bricks | Edits stamped by spells | Mesh per chunk, rebuilt when edited | Static triangle mesh per chunk; loose chunks get convex hulls |
| Lake, river | Shallow-water heightfield (2D grid of height and flow) | GPU shallow-water solver | SDF surface of heightfield plus particles, raymarched | No collider: buoyancy and drag forces |
| Spell water (lifted, thrown, split) | GPU particles | Position-based fluid on GPU | Same SDF surface | Same forces |
| Wind | 3D velocity grid | GPU stable-fluids solver | Not drawn; seen through what it moves | Drag forces |
| Clouds | 3D density grid | Pushed by the wind grid | Raymarched volume at low resolution | None |
| Smoke, fire | Density and temperature on the wind grid | GPU | Raymarched volume plus particles | None |
| Trees | Capsule skeleton plus skinned mesh | XPBD skeleton; cut parts become rigid bodies | Skinned mesh | Capsules once cut |
| Grass | Instanced blades | Vertex shader reading the wind grid | Instanced | None |
| Particles | GPU buffers | GPU, with gravity and wind | Sprites or small meshes | Scene SDF (not the physics engine) |
| Magic effects (shields, blobs, portals) | Analytic SDFs | Animated | Raymarched | Sensor or static shape when they block |

XPBD (extended position-based dynamics) solves constraints by moving positions directly. It stays stable with large time steps, which suits ropes, skeletons and fluids.

## Hard objects: convex meshes and plane cuts

Every hard object is a kit of convex pieces, and every cut is a plane clip. A clip is exact at any scale and costs microseconds per piece.

- **Kit of parts:** a house is a few hundred convex pieces: wall panels, beams, floor planks, roof tiles, doors, furniture parts. A non-convex object like a chair is several convex pieces. Nothing is fractured in advance.
- **Piece data:** the convex polyhedron (vertices and faces) in local space, its transform, its material, and the id of its original object (its ancestor). Pieces keep their ancestor's local frame, so textures and the mend spell stay consistent.
- **Plane clip:** clip each face polygon against the plane, keeping one side. The new points on the plane form the cap polygon. The result is two convex meshes.
- **Mass properties:** volume, centre of mass and inertia come exactly from the mesh, by summing tetrahedra fanned from an interior point. Reject a cut that leaves a sliver below a volume threshold.
- **Cap faces and solid materials:** surfaces are shaded with solid textures, functions of the 3D position in the ancestor's frame. Any cut then shows a consistent inside with no UV unwrapping:
  - wood: growth rings and grain
  - walls: layers by depth (plaster, brick, plaster)
  - stone: 3D noise
- **Outer faces:** triplanar mapping in object space, so the texture sticks to moving pieces. Triplanar mapping projects a texture along X, Y and Z and blends by the surface normal.

### The blade spell, across several houses

1. The player's mouse stroke defines a plane through the camera. The blade is a finite quad on that plane: stroke length times reach distance.
2. A BVH query returns every piece the quad crosses. A BVH (bounding volume hierarchy) is a tree of boxes that finds what a shape touches without testing everything.
3. Each piece is clipped and replaced by two physics bodies. Each inherits its parent's velocity at its new centre of mass, plus a small separation impulse.
4. The structure check runs on the touched area (next section).

A stroke through three houses touches roughly 100 to 300 pieces. If one frame cannot absorb that, the clips spread over two or three frames, nearest pieces first.

**Mesh hygiene:** repeated cuts add vertices, so weld near-duplicate vertices and drop degenerate faces. Cap each piece at about 64 vertices, simplifying its hull when it grows past that.

## Structure, explosions and debris

A connectivity graph decides what falls, and explosions reuse the plane clipper. Debris count is the main performance risk, so it has hard caps.

### Connectivity graph

- **Built at load from geometry:** two pieces are linked when their faces touch, and each link stores its contact area. Pieces touching the terrain are anchored.
- **After a cut:** each link of a cut piece goes to whichever new piece still holds that contact area. Then flood-fill from anchored pieces. Every piece not reached becomes dynamic; the rest stay static.
- **Optional strength:** give each link a strength proportional to its contact area, and break it when the load through it exceeds that. Floors then sag and collapse progressively instead of all at once.
- **Islands:** a set of connected pieces that falls together can be one rigid body (a compound of convex hulls) until something breaks it further. That keeps the body count low.

### Explosions

- **Voronoi fracture as plane cuts:** scatter points inside the blast radius, denser near the centre. Each point's Voronoi cell (the region closer to it than to any other point) is the piece clipped by one plane per neighbouring point. Every fragment is convex and comes from the same clipper.
- **Only nearby pieces fracture.** Pieces further out just receive an impulse that falls off with distance.
- **Blast effects:** a pressure pulse injected into the wind grid, a dust and spark burst into the particle system, and a crater stamped into the terrain SDF when the blast touches the ground.

### Debris budget

- Fragments below a size threshold become particles instead of rigid bodies.
- Bodies at rest sleep, and sleeping debris far from the player can merge into static clutter.
- A hard cap on dynamic bodies (start at 2,000). Over the cap, the oldest smallest fragments fade out first.

### Mend spell

Every piece remembers its ancestor and keeps the ancestor's local frame, so its original pose is known. Mending moves each piece back to that pose over a second or two and restores the original links. It needs no stored history and costs almost nothing, which makes it a strong showcase spell.

## Terrain: sparse SDF with overhangs

Terrain is a sparse SDF stored in bricks, edited by spells, and turned into a mesh per chunk for both rendering and collision. The ground can be split, and anything cut loose falls.

- **Storage:** the world is split into chunks of 16 x 16 x 16 voxels (a voxel is one grid cell; start at 0.25 m near the village). Only 8 x 8 x 8 bricks near the surface store distances; the rest store just inside or outside.
- **Generation at load:** noise plus shaped features (cliffs, overhangs, caves, the lake bed). Generated, not baked.
- **Editing:** each spell is a brush SDF combined into the grid:
  - dig: `max(d, -brush)`
  - raise: smooth minimum of `d` and the brush
  - crater: subtract a noisy sphere and add the removed volume as a rim
- **Re-distancing:** after an edit, recompute true distances in the touched bricks (fast sweeping or jump flooding). Otherwise raymarching, meshing and particle collisions degrade over many edits.
- **Meshing:** each edited chunk is rebuilt with Dual Contouring, which keeps the sharp edges of cuts. Surface Nets is the simpler fallback. Chunks rebuild from a queue, nearest first, a few per frame.
- **Collision:** each chunk's mesh is a static triangle mesh collider, swapped in when the rebuild finishes.
- **Cut faces:** a solid material by depth below the original surface: topsoil, then dirt, then rock strata. Any cut or crater shows believable layers.

### Splitting the ground

1. The blade spell also cuts terrain inside its quad, by removing a thin slab along the blade plane. The slab is at least two voxels wide so the two sides really separate in the grid.
2. Flood-fill the solid voxels of the touched chunks from anchored ground (bedrock and the chunk borders).
3. Any island not reached is removed from the terrain and becomes a loose chunk.

The ground stays split: the slab is a permanent edit, so the gap remains until another spell fills it.

### Loose chunks

- A loose chunk keeps its own small SDF volume, copied from the terrain voxels. Its render mesh is extracted from that volume.
- Its physics shape is a convex hull, or a few hulls built from its bricks when the shape is clearly concave.
- It can be cut again: a plane cut on its SDF is just `max(d, plane)`, followed by the same island check.

Distant terrain uses coarser voxels per level of detail, with skirts (extra strips of triangles) hiding the cracks between levels.

## Water: heightfield, particles, one SDF surface

Bulk water is a shallow-water heightfield, water in the air is GPU particles, and both render as one SDF surface. A cut splits water for a moment, then the simulation closes the gap by itself.

- **Bulk water:** a 2D grid over the lake and river (cells of 0.25 to 0.5 m), each storing water height and horizontal flow. A GPU shallow-water solver moves it. Shallow-water equations treat water as columns whose height and flow evolve, which gives waves, currents and flooding, but no overturning waves.
- **Bed from the terrain:** the solver reads ground height from the terrain SDF, refreshed when a chunk changes. Digging a channel redirects the river.
- **Water in the air:** GPU particles running position-based fluids (each particle is pushed to keep the local density constant). They carry lifted blobs, thrown water balls and splashes. Start with a budget of 32,000 to 64,000 particles.
- **Volume is conserved:** particles that land add their volume back into the heightfield, and water a spell lifts out removes it.
- **Rendering:** one surface, the smooth union of the heightfield (`p.y - h`) and the particles' spheres, raymarched. Colour comes from depth-based absorption and refraction. Foam comes from particle density and from steep slopes in the heightfield.

### Splitting water

1. The blade quad becomes a temporary wall inside the shallow-water solver. Cells in a slab along the plane are forced to zero height, and their water is pushed to both sides with velocity away from the plane.
2. The wall holds for a time set by the spell's power (0.5 to 2 s to start). Spray particles stream off both water walls.
3. The wall is released, and the solver lets the two walls of water collapse back. Nothing scripts the return: gravity does it.

Particle water splits the same way: particles inside the slab get velocity away from the plane, then gravity and cohesion merge them back. Holding the wall for a long time is a "part the lake" spell.

### Water moving objects

- Each rigid body samples water height and flow at its surface points, the same points used for collision.
- Submerged points receive buoyancy (displaced volume times water density times gravity) plus drag toward the local flow.
- Bodies push back: their displaced volume and velocity go into the cells they overlap. A wall falling into the lake makes a real wave.
- Only cells under awake bodies are read back from the GPU. One or two frames of latency is acceptable.

Other water spells fall out of the same solver: a whirlpool (inject rotation), a wave (add a height bump), freeze (cells become ice slabs made of convex pieces, which can then be cut) and drain (a sink at the black hole).

## Air, clouds and fire

One 3D wind grid on the GPU is the shared medium. Spells push air into it, and grass, trees, particles, smoke, fire, bodies and clouds read from it.

### Wind grid

- **Layout:** a velocity grid that follows the player, in two nested levels: 1 m cells over 64 x 32 x 64 m near the player, 4 m cells over the whole village.
- **Solver:** stable fluids, run on the GPU each frame: carry velocities along the flow, add spell forces, then a pressure solve that keeps the air from compressing (about 20 Jacobi iterations to start).
- **Obstacles:** cells inside the scene SDF are solid, so wind flows around houses and rushes through a fresh cut.
- **Background:** a global wind direction plus gust noise.
- **Spell forces:**
  - gust or blow: a force inside a cone
  - tornado: rotation around an axis, an updraft and an inward pull
  - explosion: an outward pressure pulse
  - black hole: a sink pulling air inward
- **Readers:** grass and foliage (vertex shader), particles (drag), rigid bodies (a drag force from their size and relative wind, read back on the CPU from the coarse level), smoke, fire and clouds.

### Clouds

- **Storage:** a density volume at cloud altitude (start at 128 x 32 x 128 cells of 8 to 16 m), moved by an upper wind layer from the same solver.
- **Rendering:** raymarched at half or quarter resolution, reusing the previous frame to stay smooth. A distance field to the nearest dense cell, rebuilt by jump flooding, lets rays skip empty sky. This is the clouds' SDF.
- **Reforming:** each cell slowly relaxes toward a noise-based target density, so clouds blown apart reform over a few minutes.
- **Blowing on clouds:** the gust spell aimed at the sky.
- **Splitting clouds:** the blade removes density in a slab along its plane and pushes air away from it. The flow and the relaxation close the gap within seconds.
- **Shadows:** cloud density is projected into a 2D shadow map over the village.

### Smoke and fire

- Smoke density and temperature ride the wind grid. Hot air rises.
- Each material has a flammability. Burning pieces emit heat, smoke and ember particles.
- Fire spreads along the connectivity graph and toward downwind pieces. Burnt links lose strength, so a burning house collapses on its own.
- Water particles and rain put fire out.

## Vegetation

Grass is a shader effect and trees are capsule skeletons. Both bend with the wind grid, and both can be cut.

### Grass

- Instanced blades generated on the GPU around the player. They bend with the wind grid, and objects flatten them by stamping into a 2D bend texture.
- **Cutting:** the blade spell writes a cut height into a 2D grass mask. Blades in the mask are drawn shorter, and clippings burst out as particles.
- Explosions flatten and scorch the mask. Fire burns it.

### Trees

- **Generated at load:** procedural branching (space colonisation or an L-system) gives a skeleton of 20 to 60 capsule segments, a skinned trunk mesh, and leaf cards attached to branch segments.
- **Motion:** XPBD on the skeleton. Each segment keeps its length and is pulled back toward its rest angle, while the wind grid pushes it. Trees near the player run the full skeleton; distant trees use a cheap vertex-shader sway.
- **Collision while standing:** the trunk is a static capsule. Branches do not collide with bodies (too costly), but impacts nearby add a push to their skeleton.

### Cutting a tree

1. The blade plane is tested against the skeleton's capsules.
2. The skeleton splits at the cut segment. Everything above becomes one rigid body: a compound of its capsules, with its mesh frozen into the body's frame.
3. The cut face is a plane clip of that segment's cylinder, shaded with the same solid wood (rings) as cut logs.
4. Leaves shake loose as particles when the top hits the ground.

## Particles

One GPU particle system serves every effect. Particles collide against the scene SDF, never the physics engine, so they stay cheap in large numbers.

- **Pipeline (compute shaders):** emit, simulate, remove dead particles, sort only the blended kinds, draw.
- **Forces:** gravity, drag toward the wind grid's velocity, spell fields (tornado, black hole), and curl noise (smooth swirling motion) for life.
- **Collision:** sample the global scene SDF for distance and normal, push out, then apply bounce and friction.
- **Start with a pool of 256,000 particles** and measure. Simple particles are cheap on the GPU; overdraw from large blended sprites is what costs.

| Kind | Emitted by | Behaviour |
|---|---|---|
| Chips | Cuts, explosions | Tiny meshes tinted with the cut material, emitted along the cap edge |
| Dust | Cuts, impacts, collapses | Soft sprites, carried by wind, slow to settle |
| Sparks, embers | Fire, stone and metal cuts | Emissive, rise with heat |
| Spray | Water splits, impacts | Return their volume to the water when they land |
| Leaves, clippings | Trees, grass, wind | Flutter: oriented, heavy drag |
| Magic | Spells | Blade glow trail, glyphs, black hole accretion swirl |
| Smoke puffs | Fire, explosions | Hand off to the smoke density once they slow down |

Chips tinted by the actual cut material are a cheap way to show that the cut was computed live.

## Other SDF uses

A coarse global scene SDF, rebuilt only where things change, serves lighting, particles and wind. Magic effects are analytic SDFs. Hard objects and terrain are still rasterized as meshes.

### Global scene SDF

- **Layout:** a clipmap around the camera, meaning nested grids of the same size where each level doubles the cell size. Start with 4 levels of 64 x 64 x 64.
- **Built from:**
  - terrain: copied from the terrain SDF
  - convex pieces: the maximum of their face-plane distances, cheap to evaluate
  - trees: capsules
- **Updates:** only bricks overlapped by pieces that moved or changed are rebuilt each frame.
- **Used for:**
  - particle collision
  - wind grid obstacles
  - soft shadows and ambient occlusion
  - global illumination rays that leave the screen, as the fallback for SSPT (screen-space path tracing)
  - spell effects that hug the scene, like a shield wrapping a house

### Magic effects

- Shields, force fields, portals and blob creatures are analytic SDFs (spheres, capsules, smooth unions plus noise), raymarched in their own bounding boxes.
- The black hole adds a screen-space lensing distortion on top.

### What is raymarched and what is rasterized

- **Raymarched:** the water surface, clouds, smoke and fire volumes, magic effects, and lighting queries.
- **Rasterized:** everything solid: house pieces, debris, trees, grass and terrain chunks.

## Physics engine: Jolt

Use Jolt Physics for every rigid body, called from Go through a C wrapper. All fields (wind, water, clouds, particles, vegetation) stay on the GPU in Overdrive's own Vulkan compute code.

### Why Jolt

- **Built for this load:** a multi-core rigid body and collision library, used by Horizon Forbidden West ([README](https://github.com/jrouwe/JoltPhysics)). Collision queries can run in parallel with the simulation step, which suits spell raycasts and blade queries.
- **The right shapes:** sphere, box, capsule, convex hull, compound, mesh and height field ([README](https://github.com/jrouwe/JoltPhysics)). Cut pieces map to convex hulls, islands to compounds, terrain chunks to static meshes.
- **Sleeping islands:** bodies in contact are grouped into islands, and a whole island sleeps when it comes to rest. Intact houses cost almost nothing.
- **Useful extras:** water buoyancy calculations, deterministic simulation, and soft bodies (cloth, soft balls) ([README](https://github.com/jrouwe/JoltPhysics)).
- **Recent changes that matter here** ([release notes](https://raw.githubusercontent.com/jrouwe/JoltPhysics/master/Docs/ReleaseNotes.md)):
  - v5.7.0 is the latest release. `MutableCompoundShape` can now change a sub-shape's position, rotation and shape in one call, which fits islands that lose pieces.
  - v5.6.0 added a cheaper friction model that no longer favours the first contact point, which helps piles of rubble.
  - v5.6.0 also added a GPU compute interface with Vulkan, DX12 and Metal back ends.
- **The constraint to respect:** dynamic triangle meshes are expensive and cannot collide with other meshes or height fields ([Jolt docs](https://jrouwe.github.io/JoltPhysics)). Moving things are therefore always convex hulls or compounds of them; only static terrain chunks are meshes.

### Alternatives considered

| Engine | Language, licence | Draw for this game | Why not first choice |
|---|---|---|---|
| [Jolt](https://github.com/jrouwe/JoltPhysics) 5.7 | C++, MIT | Everything listed above | Needs a C wrapper for Go |
| [PhysX](https://www.cgchannel.com/2025/04/nvidia-open-sources-physxs-gpu-simulation-code) 5.6 | C++, BSD-3, GPU source included | GPU rigid bodies; position-based particles and liquids | GPU path is CUDA (NVIDIA only). Dynamic triangle meshes need an SDF cooked ahead of time and the GPU pipeline ([docs](https://nvidia-omniverse.github.io/PhysX/physx/5.3.1/docs/RigidBodyCollision.html)), which works against runtime cuts |
| [Rapier](https://rapier.rs/docs/) | Rust, Apache-2.0 | Optional cross-platform determinism, snapshots, C bindings | Adds a Rust toolchain to a Go and C++ build for no gain over Jolt here |

### Go integration

- **No mature Go binding exists**, so Overdrive writes one with cgo over an existing C wrapper. The Jolt README lists several: joltc (Amer Koleci), the JoltC in zphysics, and JoltC from SecondHalfGames ([README](https://github.com/jrouwe/JoltPhysics)).
- **Batch every crossing.** Each cgo call has a fixed overhead, so add a thin C layer of bulk calls: step the world, copy all awake transforms into one buffer, apply forces from one buffer, run a batch of queries. The Dart binding just_jolt does the same, adding its own C layer for batched reads, buffered events and queries into caller buffers ([pub.dev](https://pub.dev/packages/just_jolt)).
- **Threads:** Jolt runs its own job system. The Go side only calls step and the bulk calls from one goroutine locked to an OS thread.

### Who owns what

```
Jolt Physics (CPU job threads)
  rigid bodies: cut pieces, debris, loose terrain chunks, fallen tree tops
  static colliders: terrain chunk meshes, intact pieces
  player character, spell raycasts, blade queries, sensors
        |  ^
        |  |  new bodies, forces, queries   (Go -> Jolt)
        v  |  awake transforms, contacts    (Jolt -> Go)
Overdrive CPU (Go)
  plane clipping and Voronoi fracture
  connectivity graph and support check
  mass properties, spell logic, batched calls to Jolt
        |  ^
        |  |  transforms, cut events, terrain edits             (Go -> GPU)
        v  |  wind and water samples, 1 to 2 frames late        (GPU -> Go)
Overdrive GPU (Vulkan compute)
  terrain SDF edits and chunk meshing, global scene SDF
  wind grid, water, clouds, smoke and fire
  particles, grass, tree skeletons
```

Go sits in the middle: one batched call into Jolt and one readback region from the GPU per frame are the only crossings.

### Coupling each frame

1. CPU to GPU: awake body transforms (rendering, global SDF, water displacement), cut events, terrain edits.
2. GPU to CPU: wind velocity and water height and flow at awake bodies' sample points, read back one or two frames late.
3. Those samples become drag and buoyancy forces, applied to Jolt in one batched call before the next step.

## Spell catalogue

Every spell is a combination of the systems above, so new spells cost design time rather than engine work.

| Spell | Effect | Systems it touches |
|---|---|---|
| Blade | Cuts along the mouse stroke, through several houses | Plane clip (BVH query), terrain slab and island check, temporary water wall, cloud slab, tree skeleton, grass mask, chip particles |
| Fireball | Explodes, shatters and ignites | Voronoi fracture, impulses, terrain crater, wind pressure pulse, fire, particles |
| Raise or lower ground | Pushes terrain up or down over a second | Terrain brush, chunk remesh, wakes bodies resting on top |
| Carve | Digs tunnels and cuts overhangs loose | Terrain subtract, island check, loose chunks |
| Gust | Blows objects, trees, smoke and clouds | Wind grid cone force, drag on bodies, vegetation, clouds |
| Tornado | Lifts and spins debris | Wind vortex, direct lift on bodies, dust volume, particles |
| Black hole | Pulls everything in, tears close pieces apart | Radial force with a cap on bodies woken, air sink, water drain, tidal plane cuts, accretion particles, lensing |
| Water lift and throw | Pulls a blob out of the lake and throws it | Heightfield to particles, position-based fluid, splash back into the heightfield |
| Part the water | Holds the lake open | Long-held wall in the shallow-water solver |
| Whirlpool | Spins water and drags floating objects | Rotation injected into the water, drag on bodies |
| Freeze | Turns water into cuttable ice | Water cells to convex ice slabs |
| Telekinesis | Grabs and throws a piece or a whole chunk | Spring constraint in Jolt |
| Mend | Reassembles what was broken | Pieces return to their ancestor pose, links restored |
| Ignite | Sets material alight | Fire on pieces, spread along links and downwind |
| Gravity zone | Flips or cancels gravity in an area | Per-body gravity factor in the zone |

## Performance rules and budgets

Cost must follow what spells disturb, never the size of the village. Every system gets a fixed budget and a defined way to degrade when it is exceeded.

**Rules**

1. **Asleep by default.** Intact pieces are static or sleeping; only disturbed regions simulate.
2. **Fixed-size fields.** Wind, global SDF and fine water grids follow the player at a fixed resolution.
3. **Queues, not spikes.** Big events (a cut through three houses, a large crater) spread their clips and remeshes over several frames, nearest first.
4. **Batch every boundary.** One bulk call per frame across Go and C, one readback region per frame from the GPU.
5. **One stress scene from day one:** a blade through three houses, a fireball and a tornado at the same time. Every milestone is measured on it.

**Starting budgets** (targets to measure against, not promises)

| Item | Start budget | When exceeded |
|---|---|---|
| Dynamic rigid bodies | 2,000 | Oldest small fragments fade out |
| Pieces clipped per frame | 100 | Rest queued, nearest first |
| Terrain chunks remeshed per frame | 4 | Rest queued, nearest first |
| Particles | 256,000 | Oldest dust removed first |
| Water particles | 32,000 to 64,000 | Merge back into the heightfield sooner |
| Vertices per piece | 64 | Hull simplified |
| Wind grid | 64 x 32 x 64 at 1 m, plus a 4 m village level | Fixed |
| Cloud grid | 128 x 32 x 128 | Fixed |
| Global scene SDF | 4 levels of 64 x 64 x 64 | Fixed |
| Frame at 60 fps | 16.6 ms: physics up to 4 ms on worker threads, GPU fields up to 4 ms | Lower field resolution first |

## Build order

Build the hard-object pipeline first, because every other system couples to rigid bodies. Each milestone ends with a check on the stress scene.

1. **Jolt in Go:** cgo over a C wrapper, plus the bulk C layer. Done when 2,000 boxes fall and settle at 60 fps.
2. **Convex pieces and the plane clipper:** clip, cap faces, mass properties, solid materials. Done when a mouse stroke cuts a stack of boxes and the halves fall correctly.
3. **Houses and the connectivity graph:** a kit-of-parts house generator, links built at load, the support check. Done when a cut through a wall drops exactly the unsupported part.
4. **Blade across houses:** BVH query, finite blade quad, clip queue. Done when one stroke cuts three houses within budget.
5. **Explosions and particles:** Voronoi fracture as plane cuts, the debris budget, the GPU particle system with chips and dust.
6. **Terrain:** sparse SDF bricks, brushes, re-distancing, Dual Contouring chunks with static mesh colliders, ground splitting and loose chunks.
7. **Global scene SDF and wind:** particle collision, wind obstacles, then the gust, tornado and black hole spells, then grass.
8. **Trees:** XPBD skeletons, wind response, cutting.
9. **Water:** shallow-water solver on the terrain bed, buoyancy coupling, water particles, the SDF surface, then the temporary split wall.
10. **Clouds, smoke and fire.**
11. **Showcase spells:** mend, freeze, telekinesis, ignite, gravity zone.

## Open questions and risks

Six design decisions are still open. The largest technical risk is CPU time for clipping and hull creation in a cut through several houses, so milestone 4 measures it first.

**Open questions**

- Partial crossings: when the blade ends inside a piece, cut it fully or leave it whole?
- Mend after debris faded: rebuild missing pieces from the ancestor geometry, or only move surviving pieces back?
- Water surface: true SDF union of particles and heightfield, or cheaper screen-space fluid rendering?
- Terrain meshing: Dual Contouring (sharp cuts, harder to make robust) or Surface Nets (simpler, rounder edges)?
- Terrain voxel size: 0.25 m everywhere near the village, or finer where most cutting happens?
- Multiplayer: out of scope? Jolt is deterministic, but cuts, GPU fields and readbacks would all need to be too.

**Risks and fallbacks**

- **Clipping and hull creation spikes:** queue them across frames and simplify hulls above 64 vertices.
- **Terrain collider rebuild hitches:** build chunk meshes on a worker thread and swap them in; shrink chunks if still too slow.
- **cgo overhead and garbage collection:** keep large buffers in C memory and cross the boundary once per frame.
- **Readback lag on fast objects:** keep a coarse CPU copy of the wind and water fields for immediate sampling.
- **Debris growth:** enforce the body cap strictly and turn small fragments into particles early.

## Sources

- [Jolt Physics README](https://github.com/jrouwe/JoltPhysics): features, shapes, bindings and C wrappers
- [Jolt Physics documentation](https://jrouwe.github.io/JoltPhysics): mesh shape limits, islands and sleeping, mutable compounds
- [Jolt Physics release notes](https://raw.githubusercontent.com/jrouwe/JoltPhysics/master/Docs/ReleaseNotes.md): v5.6.0 and v5.7.0 changes
- [PhysX 5.3.1 rigid body collision](https://nvidia-omniverse.github.io/PhysX/physx/5.3.1/docs/RigidBodyCollision.html): dynamic triangle meshes need a cooked SDF and the GPU pipeline
- [CG Channel: NVIDIA open-sources PhysX's GPU simulation code](https://www.cgchannel.com/2025/04/nvidia-open-sources-physxs-gpu-simulation-code)
- [Rapier documentation](https://rapier.rs/docs/)
- [just_jolt on pub.dev](https://pub.dev/packages/just_jolt): example of a batched C layer over joltc
