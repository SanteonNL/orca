package pages

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"o3a/internal/ui"
)

func TestMouseClickSelectsAndDoubleClickOpens(t *testing.T) {
	// Not parallel: double-clicks are timed, and other tests running alongside skew that.
	h := startUI(t, func(app *ui.App) { app.PickEnv() })
	h.waitFor("env prompt", "Environment?")

	// The pickers: one click only moves the selection, a double-click chooses.
	h.click("(3) act")
	h.waitSelected("act")
	if strings.Contains(h.text(), "Tenant?") {
		t.Fatal("a single click chose the environment")
	}
	h.doubleClick("(3) act")
	h.waitFor("tenant prompt", "Tenant? (act)")
	h.doubleClick("(1) fxc")
	h.waitFor("list", "ServiceRequests(act/fxc)[2]", "2 ServiceRequests loaded")

	// A table: click selects the row and stays on the page.
	h.waitSelected("sr-1")
	h.click("sr-2")
	h.waitSelected("sr-2")
	if !strings.Contains(h.text(), "ServiceRequests(act/fxc)[2]") {
		t.Fatalf("a single click opened the ServiceRequest:\n%s", h.text())
	}
	// Clicking the header row or the frame changes nothing and does not take the keyboard away.
	h.click("STATUS")
	h.click("Tenant:")
	h.click("2 ServiceRequests loaded")
	h.key(tcell.KeyUp, 0)
	h.waitSelected("sr-1")

	// Two quick clicks on different rows are not a double-click on the second: it is only selected.
	x1, y1 := h.locate("sr-1")
	x2, y2 := h.locate("sr-2")
	time.Sleep(2 * testDoubleClick)
	for _, at := range [][2]int{{x1, y1}, {x2, y2}} {
		h.screen.InjectMouse(at[0], at[1], tcell.Button1, tcell.ModNone)
		h.screen.InjectMouse(at[0], at[1], tcell.ButtonNone, tcell.ModNone)
	}
	h.waitSelected("sr-2")
	if !strings.Contains(h.text(), "ServiceRequests(act/fxc)[2]") {
		t.Fatal("quick clicks on two different rows opened the second one")
	}

	// Double-click opens, like <enter>.
	h.doubleClick("sr-2")
	h.waitFor("related", "ServiceRequest/sr-2 ", "9 related resources")

	// Clicking the ServiceRequest panel above the list must not steal the focus: keys still work.
	h.click("Intent:")
	h.key(tcell.KeyDown, 0)
	h.waitSelected("999990002 Jan Jansen") // the Patient row

	// Double-click a Patient: its page; double-click a platform CarePlan there: its details.
	h.doubleClick("999990002 Jan Jansen")
	h.waitFor("patient page", "Patient/p2 (ORCA act/fxc)", "Platform CarePlans(act)[2]")
	h.doubleClick("pf-cp-2")
	h.waitFor("careplan", "CarePlan/pf-cp-2 (platform act)")
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related again", "9 related resources")

	// The confirmation box of a delete plan cannot be clicked into.
	h.key(tcell.KeyCtrlD, 0)
	h.waitFor("plan", "will be deleted", "Type 'delete' and press enter")
	h.click("Type 'delete' and press enter")
	h.typeText("delete")
	h.key(tcell.KeyEnter, 0) // on the table this goes to the box; nothing was typed into it
	h.waitFor("still a plan", "will be deleted")
	if got := h.deletes.List(); got != "" {
		t.Fatalf("typing after a click into the confirmation box deleted: %s", got)
	}
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)
	h.quit()
}

// Every mouse action that changes the screen must make the application redraw by itself.
// tview redraws after a mouse event only when it was reported as consumed; when it was not,
// a click took effect but stayed invisible until the next key press.
func TestMouseActionsRedrawTheScreen(t *testing.T) {
	// Not parallel: double-clicks are timed, and other tests running alongside skew that.
	h := startUI(t, func(app *ui.App) { app.PickEnv() })
	h.waitFor("env prompt", "Environment?")

	h.click("(2) tst")
	h.drawnSelected("tst") // picker: single click
	h.doubleClick("(3) act")
	h.drawn("Tenant? (act)") // picker: double-click chooses
	h.doubleClick("(1) fxc")
	h.drawn("ServiceRequests(act/fxc)")
	h.waitFor("list", "2 ServiceRequests loaded")

	h.click("sr-2")
	h.drawnSelected("sr-2") // table: single click

	// Two quick clicks on different rows: the second only selects its row, and that must show.
	x2, y2 := h.locate("sr-2")
	x1, y1 := h.locate("sr-1")
	time.Sleep(2 * testDoubleClick)
	for _, at := range [][2]int{{x2, y2}, {x1, y1}} {
		h.screen.InjectMouse(at[0], at[1], tcell.Button1, tcell.ModNone)
		h.screen.InjectMouse(at[0], at[1], tcell.ButtonNone, tcell.ModNone)
	}
	h.drawnSelected("sr-1")

	h.doubleClick("sr-1")
	h.drawn("Related resources") // table: double-click opens
	h.quit()
}

