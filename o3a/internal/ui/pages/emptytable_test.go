package pages

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

// tview's Table loops forever on a navigation key when it has no selectable row. Every table
// goes through widgets.SetKeys, which keeps such keys away from an empty table. Before that,
// pressing an arrow key on an empty list froze the whole application at 100% CPU.
func TestArrowKeysOnEmptyTablesDoNotFreeze(t *testing.T) {
	t.Parallel()
	h := openList(t, "act", nil)
	navigate := func() {
		for _, k := range []tcell.Key{tcell.KeyDown, tcell.KeyUp, tcell.KeyPgDn, tcell.KeyPgUp, tcell.KeyHome, tcell.KeyEnd} {
			h.key(k, 0)
		}
		for _, r := range "jkgG" {
			h.key(tcell.KeyRune, r)
		}
	}

	// The ServiceRequest list, filtered down to nothing.
	h.key(tcell.KeyRune, '/')
	h.typeText("matches-nothing")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("empty list", "ServiceRequests(act/fxc)[0]")
	navigate()
	h.key(tcell.KeyEscape, 0) // still responds: clears the filter
	h.waitFor("list back", "ServiceRequests(act/fxc)[2]")

	// A platform CarePlan without activities: only the header row.
	h.selectRow("sr-2")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("related", "9 related resources")
	h.key(tcell.KeyDown, 0) // -> Patient
	h.key(tcell.KeyEnter, 0)
	h.waitFor("patient page", "Platform CarePlans(act)[2]")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("careplan", "Activities[0]")
	navigate()
	h.key(tcell.KeyEscape, 0)
	h.waitFor("patient page again", "Platform CarePlans(act)[2]")
	h.key(tcell.KeyEscape, 0)

	// A Task no platform CarePlan references: an empty CarePlan list.
	h.waitFor("related again", "9 related resources")
	for i := 0; i < 3; i++ {
		h.key(tcell.KeyDown, 0) // -> t-sub2 (after t-main)
	}
	h.key(tcell.KeyEnter, 0)
	h.waitFor("task without careplans", "Platform CarePlans referencing this Task(act)[0]")
	navigate()
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related once more", "9 related resources")
	h.quit()
}
