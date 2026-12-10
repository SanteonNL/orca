package pages

import (
	"context"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"o3a/internal/fhir"
	"o3a/internal/ui"
)

func (h *harness) ctrl(k tcell.Key) { h.screen.InjectKey(k, 0, tcell.ModCtrl) }

func TestDeleteTaskTakesItsSubtasksAlong(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.expectKeys("ServiceRequest page", []string{"<ctrl-t>", "Delete Task"}, nil)
	h.selectRow("t-main")
	h.ctrl(tcell.KeyCtrlT)
	// t-sub and t-sub2 are partOf t-main, so they go too. t-stray, which the store also returned
	// for the part-of search but which is partOf another Task, is not in the plan.
	text := h.waitFor("plan", "DELETE Task/t-main and its subtasks from ORCA act/fxc", "4 resource(s) will be deleted",
		"the selected Task", "t-sub2", "t-sub", "deleted with it: part of Task/t-main",
		"QuestionnaireResponse", "qr-1", "deleted with Task/t-sub, which references it", "Type 'delete' and press enter")
	// qr-gone is referenced too but no longer exists, so it is not listed.
	for _, absent := range []string{"t-stray", "sr-2 ", "Patient", "CarePlan", "keep", "qr-gone", "q-1 "} {
		if strings.Contains(strings.SplitN(text, "DELETE Task/t-main", 2)[1], absent) {
			t.Errorf("%q must not be in a Task delete plan", absent)
		}
	}

	// Subtasks cannot be kept: space changes nothing on any row.
	for i := 0; i < 4; i++ {
		h.key(tcell.KeyRune, ' ')
		h.key(tcell.KeyDown, 0)
	}
	text = h.waitFor("still all", "4 resource(s) will be deleted")
	if strings.Contains(text, "<space> toggle") {
		t.Error("the plan offers a toggle although nothing can be deselected")
	}

	h.key(tcell.KeyEnter, 0)
	h.typeText("delete")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("deleted", "Deleted 4 resource(s).", "The deleted versions stay in the store's history.")
	// Subtasks first, then the selected Task, then the response a deleted Task referenced;
	// nothing else, and nothing in the platform store.
	if got := h.deletes.List(); got != "Task/t-sub Task/t-sub2 Task/t-main QuestionnaireResponse/qr-1" {
		t.Errorf("DELETEs = %q", got)
	}
	if got := h.puts.List(); got != "" {
		t.Errorf("platform store was written to: %q", got)
	}
	h.noLocalFiles()          // a soft delete keeps no local copy
	h.key(tcell.KeyEscape, 0) // back on the ServiceRequest page, reloaded
	h.waitFor("related reloaded", "ServiceRequest/sr-2 ", "9 related resources")
	h.quit()
}

func TestDeleteLeafTaskDeletesOnlyThatTask(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.selectRow("t-sub2")
	h.ctrl(tcell.KeyCtrlT)
	h.waitFor("plan", "DELETE Task/t-sub2 and its subtasks", "1 resource(s) will be deleted")
	h.key(tcell.KeyEnter, 0)
	h.typeText("delete")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("deleted", "Deleted 1 resource(s).")
	if got := h.deletes.List(); got != "Task/t-sub2" {
		t.Errorf("DELETEs = %q", got)
	}
	h.quit()
}

func TestDeleteTaskNeedsATaskAndWriteAccess(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.key(tcell.KeyDown, 0) // -> the Patient
	h.ctrl(tcell.KeyCtrlT)
	h.waitFor("not a task", "Select a Task in the list to delete it")
	h.quit()

	h = openRelatedOfSR2(t, "prd", nil)
	for i := 0; i < 3; i++ {
		h.key(tcell.KeyDown, 0)
	}
	h.ctrl(tcell.KeyCtrlT)
	h.waitFor("protected", "Deleting is disabled in prd")
	h.quit()
	if got := h.deletes.List(); got != "" {
		t.Errorf("DELETEs = %q", got)
	}
}

// Whatever the UI does, the platform store client refuses to delete - also where writes are
// enabled, and also for Tasks.
func TestPlatformStoreNeverDeletes(t *testing.T) {
	t.Parallel()
	h := startUI(t, func(app *ui.App) {
		app.Session.AllowProtectedWrites = true
		app.Connect("prd", "fxc")
	})
	h.waitFor("list", "2 ServiceRequests loaded")
	platformClient, err := h.app.Session.Platform()
	if err != nil {
		t.Fatal(err)
	}
	if !platformClient.AllowWrites {
		t.Fatal("test needs a platform client with writes enabled")
	}
	for _, typ := range []string{"Task", "CarePlan", "Patient"} {
		for _, hard := range []bool{false, true} {
			if err := platformClient.Delete(context.Background(), typ, "x", hard); err != fhir.ErrDeleteForbidden {
				t.Errorf("platform Delete(%s, hard=%v) = %v, want ErrDeleteForbidden", typ, hard, err)
			}
		}
	}
	h.quit() // the fake platform store fails the test on any request it does not expect
}
