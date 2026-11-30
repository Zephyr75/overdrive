# Destruction: how it works

> **Scope** the destruction sandbox added on 2026-11-30 (steps 1, 2, 4, 5, 7 and 8 of `DEMO_PLAN.md`, partly), walked through package by package with the code inline: the convex geometry, splitting a Blender mesh into pieces, the blade, the fireball, breaking on impact, mend, the bodies that move pieces, Jolt, and the demo.
> **Not here** the plan and its reasons, which are in `DEMO_PLAN.md`; the renderer, which is unchanged apart from the scene edits in §9.

## The idea

A house is one mesh in the scene file marked `destructible = true`. At load, every **loose part** of that mesh (a set of triangles joined by shared vertices) becomes a **piece**: a convex polyhedron for the maths and a `scene.Mesh` of its own for the drawing. Pieces whose faces touch are **linked**, and the pieces touching the ground are **anchored**.

A spell changes the pieces and then asks one question: *which pieces does no chain of links join to an anchor?* Those lose their support. They are taken out of the graph and handed to the physics as dynamic bodies.

```
House.obj ──► loose parts ──► convex hulls ──► graph of touching pieces
                                                   │
      blade: plane clip ──┐                        │
   fireball: Voronoi ─────┼──► replace pieces ──► relink ──► flood-fill from anchors
                          │                                     │
                          │          unsupported islands ◄──────┘
                          │                  │
                          └──── bodies (Jolt or placeholder) move them, meshes follow
        mend: every piece flies back to its ancestor's pose, originals restored
```

Three packages, each depending only on the ones below it:

| package | what it holds | graphics? | tests |
| --- | --- | --- | --- |
| `convex/` | polyhedra, plane split, mass properties, hull, loose parts, contact area, support graph, fracture | none | 15, pure maths |
| `destruct/` | pieces, `Shatter`, `Cut`, `Explode`, impact breaking, `Mend`, `Update`, the `bodies` interface | `scene.Mesh` only | 7, on the real house, headless |
| `sandbox/` | the game script: keys, the `-demo` timeline, which spell hits what | none | none |

`jolt/` sits beside them, built only with `-tags jolt` (§8).

---

## 1. Convex pieces and the plane cut (`convex/clip.go`)

Every hard object is convex, so a plane cut always gives two convex halves, and every half can be cut again. A `Polyhedron` is vertices plus polygon faces, counter-clockwise seen from outside. Everything is `float64`: a piece is cut again and again, and each cut inherits the last one's rounding.

`Split` classifies the vertices by signed distance, snapping anything within `Epsilon` (1e-6) to exactly 0. The snap matters: a vertex on the plane must count as on it for *every* face that shares it, or two faces disagree and the result has a crack.

```go
d := plane.Distance(v)
if math.Abs(d) < Epsilon {
	d = 0
}
```

Each face is then clipped Sutherland-Hodgman style: walk its edges, keep the vertices on this side, and insert a point where an edge crosses. The crossing is computed **once per edge**, from the lower vertex index, and cached. That way both halves and both faces sharing the edge get bit-identical coordinates:

```go
key := [2]int{min(a, b), max(a, b)}
if p, seen := crossings[key]; seen {
	return p
}
lo, hi := key[0], key[1]
t := distances[lo] / (distances[lo] - distances[hi])
```

The points on the plane form the **cap**: sorted by angle about their centre in the plane, wound to face out of each half, and marked `Cap: true` so they render with the inside material. A plane that misses or only grazes the piece (along a face, through a corner) returns `ok = false`. `Clip` (in `fracture.go`) is the same thing but always answers, keeping all, part or none of the piece, which is what intersecting many half-spaces needs.

**Mass properties** (`mass.go`) are exact. Each face is fanned into triangles, and each triangle and the origin form a signed tetrahedron, whose signs cancel outside the solid. The inertia sums each tetrahedron's covariance (Blow and Binstock) and moves it to the centroid. The test checks a 2 × 4 × 6 box away from the origin against the textbook `V(b² + c²)/12`.