// A mouse side button is the back command: what <esc> does on the visible page.
func TestMouseSideButtonGoesBack(t *testing.T) {
	// Not parallel: double-clicks are timed, and other tests running alongside skew that.
	h := openPatientPage(t, "act")
	press := func(button tcell.ButtonMask) {
		time.Sleep(300 * time.Millisecond) // a new press, not the previous one still held
		h.screen.InjectMouse(10, 10, button, tcell.ModNone)
		h.screen.InjectMouse(11, 10, button, tcell.ModNone) // still held while the mouse moves
		h.screen.InjectMouse(11, 10, tcell.ButtonNone, tcell.ModNone)
	}
	press(tcell.Button4)
	h.drawn("Related resources") // one step back, and only one although the button was held
	text := h.waitFor("on the ServiceRequest page", "9 related resources")
	if strings.Contains(text, "ServiceRequests(act/fxc)") {
		t.Fatal("one press of the side button went back two pages")
	}
	press(tcell.Button5) // either side button
	h.drawn("ServiceRequests(act/fxc)[2]")
	press(tcell.Button4) // on the root page <esc> has nothing to go back to: stays
	h.waitFor("still the list", "ServiceRequests(act/fxc)[2]", "2 ServiceRequests loaded")
	h.quit()
}

// The panels of the pages one came through pile up above the current page. A double-click on
// one of them rewinds to its page, however many pages lie in between.
func TestDoubleClickOnAPanelRewindsToItsPage(t *testing.T) {
	// Not parallel: double-clicks are timed, and other tests running alongside skew that.
	h := openPatientPage(t, "act")
	h.key(tcell.KeyEnter, 0) // a platform CarePlan: ServiceRequest panel, Patient panel, CarePlan panel
	h.waitFor("careplan", "ServiceRequest/sr-2 ", "Patient/p2 (ORCA act/fxc)", "CarePlan/pf-cp-1 (platform act)")

	// A single click does nothing; the page keeps the keyboard.
	h.click("BSN:")
	h.waitFor("still the careplan", "CarePlan/pf-cp-1 (platform act)")

	// The Patient panel: back to the patient page.
	h.doubleClick("BSN:")
	h.drawn("Platform CarePlans(act)[2]")
	if strings.Contains(h.text(), "CarePlan/pf-cp-1 (platform act)") {
		t.Fatal("the CarePlan page is still showing")
	}
	h.key(tcell.KeyDown, 0) // keys work on the page rewound to
	h.waitSelected("pf-cp-2")

	// From two pages deep, the ServiceRequest panel: straight back to the ServiceRequest page.
	h.key(tcell.KeyEnter, 0)
	h.waitFor("careplan again", "CarePlan/pf-cp-2 (platform act)")
	h.doubleClick("Intent:")
	h.drawn("Related resources")
	text := h.waitFor("ServiceRequest page", "9 related resources")
	if strings.Contains(text, "Platform CarePlans") || strings.Contains(text, "CarePlan/pf-cp-2 (platform act)") {
		t.Fatal("pages above the ServiceRequest page are still showing")
	}
	h.key(tcell.KeyDown, 0)
	h.waitSelected("cp-1") // the selection was on the Patient; keys work here too

	// On its own page a panel has nowhere to rewind to: nothing happens.
	h.doubleClick("Intent:")
	h.waitFor("still the ServiceRequest page", "9 related resources")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("list", "2 ServiceRequests loaded")
	h.quit()
}

// A modal (picker, help) keeps the keyboard whatever is clicked. A press that nothing consumed
// used to fall through to the page below, whose table took the focus: the picker stayed on
// screen but the arrow keys and <enter> no longer reached it.
func TestClickingInAModalKeepsItsKeysWorking(t *testing.T) {
	// Not parallel: double-clicks are timed, and other tests running alongside skew that.
	h := startUI(t, func(app *ui.App) { app.PickEnv() })
	h.waitFor("env prompt", "Environment?")

	h.click("(2) tst")
	h.waitPicked("(2) tst")
	h.key(tcell.KeyDown, 0) // the arrow keys still drive the picker
	h.waitPicked("(3) act")
	h.click("ID") // next to the picker, on the table behind it
	h.click("(3) act")
	h.key(tcell.KeyUp, 0)
	h.waitPicked("(2) tst")
	h.key(tcell.KeyEnter, 0) // and so does <enter>
	h.waitFor("tenant prompt", "Tenant? (tst)")

	h.click("(1) fxc")
	h.waitPicked("(1) fxc")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("list", "ServiceRequests(tst/fxc)[2]", "2 ServiceRequests loaded")

	// The picker reopened over a loaded page: same thing.
	h.key(tcell.KeyRune, 'c')
	h.waitFor("env picker again", "Environment?")
	h.click("(4) prd")
	h.click("sr-2") // a row of the table underneath must not get selected, nor take the focus
	h.key(tcell.KeyUp, 0)
	h.waitPicked("(3) act")
	h.key(tcell.KeyEscape, 0)
	h.waitGone("the picker", "Environment?")
	h.waitSelected("sr-1") // the list is as it was

	// The help: clicking it, or next to it, does not take the keys away from it.
	h.key(tcell.KeyRune, '?')
	h.waitFor("help", "On this page")
	h.click("Everywhere")
	h.click("sr-2")
	h.key(tcell.KeyEscape, 0)
	h.waitGone("the help", "On this page")
	h.waitSelected("sr-1")
	h.quit()
}
