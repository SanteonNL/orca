package pages

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// header returns the top lines of the screen, where the key hints are (the status line at the
// bottom mentions keys too, so the whole screen cannot be used).
func (h *harness) header() string {
	h.app.TV.QueueUpdateDraw(func() {})
	lines := strings.Split(h.text(), "\n")
	return strings.Join(lines[:6], "\n")
}

// expectKeys waits until the header shows every wanted hint, then checks the unwanted are absent.
func (h *harness) expectKeys(what string, want, absent []string) {
	h.t.Helper()
	var head string
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		head = h.header()
		ok := true
		for _, w := range want {
			ok = ok && strings.Contains(head, w)
		}
		if ok {
			break
		}
	}
	for _, w := range want {
		if !strings.Contains(head, w) {
			h.t.Errorf("%s: header lacks %q:\n%s", what, w, head)
		}
	}
	for _, a := range absent {
		if strings.Contains(head, a) {
			h.t.Errorf("%s: header advertises %q, which does nothing here:\n%s", what, a, head)
		}
	}
}

// The header only advertises keys that work on the visible page, in its current state.
func TestHeaderShowsOnlyTheKeysOfTheVisiblePage(t *testing.T) {
	t.Parallel()
	h := openList(t, "act", nil)
	h.expectKeys("ServiceRequest list", []string{"<enter>", "Open", "</>", "Filter", "<c>", "Switch env/tenant", "<b>", "Browse all resources", "<q>", "Quit"},
		[]string{"Delete", "Deleted patients", "Task status", "Backoffice"}) // act has no purging

	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0)
	h.waitFor("related", "9 related resources")
	h.expectKeys("ServiceRequest page", []string{"<enter>", "<d>", "View JSON", "<s>", "Task status", "<ctrl-t>", "Delete Task", "<ctrl-d>", "Delete ServiceRequest", "<esc>", "Back"},
		[]string{"Filter", "Switch env", "Browse", "Quit"})

	h.key(tcell.KeyDown, 0) // -> Patient
	h.key(tcell.KeyEnter, 0)
	h.waitFor("patient page", "Platform CarePlans(act)[2]")
	h.expectKeys("patient page", []string{"CarePlan details", "<o>", "Open in Backoffice", "<m>", "Move event-basedOn"},
		[]string{"Task status", "Delete", "Filter"}) // a Patient has no Task status

	h.key(tcell.KeyEnter, 0) // a platform CarePlan
	h.waitFor("careplan", "CarePlan/pf-cp-1 (platform act)")
	h.expectKeys("platform CarePlan", []string{"<d>", "View JSON", "<o>", "open in Backoffice", "<esc>", "Back"}, []string{"Move", "Reload", "<enter>"})
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related again", "9 related resources")

	// A delete plan: its keys follow its state.
	h.key(tcell.KeyCtrlD, 0)
	h.waitFor("plan", "will be deleted")
	h.expectKeys("delete plan", []string{"<space>", "Keep / delete", "<h>", "Hard delete on/off", "<enter>", "Confirm", "<esc>", "Cancel"},
		[]string{"View JSON", "Task status", "Delete Task"})
	h.key(tcell.KeyEnter, 0)
	h.typeText("delete")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("deleted", "Deleted 7 resource(s).")
	h.expectKeys("finished delete", []string{"<esc>", "Back"}, []string{"<space>", "<h>", "Confirm"})
	h.key(tcell.KeyEscape, 0)
	h.waitFor("list", "2 ServiceRequests loaded")
	h.quit()
}

// Keys that modify data are not advertised where modifying is switched off.
func TestHeaderHidesModifyingKeysWhereTheyAreDisabled(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "prd", nil)
	h.expectKeys("ServiceRequest page in prd", []string{"<enter>", "<d>", "<esc>"}, []string{"Delete", "Task status"})
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0)
	h.waitFor("patient page", "Platform CarePlans(prd)[2]")
	h.expectKeys("patient page in prd", []string{"CarePlan details"}, []string{"Move", "Backoffice"}) // no Backoffice configured for prd either
	h.quit()

	// tst is the only environment of the fixture with purging switched on.
	h = openList(t, "tst", nil)
	h.expectKeys("ServiceRequest list in tst", []string{"<x>", "Deleted patients"}, nil)
	h.quit()
}
