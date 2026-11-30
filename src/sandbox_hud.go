package main

import (
	"fmt"

	"github.com/Zephyr75/gutter/ui"

	"github.com/Zephyr75/overdrive/core"
	"github.com/Zephyr75/overdrive/sandbox"
)

// The destruction sandbox's overlay: what happened last and how much is still
// standing top-left, the keys bottom-left, the middle left to the scene
func sandboxHUD(village *sandbox.Village, scripted bool) func(app core.App) ui.UIElement {
	return func(app core.App) ui.UIElement {
		standing, fallen := village.Counts()
		physics := "no structures"
		if len(village.Structures) > 0 {
			physics = village.Structures[0].Physics()
		}
		keys := "B   blade across the screen\nF   fireball at the crosshair\nM   mend\nWASD and mouse   move"
		if scripted {
			keys = "Scripted demo (-demo)\nblade, blade, blade, fireball, mend"
		}
		return ui.Column{
			Properties: ui.Properties{Padding: ui.SpacingEqual(ui.ScalePixel, 24)},
			Style:      ui.Style{Color: clear},
			Children: []ui.UIElement{
				row(16, panel(30, text(fmt.Sprintf("DESTRUCTION SANDBOX\n%s\n%d standing   %d fallen   %d broke on impact   %s",
					village.Status, standing, fallen, village.ImpactBreaks(), physics), 16, white)), space(70)),
				ui.Container{Properties: rel(100, 70), Style: ui.Style{Color: clear}},
				row(14, panel(30, text(keys, 16, muted)), space(70)),
			},
		}
	}
}
