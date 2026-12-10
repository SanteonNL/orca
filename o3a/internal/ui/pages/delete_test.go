package pages

import (
	"context"
	"o3a/internal/fhir"
	"o3a/internal/ui"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestDeleteServiceRequest(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.waitFor("mode", "read-write")

	h.key(tcell.KeyCtrlD, 0)
	h.waitFor("plan", "DELETE ServiceRequest/sr-2 from ORCA act/fxc", "7 resource(s) will be deleted",
		"DELETE (fixed)", "never deleted: has no reference to this ServiceRequest or its Tasks",
		"SHARED: subject of 1 other ServiceRequest(s)",
		"SHARED: 1 activity reference(s) to Tasks outside this list — <space> to keep",
		"does not exist", "Type 'delete' and press enter")

	// Wrong confirmation text: nothing happens.
	h.key(tcell.KeyEnter, 0)
	h.typeText("yes")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("mismatch", "Nothing deleted", "did not match 'delete'")
	if got := h.deletes.List(); got != "" {
		t.Fatalf("deleted without confirmation: %s", got)
	}

	// Everything deletable is selected by default, including the shared Patient and CarePlan.
	// Space does nothing on the ServiceRequest (always deleted); on the Patient and the CarePlan
	// it deselects them, which is what this run does to keep them.
	h.key(tcell.KeyRune, ' ')
	h.key(tcell.KeyDown, 0) // -> Patient
	h.key(tcell.KeyRune, ' ')
	h.waitFor("patient kept", "6 resource(s) will be deleted")
	h.key(tcell.KeyDown, 0) // -> CarePlan
	h.key(tcell.KeyRune, ' ')
	h.waitFor("careplan kept", "5 resource(s) will be deleted")
	for _, it := range h.app.Top().(*deletePage).plan {
		if it.Res.Type == "Questionnaire" {
			if it.Allowed || it.Delete || !it.Locked {
				t.Errorf("%s must be locked and never deletable: %+v", it.Res.Key(), it)
			}
			it.Delete = true // even a forced selection must not result in a DELETE (checked below)
		}
	}

	h.key(tcell.KeyEnter, 0)
	h.typeText("delete")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("deleted", "Deleted 5 resource(s).", "The deleted versions stay in the store's history.")

	// Subtasks first, then the main Task, the ServiceRequest last. Patient, CarePlan and Questionnaire stay.
	if got, want := h.deletes.List(), "Task/t-sub2 Task/t-sub Task/t-main QuestionnaireResponse/qr-1 ServiceRequest/sr-2"; got != want {
		t.Errorf("DELETEs = %q, want %q", got, want)
	}
	h.noLocalFiles() // a soft delete keeps no local copy: the store's history has it

	h.key(tcell.KeyEscape, 0) // back to a freshly loaded list
	h.waitFor("list after delete", "ServiceRequests(act/fxc)[2]", "2 ServiceRequests loaded")
	h.quit()
}

func TestDeleteWithDefaultsRemovesEverythingDeletable(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.key(tcell.KeyCtrlD, 0)
	h.waitFor("plan", "7 resource(s) will be deleted", "SHARED: subject of 1 other ServiceRequest(s)")
	h.key(tcell.KeyEnter, 0)
	h.typeText("delete")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("deleted", "Deleted 7 resource(s).")
	want := "Task/t-sub2 Task/t-sub Task/t-main QuestionnaireResponse/qr-1 ServiceRequest/sr-2 CarePlan/cp-1 Patient/p2"
	if got := h.deletes.List(); got != want {
		t.Errorf("DELETEs = %q, want %q", got, want)
	}
	h.quit()
}

func TestHardDeleteIsOptInPerDelete(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.key(tcell.KeyCtrlD, 0)
	text := h.waitFor("plan", "7 resource(s) will be deleted", "Type 'delete' and press enter")
	if strings.Contains(text, "HARD") {
		t.Fatal("hard delete must be off by default")
	}
	h.key(tcell.KeyRune, 'h')
	h.waitFor("hard on", "HARD DELETE ServiceRequest/sr-2", "7 resource(s) will be HARD deleted", "cannot be restored",
		"Type 'hard delete' and press enter")
	h.key(tcell.KeyRune, 'h')
	h.waitFor("hard off", "7 resource(s) will be deleted", "Type 'delete' and press enter")
	h.key(tcell.KeyRune, 'h')
	h.waitFor("hard on again", "Type 'hard delete' and press enter")

	// The normal phrase does not confirm a hard delete.
	h.key(tcell.KeyEnter, 0)
	h.typeText("delete")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("mismatch", "Nothing deleted", "did not match 'hard delete'")
	if got := h.deletes.List(); got != "" {
		t.Fatalf("deleted without the hard-delete phrase: %s", got)
	}

	h.key(tcell.KeyEnter, 0)
	h.typeText("hard delete")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("deleted", "Hard deleted 7 resource(s).", "Backup:")
	// With backupDir configured (the harness sets it), a hard delete keeps a copy there.
	backups, _ := filepath.Glob(filepath.Join(h.app.Session.BackupRoot, "*_act_fxc_o3a-delete_sr-2", "*.json"))
	if len(backups) != 7 {
		t.Errorf("backup files = %v, want 7", backups)
	}
	if data, err := os.ReadFile(filepath.Join(h.app.Session.BackupRoot, filepath.Base(filepath.Dir(backups[0])), "Task_t-main.json")); err != nil || !strings.Contains(string(data), `"id": "t-main"`) {
		t.Errorf("backup of Task/t-main missing or wrong: %v", err)
	}
	want := "Task/t-sub2?hardDelete=true Task/t-sub?hardDelete=true Task/t-main?hardDelete=true " +
		"QuestionnaireResponse/qr-1?hardDelete=true ServiceRequest/sr-2?hardDelete=true CarePlan/cp-1?hardDelete=true Patient/p2?hardDelete=true"
	if got := h.deletes.List(); got != want {
		t.Errorf("DELETEs = %q, want %q", got, want)
	}

	// Hard delete does not stick: the next plan starts as a normal delete again.
	h.key(tcell.KeyEscape, 0)
	h.waitFor("list", "2 ServiceRequests loaded")
	h.key(tcell.KeyDown, 0) // the fake store still serves sr-2
	h.key(tcell.KeyEnter, 0)
	h.waitFor("related", "9 related resources")
	h.key(tcell.KeyCtrlD, 0)
	text = h.waitFor("second plan", "will be deleted", "Type 'delete' and press enter")
	if strings.Contains(text, "HARD") {
		t.Error("hard delete carried over to the next delete")
	}
	h.key(tcell.KeyEscape, 0)
	h.quit()
}

func TestPrdIsReadOnlyByDefault(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "prd", nil)
	h.waitFor("mode", "read-only", "--allow-protected-writes")
	h.key(tcell.KeyCtrlD, 0)
	h.waitFor("refused", "Deleting is disabled in prd", "--allow-protected-writes")
	if strings.Contains(h.text(), "will be deleted") {
		t.Error("delete plan opened in prd without --allow-protected-writes")
	}
	// Even if the UI were bypassed, the client itself refuses to write.
	if err := h.app.Session.Orca.Delete(context.Background(), "ServiceRequest", "sr-2", false); err != fhir.ErrReadOnly {
		t.Errorf("client.Delete in prd = %v, want fhir.ErrReadOnly", err)
	}
	h.quit()
	if got := h.deletes.List(); got != "" {
		t.Errorf("prd received DELETEs: %s", got)
	}
}

