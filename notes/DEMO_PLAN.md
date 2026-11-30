# Demo plan: destructible magic sandbox

2026-11-30 · Antoine · condensed from the [plan doc](https://claude.ai/artifact/TAiZUXWG2zXBovgkb23NpE), which keeps the full version

## The demo

A sandbox: a short village street, three to five houses with interiors, and five spells that destroy it live. There is no goal or win condition, only the spells. Nothing is pre-fractured or baked: every cut and every fragment is computed when the spell lands. The showpiece is one blade stroke through several houses, the unsupported parts falling, then a mend spell putting it all back.

- **Target:** Linux, desktop GPU, 60 fps, cost scaling with what a spell disturbed rather than with the size of the village.
- **Camera:** the existing free-fly mouse-look camera. No character controller.
- **Controls:** the five spells fill the existing five-slot hotbar. Number keys or the wheel select one, and left mouse casts it: drag for the blade, click for the others.
- **Representation:** every hard object is a kit of convex triangle meshes, and every cut is a plane clip. A convex shape cut by a plane always gives two convex shapes, which physics engines collide fastest.
- **Ground:** the existing static terrain mesh. It is not cut in the demo.

## Spells

| Slot | Spell | Effect | Built from |
| --- | --- | --- | --- |
| 1 | Blade | Cuts along the mouse stroke, through several houses | BVH query, plane clip, connectivity check, chip particles |
| 2 | Fireball | Shatters pieces near the impact and throws the rest | Voronoi fracture as plane cuts, impulses falling off with distance, dust and sparks |
| 3 | Telekinesis | Grabs a piece or a fallen chunk and throws it | Spring constraint in Jolt |
| 4 | Gust | Blows loose pieces in a cone | A force on the bodies inside the cone (no wind simulation) |
| 5 | Mend | Rebuilds what was broken | Every original piece restored at its pose, links restored |

## Houses from Blender

Each house is **one Blender object** whose pieces are its **loose parts**: a wall panel, a beam, a plank or a chair leg is its own disconnected cube (Shift+D in Edit Mode). That keeps both sides simple: one OBJ per house, and no per-piece objects to manage.

- **As few pieces as convexity allows.** A plain wall is one box, a wall with a window the four boxes around the hole, the roof two prisms, and a chair a seat, a back and four legs. The detail comes at runtime: a piece that hits something faster than its material's break speed (`[breakSpeed]` in the scene file, per material name) shatters from where it hit.
- **The material name picks the cut face:** `wood`, `stone` or `plaster`, each with its own solid texture.
- **The exporter changes by one thing:** a `destructible` custom property on the object, written into the TOML entry.
- **The engine does the rest at load:**
  1. Split the OBJ into pieces by connected vertices, grouping by the OBJ's position indices rather than by coordinates, so two cubes whose corners merely coincide stay separate.
  2. Take each piece's convex hull, and log a warning naming the piece when the hull's volume is clearly larger than the mesh's, meaning it was not convex.
  3. Link pieces whose faces touch, storing the contact area, and anchor the pieces touching the ground.

## How it works

**Pieces.** Each piece stores its convex polyhedron in local space, its transform, its material and the id of its original piece (its ancestor), whose local frame it keeps. Volume, centre of mass and inertia come exactly from the mesh by summing tetrahedra. A cut that would leave a sliver below a volume threshold is rejected. Repeated cuts are kept clean by welding near-duplicate vertices and capping a piece at about 64 vertices.

**Cut faces.** Surfaces are shaded with solid textures, functions of the 3D position in the ancestor's frame, so any cut shows a consistent inside with no UV unwrapping: rings and grain for wood, plaster-brick-plaster layers for walls, 3D noise for stone. Outer faces use triplanar mapping in object space.

**The blade.** The mouse stroke defines a plane through the camera, and the blade is a finite quad on it. A BVH query returns every piece the quad touches, and **every piece it touches is cut across its whole width**, even where the stroke ends partway through it. Each is replaced by two bodies that inherit the parent's velocity at their new centre of mass, plus a small separation impulse. A stroke through three houses touches roughly 100 to 300 pieces. Clips past the per-frame budget are queued, nearest first.

**What falls.** After a cut, each link of a cut piece goes to whichever new piece still holds that contact, then a flood-fill from the anchors finds what is still supported. Everything unreached becomes dynamic. A connected set that falls together is one compound body until something breaks it further, which keeps the body count low.

**Debris.** Fragments below a size threshold become particles instead of bodies. Bodies at rest sleep. Past the cap on dynamic bodies, the oldest small fragments fade out first.

**Mend.** Every original piece's geometry and pose are kept from load. Mending moves surviving pieces back over a second or two, **recreates the pieces whose debris faded out** from that original geometry, and restores the links, so a house always comes back whole.

## Physics: Jolt

Jolt Physics handles every rigid body, called from Go through cgo over an existing C wrapper (joltc, zphysics' JoltC or SecondHalfGames' JoltC; picked in step 1). It has convex hulls and compounds for cut pieces and islands, and islands at rest sleep, so intact houses cost nearly nothing. Dynamic triangle meshes are expensive in Jolt, so anything that moves is a convex hull or a compound of them.

Every crossing is batched: a thin C layer steps the world, copies all awake transforms into one buffer, applies forces from one buffer and runs a batch of queries. All Jolt calls come from one goroutine locked to an OS thread.

Jolt **replaces** the Verlet world in `src/physics/`. The pinball scene is ported to it first, as the test that the binding works, and `gameobject` scripts reach bodies through the new layer.

## Engine work this needs

Found by reading the current code; each one breaks before the demo does.

- **Draw batching.** Every mesh is one draw with its own `DrawUniforms` upload (120 bytes) in every pass that draws it, shadow tiles included. A few thousand bodies overflow the 2 MiB per-frame arena (`arenaSize`, `vulkan/backend.go`), which panics by design. `DrawCall` already has `Instances` and `Indirect`; the scene layer has to use them.
- **Shadows only from pieces above a size.** Every movable caster in a light's radius re-bakes that light's dynamic tiles when it moves, under a per-frame budget. Fragments below a size threshold cast no shadow, so the budget goes on falling walls and floors.
- **Mesh handle reuse.** `CreateMesh` is cheap enough to call per cut (one VMA allocation, no submit), but handles are only appended, so a long session needs slots to be reused.
- **First unit tests.** The OBJ splitter, the clipper, the mass properties and the connectivity flood-fill are pure CPU code with no GPU. They should get tests before the blade is called done.

## Build order

From step 4 on, each step ends with a measurement on one stress scene: a blade through three houses and a fireball at once.

1. **Jolt in Go, proven on pinball.** cgo over a C wrapper, plus the batched C layer. The pinball scene runs on Jolt and the Verlet world is deleted. Done when pinball plays as before and 2,000 boxes fall and settle at 60 fps.
2. **Plane clipper.** Clip, cap faces, mass properties, solid materials, with unit tests. Done when a mouse stroke cuts a stack of boxes and the halves fall correctly.
3. **Draw batching and debris shadows.** Instanced or indirect draws for pieces, and the shadow size threshold. Done when 2,000 pieces draw at 60 fps without growing the arena.
4. **Houses and support.** The `destructible` export property, the OBJ splitter, hulls with the convexity warning, links at load, the flood-fill. Done when a cut through a wall of a Blender house drops exactly the unsupported part.
5. **Blade across houses.** BVH query, finite blade quad, clip queue, the hotbar and mouse controls. Done when one stroke cuts three houses within budget.
6. **Particles.** One GPU particle system for chips, dust and sparks, colliding with the ground mesh's height only.
7. **Fireball, telekinesis, gust.**
8. **Mend**, including recreating faded pieces.

## Progress

As of 2026-11-30; `DESTRUCTION.md` walks through the code.

| Step | State |
| --- | --- |
| 1. Jolt in Go, proven on pinball | **Half done.** `build_jolt.sh`, the `jolt` package and its batched `bridge.c` work, behind `-tags jolt`. 2,000 boxes settle, at 9.6 ms a step on a 4-core cloud container. Pinball is **not** ported and the Verlet world is still there. |
| 2. Plane clipper | **Done.** `convex/`: clip, caps, exact mass properties, hulls, with 15 unit tests. Solid materials are a flat inside colour per material name for now. |
| 3. Draw batching and debris shadows | **Debris shadows done** (pieces under 2 litres cast none). Draw batching not started: still one draw per piece per pass. |
| 4. Houses and support | **Done.** The exporter writes a `destructible` custom property as `destructible = true` (`xml_export.py`, **not yet tried in Blender**: there is none in the cloud container). The engine reads `destructible = true`, splits loose parts, hulls them, warns about non-convex parts and inward faces, links and anchors them. `assets/village/make_village.py` writes a test village in the agreed format. |
| 5. Blade across houses | **Done** for keys and a scripted timeline (wedge test, cut across the whole width, support flood-fill, push along the stroke). The clip queue and mouse-drawn strokes in the hotbar are not done. |
| 6. Particles | **Not started.** |
| 7. Fireball, telekinesis, gust | **Fireball done** (Voronoi fracture as plane cuts, radial throw). Telekinesis and gust not started. |
| 8. Mend | **Done**, including rebuilding pieces that were cut or broken. |
| Breaking on impact (added after the plan) | **Done.** Houses are modelled as few big pieces (38 for a two-storey house, where the first version had 99 for one storey), in a test city of fourteen houses of two to five storeys; a loose piece hitting something faster than its material's break speed shatters into Voronoi fragments from the estimated impact point. |

## Starting budgets

| Item | Budget | When exceeded |
| --- | --- | --- |
| Dynamic rigid bodies | 2,000 | Oldest small fragments fade out |
| Pieces clipped per frame | 100 | Rest queued, nearest first |
| Vertices per piece | 64 | Hull simplified |
| Particles | 64,000 | Oldest dust removed first |
| Physics per frame | 4 ms on Jolt's worker threads | Smaller fracture counts |

## To do later

The full plan doc covers each of these; none is needed for the demo.

- **Ignite:** fire spreading along the connectivity graph, burnt links weakening until a house collapses
- **Objectives or a game loop** on top of the sandbox
- **A first-person walker** with a Jolt character controller
- **Windows and macOS builds**
- **Terrain as a sparse SDF**, edited by spells, meshed per chunk, splittable, with loose chunks falling
- **Water:** a shallow-water heightfield plus particle fluid, one raymarched surface, the blade parting a lake, buoyancy
- **A GPU wind grid** that houses block, moving grass, trees, smoke, particles and clouds
- **Raymarched clouds, smoke and fire volumes**
- **Vegetation:** instanced grass that can be mown, trees as XPBD capsule skeletons that can be felled
- **A global scene SDF** for particle collision, wind obstacles, soft shadows and off-screen GI rays
- **Magic effects as analytic SDFs:** shields, portals, blob creatures
- **More spells:** tornado, black hole, raise or carve ground, water lift and throw, whirlpool, freeze, gravity zone
- **Clustered forward lighting**, needed once fire adds many lights past the 64-light cap
- **Multiplayer**, which would need cuts, GPU fields and readbacks to be deterministic
