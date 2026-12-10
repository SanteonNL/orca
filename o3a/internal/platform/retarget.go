package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"o3a/internal/fhir"
	"o3a/internal/orca"
)

// RetargetOutcome reports what RetargetCarePlan did. Steps is filled even when it fails halfway.
type RetargetOutcome struct {
	Steps   []string // one line per step: done, skipped, failed or unknown
	Applied int      // resources known to have been updated
	Unknown bool     // an update was sent but not answered: it may or may not have been applied
}

// RetargetCarePlan makes platform CarePlan carePlanID reference ORCA Task taskID through its
// event-basedOn extension, also when it references another Task now. Afterwards the Task is set
// to "in-progress", and the Task the CarePlan referenced before, when it exists in this ORCA
// store, to "cancelled".
//
// Everything is re-read first. Nothing is changed when a precondition fails:
//   - the CarePlan belongs to one of patientIDs (the platform Patients of the Task's patient);
//   - it has at most one event-basedOn extension, and that does not reference the Task already;
//   - the Task exists in the ORCA store;
//   - the address to write is known (see below).
//
// event-basedOn holds a full address such as https://host/orca/cps/<tenant>/Task/<id>, which
// cannot be derived from the configuration. It is taken, in this order, from: another CarePlan
// of the patient that already references this Task (its whole reference is copied); the
// CarePlan's own current reference, when that is one of this tenant; another reference of this
// tenant among the patient's CarePlans. Without any of those the retarget is refused.
//
// Order: 1. the CarePlan, 2. the Task -> in-progress, 3. the old Task -> cancelled. It stops
// at the first failure.
func RetargetCarePlan(ctx context.Context, orcaClient, platformClient *fhir.Client, tenant, taskID, carePlanID string, patientIDs []string) (*RetargetOutcome, error) {
	out := &RetargetOutcome{}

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

	cp, err := load(platformClient, "CarePlan", carePlanID)
	if err != nil {
		return out, err
	}
	task, err := load(orcaClient, "Task", taskID)
	if err != nil {
		return out, err
	}

	// Preconditions on the CarePlan.
	patient := orca.SubjectPatientID(cp.Doc)
	if patient == "" || !slices.Contains(patientIDs, patient) {
		return out, fmt.Errorf("CarePlan/%s does not belong to the platform Patient of this Task (subject Patient/%s)", carePlanID, patient)
	}
	exts, _ := cp.Doc["extension"].([]any)
	at := -1
	for i, ext := range exts {
		if !isEventBasedOn(ext) {
			continue
		}
		if at >= 0 {
			return out, fmt.Errorf("CarePlan/%s has more than one event-basedOn extension; it is not clear which to replace", carePlanID)
		}
		at = i
	}
	oldRef, oldTaskID := "", ""
	if at >= 0 {
		oldRef = fhir.DigStr(exts[at], "valueReference", "reference")
		oldTaskID = taskIDOf(oldRef)
	}
	if oldTaskID == taskID {
		return out, fmt.Errorf("CarePlan/%s already references Task/%s", carePlanID, taskID)
	}

	// The new reference.
	newRef, source, err := retargetReference(ctx, platformClient, tenant, taskID, patient, carePlanID, oldRef)
	if err != nil {
		return out, err
	}

	// The Task the CarePlan referenced before: only when it exists in this ORCA store.
	var old *res
	if oldTaskID != "" {
		old, err = load(orcaClient, "Task", oldTaskID)
		var status *fhir.StatusError
		switch {
		case errors.As(err, &status) && (status.Code == http.StatusNotFound || status.Code == http.StatusGone):
			old = nil // not a Task of this store (any more): nothing to cancel
		case err != nil:
			return out, err
		}
	}

	// Planned resources.
	newExt := map[string]any{"url": eventBasedOnURL, "valueReference": newRef}
	if at >= 0 {
		if m, ok := exts[at].(map[string]any); ok {
			m["valueReference"] = newRef // keep the extension where it is, with its own url spelling
		} else {
			exts[at] = newExt
		}
	} else {
		cp.Doc["extension"] = append(exts, newExt)
	}
	taskStatus := fhir.DigStr(task.Doc, "status")
	task.Doc["status"] = "in-progress"
	oldStatus := ""
	if old != nil {
		oldStatus = fhir.DigStr(old.Doc, "status")
		old.Doc["status"] = "cancelled"
	}

	involved := []*res{cp, task}
	if old != nil {
		involved = append(involved, old)
	}
	planned := map[*res][]byte{}
	for _, r := range involved {
		body, err := fhir.EncodeExact(r.Doc)
		if err != nil {
			return out, err
		}
		planned[r] = body
	}

	change := "add event-basedOn → Task/" + taskID + " to CarePlan/" + carePlanID
	if oldTaskID != "" {
		change = "CarePlan/" + carePlanID + ": event-basedOn Task/" + oldTaskID + " → Task/" + taskID
	}
	steps := []struct {
		r    *res
		what string
		skip string
	}{
		{cp, change + " (address taken from " + source + ")", ""},
		{task, "set ORCA Task/" + taskID + " status " + taskStatus + " → in-progress", ""},
		{old, "set old ORCA Task/" + oldTaskID + " status " + oldStatus + " → cancelled", ""},
	}
	if taskStatus == "in-progress" {
		steps[1].skip = "Task/" + taskID + " is already in-progress"
	}
	switch {
	case oldTaskID == "":
		steps[2].skip = "the CarePlan referenced no Task before"
	case old == nil:
		steps[2].skip = "old Task/" + oldTaskID + " does not exist in this ORCA store"
	case oldStatus == "cancelled":
		steps[2].skip = "old Task/" + oldTaskID + " is already cancelled"
	}
	for i, st := range steps {
		n := fmt.Sprintf("%d/%d", i+1, len(steps))
		if st.skip != "" {
			out.Steps = append(out.Steps, n+" skipped: "+st.skip)
			continue
		}
		after, err := st.r.client.Update(ctx, st.r.typ, st.r.id, planned[st.r], fhir.DigStr(st.r.Doc, "meta", "versionId"))
		if err != nil {
			// The store (or the client) saying no is definite; anything else happened after the
			// request went out, so the update may have been applied.
			var rejected *fhir.StatusError
			if errors.As(err, &rejected) || errors.Is(err, fhir.ErrReadOnly) || errors.Is(err, fhir.ErrUpdateForbidden) {
				out.Steps = append(out.Steps, n+" FAILED: "+st.what)
				return out, fmt.Errorf("step %s (%s) failed: %w", n, st.what, err)
			}
			out.Unknown = true
			out.Steps = append(out.Steps, n+" UNKNOWN: "+st.what)
			return out, fmt.Errorf("step %s (%s): %w: %v", n, st.what, orca.ErrOutcomeUnknown, err)
		}
		out.Applied++
		out.Steps = append(out.Steps, n+" done: "+st.what+nowVersion(after))
	}
	return out, nil
}

