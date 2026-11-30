package destruct

import (
	"math"
	"testing"

	"github.com/go-gl/glfw/v3.3/glfw"
	"github.com/go-gl/mathgl/mgl32"

	"github.com/Zephyr75/overdrive/paths"
	"github.com/Zephyr75/overdrive/renderer"
	"github.com/Zephyr75/overdrive/scene"
	"github.com/Zephyr75/overdrive/settings"
)

// A backend that hands out handles and draws nothing, so a scene loads and
// pieces are added with no GPU
type stubBackend struct{ next uint32 }

func (b *stubBackend) handle() uint32 { b.next++; return b.next }

func (b *stubBackend) Init(*glfw.Window, renderer.Request) error { return nil }
func (b *stubBackend) Shutdown()                                 {}
func (b *stubBackend) Capacities() renderer.Capacities {
	return renderer.Capacities{SampleCounts: 1, BackbufferSamples: 1, Formats: func(renderer.Format) bool { return true }}
}
func (b *stubBackend) BackbufferSize() (int, int) { return 1280, 720 }
func (b *stubBackend) CreateImage(renderer.ImageSpec) renderer.ImageHandle {
	return renderer.ImageHandle(b.handle())
}
func (b *stubBackend) CreateView(renderer.ImageHandle, renderer.ViewSpec) renderer.ViewHandle {
	return renderer.ViewHandle(b.handle())
}
func (b *stubBackend) UpdateImage(renderer.ImageHandle, renderer.ImageData) {}
func (b *stubBackend) CreateBuffer(renderer.BufferSpec) (renderer.BufferHandle, renderer.Address) {
	return renderer.BufferHandle(b.handle()), 0
}
func (b *stubBackend) UpdateBuffer(renderer.BufferHandle, uint64, any) {}
func (b *stubBackend) ReadBuffer(renderer.BufferHandle) []byte         { return nil }
func (b *stubBackend) CreateMesh(renderer.MeshSpec) renderer.MeshHandle {
	return renderer.MeshHandle(b.handle())
}
func (b *stubBackend) CreateSampler(renderer.SamplerSpec) renderer.SamplerHandle {
	return renderer.SamplerHandle(b.handle())
}
func (b *stubBackend) CreatePipeline(renderer.PipelineSpec) (renderer.PipelineHandle, error) {
	return renderer.PipelineHandle(b.handle()), nil
}
func (b *stubBackend) Slot(renderer.Handle) uint32 { return 0 }
func (b *stubBackend) Destroy(renderer.Handle)     {}
func (b *stubBackend) ReloadPipelines() error      { return nil }
func (b *stubBackend) Frame(func(renderer.Frame))  {}

// The demo village loaded on the stub, every house shattered
func shatteredVillage(t *testing.T) (*scene.Scene, []*Structure) {
	t.Helper()
	resetPhysics()
	if err := settings.Load(paths.Config("vulkan.toml")); err != nil {
		t.Fatal(err)
	}
	level, err := scene.NewScene(paths.Asset("village/village.toml"), &stubBackend{})
	if err != nil {
		t.Fatal(err)
	}
	var structures []*Structure
	for _, mesh := range level.Meshes {
		if mesh.Destructible {
			structure, err := Shatter(&level, mesh)
			if err != nil {
				t.Fatal(err)
			}
			structures = append(structures, structure)
		}
	}
	return &level, structures
}

