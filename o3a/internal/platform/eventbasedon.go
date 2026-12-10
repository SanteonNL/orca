// Package platform holds what o3a knows about the platform FHIR store: the CarePlans of a
// patient, the event-basedOn extension that links a platform CarePlan to an ORCA Task, and the
// changes that touch both stores (moving and retargeting that link, a CarePlan's status).
// It builds on orca; orca knows nothing about the platform.
package platform

import (
	"slices"
	"sort"
	"strings"

	"o3a/internal/fhir"
)

// The event-basedOn extension is how a platform CarePlan points at the ORCA Task it is based on.

const eventBasedOnURL = "http://hl7.org/fhir/StructureDefinition/event-basedOn"

// isEventBasedOn reports whether ext is an event-basedOn extension, whatever it references.
func isEventBasedOn(ext any) bool {
	return strings.HasSuffix(strings.ToLower(fhir.DigStr(ext, "url")), "event-basedon")
}

// isEventBasedOnFor reports whether ext is an event-basedOn extension referencing Task taskID.
func isEventBasedOnFor(ext any, taskID string) bool {
	if !strings.HasSuffix(strings.ToLower(fhir.DigStr(ext, "url")), "event-basedon") {
		return false
	}
	ref := fhir.DigStr(ext, "valueReference", "reference")
	i := strings.LastIndex(ref, "Task/")
	return i >= 0 && strings.SplitN(ref[i+len("Task/"):], "/", 2)[0] == taskID
}

// taskIDOf returns the Task id a reference ends in ("" when it is not a Task reference).
func taskIDOf(reference string) string {
	i := strings.LastIndex(reference, "Task/")
	if i < 0 {
		return ""
	}
	return strings.SplitN(reference[i+len("Task/"):], "/", 2)[0]
}

// eventBasedOnTasks returns the Task ids referenced by event-basedOn extensions anywhere in the resource.
func eventBasedOnTasks(v any) []string {
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case []any:
			for _, e := range t {
				walk(e)
			}
		case map[string]any:
			if u, _ := t["url"].(string); strings.HasSuffix(strings.ToLower(u), "event-basedon") {
				ref := fhir.DigStr(t, "valueReference", "reference")
				if i := strings.LastIndex(ref, "Task/"); i >= 0 {
					if id := strings.SplitN(ref[i+len("Task/"):], "/", 2)[0]; id != "" && !slices.Contains(out, id) {
						out = append(out, id)
					}
				}
			}
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(v)
	sort.Strings(out)
	return out
}