// retargetReference builds the valueReference that makes an event-basedOn extension point at
// Task taskID, and says where the address came from. See RetargetCarePlan for the order.
func retargetReference(ctx context.Context, platformClient *fhir.Client, tenant, taskID, patientID, carePlanID, oldRef string) (map[string]any, string, error) {
	plans, err := orca.SearchAll(ctx, platformClient, "CarePlan?subject="+url.QueryEscape("Patient/"+patientID)+"&_count=200")
	if err != nil {
		return nil, "", fmt.Errorf("reading the patient's CarePlans: %w", err)
	}
	ofTenant := func(ref string) bool { return strings.Contains(ref, "/"+tenant+"/Task/") }
	withTask := func(ref string) map[string]any {
		return map[string]any{"reference": ref[:strings.LastIndex(ref, "Task/")] + "Task/" + taskID, "type": "Task"}
	}

	// 1. Another CarePlan that references this very Task: copy its reference as it is.
	tenantRef, tenantFrom := "", ""
	for _, p := range plans {
		if p.Type != "CarePlan" || p.ID == carePlanID {
			continue
		}
		exts, _ := p.Doc["extension"].([]any)
		for _, ext := range exts {
			if !isEventBasedOn(ext) {
				continue
			}
			ref := fhir.DigStr(ext, "valueReference", "reference")
			if taskIDOf(ref) == taskID {
				if vr, ok := fhir.Dig(ext, "valueReference").(map[string]any); ok {
					copied := map[string]any{}
					for k, v := range vr {
						copied[k] = v
					}
					return copied, "CarePlan/" + p.ID + ", which references this Task", nil
				}
			}
			if tenantRef == "" && ofTenant(ref) {
				tenantRef, tenantFrom = ref, "CarePlan/"+p.ID
			}
		}
	}
	// 2. The CarePlan's own reference, when it is one of this tenant.
	if ofTenant(oldRef) {
		return withTask(oldRef), "its current reference", nil
	}
	// 3. Another reference of this tenant among the patient's CarePlans.
	if tenantRef != "" {
		return withTask(tenantRef), tenantFrom + ", a reference of tenant " + tenant, nil
	}
	return nil, "", fmt.Errorf("the address for Task/%s is unknown: none of this patient's platform CarePlans has an event-basedOn reference of tenant %q to take it from", taskID, tenant)
}
