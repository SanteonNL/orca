package pages

import (
	"strings"

	"o3a/internal/fhir"
	"o3a/internal/orca"
	"o3a/internal/ui"
)

func init() { register(openTask, "Task") }

// openTask opens the task page: task details plus the platform CarePlans that reference the Task.
func openTask(app *ui.App, sc srContext, task *orca.Resource) {
	openPlatformPage(app, sc, task, task.TaskDetails(), taskPatientBSN(task, sc.Rows()), task.ID)
}

// taskPatientBSN finds the BSN of the Task's patient: Task.for when it carries the BSN itself,
// otherwise the ORCA Patient that Task.for points at, taken from the ServiceRequest's related
// resources. A Task without Task.for falls back to the ServiceRequest's only Patient.
func taskPatientBSN(task *orca.Resource, related []*orca.Resource) string {
	if bsn := task.TaskBSN(); bsn != "" {
		return bsn
	}
	var patients []*orca.Resource
	for _, r := range related {
		if r.Type == "Patient" && r.Raw != nil {
			patients = append(patients, r)
		}
	}
	bsn := ""
	forRef := fhir.DigStr(task.Doc, "for", "reference")
	for _, p := range patients {
		if forRef != "" && strings.HasSuffix(forRef, p.Key()) {
			bsn = p.BSN()
		}
	}
	if bsn == "" && forRef == "" && len(patients) == 1 {
		bsn = patients[0].BSN()
	}
	return bsn
}
