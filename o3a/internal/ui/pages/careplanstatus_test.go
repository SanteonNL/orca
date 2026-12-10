package pages

import (
	"context"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"o3a/internal/fakefhir"
)

func TestChangePlatformCarePlanStatusFromThePatientPage(t *testing.T) {
	t.Parallel()
	h := openPatientPage(t, "act")
	h.expectKeys("patient page", []string{"<s>", "CarePlan status"}, []string{"Task status"})

	h.key(tcell.KeyRune, 's') // the selected CarePlan: pf-cp-1, active
	h.waitFor("status page", "CHANGE CarePlan status (platform act)", "CarePlan/pf-cp-1 (platform act)", "Current:", "active",
		"Set the status of CarePlan/pf-cp-1 to", "(current)", "Type 'set' and press enter") // the list scrolls: not every status is on screen
	if strings.Contains(h.text(), "in-progress") {
		t.Error("Task statuses are offered for a CarePlan")
	}

	h.key(tcell.KeyEnter, 0) // the status it already has
	h.waitFor("same status", "Nothing to change", "the CarePlan already has status active")

	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyDown, 0) // active -> on-hold -> revoked -> completed
	h.waitFor("picked", "New:", "completed")
	h.key(tcell.KeyEnter, 0)
	h.typeText("yes")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("mismatch", "Nothing changed", "did not match 'set'")
	if got := h.puts.List(); got != "" {
		t.Fatalf("wrote without confirmation: %s", got)
	}

	h.key(tcell.KeyEnter, 0)
	h.typeText("set")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("changed", "Status changed.", "status active → completed")
	// One update, of that CarePlan, in the platform store; nothing in ORCA.
	if got := h.puts.List(); got != "CarePlan/pf-cp-1" {
		t.Errorf("platform PUTs = %q", got)
	}
	if got := h.deletes.List(); got != "" {
		t.Errorf("ORCA store was written to: %q", got)
	}
	raw, err := fakefhir.Client(h.platform).Read(context.Background(), "CarePlan", "pf-cp-1")
	if err != nil {
		t.Fatal(err)
	}
	// Only the status changed: the event-basedOn reference, the other extension and a decimal's
	// precision are as they were.
	cp := string(raw)
	if !strings.Contains(cp, `"status":"completed"`) || !strings.Contains(cp, "/Task/t-main") || !strings.Contains(cp, `"valueDecimal":1.50`) {
		t.Errorf("CarePlan after the status change: %s", cp)
	}
	h.noLocalFiles()

	h.key(tcell.KeyEscape, 0) // back on the patient page, reloaded from the store
	h.waitFor("patient page reloaded", "Patient/p2 (ORCA act/fxc)", "Platform CarePlans(act)[2]", "completed")

	// A CarePlan in a final status can still be changed, with a warning.
	h.key(tcell.KeyRune, 's')
	h.waitFor("warning", "Current:", "completed", "Warning:", "the CarePlan is currently completed, which is normally final")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("patient page", "Platform CarePlans(act)[2]")
	h.quit()
}

func TestCarePlanStatusIsDisabledInProtectedEnvironments(t *testing.T) {
	t.Parallel()
	h := openPatientPage(t, "prd")
	h.expectKeys("patient page in prd", []string{"<enter>"}, []string{"CarePlan status"})
	h.key(tcell.KeyRune, 's')
	h.waitFor("refused", "Modifying data is disabled in prd")
	h.quit()
	if h.puts.List() != "" || h.deletes.List() != "" {
		t.Errorf("prd received writes: platform %q orca %q", h.puts.List(), h.deletes.List())
	}
}

// On the task page <s> stays about the ORCA Task: a platform CarePlan's status is not changed there.
func TestTaskPageStatusKeyIsAboutTheTask(t *testing.T) {
	t.Parallel()
	h := openTaskPage(t, "act", nil)
	h.expectKeys("task page", []string{"<s>", "Task status"}, []string{"CarePlan status"})
	h.key(tcell.KeyRune, 's')
	text := h.waitFor("task status page", "CHANGE Task status (ORCA act/fxc)")
	if strings.Contains(text, "CHANGE CarePlan status") {
		t.Error("a CarePlan status page opened from the task page")
	}
	h.key(tcell.KeyEscape, 0)
	h.quit()
}
