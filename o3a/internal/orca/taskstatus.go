package orca

import (
	"context"

	"o3a/internal/fhir"
)

// TaskStatuses are the statuses a FHIR R4 Task can have, in workflow order.
var TaskStatuses = []string{
	"draft", "requested", "received", "accepted", "rejected", "ready",
	"cancelled", "in-progress", "on-hold", "failed", "completed", "entered-in-error",
}

// TerminalTaskStatus reports Task statuses that normally are not reopened.
func TerminalTaskStatus(status string) bool {
	switch status {
	case "completed", "cancelled", "failed", "rejected", "entered-in-error":
		return true
	}
	return false
}

// SetTaskStatus changes the status of one ORCA Task (c must be the ORCA client) and returns
// the status it had and the version it has now. See UpdateStatus for how.
func SetTaskStatus(ctx context.Context, c *fhir.Client, taskID, status string) (previous, version string, err error) {
	return UpdateStatus(ctx, c, "Task", taskID, status, TaskStatuses)
}
