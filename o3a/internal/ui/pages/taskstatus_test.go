package pages

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"o3a/internal/fakefhir"
	"o3a/internal/fhir"
	"o3a/internal/ui"
)

func TestChangeTaskStatus(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.expectKeys("page with a Task", []string{"<s>", "Task status"}, nil)
	for i := 0; i < 3; i++ {
		h.key(tcell.KeyDown, 0) // -> t-main (accepted)
	}
	h.key(tcell.KeyRune, 's')
	// The cursor starts on the current status (the list scrolls, so not every status is on screen).
	h.waitFor("status page", "CHANGE Task status (ORCA act/fxc)", "Task/t-main (ORCA act/fxc)", "Current:", "accepted",
		"Set the status of Task/t-main to", "(current)", "Type 'set' and press enter")

	h.key(tcell.KeyEnter, 0) // the current status: nothing to do
	h.waitFor("same status", "Nothing to change", "already has status accepted")

	h.selectRow("on-hold")
	h.waitFor("picked", "New:", "on-hold")
	h.key(tcell.KeyEnter, 0)
	h.typeText("yes")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("mismatch", "Nothing changed", "did not match 'set'")
	if got := h.deletes.List(); got != "" {
		t.Fatalf("wrote without confirmation: %s", got)
	}

	h.key(tcell.KeyEnter, 0)
	h.typeText("set")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("changed", "Status changed.", "status accepted → on-hold", "Task/t-main is now version 4; the previous version stays in the store's history.")
	if got := h.deletes.List(); got != "PUT Task/t-main status=on-hold" {
		t.Errorf("ORCA writes = %q", got)
	}
	if got := h.puts.List(); got != "" {
		t.Errorf("platform store was written to: %q", got)
	}
	h.noLocalFiles()

	h.key(tcell.KeyEscape, 0) // back on the reloaded ServiceRequest page
	h.waitFor("related reloaded", "9 related resources", "on-hold")
	h.quit()
}

func TestChangeTaskStatusFromTheTaskPage(t *testing.T) {
	t.Parallel()
	h := openTaskPage(t, "act", nil)
	h.expectKeys("page with a Task", []string{"<s>", "Task status"}, nil)
	h.key(tcell.KeyRune, 's')
	h.waitFor("status page", "Set the status of Task/t-main to", "(current)")
	h.key(tcell.KeyUp, 0) // accepted -> received
	h.key(tcell.KeyEnter, 0)
	h.typeText("set")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("changed", "status accepted → received")
	// Only the ORCA Task - not the platform CarePlan the page lists, nor anything else there.
	if h.deletes.List() != "PUT Task/t-main status=received" || h.puts.List() != "" {
		t.Errorf("writes: orca %q platform %q", h.deletes.List(), h.puts.List())
	}
	h.key(tcell.KeyEscape, 0) // past the task page, back to the reloaded ServiceRequest page
	h.waitFor("related reloaded", "9 related resources", "received")
	h.quit()
}

func TestChangeTaskStatusNeedsATaskAndWriteAccess(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.key(tcell.KeyDown, 0) // -> the Patient
	h.key(tcell.KeyRune, 's')
	h.waitFor("not a task", "Select a Task in the list to change its status")
	h.quit()

	h = openRelatedOfSR2(t, "prd", nil)
	for i := 0; i < 3; i++ {
		h.key(tcell.KeyDown, 0)
	}
	h.key(tcell.KeyRune, 's')
	h.waitFor("protected", "Modifying data is disabled in prd")
	h.quit()
	if got := h.deletes.List(); got != "" {
		t.Errorf("writes = %q", got)
	}

	// On the patient page the key is about the selected platform CarePlan, never about a Task.
	h = openPatientPage(t, "act")
	h.key(tcell.KeyRune, 's')
	text := h.waitFor("careplan status page", "CHANGE CarePlan status")
	if strings.Contains(text, "CHANGE Task status") {
		t.Error("a Task status page opened from the patient page")
	}
	h.key(tcell.KeyEscape, 0)
	h.waitFor("patient page", "Platform CarePlans(act)[2]")
	h.quit()
}

// Whatever the UI does, the platform store client refuses to update a Task - also where writes
// are enabled. CarePlans there can still be updated (moving an event-basedOn extension).
func TestPlatformTaskIsNeverChanged(t *testing.T) {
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
	for _, typ := range []string{"Task", "Patient", "ServiceRequest"} {
		if _, err := platformClient.Update(context.Background(), typ, "x", []byte(`{}`), "1"); !errors.Is(err, fhir.ErrUpdateForbidden) {
			t.Errorf("platform Update(%s) = %v, want ErrUpdateForbidden", typ, err)
		}
	}
	if _, err := platformClient.Update(context.Background(), "CarePlan", "pf-cp-2", []byte(`{"resourceType":"CarePlan","id":"pf-cp-2"}`), "2"); err != nil {
		t.Errorf("platform CarePlan update must still work: %v", err)
	}
	h.quit()
	if got := h.puts.List(); got != "CarePlan/pf-cp-2" {
		t.Errorf("platform PUTs = %q", got)
	}
}

