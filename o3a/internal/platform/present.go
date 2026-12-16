package platform

import (
	"strings"

	"o3a/internal/orca"
)

// CarePlanDetails is orca's CarePlan panel for a platform CarePlan: the same rows, plus the ORCA
// Tasks it is based on (its event-basedOn extensions), right after "Based on".
func CarePlanDetails(r *orca.Resource, conditions string) [][2]string {
	details := r.CarePlanDetails(conditions)
	tasks := strings.Join(eventBasedOnTasks(r.Doc), ", ")
	if tasks == "" {
		return details
	}
	row := [2]string{"ORCA Task (event-basedOn)", tasks}
	at := len(details)
	for i, d := range details {
		if d[0] == "Activities" || d[0] == "Created" || d[0] == "Updated" || d[0] == "Version" {
			at = i
			break
		}
	}
	return append(details[:at:at], append([][2]string{row}, details[at:]...)...)
}
