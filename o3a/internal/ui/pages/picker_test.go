package pages

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"o3a/internal/ui"
)

// The selected item of the environment / tenant picker must have fixed, contrasting colours.
// Left to the theme it became "the terminal's default text colour on white", which is light
// on light in a terminal with a dark background and light text.
func TestPickerSelectionHasExplicitContrast(t *testing.T) {
	t.Parallel()
	h := startUI(t, func(app *ui.App) { app.PickEnv() })
	h.waitFor("env prompt", "Environment?", "dev", "prd")
	// check waits for the cell to get the wanted colours: a key press is handled asynchronously.
	check := func(what, text string, selected bool) {
		t.Helper()
		wantFg, wantBg := tcell.ColorWhite, tcell.ColorBlack
		if selected {
			wantFg, wantBg = tcell.ColorBlack, tcell.ColorAqua
		}
		var fg, bg tcell.Color
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			h.app.TV.QueueUpdateDraw(func() {})
			if fg, bg = h.coloursOf(text); fg == wantFg && bg == wantBg {
				return
			}
		}
		t.Errorf("%s (%q): %v on %v, want %v on %v (never the terminal's own default)", what, text, fg, bg, wantFg, wantBg)
	}
	check("selected environment", "dev", true)
	check("other environment", "tst", false)

	h.key(tcell.KeyDown, 0)
	check("environment after moving down", "tst", true)
	check("previously selected environment", "dev", false)

	h.key(tcell.KeyDown, 0) // tst -> act, which has several tenants
	h.key(tcell.KeyEnter, 0)
	h.waitFor("tenant prompt", "Tenant? (act)")
	check("selected tenant", "fxc", true)
	check("other tenant", "mck", false)
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)
}
