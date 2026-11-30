# Demo plan: destructible magic sandbox

2026-11-30 · Antoine · condensed from the [plan doc](https://claude.ai/artifact/TAiZUXWG2zXBovgkb23NpE), which keeps the full version

## The demo

A short village street, three to five houses with interiors, and a handful of spells that destroy it live. Nothing is pre-fractured or baked: every cut and every fragment is computed when the spell lands. The showpiece is one blade stroke through several houses, the unsupported parts falling, then a mend spell putting it all back.

- **Target:** desktop GPU, 60 fps, cost scaling with what a spell disturbed rather than with the size of the village.
- **Representation:** every hard object is a kit of convex triangle meshes, and every cut is a plane clip. A convex shape cut by a plane always gives two convex shapes, which physics engines collide fastest.
- **Ground:** the existing static terrain mesh. It is not cut in the demo.

## Spells

| Spell | Effect | Built from |
| --- | --- | --- |
| Blade | Cuts along the mouse stroke, through several houses | BVH query, plane clip, connectivity check, chip particles |
| Fireball | Shatters pieces near the impact and throws the rest | Voronoi fracture as plane cuts, impulses falling off with distance, dust and sparks |
| Telekinesis | Grabs a piece or a fallen chunk and throws it | Spring constraint in Jolt |
| Gust | Blows loose pieces in a cone | A force on the bodies inside the cone (no wind simulation) |
| Mend | Reassembles what was broken | Pieces return to their ancestor's pose, links restored |
| Ignite (stretch) | Sets a house alight until it collapses | Fire spreading along the connectivity graph, burnt links losing strength, ember particles and a few point lights |

## How it works

**Pieces.** Each piece stores its convex polyhedron in local space, its transform, its material and the id of its original object (its ancestor), whose local frame it keeps. Volume, centre of mass and inertia come exactly from the mesh by summing tetrahedra. A cut that would leave a sliver below a volume threshold is rejected. Repeated cuts are kept clean by welding near-duplicate vertices and capping a piece at about 64 vertices.

**Cut faces.** Surfaces are shaded with solid textures, functions of the 3D position in the ancestor's frame, so any cut shows a consistent inside with no UV unwrapping: rings and grain for wood, plaster-brick-plaster layers for walls, 3D noise for stone. Outer faces use triplanar mapping in object space.

**The blade.** The mouse stroke defines a plane through the camera, and the blade is a finite quad on it. A BVH query returns every piece the quad crosses; each is clipped and replaced by two bodies that inherit the parent's velocity at their new centre of mass, plus a small separation impulse. A stroke through three houses touches roughly 100 to 300 pieces. Clips past the per-frame budget are queued, nearest first.

**What falls.** At load, pieces whose faces touch are linked, each link storing its contact area, and pieces touching the ground are anchored. After a cut, each link goes to whichever new piece still holds that contact, then a flood-fill from the anchors finds what is still supported. Everything unreached becomes dynamic. A connected set that falls together is one compound body until something breaks it further, which keeps the body count low.

**Debris.** Fragments below a size threshold become particles instead of bodies. Bodies at rest sleep. Past the cap on dynamic bodies, the oldest small fragments fade out first.

**Mend.** Every piece knows its ancestor's pose, so mending moves each piece back over a second or two and restores the links. It needs no stored history.

## Physics: Jolt

Jolt Physics handles every rigid body, called from Go through cgo over an existing C wrapper (joltc, zphysics' JoltC or SecondHalfGames' JoltC). It has convex hulls and compounds for cut pieces and islands, and islands at rest sleep, so intact houses cost nearly nothing. Dynamic triangle meshes are expensive in Jolt, so anything that moves is a convex hull or a compound of them.

Every crossing is batched: a thin C layer steps the world, copies all awake transforms into one buffer, applies forces from one buffer and runs a batch of queries. All Jolt calls come from one goroutine locked to an OS thread.

Jolt replaces the Verlet world in `src/physics/`, including the pinball colliders, so `gameobject` scripts need a new way to reach bodies.

## Engine work this needs

Found by reading the current code; each one breaks before the demo does.

- **Draw batching.** Every mesh is one draw with its own `DrawUniforms` upload (120 bytes) in every pass that draws it, shadow tiles included. A few thousand bodies overflow the 2 MiB per-frame arena (`arenaSize`, `vulkan/backend.go`), which panics by design. `DrawCall` already has `Instances` and `Indirect`; the scene layer has to use them.
- **Shadows for debris.** Every movable caster in a light's radius re-bakes that light's dynamic tiles when it moves, under a per-frame budget. A collapsing house re-bakes every nearby tile each frame, and lights that miss the budget show stale shadows. Small fragments probably should not cast at all.
- **Mesh handle reuse.** `CreateMesh` is cheap enough to call per cut (one VMA allocation, no submit), but handles are only appended, so a long session needs slots to be reused.
- **First unit tests.** The clipper, the mass properties and the connectivity flood-fill are pure CPU code with no GPU. They should get tests before the blade is called done.

## Build order

Each step ends with a measurement on one stress scene: a blade through three houses and a fireball at once.

1. **Jolt in Go.** cgo over a C wrapper, plus the batched C layer. Done when 2,000 boxes fall and settle at 60 fps.
2. **Plane clipper.** Clip, cap faces, mass properties, solid materials, with unit tests. Done when a mouse stroke cuts a stack of boxes and the halves fall correctly.
3. **Draw batching and debris shadows.** Instanced or indirect draws for pieces, and a shadow policy for small fragments. Done when 2,000 pieces draw at 60 fps without growing the arena.
4. **Houses and support.** A kit-of-parts house, links built at load, the flood-fill. Done when a cut through a wall drops exactly the unsupported part.
5. **Blade across houses.** BVH query, finite blade quad, clip queue. Done when one stroke cuts three houses within budget.
6. **Particles.** One GPU particle system for chips, dust and sparks, colliding with the ground mesh's height only.
7. **Fireball, telekinesis, gust.**
8. **Mend**, then **ignite** if time allows.

## Starting budgets

| Item | Budget | When exceeded |
| --- | --- | --- |
| Dynamic rigid bodies | 2,000 | Oldest small fragments fade out |
| Pieces clipped per frame | 100 | Rest queued, nearest first |
| Vertices per piece | 64 | Hull simplified |
| Particles | 64,000 | Oldest dust removed first |
| Physics per frame | 4 ms on Jolt's worker threads | Smaller fracture counts |

## Open questions

- Houses generated at load, or authored in Blender as separate pieces through the existing exporter?
- When the blade ends inside a piece, cut it fully or leave it whole?
- Mend after debris has faded: rebuild missing pieces from the ancestor, or only move the survivors back?

## To do later

The full plan doc covers each of these; none is needed for the demo.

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