func TestPrdWritesNeedFlagAndStrongerConfirmation(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "prd", func(app *ui.App) { app.Session.AllowProtectedWrites = true })
	h.waitFor("mode", "PRD WRITES ENABLED")
	h.key(tcell.KeyCtrlD, 0)
	h.waitFor("plan", "DELETE ServiceRequest/sr-2 from ORCA prd/fxc", "Type 'delete prd' and press enter")
	h.key(tcell.KeyEnter, 0)
	h.typeText("delete") // the non-prd phrase is not enough
	h.key(tcell.KeyEnter, 0)
	h.waitFor("mismatch", "Nothing deleted", "did not match 'delete prd'")
	if got := h.deletes.List(); got != "" {
		t.Errorf("deleted in prd without the prd phrase: %s", got)
	}
	h.key(tcell.KeyEscape, 0)
	h.waitFor("back", "9 related resources")
	h.quit()
}

func TestPlatformClientNeverWrites(t *testing.T) {
	t.Parallel()
	h := startUI(t, func(app *ui.App) { app.Connect("act", "fxc") })
	h.waitFor("list", "2 ServiceRequests loaded")
	c, _ := h.app.Session.NewPlatformClient("act")
	if err := c.Delete(context.Background(), "CarePlan", "pf-cp-1", true); err != fhir.ErrReadOnly {
		t.Errorf("platform client Delete = %v, want fhir.ErrReadOnly", err)
	}
	h.quit()
}

// A QuestionnaireResponse goes exactly when a Task referencing it goes.
func TestQuestionnaireResponseFollowsItsTask(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.key(tcell.KeyCtrlD, 0)
	h.waitFor("plan", "7 resource(s) will be deleted", "qr-1", "deleted with Task/t-sub, which references it")

	// Keep Task/t-sub (the one referencing qr-1): the response is kept with it, and cannot be
	// selected on its own.
	h.selectRow("t-sub")
	h.key(tcell.KeyRune, ' ')
	h.waitFor("task and response kept", "5 resource(s) will be deleted", "kept: Task/t-sub (which references it) is kept")
	h.selectRow("qr-1")
	h.key(tcell.KeyRune, ' ')
	h.waitFor("response cannot be selected alone", "5 resource(s) will be deleted")

	h.key(tcell.KeyEnter, 0)
	h.typeText("delete")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("deleted", "Deleted 5 resource(s).")
	if got := h.deletes.List(); strings.Contains(got, "qr-1") || strings.Contains(got, "Task/t-sub ") {
		t.Errorf("kept Task or its QuestionnaireResponse was deleted: %s", got)
	}
	h.quit()
}

// Without backupDir in the configuration a hard delete keeps no copy: the phrase says so, the
// shorter phrase is refused, and nothing is written locally.
func TestHardDeleteWithoutBackupDirSaysSo(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", func(app *ui.App) { app.Session.BackupRoot = "" })
	h.key(tcell.KeyCtrlD, 0)
	h.waitFor("plan", "Type 'delete' and press enter") // a soft delete needs no backup
	h.key(tcell.KeyRune, 'h')
	h.waitFor("hard on", "7 resource(s) will be HARD deleted", "and no backup is kept",
		"Type 'hard delete without backup' and press enter")

	h.key(tcell.KeyEnter, 0)
	h.typeText("hard delete")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("mismatch", "Nothing deleted", "did not match 'hard delete without backup'")
	if got := h.deletes.List(); got != "" {
		t.Fatalf("deleted with the phrase that promises a backup: %s", got)
	}

	h.key(tcell.KeyEnter, 0)
	h.typeText("hard delete without backup")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("deleted", "Hard deleted 7 resource(s).", "No backup was kept.")
	h.quit()
}
