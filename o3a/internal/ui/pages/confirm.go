package pages

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/ui"
)

// confirmation is the typed-phrase step every modifying page ends with: the user types a
// phrase into an input; only an exact match starts the action.
type confirmation struct {
	Phrase  func() string    // what must be typed (may change, e.g. with the hard-delete toggle)
	Locked  func() bool      // true while the action runs or after it finished: input is ignored
	Nothing string           // completes "Nothing …:" in the refusal, e.g. "deleted", "changed"
	Refused func(msg string) // shows why nothing happened
	Run     func()           // starts the action
}

// attach wires the confirmation to its input field. Whatever was typed, the input is cleared
// and the focus goes back to the page's table; esc there simply leaves the input.
func (c confirmation) attach(app *ui.App, input *tview.InputField, back tview.Primitive) {
	input.SetDoneFunc(func(key tcell.Key) {
		if c.Locked() {
			return
		}
		typed := strings.TrimSpace(input.GetText())
		input.SetText("")
		app.TV.SetFocus(back)
		if key != tcell.KeyEnter {
			return
		}
		if phrase := c.Phrase(); typed != phrase {
			c.Refused(fmt.Sprintf("[red]Nothing %s:[-] confirmation text did not match '%s'", c.Nothing, phrase))
			return
		}
		c.Run()
	})
}

// savedVersion tells the user where the state before a change is: in the store's own history.
// o3a keeps no local copy of what it changes.
func savedVersion(ref, version string) string {
	if version == "" {
		return ref + " was updated; its previous version stays in the store's history."
	}
	return ref + " is now version " + version + "; the previous version stays in the store's history."
}
