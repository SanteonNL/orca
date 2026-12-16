package pages

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestCarePlanPages(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.selectRow("cp-1")
	h.key(tcell.KeyEnter, 0)
	// The ORCA CarePlan: details on top (under the ServiceRequest panel), activities below.
	// Task/t-main belongs to this ServiceRequest, Task/t-other is somebody else's.
	h.waitFor("orca careplan", "ServiceRequest/sr-2 ", "CarePlan/cp-1 (ORCA act/fxc)", "Title:", "Zorgplan", "Status:", "active",
		"Activities[2]", "ACTIVITY", "NOTE", "Task/t-main", "accepted", "Task.focus → this ServiceRequest",
		"Task/t-other", "not part of this ServiceRequest", "2 item(s)")
	h.key(tcell.KeyRune, 'd')
	h.waitFor("orca careplan json", "CarePlan/cp-1 (ORCA act/fxc)", `"title": "Zorgplan"`)
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related", "9 related resources")

	// A platform CarePlan, from the patient page: <enter> now shows details, <d> the JSON.
	h.selectRow("p2")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("patient page", "Platform CarePlans(act)[2]")
	h.key(tcell.KeyEnter, 0)
	// The Patient panel stays on top, the CarePlan comes below it.
	text := h.waitFor("platform careplan", "ServiceRequest/sr-2 ", "Patient/p2 (ORCA act/fxc)", "BSN:", "999990002", "Jan Jansen",
		"CarePlan/pf-cp-1 (platform act)", "Addresses:", "COPD", "Subject:", "Patient/pf-p1",
		"ORCA Task (event-basedOn):", "t-main", "Activities[0]")
	if strings.Contains(text, "Platform CarePlans(act)") {
		t.Error("the CarePlan list is still showing")
	}
	if strings.Index(text, "Patient/p2 (ORCA act/fxc)") > strings.Index(text, "CarePlan/pf-cp-1 (platform act)") {
		t.Error("the Patient panel must be above the CarePlan")
	}
	h.key(tcell.KeyEscape, 0)
	h.waitFor("back on patient page", "Platform CarePlans(act)[2]")
	h.quit()
	if got := h.deletes.List(); got != "" {
		t.Errorf("viewing CarePlans wrote to the store: %s", got)
	}
}
