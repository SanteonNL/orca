package platform

import (
	"context"
	"errors"
	"fmt"

	"o3a/internal/fhir"
	"o3a/internal/orca"
)

// MoveOutcome reports what MoveEventBasedOn did. Steps is filled even when it fails halfway.
type MoveOutcome struct {
	Steps   []string // one line per step: done, skipped or failed
	Applied int      // number of resources actually updated
}

// moveEventBasedOn moves the event-basedOn extension that references ORCA Task taskID from
// platform CarePlan fromID to platform CarePlan toID, and when that succeeded sets the ORCA Task
// to "in-progress". It has no rules about the CarePlans' own statuses: they are neither
// required nor changed.
//
// All three resources are re-read first, so decisions and the If-Match version locks are based
// on current data. Preconditions (nothing is changed when one fails):
//   - both CarePlans exist and have the same subject Patient;
//   - the source CarePlan carries a top-level event-basedOn extension for the Task;
//   - the Task exists in the ORCA store.
//
// Order: 1. add to target (skipped if it already references the Task), 2. remove from source,
// 3. Task -> in-progress (skipped if already). It stops at the first failure.
func MoveEventBasedOn(ctx context.Context, orcaClient, platformClient *fhir.Client, taskID, fromID, toID string) (*MoveOutcome, error) {
	out := &MoveOutcome{}
	if fromID == toID {
		return out, errors.New("source and target CarePlan are the same")
	}

	type res struct {
		client *fhir.Client
		typ    string
		id     string
		Doc    map[string]any
	}
	load := func(c *fhir.Client, typ, id string) (*res, error) {
		raw, err := c.Read(ctx, typ, id)
		if err != nil {
			return nil, fmt.Errorf("reading %s/%s: %w", typ, id, err)
		}
		doc, err := fhir.DecodeExact(raw)
		if err != nil {
			return nil, err
		}
		return &res{client: c, typ: typ, id: id, Doc: doc}, nil
	}
	from, err := load(platformClient, "CarePlan", fromID)
	if err != nil {
		return out, err
	}
	to, err := load(platformClient, "CarePlan", toID)
	if err != nil {
		return out, err
	}
	task, err := load(orcaClient, "Task", taskID)
	if err != nil {
		return out, err
	}

	// Preconditions.
	fromPatient, toPatient := orca.SubjectPatientID(from.Doc), orca.SubjectPatientID(to.Doc)
	if fromPatient == "" || fromPatient != toPatient {
		return out, fmt.Errorf("the CarePlans do not belong to the same platform Patient (%q vs %q)", fromPatient, toPatient)
	}
	fromExts, _ := from.Doc["extension"].([]any)
	var moving any
	var remaining []any
	for _, ext := range fromExts {
		if moving == nil && isEventBasedOnFor(ext, taskID) {
			moving = ext
			continue
		}
		remaining = append(remaining, ext)
	}
	if moving == nil {
		return out, fmt.Errorf("CarePlan/%s no longer has an event-basedOn extension for Task/%s", fromID, taskID)
	}
	toExts, _ := to.Doc["extension"].([]any)
	toHasIt := false
	for _, ext := range toExts {
		toHasIt = toHasIt || isEventBasedOnFor(ext, taskID)
	}
	taskStatus := fhir.DigStr(task.Doc, "status")

	// Planned resources.
	if !toHasIt {
		to.Doc["extension"] = append(toExts, moving)
	}
	if len(remaining) == 0 {
		delete(from.Doc, "extension")
	} else {
		from.Doc["extension"] = remaining
	}
	task.Doc["status"] = "in-progress"

	planned := map[*res][]byte{}
	for _, r := range []*res{to, from, task} {
		body, err := fhir.EncodeExact(r.Doc)
		if err != nil {
			return out, err
		}
		planned[r] = body
	}

	steps := []struct {
		r    *res
		what string
		skip string
	}{
		{to, "add event-basedOn → Task/" + taskID + " to CarePlan/" + toID, ""},
		{from, "remove event-basedOn → Task/" + taskID + " from CarePlan/" + fromID, ""},
		{task, "set ORCA Task/" + taskID + " status " + taskStatus + " → in-progress", ""},
	}
	if toHasIt {
		steps[0].skip = "CarePlan/" + toID + " already references the Task"
	}
	if taskStatus == "in-progress" {
		steps[2].skip = "Task is already in-progress"
	}
	for i, st := range steps {
		n := fmt.Sprintf("%d/%d", i+1, len(steps))
		if st.skip != "" {
			out.Steps = append(out.Steps, n+" skipped: "+st.skip)
			continue
		}
		after, err := st.r.client.Update(ctx, st.r.typ, st.r.id, planned[st.r], fhir.DigStr(st.r.Doc, "meta", "versionId"))
		if err != nil {
			out.Steps = append(out.Steps, n+" FAILED: "+st.what)
			return out, fmt.Errorf("step %s (%s) failed: %w", n, st.what, err)
		}
		out.Applied++
		out.Steps = append(out.Steps, n+" done: "+st.what+nowVersion(after))
	}
	return out, nil
}

// nowVersion describes the version an update produced, for a step line (" (now version 8)").
func nowVersion(after []byte) string {
	if v := orca.VersionOf(after); v != "" {
		return " (now version " + v + ")"
	}
	return ""
}
