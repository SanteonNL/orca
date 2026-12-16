package platform

import (
	"context"

	"o3a/internal/fhir"
	"o3a/internal/orca"
)

// CarePlanStatuses are the statuses a FHIR R4 CarePlan can have.
var CarePlanStatuses = []string{
	"draft", "active", "on-hold", "revoked", "completed", "entered-in-error", "unknown",
}

// TerminalCarePlanStatus reports CarePlan statuses that normally are not left again.
func TerminalCarePlanStatus(status string) bool {
	return status == "completed" || status == "revoked" || status == "entered-in-error"
}

// SetCarePlanStatus changes the status of one platform CarePlan (c must be the platform client)
// and returns the status it had and the version it has now. See orca.UpdateStatus for how.
func SetCarePlanStatus(ctx context.Context, c *fhir.Client, carePlanID, status string) (previous, version string, err error) {
	return orca.UpdateStatus(ctx, c, "CarePlan", carePlanID, status, CarePlanStatuses)
}
