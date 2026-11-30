package destruct

import (
	"testing"

	"github.com/go-gl/mathgl/mgl64"

	"github.com/Zephyr75/overdrive/convex"
	"github.com/Zephyr75/overdrive/paths"
	"github.com/Zephyr75/overdrive/scene"
)

// The demo village's first house, parsed with no GPU
func villageHouse(t *testing.T) *Structure {
	t.Helper()
	level, err := scene.LoadScene(paths.Asset("village/village.toml"))
	if err != nil {
		t.Fatal(err)
	}
	house := level.FindMesh("House1")
	if house == nil || !house.Destructible {
		t.Fatal("no destructible House1 in the village")
	}
	structure, err := split(house)
	if err != nil {
		t.Fatal(err)
	}
	return structure
}

// Every loose part becomes a piece, none is reported non-convex or unsupported,
// and the whole house stands as loaded
func TestVillageHouseSplits(t *testing.T) {
	structure := villageHouse(t)
	// The foundation, 3 + 4 + 4 + 1 wall pieces downstairs (door, window, window,
	// plain), 4 + 4 + 1 + 1 upstairs, the two floor slabs, 2 roof halves, a
	// 5-piece table and a 6-piece chair
	if got := len(structure.Pieces); got != 38 {
		t.Errorf("%d pieces, want 38", got)
	}
	for _, warning := range structure.Warnings {
		t.Error(warning)
	}
	standing := structure.Graph.Supported(structure.anchored)
	if len(standing) != len(structure.Pieces) {
		t.Errorf("%d of %d pieces stand at load", len(standing), len(structure.Pieces))
	}
	for id, piece := range structure.Pieces {
		if piece.Volume <= 0 || !piece.Shape.IsConvex(1e-6) {
			t.Errorf("piece %d: volume %v, convex %v", id, piece.Volume, piece.Shape.IsConvex(1e-6))
		}
	}
}

// A level cut through every wall at 1.5 m drops the walls' upper halves, the
// ceiling and the roof, and leaves the foundation, the lower walls and the
// furniture, which stands below the cut, standing
func TestLevelCutDropsTheUpperHouse(t *testing.T) {
	structure := villageHouse(t)
	plane := convex.PlaneThrough(mgl64.Vec3{0, 1.5, 0}, mgl64.Vec3{0, 1, 0})
	cut := 0
	for _, id := range sortedIDs(structure.Pieces) {
		piece := structure.Pieces[id]
		below, above, ok := piece.Shape.Split(plane)
		if !ok {
			continue
		}
		cut++
		halves := map[int]*convex.Polyhedron{}
		for _, shape := range []convex.Polyhedron{below, above} {
			props := shape.MassProperties()
			half := &Piece{ID: structure.nextID, Shape: shape, Centroid: props.Centroid, Volume: props.Volume}
			structure.nextID++
			structure.Pieces[half.ID] = half
			halves[half.ID] = &half.Shape
		}
		delete(structure.Pieces, id)
		structure.Graph.Replace(id, halves, structure.shapes(), contactGap, minContactArea)
	}
	// The wall panels of the middle row cross 1.5 m, and the chair's back
	if cut == 0 {
		t.Fatal("the cut crossed nothing")
	}
	standing := structure.Graph.Supported(structure.anchored)
	for id, piece := range structure.Pieces {
		lo, hi := piece.Shape.Bounds()
		above := lo[1] >= 1.5-1e-9
		below := hi[1] <= 1.5+1e-9
		switch {
		case above && standing[id]:
			t.Errorf("piece %d above the cut (y %.2f to %.2f) still stands", id, lo[1], hi[1])
		case below && !standing[id]:
			t.Errorf("piece %d below the cut (y %.2f to %.2f) fell", id, lo[1], hi[1])
		}
	}
}
