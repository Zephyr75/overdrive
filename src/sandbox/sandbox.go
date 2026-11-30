// Package sandbox is the destruction demo's game script: it shatters every
// destructible mesh at start, then cuts and mends on keys or on a timeline
package sandbox

import (
	"fmt"

	"github.com/go-gl/glfw/v3.3/glfw"
	"github.com/go-gl/mathgl/mgl32"

	"github.com/Zephyr75/overdrive/destruct"
	"github.com/Zephyr75/overdrive/gameobject"
	"github.com/Zephyr75/overdrive/settings"
)

// How far a blade reaches from the camera, in metres
const bladeReach = 60

// What a spell does
type Spell int

const (
	// Cuts along a stroke from From to To
	Blade Spell = iota
	// Explodes where the screen point From meets the first piece
	Fireball
	// Flies every piece home
	Mend
)

// Radius of a fireball's blast, in metres
const fireballRadius = 2.2

// One spell, Seconds after the simulation starts when it is scripted
type Event struct {
	Seconds float32
	Spell   Spell
	// Screen points, -1 to 1 with y up
	From, To mgl32.Vec2
	Label    string
}

// Cuts down the three houses of the demo village, blows up the middle one and
// mends them all, for recordings
var DemoTimeline = []Event{
	{Seconds: 1.0, Spell: Blade, From: mgl32.Vec2{-0.95, 0.5}, To: mgl32.Vec2{0.95, -0.12}, Label: "blade: one stroke through three houses"},
	{Seconds: 5.0, Spell: Blade, From: mgl32.Vec2{-0.9, -0.02}, To: mgl32.Vec2{-0.15, -0.02}, Label: "blade: across the left house"},
	{Seconds: 8.5, Spell: Fireball, From: mgl32.Vec2{-0.12, -0.02}, Label: "fireball: the middle house"},
	{Seconds: 12.5, Spell: Mend, Label: "mend"},
}

// The demo's state, which the HUD reads
type Village struct {
	Structures []*destruct.Structure
	// Played instead of the keys when set
	Timeline []Event
	// The last thing that happened, for the HUD
	Status  string
	elapsed float32
	next    int
	keys    map[glfw.Key]bool
}

func (village *Village) Start(game *gameobject.Game) {
	village.keys = map[glfw.Key]bool{}
	for _, mesh := range game.Scene().Meshes {
		if !mesh.Destructible {
			continue
		}
		structure, err := destruct.Shatter(game.Scene(), mesh)
		if err != nil {
			fmt.Println("sandbox:", err)
			continue
		}
		for _, warning := range structure.Warnings {
			fmt.Println("sandbox:", warning)
		}
		village.Structures = append(village.Structures, structure)
	}
	village.Status = "ready"
	if len(village.Structures) > 0 {
		village.Status = fmt.Sprintf("%d structures, %d pieces", len(village.Structures), village.pieceCount())
	}
}

func (village *Village) Update(game *gameobject.Game) {
	dt := game.DeltaTime()
	village.elapsed += dt
	if village.Timeline != nil {
		for village.next < len(village.Timeline) && village.elapsed >= village.Timeline[village.next].Seconds {
			village.play(game, village.Timeline[village.next])
			village.next++
		}
	} else {
		village.keyboard(game)
	}
	for _, structure := range village.Structures {
		structure.Update(game.Scene(), dt)
	}
}

// B slices along the screen's middle, from left to right; F throws a fireball
// at the crosshair; M mends
func (village *Village) keyboard(game *gameobject.Game) {
	if village.pressed(game.Window(), glfw.KeyB) {
		village.play(game, Event{Spell: Blade, From: mgl32.Vec2{-0.9, 0.05}, To: mgl32.Vec2{0.9, -0.05}, Label: "blade"})
	}
	if village.pressed(game.Window(), glfw.KeyF) {
		village.play(game, Event{Spell: Fireball, Label: "fireball"})
	}
	if village.pressed(game.Window(), glfw.KeyM) {
		village.play(game, Event{Spell: Mend, Label: "mend"})
	}
}

// Whether the key went down since the last step, rather than is down
func (village *Village) pressed(window *glfw.Window, key glfw.Key) bool {
	down := window != nil && window.GetKey(key) == glfw.Press
	was := village.keys[key]
	village.keys[key] = down
	return down && !was
}

func (village *Village) play(game *gameobject.Game, event Event) {
	window := settings.Current.Window
	aspect := float32(window.Width) / float32(window.Height)
	cam := game.Scene().Camera()
	switch event.Spell {
	case Mend:
		for _, structure := range village.Structures {
			structure.Mend()
		}
		village.Status = event.Label
	case Blade:
		blade := destruct.BladeFromStroke(cam, aspect, event.From, event.To, bladeReach)
		cut := 0
		for _, structure := range village.Structures {
			cut += structure.Cut(game.Scene(), blade)
		}
		village.Status = fmt.Sprintf("%s: %d pieces cut", event.Label, cut)
	case Fireball:
		// The nearest piece of any structure along the aimed ray
		dir := cam.Ray(aspect, event.From)
		nearest := float32(-1)
		for _, structure := range village.Structures {
			if _, t, ok := structure.Raycast(cam.Pos, dir); ok && (nearest < 0 || t < nearest) {
				nearest = t
			}
		}
		if nearest < 0 {
			village.Status = event.Label + ": missed"
			return
		}
		centre := cam.Pos.Add(dir.Mul(nearest))
		hit := 0
		for _, structure := range village.Structures {
			hit += structure.Explode(game.Scene(), centre, fireballRadius)
		}
		village.Status = fmt.Sprintf("%s: %d pieces blown apart", event.Label, hit)
	}
}

// Pieces standing and fallen across every structure
func (village *Village) Counts() (standing, fallen int) {
	for _, structure := range village.Structures {
		s, f := structure.Counts()
		standing += s
		fallen += f
	}
	return standing, fallen
}

func (village *Village) pieceCount() int {
	standing, fallen := village.Counts()
	return standing + fallen
}
