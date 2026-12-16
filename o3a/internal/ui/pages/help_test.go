package pages

import (
	"o3a/internal/ui"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestHelpListsTheKeysOfThePage(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.expectKeys("header", []string{"<?>", "All keys"}, nil)

	h.key(tcell.KeyRune, '?')
	text := h.waitFor("help", "Keys — <esc> close", "On this page", "<ctrl-t>", "Delete Task", "<h>", "History", "<a>", "Audit trail",
		"Everywhere", "double-click", "Same as <enter> on that row", "shift + drag")
	if strings.Contains(text, "Switch env/tenant") {
		t.Error("the help lists a key of another page")
	}
	h.key(tcell.KeyRune, 'd') // keys go to the help, not to the page underneath
	h.waitFor("still help", "On this page")
	h.key(tcell.KeyEscape, 0)
	h.waitGone("the help", "On this page")
	h.waitFor("closed", "9 related resources")
	h.key(tcell.KeyDown, 0) // the page has the keyboard again
	h.waitSelected("999990002 Jan Jansen")

	// In the JSON view, which has no header, the help is the only place its keys are listed.
	h.key(tcell.KeyRune, 'd')
	h.waitFor("json", "Patient/p2 (ORCA act/fxc)")
	h.key(tcell.KeyRune, '?')
	h.waitFor("json help", "On this page", "Find text (case-insensitive)")
	h.key(tcell.KeyRune, '?') // "?" closes it too
	h.waitGone("the help", "On this page")
	h.waitFor("json again", "Patient/p2 (ORCA act/fxc)")
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)
	h.waitFor("list", "2 ServiceRequests loaded")

	// While typing, "?" is a character like any other.
	h.key(tcell.KeyRune, '/')
	h.typeText("sr?")
	h.waitFor("typed into the filter", "</sr?>")
	if strings.Contains(h.text(), "On this page") {
		t.Fatal("typing ? into the filter opened the help")
	}
	h.key(tcell.KeyEscape, 0)
	h.quit()
}

// The pickers start on the environment and tenant that are open, so switching is a short walk.
func TestPickersStartOnWhatIsOpen(t *testing.T) {
	t.Parallel()
	h := openList(t, "act", nil)
	h.key(tcell.KeyRune, 'c')
	h.waitFor("env picker", "Environment?")
	h.waitPicked("(3) act")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("tenant picker", "Tenant? (act)")
	h.waitPicked("(1) fxc")
	h.key(tcell.KeyEscape, 0) // back to the environments
	h.key(tcell.KeyUp, 0)     // another environment: its tenant list starts at the top
	h.key(tcell.KeyEnter, 0)
	h.waitFor("other tenant picker", "Tenant? (tst)")
	h.waitPicked("(1) fxc")
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)
	h.quit()
}

// Connecting reports what was opened, which main uses to remember it for the next start.
func TestConnectReportsWhatWasOpened(t *testing.T) {
	t.Parallel()
	var opened []string
	h := startUI(t, func(app *ui.App) {
		app.OnConnect = func(env, tenant string) { opened = append(opened, env+"/"+tenant) }
		app.Connect("act", "fxc")
	})
	h.waitFor("list", "ServiceRequests(act/fxc)[2]")
	h.key(tcell.KeyRune, 'c')
	h.waitFor("env picker", "Environment?")
	h.key(tcell.KeyUp, 0) // act -> tst
	h.key(tcell.KeyEnter, 0)
	h.waitFor("tenant picker", "Tenant? (tst)")
	h.key(tcell.KeyEnter, 0) // fxc
	h.waitFor("other list", "ServiceRequests(tst/fxc)[2]")
	h.quit()
	if got := strings.Join(opened, " "); got != "act/fxc tst/fxc" {
		t.Errorf("OnConnect calls = %q", got)
	}
}
