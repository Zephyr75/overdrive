package destruct

import (
	"math"
	"testing"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/go-gl/mathgl/mgl64"

	"github.com/Zephyr75/overdrive/convex"
	"github.com/Zephyr75/overdrive/scene"
)

// A flat landing touches with the middle of the bottom face, a corner-first
// one with that corner
func TestImpactPoint(t *testing.T) {
	piece := &Piece{Shape: convex.Box(mgl64.Vec3{-0.5, -0.5, -0.5}, mgl64.Vec3{0.5, 0.5, 0.5}), Mesh: &scene.Mesh{}}
	piece.Mesh.SetScale(mgl32.Vec3{1, 1, 1})
	piece.Mesh.Place(mgl32.Vec3{0, 3, 0}, mgl32.QuatIdent())
	for _, c := range []struct {
		name   string
		change mgl32.Vec3
		want   mgl32.Vec3
	}{
		{"flat landing", mgl32.Vec3{0, 6, 0}, mgl32.Vec3{0, 2.5, 0}},
		{"corner first", mgl32.Vec3{1, 1, 1}, mgl32.Vec3{-0.5, 2.5, -0.5}},
	} {
		if got := impactPoint(piece, c.change); got.Sub(c.want).Len() > 1e-5 {
			t.Errorf("%s: impact at %v, want %v", c.name, got, c.want)
		}
	}
}

// Lifts the left house's plain right wall, downstairs, above open ground beside the village
// and lets it fall from height, returning the house and the wall's ancestor
func dropWall(t *testing.T, height float32) (*scene.Scene, *Structure, int) {
	t.Helper()
	level, structures := shatteredVillage(t)
	house := structures[0]
	var wall *Piece
	for _, id := range sortedIDs(house.Pieces) {
		lo, hi := house.Pieces[id].Shape.Bounds()
		// The one plaster piece that is the whole right wall of the ground floor
		if house.Pieces[id].Material.Name == "plaster" && lo[0] > 2.2 && lo[1] < 0.5 && hi[1]-lo[1] > 2 {
			wall = house.Pieces[id]
		}
	}
	if wall == nil {
		t.Fatal("no single-piece right wall in the house")
	}
	house.Graph.RemovePiece(wall.ID)
	house.bodies.remove(wall.ID)
	wall.detached = true
	// Six metres out of the house, clear of everything, and lifted
	wall.Mesh.Place(wall.Mesh.Position.Add(mgl32.Vec3{-6, height, 0}), wall.Mesh.Rotation)
	house.launch(wall, mgl32.Vec3{}, mgl32.Vec3{})
	for range 240 {
		house.Update(level, 1.0/120)
	}
	return level, house, wall.Ancestor
}

func fragmentsOf(house *Structure, ancestor int) (count int, volume float64) {
	for _, piece := range house.Pieces {
		if piece.Ancestor == ancestor {
			count++
			volume += piece.Volume
		}
	}
	return count, volume
}

// Dropped from 3 m the wall lands at about 7.7 m/s, past plaster's 4 m/s, and
// breaks into fragments that keep its whole volume
func TestHardLandingBreaks(t *testing.T) {
	_, house, ancestor := dropWall(t, 3)
	count, volume := fragmentsOf(house, ancestor)
	want := house.original[ancestor].Volume
	t.Logf("%s: the wall broke into %d", house.Physics(), count)
	if count < 2 {
		t.Error("a 3 m fall did not break the wall")
	}
	if math.Abs(volume-want) > 1e-6*want {
		t.Errorf("fragments hold %v m³, the wall held %v", volume, want)
	}
}

// From 0.5 m it lands at about 3.1 m/s, under plaster's 4 m/s, and stays whole.
// The one-step velocity change there reaches 4.1 m/s on Jolt, which is why the
// break is judged on the speed it hit at rather than on that change
func TestSoftLandingHolds(t *testing.T) {
	_, house, ancestor := dropWall(t, 0.5)
	if count, _ := fragmentsOf(house, ancestor); count != 1 {
		t.Errorf("a 0.5 m fall broke the wall into %d", count)
	}
}