**What the tests pin down** (`convex_test.go`):
- 60 random cuts conserve the total volume and the combined centre of mass to 1e-9, and every piece stays convex.
- Breaking the clipper on purpose (halving `t` above) fails two of them, so they really do exercise it.

## 2. Hulls, loose parts and support (`hull.go`, `parts.go`, `contact.go`, `support.go`)

**`Hull`** is incremental: start from a tetrahedron, then add each outside point by deleting the faces it sees and fanning new ones from the horizon. Quadratic, fine for a piece's few dozen corners. Coplanar triangles are merged into one polygon, and points that lie on an edge are dropped, so a cube with extra points on its faces still comes out as 6 quads and 8 corners.

**`LooseParts`** is a union-find over **vertex indices**, not positions. Two cubes whose corners coincide stay two parts, which is what lets an artist stack pieces in Blender as separate loose parts of one object (Shift+D in Edit Mode).

**`ContactArea`** is how much two pieces touch. Two faces touch when they are on one plane, facing each other, within `gap` (2 mm, `destruct.contactGap`, to absorb Blender snapping). The area is the overlap of the two polygons, measured by clipping one by the other in 2D. Touching along an edge or at a corner gives zero area. That matters at a cut: the halves of two neighbouring pieces still meet along the cut line, but over no area, so they are not linked.

**`Graph`** holds the links by piece id. `Replace(old, halves, …)` relinks each half to whichever of the old piece's neighbours it still touches, and **never to its sibling**: the blade went between them. `Supported(anchored)` is a breadth-first flood-fill from the anchors; everything it does not reach falls. `Islands` groups what falls into connected sets.

## 3. From a Blender mesh to pieces (`destruct/structure.go`)

`split` (no GPU) does the work, and `Shatter` adds the meshes and the bodies on top:

1. Triangles by OBJ position index, each with its face group, then `LooseParts`.
2. Per part, the hull is the piece's shape. Its material is the face group most of its triangles came from.
3. **Two checks per part, both reported as warnings at load:**
   - the part's own signed volume is ≤ 0: `has inward faces or a hole … recalculate its normals in Blender`.
   - the hull is more than 5% bigger than the part: `is not convex … split it in Blender`.
4. `Connect` links the pieces. A piece is anchored when its lowest point is within `contactGap` of the mesh's lowest point, which is the ground the house stands on. Any piece the flood-fill does not reach at load gets `is held up by nothing and will fall`.

The first check exists because it fired on a real bug: the generator's roof prisms were wound inside out, and the convexity check alone had reported them as "not convex", which was the wrong advice.

Each piece's **mesh** (`destruct/mesh.go`) has its vertices about the piece's centroid and stands where that centroid is. Moving a piece is therefore `Mesh.Place`, the same model-matrix-only move the rest of the engine uses. The shape never leaves the **ancestor's frame**: a piece cut five times still stores its corners where they were in the original house. That one rule makes three things consistent:
- the box-projected UVs line up across a cut;
- the inside material is continuous;
- mend knows exactly where home is.

A piece under 2 litres (`minShadowVolume`) casts no shadow, the agreed threshold, so falling chips do not spend the dynamic atlas's re-bake budget.

Faces go in two groups, the artist's faces in the piece's material and the caps in its inside colour (`insideOf`: brick behind plaster, paler wood, lighter stone). That is a stand-in for the solid textures the plan calls for, which need a shader of their own.

## 4. The blade (`destruct/blade.go`)

A stroke between two screen points becomes a `Blade`: the camera position and the two rays through the stroke's ends (`Camera.Ray`, using the same vertical FOV the projection uses). The blade is the **wedge** between those rays out to `Reach`, not the whole plane, so a house behind the stroke's end is not cut.

For every piece:

