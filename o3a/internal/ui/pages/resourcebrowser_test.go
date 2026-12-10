package pages

import (
	"errors"
	"o3a/internal/fhir"
	"o3a/internal/ui"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestBrowseResourcesByHierarchy(t *testing.T) {
	t.Parallel()
	h := openList(t, "act", nil)
	h.key(tcell.KeyRune, 'b')
	// The top-level types, each with how many the store holds.
	text := h.waitFor("roots", "Browse FHIR resources (ORCA act/fxc)", "RESOURCE TYPE", "Patient", "Organization", "Practitioner",
		"PlanDefinition", "Questionnaire", "AuditEvent", "SearchParameter", "Top-level resource types")
	for _, child := range []string{"ServiceRequest ", "CarePlan ", "Task ", "Condition "} {
		if strings.Contains(strings.SplitN(text, "RESOURCE TYPE", 2)[1], child) {
			t.Errorf("%q is not a top-level type", strings.TrimSpace(child))
		}
	}
	h.waitLine("count", "Patient ", " 1 ")

	h.key(tcell.KeyEnter, 0) // Patient
	h.waitFor("patients", "Patient[1]", "p2", "999990002 Jan Jansen", "1 Patient")
	h.key(tcell.KeyEnter, 0)
	// One Patient: its details, and what hangs under it with counts.
	text = h.waitFor("patient", "Patient/p2 (ORCA act/fxc)", "BSN:", "999990002", "↳ under it", "ServiceRequest.subject",
		"CarePlan.subject", "Task.patient", "Condition.subject", "Observation.subject", "Flag.subject")
	h.waitLine("count", "ServiceRequest.subject", " 2 ")

	h.key(tcell.KeyEnter, 0) // ServiceRequests of the Patient
	h.waitFor("patient's servicerequests", "Patient/p2 › ServiceRequest[2]", "sr-1", "sr-2")
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0) // sr-2
	h.waitFor("servicerequest", "ServiceRequest/sr-2 (ORCA act/fxc)", "Patient/p2 › ServiceRequest/sr-2",
		"↳ under it", "Task.focus", "→ points at", "Patient/p2", "ServiceRequest.subject")

	h.key(tcell.KeyEnter, 0) // its Tasks
	h.waitFor("tasks", "ServiceRequest/sr-2 › Task[2]", "t-main", "t-sub2")
	h.key(tcell.KeyEnter, 0) // t-main
	text = h.waitFor("task", "Task/t-main (ORCA act/fxc)", "Patient/p2 › ServiceRequest/sr-2 › Task/t-main", "Task.part-of",
		"ServiceRequest/sr-2", "Task.focus", "Patient/p2", "Task.for", "CarePlan/cp-1", "Task.basedOn")
	h.waitLine("count", "Task.part-of", " 2 ")

	// Following a reference upward: the Patient the Task is for, read by id.
	for i := 0; i < 3; i++ {
		h.key(tcell.KeyDown, 0) // part-of -> CarePlan/cp-1 -> ServiceRequest/sr-2 -> Patient/p2
	}
	h.key(tcell.KeyEnter, 0)
	// The trail is shortened to its last three steps.
	h.waitFor("patient via reference", "Patient/p2 (ORCA act/fxc)", "… › ServiceRequest/sr-2 › Task/t-main › Patient/p2", "ServiceRequest.subject")

	h.key(tcell.KeyRune, 'd')
	h.waitFor("json", "Patient/p2 (ORCA act/fxc)", `"family": "Jansen"`)
	h.key(tcell.KeyEscape, 0)

	for i := 0; i < 7; i++ { // patient, task, tasks, servicerequest, servicerequests, patient, patients
		h.key(tcell.KeyEscape, 0)
	}
	h.waitFor("roots again", "Browse FHIR resources (ORCA act/fxc)")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("the enrollment list is still there", "ServiceRequests(act/fxc)[2]", "2 ServiceRequests loaded")
	h.quit()
	if h.deletes.List() != "" || h.puts.List() != "" {
		t.Errorf("browsing wrote: orca %q platform %q", h.deletes.List(), h.puts.List())
	}
}

func lineWith(text, part string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, part) {
			return l
		}
	}
	return ""
}

// <tab> on the first page switches between the ORCA store of the tenant and the platform store of
// the environment; everything below then browses the store it was opened in.
func TestBrowseTogglesBetweenTheOrcaAndThePlatformStore(t *testing.T) {
	t.Parallel()
	h := openList(t, "act", nil)
	h.key(tcell.KeyRune, 'b')
	h.waitFor("orca roots", "Browse FHIR resources (ORCA act/fxc)", "Top-level resource types of the ORCA store")
	h.expectKeys("orca roots", []string{"<tab>", "Switch to the platform store"}, nil)

	h.key(tcell.KeyTab, 0)
	text := h.waitFor("platform roots", "Browse FHIR resources (platform act)", "Top-level resource types of the platform store", "Patient")
	h.expectKeys("platform roots", []string{"<tab>", "Switch to the ORCA store"}, nil)
	if strings.Contains(text, "ORCA act/fxc") {
		t.Error("the title still names the ORCA store")
	}

	h.key(tcell.KeyEnter, 0) // the platform store's Patients
	h.waitFor("platform patients", "Patient[1]", "pf-p1", "Jan Jansen")
	h.key(tcell.KeyEnter, 0)
	text = h.waitFor("platform patient", "Patient/pf-p1 (platform act)", "CarePlan.subject")
	h.waitLine("count", "CarePlan.subject", " 2 ")
	h.key(tcell.KeyDown, 0) // ServiceRequest -> CarePlan
	h.key(tcell.KeyEnter, 0)
	h.waitFor("platform careplans", "Patient/pf-p1 › CarePlan[2]", "pf-cp-1", "pf-cp-2")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("platform careplan", "CarePlan/pf-cp-1 (platform act)", "→ points at", "Patient/pf-p1", "Condition/c1")
	h.key(tcell.KeyRune, 'd')
	h.waitFor("json", "CarePlan/pf-cp-1 (platform act)", "event-basedOn")
	h.key(tcell.KeyEscape, 0)
	for i := 0; i < 4; i++ { // careplan, careplans, patient, patients
		h.key(tcell.KeyEscape, 0)
	}

	// Back on the first page it is still the platform store; <tab> returns to the ORCA store.
	h.waitFor("platform roots again", "Browse FHIR resources (platform act)")
	h.key(tcell.KeyTab, 0)
	h.waitFor("orca roots again", "Browse FHIR resources (ORCA act/fxc)")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("orca patients", "Patient[1]", "p2", "999990002 Jan Jansen")
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)
	h.waitFor("list", "2 ServiceRequests loaded")
	h.quit()
	if h.deletes.List() != "" || h.puts.List() != "" {
		t.Errorf("browsing wrote: orca %q platform %q", h.deletes.List(), h.puts.List())
	}
}

// An environment without a platform store: the toggle says so and stays on the ORCA store.
func TestBrowseToggleWithoutAPlatformStore(t *testing.T) {
	t.Parallel()
	h := openList(t, "act", func(app *ui.App) {
		app.Session.NewPlatformClient = func(env string) (*fhir.Client, error) {
			return nil, errors.New(`no platform store (platformUrl) configured for env "` + env + `"`)
		}
	})
	h.key(tcell.KeyRune, 'b')
	h.waitFor("orca roots", "Browse FHIR resources (ORCA act/fxc)")
	h.key(tcell.KeyTab, 0)
	h.waitFor("refused", "no platform store (platformUrl) configured", "Browse FHIR resources (ORCA act/fxc)")
	h.quit()
}