// A refusal by the store leaves the page usable: pick again and it works. Leaving afterwards
// reloads the ServiceRequest page, since the refusal showed our picture of the Task was stale.
func TestTaskStatusRefusalCanBeRetried(t *testing.T) {
	t.Parallel()
	var orcaSrv *httptest.Server
	h := openRelatedOfSR2WithStore(t, "act", func(app *ui.App, srv *httptest.Server) { orcaSrv = srv })
	for i := 0; i < 3; i++ {
		h.key(tcell.KeyDown, 0) // -> t-main, shown as accepted
	}
	// Meanwhile somebody else moves the Task to in-progress.
	other := fakefhir.Client(orcaSrv)
	other.AllowWrites = true
	if _, err := other.Update(context.Background(), "Task", "t-main", []byte(`{"resourceType":"Task","id":"t-main","status":"in-progress"}`), "3"); err != nil {
		t.Fatal(err)
	}

	h.key(tcell.KeyRune, 's')
	h.waitFor("status page", "Current:", "accepted")
	h.selectRow("in-progress")
	h.key(tcell.KeyEnter, 0)
	h.typeText("set")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("refused", "Nothing changed", "already has status in-progress", "pick a status to try again")

	h.selectRow("on-hold")
	h.waitFor("picked again", "New:", "on-hold")
	h.key(tcell.KeyEnter, 0)
	h.typeText("set")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("changed", "Status changed.", "status in-progress → on-hold")
	if got := h.deletes.List(); got != "PUT Task/t-main status=in-progress PUT Task/t-main status=on-hold" {
		t.Errorf("ORCA writes = %q", got)
	}
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related reloaded", "9 related resources", "on-hold")
	h.quit()
}

// A refusal alone, without a later success, still reloads on the way out.
func TestTaskStatusRefusalReloadsOnLeaving(t *testing.T) {
	t.Parallel()
	var orcaSrv *httptest.Server
	h := openRelatedOfSR2WithStore(t, "act", func(app *ui.App, srv *httptest.Server) { orcaSrv = srv })
	for i := 0; i < 3; i++ {
		h.key(tcell.KeyDown, 0)
	}
	other := fakefhir.Client(orcaSrv)
	other.AllowWrites = true
	if _, err := other.Update(context.Background(), "Task", "t-main", []byte(`{"resourceType":"Task","id":"t-main","status":"in-progress"}`), "3"); err != nil {
		t.Fatal(err)
	}
	h.key(tcell.KeyRune, 's')
	h.waitFor("status page", "Current:", "accepted")
	for i := 0; i < 4; i++ {
		h.key(tcell.KeyDown, 0)
	}
	h.key(tcell.KeyEnter, 0)
	h.typeText("set")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("refused", "already has status in-progress")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related shows the store's status", "9 related resources", "in-progress")
	h.quit()
}

// The update is sent but never answered. <esc> aborts the wait; the page must not claim that
// nothing changed, and leaving reloads the ServiceRequest page (also from the task page).
func TestTaskStatusUnansweredUpdateIsReportedAsUnknown(t *testing.T) {
	t.Parallel()
	var aborted chan string
	h := startUI(t, func(app *ui.App) {
		orcaSrv, _ := fakefhir.StoreRecording(t)
		blocking, ch := fakefhir.Blocking(t, orcaSrv, func(r *http.Request) bool {
			return r.Method == http.MethodPut && r.URL.Path == "/Task/t-main"
		})
		aborted = ch
		app.Session.NewClient = func(env, tenant string) (*fhir.Client, error) { return fakefhir.Client(blocking), nil }
		app.Connect("act", "fxc")
	})
	h.waitFor("list", "2 ServiceRequests loaded")
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0)
	h.waitFor("related", "9 related resources")
	h.selectRow("t-main")
	h.key(tcell.KeyEnter, 0) // the task page
	h.waitFor("task page", "Task/t-main (ORCA act/fxc)")
	h.key(tcell.KeyRune, 's')
	h.waitFor("status page", "(current)")
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0)
	h.typeText("set")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("applying", "Applying…", "<esc> to cancel")

	h.key(tcell.KeyEscape, 0) // cancels the request, does not leave the page
	text := h.waitFor("unknown", "Outcome unknown", "the store did not confirm the change",
		"unknown: status may be rejected or still accepted")
	fakefhir.ExpectAbort(t, aborted, "/Task/t-main")
	if strings.Contains(text, "Nothing changed") {
		t.Error("an unanswered update was reported as nothing changed")
	}

	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0) // locked: no second attempt on an unknown state
	h.waitFor("still unknown", "Outcome unknown")
	h.key(tcell.KeyEscape, 0) // past the task page, straight to the reloaded ServiceRequest page
	h.waitFor("related reloaded", "ServiceRequest/sr-2 ", "9 related resources")
	h.quit()
}
