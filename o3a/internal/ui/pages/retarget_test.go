package pages

import (
	"context"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"o3a/internal/fakefhir"
)

// openSubTaskPage opens the page of Task/t-sub2, which no platform CarePlan references.
func openSubTaskPage(t *testing.T, env string) *harness {
	t.Helper()
	h := openRelatedOfSR2(t, env, nil)
	h.selectRow("t-sub2")
	h.key(tcell.KeyEnter, 0)
	// "[0]" is in the title before the CarePlans have loaded too: wait for the loaded status.
	h.waitFor("task page", "Task/t-sub2 (ORCA "+env+"/fxc)", "Platform CarePlans referencing this Task("+env+")[0]",
		"0 of the patient's 2 platform CarePlans reference this Task")
	return h
}

func TestRetargetCarePlanToTheSelectedTask(t *testing.T) {
	t.Parallel()
	h := openSubTaskPage(t, "act")
	h.expectKeys("task page", []string{"<t>", "Retarget a CarePlan"}, nil)

	h.key(tcell.KeyRune, 't')
	// Every CarePlan of the patient is offered, also pf-cp-1, which references another Task.
	h.waitFor("retarget page", "RETARGET a platform CarePlan", "Retarget which CarePlan to this Task?", "[2]",
		"Task/t-sub2 (ready)", "CarePlan/pf-cp-1 (active, COPD)",
		"its event-basedOn: Task/t-main → Task/t-sub2",
		"Task/t-sub2 status ready → in-progress",
		"old Task/t-main → cancelled, if it exists in ORCA act/fxc",
		"Type 'retarget' and press enter")

	// A CarePlan with several references: it is not clear which to replace, so it is refused.
	h.key(tcell.KeyDown, 0)
	h.waitFor("ambiguous", "CarePlan/pf-cp-2", "Problem:", "references 2 Tasks")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("refused", "Cannot retarget")
	h.key(tcell.KeyUp, 0)
	h.waitFor("first again", "its event-basedOn: Task/t-main → Task/t-sub2")

	// Wrong confirmation: nothing is written anywhere.
	h.key(tcell.KeyEnter, 0)
	h.typeText("move")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("mismatch", "Nothing changed", "did not match 'retarget'")
	if h.puts.List() != "" || h.deletes.List() != "" {
		t.Fatalf("wrote without confirmation: platform %q orca %q", h.puts.List(), h.deletes.List())
	}

	h.key(tcell.KeyEnter, 0)
	h.typeText("retarget")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("retargeted", "Retargeted.",
		"1/3 done: CarePlan/pf-cp-1: event-basedOn Task/t-main → Task/t-sub2", "(now version 8)",
		"2/3 done: set ORCA Task/t-sub2 status ready → in-progress",
		"3/3 done: set old ORCA Task/t-main status accepted → cancelled")
	h.expectKeys("finished", []string{"<esc>", "Back"}, []string{"Confirm"})

	// The CarePlan first, then the selected Task, then the old one.
	if got := h.puts.List(); got != "CarePlan/pf-cp-1" {
		t.Errorf("platform PUTs = %q", got)
	}
	if got := h.deletes.List(); got != "PUT Task/t-sub2 status=in-progress PUT Task/t-main status=cancelled" {
		t.Errorf("ORCA writes = %q", got)
	}
	raw, err := fakefhir.Client(h.platform).Read(context.Background(), "CarePlan", "pf-cp-1")
	if err != nil {
		t.Fatal(err)
	}
	cp := string(raw)
	// The address keeps its form and now ends in the new Task; what described the old Task is gone;
	// the rest of the CarePlan (another extension, a decimal's precision, the status) is untouched.
	if !strings.Contains(cp, `"reference":"https://orca.example/orca/cps/fxc/Task/t-sub2"`) || strings.Contains(cp, "t-main") {
		t.Errorf("CarePlan after retargeting: %s", cp)
	}
	if !strings.Contains(cp, `"valueDecimal":1.50`) || !strings.Contains(cp, `"status":"active"`) || strings.Count(cp, "event-basedOn") != 1 {
		t.Errorf("the rest of the CarePlan changed: %s", cp)
	}
	h.noLocalFiles() // the previous versions are in the stores' history

	h.key(tcell.KeyEscape, 0) // back on the reloaded ServiceRequest page
	h.waitFor("related reloaded", "9 related resources", "cancelled", "in-progress")
	h.quit()
}

func TestRetargetIsDisabledInProtectedEnvironments(t *testing.T) {
	t.Parallel()
	h := openSubTaskPage(t, "prd")
	h.expectKeys("task page in prd", []string{"<enter>"}, []string{"Retarget"})
	h.key(tcell.KeyRune, 't')
	h.waitFor("refused", "Modifying data is disabled in prd")
	h.quit()
	if h.puts.List() != "" || h.deletes.List() != "" {
		t.Errorf("prd received writes: platform %q orca %q", h.puts.List(), h.deletes.List())
	}
}

// The key belongs to the task page; on the patient page there is no Task to retarget to.
func TestRetargetOnlyFromATaskPage(t *testing.T) {
	t.Parallel()
	h := openPatientPage(t, "act")
	h.expectKeys("patient page", []string{"<m>"}, []string{"Retarget"})
	h.key(tcell.KeyRune, 't')
	text := h.waitFor("unchanged", "Platform CarePlans(act)[2]")
	if strings.Contains(text, "RETARGET") {
		t.Error("retarget page opened from the patient page")
	}
	h.quit()
}
