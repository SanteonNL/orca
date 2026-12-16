package pages

import (
	"o3a/internal/ui"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestUIFlow(t *testing.T) {
	t.Parallel()
	h := startUI(t, func(app *ui.App) { app.PickEnv() })
	waitFor, key := h.waitFor, h.key

	waitFor("env prompt", "Environment?", "dev", "prd")
	key(tcell.KeyRune, '3') // act
	waitFor("tenant prompt", "Tenant? (act)", "dmo")
	key(tcell.KeyRune, '1') // fxc
	// sr-1 has an encounter; sr-2 has neither encounter nor workflow id and gets the warning.
	waitFor("list", "ServiceRequests(act/fxc)[2]", "sr-1", "Telemonitoring", "COPD [x]", "sr-2", "2 ServiceRequests loaded",
		"ENCOUNTER / WORKFLOW", "enc: ENC-77", "⚠ no encounter or workflow id", "⚠ 1 without encounter or workflow id")
	if warn, ok := h.colourOf("⚠ no encounter"), h.colourOf("enc: ENC-77"); warn != tcell.ColorOrangeRed || ok == tcell.ColorOrangeRed {
		t.Errorf("warning colour %v, normal value colour %v", warn, ok)
	}

	key(tcell.KeyRune, '/')
	for _, r := range "completed" {
		key(tcell.KeyRune, r)
	}
	text := waitFor("filtered", "ServiceRequests(act/fxc)[1]", "sr-2")
	if strings.Contains(text, "sr-1") {
		t.Error("filter did not hide sr-1")
	}
	key(tcell.KeyEnter, 0)  // leave filter input
	key(tcell.KeyRune, 'd') // JSON of selected row
	waitFor("detail", "ServiceRequest/sr-2", `"resourceType": "ServiceRequest"`)
	key(tcell.KeyEscape, 0)

	key(tcell.KeyEnter, 0) // related resources of sr-2
	text = waitFor("related", "ServiceRequest/sr-2 ", "Status:", "Subject:", "Patient/p2", "Related resources[9]", "selected", "Warning:", "⚠ no encounter or workflow id",
		"999990002 Jan Jansen", "referenced by ServiceRequest.subject, Task.for",
		"Zorgplan", "referenced by Task.basedOn",
		"t-main", "Task.focus → this ServiceRequest", "└─ Task", "t-sub", "part of Task/t-main",
		"  └─ Questionnaire", "  └─ QuestionnaireResponse",
		"Intake", "qr-gone", "(not found)", "9 related resources")
	// Both subtasks must be marked as such: t-sub2 comes back from the focus search itself
	// (like real ORCA subtasks), t-sub only from the part-of search.
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "t-sub") && !(strings.Contains(line, "└─ Task") && strings.Contains(line, "part of Task/t-main")) {
			t.Errorf("subtask row not marked as part of its parent: %s", strings.TrimSpace(line))
		}
	}
	// The Questionnaire and the responses hang under Task/t-sub, the Task that references them,
	// one level deeper than that subtask.
	lines := strings.Split(text, "\n")
	row := func(id string) int {
		for i, l := range lines {
			if strings.Contains(l, " "+id+" ") {
				return i
			}
		}
		t.Fatalf("no row for %s", id)
		return -1
	}
	if !(row("t-sub") < row("q-1") && row("q-1") < row("qr-1") && row("qr-1") < row("qr-gone")) {
		t.Error("Questionnaire and responses are not listed directly under their Task")
	}
	for _, id := range []string{"q-1", "qr-1", "qr-gone"} {
		if l := lines[row(id)]; !strings.Contains(l, "  └─ Questionnaire") {
			t.Errorf("%s is not drawn as a child of its Task: %s", id, strings.TrimSpace(l))
		}
	}
	if strings.Contains(text, "t-other") {
		t.Error("pulled in a Task of another ServiceRequest via the CarePlan")
	}
	key(tcell.KeyDown, 0)  // sr-2 -> p2
	key(tcell.KeyEnter, 0) // patient page
	waitFor("patient", "ServiceRequest/sr-2 ", "Intent:", "Patient/p2 (ORCA act/fxc)", "BSN:", "999990002", "Jan Jansen", "1950-01-02", "male",
		"Platform CarePlans(act)[2]", "pf-cp-1", "COPD", "t-main", "pf-p1", "pf-cp-2", "Hartfalen",
		"2 platform CarePlans for 1 platform Patient(s)")
	key(tcell.KeyDown, 0)
	key(tcell.KeyRune, 'd')
	waitFor("platform careplan detail", "CarePlan/pf-cp-2 (platform act)", `"status": "draft"`)
	key(tcell.KeyEscape, 0) // back to patient page
	waitFor("patient again", "Platform CarePlans(act)[2]")
	key(tcell.KeyEscape, 0) // back to related
	waitFor("related after patient", "Related resources[9]", "9 related resources")
	for i := 0; i < 2; i++ {
		key(tcell.KeyDown, 0) // p2 -> cp-1 -> t-main
	}
	key(tcell.KeyEnter, 0) // task page: BSN comes from the ORCA Patient that Task.for points at
	text = waitFor("task", "ServiceRequest/sr-2 ", "Intent:", "Task/t-main (ORCA act/fxc)", "Focus:", "ServiceRequest/sr-2", "For:", "Patient/p2",
		"Based on:", "CarePlan/cp-1", "Platform CarePlans referencing this Task(act)[1]", "pf-cp-1", "COPD",
		"1 of the patient's 2 platform CarePlans reference this Task")
	if strings.Contains(text, "pf-cp-2") {
		t.Error("task page lists a platform CarePlan that does not reference the Task")
	}
	key(tcell.KeyRune, 'd')
	waitFor("task careplan detail", "CarePlan/pf-cp-1 (platform act)", "event-basedOn")
	key(tcell.KeyEscape, 0)
	key(tcell.KeyEscape, 0) // back to related
	waitFor("related after task", "Related resources[9]", "9 related resources")
	key(tcell.KeyDown, 0) // t-main -> t-sub2: no Task.for, falls back to the only Patient; no CarePlan references it
	key(tcell.KeyEnter, 0)
	waitFor("subtask", "Task/t-sub2 (ORCA act/fxc)", "Part of:", "Task/t-main",
		"Platform CarePlans referencing this Task(act)[0]", "0 of the patient's 2 platform CarePlans reference this Task")
	key(tcell.KeyEscape, 0)
	waitFor("related after subtask", "9 related resources")

	key(tcell.KeyDown, 0)
	key(tcell.KeyDown, 0) // t-sub2 -> t-sub -> q-1
	key(tcell.KeyEnter, 0)
	waitFor("questionnaire", "ServiceRequest/sr-2 ", "Intent:", "Questionnaire/q-1 (ORCA act/fxc)", "Title:", "Intake", "Questions[4]",
		"LINK ID", "ANSWER OPTIONS", "Rookt u?", "boolean", "yes", "Klachten", "group",
		"  Hoe benauwd bent u?", "choice", "Niet | Erg", "  Gewicht", "quantity", "4 item(s)")
	key(tcell.KeyEscape, 0)
	waitFor("related after questionnaire", "9 related resources")
	key(tcell.KeyDown, 0) // -> qr-1
	key(tcell.KeyEnter, 0)
	// Question texts come from the Questionnaire, since the response only has linkIds.
	text = waitFor("response", "ServiceRequest/sr-2 ", "Intent:", "QuestionnaireResponse/qr-1 (ORCA act/fxc)", "Questionnaire:", "http://example.org/Questionnaire/intake",
		"Subject:", "Patient/p2", "Answers[4]", "Rookt u?", "no", "Klachten", "  Hoe benauwd bent u?", "Erg", "  Gewicht", "81.5 kg")
	key(tcell.KeyRune, 'd')
	waitFor("response json", "QuestionnaireResponse/qr-1 (ORCA act/fxc)", `"valueBoolean": false`)
	key(tcell.KeyEscape, 0)
	key(tcell.KeyEscape, 0)
	waitFor("related after response", "9 related resources")
	for i := 0; i < 3; i++ {
		key(tcell.KeyUp, 0) // qr-1 -> q-1 -> t-sub -> t-sub2
	}
	key(tcell.KeyUp, 0)
	key(tcell.KeyRune, 'd')
	waitFor("related detail", "Task/t-main", `"status": "accepted"`)
	key(tcell.KeyEscape, 0) // back to related
	waitFor("related again", "Related resources[9]")
	key(tcell.KeyEscape, 0) // back to list
	key(tcell.KeyEscape, 0) // clears the filter
	waitFor("back", "ServiceRequests(act/fxc)[2]", "sr-1")

	h.quit()
	if got := h.deletes.List(); got != "" {
		t.Errorf("browsing must never delete, got DELETEs: %s", got)
	}
}