// The demo's first stroke, from the scene's own camera: what it cuts falls,
// moving down and coming to rest above the ground, and mend puts every piece
// back exactly
func TestBladeDropsAndMendRestores(t *testing.T) {
	level, structures := shatteredVillage(t)
	blade := BladeFromStroke(level.Camera(), 1280.0/720, mgl32.Vec2{-0.95, 0.5}, mgl32.Vec2{0.95, -0.12}, 60)
	cut := 0
	for _, s := range structures {
		cut += s.Cut(level, blade)
	}
	if cut == 0 {
		t.Fatal("the stroke cut nothing")
	}
	// Where each detached piece starts, to see it move
	start := map[*Piece]mgl32.Vec3{}
	for _, s := range structures {
		for _, piece := range s.Pieces {
			if piece.detached {
				start[piece] = piece.Mesh.Position
			}
		}
	}
	if len(start) == 0 {
		t.Fatal("nothing fell")
	}
	for range 240 {
		for _, s := range structures {
			s.Update(level, 1.0/60)
		}
	}
	moved, lowest := 0, float32(1e9)
	for piece, from := range start {
		if piece.Mesh.Position.Sub(from).Len() > 0.05 {
			moved++
		}
		lowest = min(lowest, piece.Mesh.Position[1])
	}
	t.Logf("%s: %d pieces cut, %d detached, %d moved, lowest centroid at y %.2f", structures[0].Physics(), cut, len(start), moved, lowest)
	if moved == 0 {
		t.Error("no detached piece moved in 4 s")
	}
	if lowest < -0.1 {
		t.Errorf("a piece fell through the ground to y %.2f", lowest)
	}

	for _, s := range structures {
		s.Mend()
	}
	for range 120 {
		for _, s := range structures {
			s.Update(level, 1.0/60)
		}
	}
	for _, s := range structures {
		if s.Mending() {
			t.Fatal("still mending after 2 s")
		}
		standing, fallen := s.Counts()
		if fallen != 0 || standing != len(s.original) {
			t.Errorf("after mend: %d standing, %d fallen, want %d and 0", standing, fallen, len(s.original))
		}
		for id, piece := range s.Pieces {
			home := s.Source.ToWorld(vec32(piece.Centroid))
			if piece.Mesh.Position.Sub(home).Len() > 1e-4 || !piece.Mesh.Visible() {
				t.Errorf("piece %d not home after mend", id)
			}
		}
	}
}

// A fireball bursting inside a house's front wall breaks the pieces it reaches
// into fragments that keep all their volume, throws them clear, and mend
// rebuilds the house from them
func TestFireballBreaksAndMendRebuilds(t *testing.T) {
	level, structures := shatteredVillage(t)
	// House1, the two-storey house, whatever the rest of the city is
	house := structures[0]
	volume := func() (total float64) {
		for _, piece := range house.Pieces {
			total += piece.Volume
		}
		return total
	}
	before, count := volume(), len(house.Pieces)
	// A metre inside the front wall, at the door's height, where the sandbox
	// bursts a fireball that hits it
	centre := house.Source.ToWorld(mgl32.Vec3{1.0, 1.4, 1.0})
	hit := house.Explode(level, centre, 2.2)
	if hit == 0 {
		t.Fatal("the blast reached nothing")
	}
	if len(house.Pieces) <= count {
		t.Errorf("%d pieces after the blast, %d before: nothing broke", len(house.Pieces), count)
	}
	if after := volume(); math.Abs(after-before) > 1e-6*before {
		t.Errorf("volume %v after the blast, %v before", after, before)
	}
	start := map[*Piece]mgl32.Vec3{}
	for _, piece := range house.Pieces {
		if piece.detached {
			start[piece] = piece.Mesh.Position
		}
	}
	for range 60 {
		house.Update(level, 1.0/60)
	}
	// Thrown at least half a metre in a second, which a fragment pinned in place is not
	flew := 0
	for piece, from := range start {
		if piece.Mesh.Position.Sub(from).Len() > 0.5 {
			flew++
		}
	}
	t.Logf("%s: %d pieces hit, %d pieces now, %d of %d loose ones thrown over half a metre", house.Physics(), hit, len(house.Pieces), flew, len(start))
	if flew < len(start)/4 {
		t.Errorf("only %d of %d loose pieces moved half a metre in a second", flew, len(start))
	}
	house.Mend()
	for range 120 {
		house.Update(level, 1.0/60)
	}
	if standing, fallen := house.Counts(); fallen != 0 || standing != count {
		t.Errorf("after mend: %d standing, %d fallen, want %d and 0", standing, fallen, count)
	}
}
