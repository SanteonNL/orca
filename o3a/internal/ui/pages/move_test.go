package pages

import (
	"context"
	"o3a/internal/fakefhir"
	"o3a/internal/fhir"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestMoveEventBasedOnToOtherCarePlan(t *testing.T) {
	t.Parallel()
	h := openTaskPage(t, "act", nil)
	h.key(tcell.KeyRune, 'm')
	// Only the patient's OTHER CarePlans are offered as target.
	text := h.waitFor("move page", "MOVE event-basedOn", "event-basedOn → Task/t-main", "From:", "CarePlan/pf-cp-1 (active, COPD)",
		"To:", "CarePlan/pf-cp-2 (draft, Hartfalen)", "Task status accepted → in-progress",
		"Other platform CarePlans of Patient/pf-p1(act)[1]", "Type 'move' and press enter")
	if strings.Count(text, "pf-cp-1") != 1 { // only in the "From" line, not as a selectable row
		t.Errorf("source CarePlan offered as its own target:\n%s", text)
	}

	// Wrong confirmation: nothing is written anywhere.
	h.key(tcell.KeyEnter, 0)
	h.typeText("yes")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("mismatch", "Nothing changed", "did not match 'move'")
	if h.puts.List() != "" || h.deletes.List() != "" {
		t.Fatalf("wrote without confirmation: platform %q orca %q", h.puts.List(), h.deletes.List())
	}

	h.key(tcell.KeyEnter, 0)
	h.typeText("move")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("moved", "Moved.", "1/3 done: add event-basedOn → Task/t-main to CarePlan/pf-cp-2",
		"2/3 done: remove event-basedOn → Task/t-main from CarePlan/pf-cp-1",
		"3/3 done: set ORCA Task/t-main status accepted → in-progress")

	// Target first, then source, then the ORCA Task - and only after both CarePlans succeeded.
	if got := h.puts.List(); got != "CarePlan/pf-cp-2 CarePlan/pf-cp-1" {
		t.Errorf("platform PUTs = %q", got)
	}
	if got := h.deletes.List(); got != "PUT Task/t-main status=in-progress" {
		t.Errorf("ORCA writes = %q", got)
	}

	// The stored resources: the extension moved verbatim, everything else untouched.
	read := func(id string) string {
		raw, err := fakefhir.Client(h.platform).Read(context.Background(), "CarePlan", id)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	from, to := read("pf-cp-1"), read("pf-cp-2")
	if strings.Contains(from, "event-basedOn") || !strings.Contains(from, `"valueDecimal":1.50`) || !strings.Contains(from, `"status":"active"`) {
		t.Errorf("source CarePlan after move (extension must be gone, other extension, decimal precision and status kept): %s", from)
	}
	if !strings.Contains(to, `"reference":"https://orca.example/orca/cps/fxc/Task/t-main"`) || !strings.Contains(to, `"status":"draft"`) || !strings.Contains(to, "Hartfalen") {
		t.Errorf("target CarePlan after move: %s", to)
	}

	h.noLocalFiles() // the previous versions are in the stores' history

	// Back on a reloaded ServiceRequest page; the Task page now lists the other CarePlan.
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related reloaded", "9 related resources", "in-progress")
	h.key(tcell.KeyEnter, 0) // the selection is still on Task/t-main
	text = h.waitFor("task page after", "Platform CarePlans referencing this Task(act)[1]", "pf-cp-2", "Hartfalen")
	if strings.Contains(text, "pf-cp-1") {
		t.Error("old CarePlan still listed as referencing the Task")
	}
	h.quit()
}

func TestMoveIsDisabledInProtectedEnvironments(t *testing.T) {
	t.Parallel()
	h := openTaskPage(t, "prd", nil)
	h.key(tcell.KeyRune, 'm')
	h.waitFor("refused", "Modifying data is disabled in prd", "--allow-protected-writes")
	if strings.Contains(h.text(), "MOVE event-basedOn") {
		t.Error("move page opened in prd without --allow-protected-writes")
	}
	// The clients refuse too, should the UI ever be bypassed.
	platformClient, err := h.app.Session.Platform()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := platformClient.Update(context.Background(), "CarePlan", "pf-cp-2", []byte(`{}`), "2"); err != fhir.ErrReadOnly {
		t.Errorf("platform Update in prd = %v, want fhir.ErrReadOnly", err)
	}
	if _, err := h.app.Session.Orca.Update(context.Background(), "Task", "t-main", []byte(`{}`), "3"); err != fhir.ErrReadOnly {
		t.Errorf("ORCA Update in prd = %v, want fhir.ErrReadOnly", err)
	}
	h.quit()
	if h.puts.List() != "" || h.deletes.List() != "" {
		t.Errorf("prd received writes: platform %q orca %q", h.puts.List(), h.deletes.List())
	}
}

func TestMoveFromPatientPage(t *testing.T) {
	t.Parallel()
	h := openPatientPage(t, "act")

	// pf-cp-1 references exactly one Task: straight to the target list.
	h.key(tcell.KeyRune, 'm')
	h.waitFor("move page", "event-basedOn → Task/t-main", "CarePlan/pf-cp-1 (active, COPD)", "CarePlan/pf-cp-2 (draft, Hartfalen)",
		"Task status accepted → in-progress", "Other platform CarePlans of Patient/pf-p1(act)[1]")
	h.key(tcell.KeyEnter, 0)
	h.typeText("move")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("moved", "Moved.", "3/3 done: set ORCA Task/t-main status accepted → in-progress")
	if got := h.puts.List(); got != "CarePlan/pf-cp-2 CarePlan/pf-cp-1" {
		t.Errorf("platform PUTs = %q", got)
	}
	if got := h.deletes.List(); got != "PUT Task/t-main status=in-progress" {
		t.Errorf("ORCA writes = %q", got)
	}
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related reloaded", "9 related resources")
	h.quit()
}

func TestMoveFromPatientPageAsksWhichTask(t *testing.T) {
	t.Parallel()
	h := openPatientPage(t, "act")
	h.key(tcell.KeyDown, 0) // -> pf-cp-2, which references Task/t-x and Task/t-y
	h.key(tcell.KeyRune, 'm')
	h.waitFor("task choice", "Which Task reference of CarePlan/pf-cp-2 should move? [2]", "t-x", "t-y",
		"(not part of this ServiceRequest)", "select the reference to move")
	h.selectRow("t-y")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("targets", "event-basedOn → Task/t-y", "From:", "CarePlan/pf-cp-2", "To:", "CarePlan/pf-cp-1 (active, COPD)",
		"Task status (read when applying) → in-progress", "Move to which CarePlan?")

	// Task/t-y does not exist in this ORCA store: the move is refused before anything is written.
	h.key(tcell.KeyEnter, 0)
	h.typeText("move")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("refused", "Nothing changed", "reading Task/t-y")
	if h.puts.List() != "" || h.deletes.List() != "" {
		t.Errorf("wrote although the Task is unknown: platform %q orca %q", h.puts.List(), h.deletes.List())
	}
	h.key(tcell.KeyEscape, 0) // nothing applied: back on the patient page
	h.waitFor("back on patient page", "Platform CarePlans(act)[2]")
	h.quit()
}

func TestMoveFromPatientPageIsDisabledInProtectedEnvironments(t *testing.T) {
	t.Parallel()
	h := openPatientPage(t, "prd")
	h.key(tcell.KeyRune, 'm')
	h.waitFor("refused", "Modifying data is disabled in prd")
	h.quit()
	if h.puts.List() != "" || h.deletes.List() != "" {
		t.Errorf("prd received writes: platform %q orca %q", h.puts.List(), h.deletes.List())
	}
}