1. **The plane is moved into the piece's ancestor frame** through its mesh as it stands now, so a piece lying on the ground at an angle is cut where the blade actually crosses it. The point goes through `ToLocal`. The normal goes through the inverse transpose, which for `T·R·S` is `S·Rᵀ`: the scale itself, not its inverse.
2. `Split`. If it misses, skip.
3. **Coverage**: the cap polygon, taken back to the world, must overlap the wedge triangle in the blade's plane. If it does at all, the piece is cut across its whole width (the agreed rule for a stroke ending inside a piece).
4. `replace` swaps the piece for its halves in the scene, the graph and the bodies. A piece that was already loose has halves that fly on at its velocity, pushed apart along the blade normal (`separationSpeed`, 0.6 m/s).

Then `settle` flood-fills and detaches every unsupported island. Each freed piece starts at **`bladePush` (2.5 m/s) along the stroke**.

Why the push: without it, a level cut leaves the top of a wall resting on its own lower half. The graph calls it unsupported, but physically it is held up, and with Jolt's friction of 0.6 nothing slides below about 31°. That is correct physics, not a bug; the first recording showed 79 pieces "fallen" and 3 moving. A screen-space stroke through three houses cannot be steeper than about 22°, so the spell throws what it frees.

## 5. The fireball (`convex/fracture.go`, `destruct/fireball.go`)

**`Fracture(seeds)`** gives each seed its Voronoi cell: the part of the piece closer to that seed than to any other. Each cell is the piece `Clip`ped by the bisector plane between its seed and every other seed:

```go
bisector := PlaneThrough(seed.Add(other).Mul(0.5), other.Sub(seed))
cell, alive = cell.Clip(bisector)
```

So every fragment is convex and comes from the same clipper as a blade. The test checks 13 seeds, one outside the box, give cells that are all convex and sum to the box's volume.

**`Explode(centre, radius)`** handles every piece whose centroid is inside the radius:

- **Seeds:** 2 to 7 of them, more the nearer the piece is to the blast, each pulled up to a quarter of the way toward the centre, so the side facing the blast breaks finest. The random generator is seeded by the piece id, so a blast breaks the same piece the same way on every run, and recordings are reproducible.
- **Fragments** go through `replace`, then become dynamic at the piece's velocity plus `blastVelocity`: outwards at up to 14 m/s, falling to 0 at the radius, plus a 4 m/s lift and a per-fragment spin. The first values, 9 and 2.5, left a blast crumbling in place, because fragments born packed together absorb each other's push.
- **Where it bursts:** the sandbox detonates the fireball 1 m past the surface its ray hits (`fireballDepth`), with a 3.5 m radius. A blast centred on the front face pushes half its fragments into the ground and the rubble behind; one inside the target throws it outwards.
- **Small pieces:** anything under 2 litres is thrown whole rather than broken.

`settle` then drops what the blast's holes left unsupported. The sandbox aims with `Structure.Raycast`: a ray against every piece's world-space hull, the nearest hit across all structures.

## 6. Breaking on impact (`destruct/impact.go`)

Houses are modelled with as few pieces as convexity allows: a plain wall is one box, a wall with an opening the 3 or 4 boxes around it, the foundation and each floor one slab and the roof two prisms. The scene is a city of fourteen houses of two to five storeys along two streets (741 pieces; a two-storey house is 38), so what a spell frees falls far enough to break. Its `configs/city.toml` widens the sun's shadow box (`sunHalfExtent` 55 m, `farPlane` 150 m): the box is centred on the camera, and the default 10 m box would leave most of the city unshadowed. The detail comes at runtime: a loose piece that **runs into something faster than its material's break speed** shatters, from the point that hit.

**The break speed** is per material name, in m/s, in the scene file, so it belongs to the assets:

```toml
[breakSpeed]
plaster = 4.0
wood = 6.0
roof = 5.0
stone = 9.0
```

A material missing from the table never breaks. A drop from height h hits at √(2gh), so plaster's 4 m/s is a fall of about 0.8 m.

**Telling an impact.** `Update` already reads every loose piece's pose once a step, in one batch; the velocity now comes with it (three more floats a body in `od_poses`). Each piece remembers its velocity from the last step. `breakOnImpact` then works in two stages:

1. **Is it touching something?** The velocity change in one step, minus what gravity added, is the push something gave it. Above 1 m/s (`contactSign`), a contact has just started.
2. **How hard did it hit?** The speed it was moving *into* that contact, which is the velocity before the step projected on the push:

   ```go
   speed := -before.Dot(change.Normalize())
   ```

   The size of the change itself is no measure, and the first version used it. Measured on a wall dropped onto the ground under Jolt:

   | fall | impact speed | biggest one-step change |
   | --- | --- | --- |
   | 0.5 m | 3.1 m/s | 4.1 m/s: it would have broken plaster |
   | 3.0 m | 7.7 m/s | 5.3 m/s, spread over 3 steps |

   A wall landing on its edge turns part of the stop into a topple, and a bounce adds to the change. The approach speed has neither problem.

**Where it hit** (`impactPoint`) is estimated from the same velocities: the piece's corners furthest out against the push, averaged over everything within 2 cm of the outermost. A flat landing gives the middle of the face it landed on, a corner-first landing that corner. Jolt's exact contact points would need its contact listener, whose callbacks run on Jolt's worker threads and which the placeholder does not have. The estimate needs nothing new.

**The fracture** is the fireball's: Voronoi cells (`Fracture`) from seeds drawn toward the impact point (`seedsToward`, shared with the fireball, which passes a weaker pull). The seeds go up to 60% of the way to the point, against the blast's 25%, so the pieces are small where it hit and large away from it. How many there are follows how hard it hit: 2 just over the break speed, 7 at twice it. The fragments keep the piece's velocity and spin, plus 1 m/s spreading away from the impact point so the break shows.

**Guards:**
- **Cooldown.** A launched piece (blade halves, blast fragments, impact fragments, freshly freed walls) cannot break for 30 steps, a quarter second. Fragments are born touching, and the impact that made them would otherwise break them again.
- **Size.** Pieces under 2 litres never break.
- **Budget.** At most 8 pieces break in one step; the rest of a big collapse breaks on later impacts.

**What the tests pin down** (`impact_test.go`):
- `impactPoint`: the bottom face's centre for a flat landing, the corner for a corner-first one.
- A wall dropped from 3 m breaks, and its fragments hold exactly its volume.
- Dropped from 0.5 m, the case the first version got wrong, it stays whole.

The HUD counts pieces that broke on impact (`Structure.ImpactBreaks`). In the `-demo` timeline, a headless run on Jolt shatters 19 pieces on impact, 13 of them on the ground. Each stroke is aimed by projecting two points of a building's front onto the screen, and steep enough that what it frees slides off; a level stroke frees the top of a house but leaves it resting on its cut.

A sweep of drop heights on Jolt, run while writing this, gave 1 piece up to 3.8 m/s, then 2, 3, 4 and 7 pieces at 4.2, 4.6, 5.8 and 7.9 m/s.

**A test-only trap found on the way:** Jolt has one world per process, so every test that built a village added another one to the same world. A wall dropped in one test landed on the debris of the last, which made the first sweep look random. `resetPhysics` (a no-op for the placeholder) now starts Jolt afresh, and `shatteredVillage` calls it.

## 7. Mend (`destruct/update.go`)

`Shatter` keeps a copy of every piece as loaded. `Mend` removes every body, records where each piece is, and for 1.5 s eases each one (smoothstep) from there to its **home**: its ancestor's pose, `Source.ToWorld(centroid)` with the source's rotation. Home needs no history, because the shape never left the ancestor's frame.

At the end, the cut pieces are hidden and the originals shown again at home with static bodies, and the graph is rebuilt. Fragments of a piece swap back to the one original they came from. That is the agreed "rebuild missing" behaviour: a house always comes back whole, even if some of its debris had gone.

## 8. What moves the pieces (`destruct/bodies*.go`, `jolt/`)

`destruct` talks to physics through one small interface, `bodies`: `addStatic`, `addDynamic`, `addGround`, `remove`, `step`, `pose`, `velocity`, `asleep`, `name`. Two implementations are chosen by build tag, so **the default build links no C++**:

| build | file | what it does |
| --- | --- | --- |
| `go build` | `bodies_simple.go` (`!jolt`) | **placeholder**: loose pieces drop straight down and stop on the ground or the first standing piece under them. No rotation, no sliding, and they pass through each other. Enough to see the support logic work. |
| `go build -tags jolt` | `bodies_jolt.go` + `jolt/` | standing pieces are static Jolt hulls and loose ones dynamic, so they tumble, slide off their cuts and pile up |

The Jolt side has three parts:

- **`build_jolt.sh`** fetches Jolt v5.7.0 and joltc at a pinned commit and builds both as **static** libraries into the git-ignored `src/jolt/lib/` (about 40 s). Static means the binary needs no rpath.
- **`jolt/bridge.c`** is the plan's batched C layer: one call steps the world, and `od_poses` reads any number of poses in one crossing. `Structure.Update` reads every loose piece through it once a frame (`bodies.poses`). Jolt has no scale, so the hull points are scaled into the world before they go in.
- **`jolt_test.go`** is the plan's milestone 1: 2,000 boxes fall and all settle in 240 steps, none through the ground. It logs **9.6 ms per step on this 4-core container**, against the plan's 4 ms budget. Timing is logged rather than asserted, as it depends on the machine; `go test -tags jolt -v ./jolt` prints it on yours.

## 9. What changed outside the new packages

- **`scene.Meshes` is `[]*Mesh`.** A `*Mesh` from `FindMesh` used to point into a slice that an append could move; physics bodies hold such pointers. `AddMesh` appends meshes built in code, uploading geometry only: a piece reuses its source mesh's uploaded material, textures included.
- **Empty face groups get no mesh and no draw** (`Mesh.uploadGeometry`, `Mesh.draw`). `CreateMesh` with no indices falls back to drawing every vertex in the buffer, so an empty group repainted the whole mesh in its own material. Every uncut piece has an empty cap group, so for a while every wall rendered in the brick cap colour. The plaster-turned-green experiment is what found it. Any OBJ with an empty `usemtl` group would have hit it too.
- **`Scene.BreakSpeed`** is the scene file's `[breakSpeed]` table, per material name.
- **`Material.Name`** is the MTL `newmtl` name; **`MeshToml.Destructible`** is the `destructible` key; **`Camera.Ray`** is the screen-to-world ray.
- **`-record DIR -frames N`** writes frames 0 to N−1 as PNGs on the same fixed 1/60 s clock `-screenshot` uses, so a run becomes a video:

  ```sh
  ffmpeg -framerate 60 -i DIR/frame_%04d.png -c:v libx264 -pix_fmt yuv420p demo.mp4
  ```

Pinball renders **pixel-identical** to before all of these, checked by diffing `-screenshot` at frame 90.

## 10. Running it

```sh
cd src
go run . -config city.toml -scene village/village.toml          # placeholder physics; B blade, F fireball, M mend
./build_jolt.sh && go run -tags jolt . -config city.toml -scene village/village.toml -demo   # the scripted demo on Jolt
go test ./convex ./destruct                   # 22 tests, no GPU
go test -tags jolt -v ./jolt ./destruct       # the same on Jolt, plus the 2,000-box timing
```

`assets/village/make_village.py` regenerates the village. It stands in for a Blender export, in the exact format agreed for houses: one OBJ per house, every piece a convex loose part, materials named `wood`, `stone`, `plaster` (and `roof`, which only tints its caps paler).

## Limits worth knowing

- **One draw and one `DrawUniforms` per piece per pass**, as before. 297 pieces is far from the 2 MiB arena, but the plan's 2,000-body cap is not: step 3 of the plan (batched draws) is still open.
- **Hidden meshes are never destroyed.** Every cut adds meshes, and the old ones are only hidden. Fine for a demo session; the mesh handle reuse item in the plan is still open.
- **Interaction is keys only.** The blade is a fixed stroke across the screen (B) and the fireball goes at the crosshair (F). Mouse-drawn strokes and the hotbar are step 5's remaining work.
- **Gust and telekinesis are not written yet.**
