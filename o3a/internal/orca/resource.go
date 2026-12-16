// Package orca holds what o3a knows about ORCA data: the resource models, how resources relate
// to a ServiceRequest, the platform-store lookups, and the delete and move rules.
package orca

import (
	"context"
	"encoding/json"
	"fmt"
	"o3a/internal/fhir"
	"slices"
	"sort"
	"strings"
	"time"
)

const BSNSystem = "http://fhir.nl/fhir/NamingSystem/bsn"

func fmtTime(ts string) string {
	if t, err := time.Parse(time.RFC3339, ts); err == nil {
		return t.Local().Format("2006-01-02 15:04:05")
	}
	return ts
}

// Resource is a generic view of any FHIR resource, shown in the "related" table.
type Resource struct {
	Type     string
	ID       string
	Status   string
	Relation string // how it relates to the selected ServiceRequest
	Depth    int    // nesting level in the Task tree (0 = not a subtask)
	Summary  string
	Updated  string
	Raw      json.RawMessage // nil when the resource is referenced but does not exist

	Doc map[string]any
}

var RelHeaders = []string{"TYPE", "ID", "STATUS", "RELATION", "SUMMARY", "UPDATED"}

func (r *Resource) Columns() []string {
	typ := r.Type
	if r.Depth > 0 {
		typ = strings.Repeat("  ", r.Depth-1) + "└─ " + typ // subtasks are drawn as a tree under their parent
	}
	return []string{typ, r.ID, r.Status, r.Relation, r.Summary, r.Updated}
}

func (r *Resource) Key() string { return r.Type + "/" + r.ID }

func conceptLabel(v any) string {
	return fhir.FirstNonEmpty(fhir.DigStr(v, "text"), fhir.DigStr(v, "coding", "display"), fhir.DigStr(v, "coding", "code"))
}

// humanName renders the first HumanName of a resource ("" when name is not a HumanName list).
func humanName(doc map[string]any) string {
	if _, ok := doc["name"].([]any); !ok {
		return ""
	}
	var parts []string
	given, _ := fhir.Dig(doc, "name", "given").([]any)
	for _, g := range given {
		if s, ok := g.(string); ok {
			parts = append(parts, s)
		}
	}
	parts = append(parts, fhir.DigStr(doc, "name", "family"))
	return fhir.FirstNonEmpty(fhir.DigStr(doc, "name", "text"), strings.TrimSpace(strings.Join(parts, " ")))
}

func summarize(doc map[string]any) string {
	if doc["resourceType"] == "Patient" {
		given, _ := fhir.Dig(doc, "name", "given").([]any)
		first := ""
		if len(given) > 0 {
			first, _ = given[0].(string)
		}
		name := fhir.FirstNonEmpty(fhir.DigStr(doc, "name", "text"), strings.TrimSpace(first+" "+fhir.DigStr(doc, "name", "family")))
		return strings.TrimSpace(fhir.DigStr(doc, "identifier", "value") + " " + name)
	}
	return fhir.FirstNonEmpty(
		conceptLabel(doc["code"]),
		fhir.DigStr(doc, "title"),
		fhir.DigStr(doc, "name"),
		fhir.DigStr(doc, "description"),
		fhir.DigStr(doc, "focus", "display"),
		fhir.DigStr(doc, "questionnaire"),
		fhir.DigStr(doc, "input", "valueReference", "reference"),
		conceptLabel(fhir.Dig(doc, "category")),
		humanName(doc), // Practitioner
		strings.TrimSpace(fhir.FirstNonEmpty(fhir.DigStr(doc, "practitioner", "display"), refLabel(doc["practitioner"]))+" "+
			fhir.FirstNonEmpty(fhir.DigStr(doc, "organization", "display"), refLabel(doc["organization"]))), // PractitionerRole
		strings.TrimSpace(fhir.FirstNonEmpty(fhir.DigStr(doc, "type", "display"), fhir.DigStr(doc, "type", "code"))+" "+
			fhir.DigStr(doc, "action")+" "+refLabel(fhir.Dig(doc, "entity", "what"))), // AuditEvent
	)
}

func ParseResource(raw json.RawMessage) (*Resource, error) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("invalid resource: %w", err)
	}
	return &Resource{
		Type:    fhir.DigStr(doc, "resourceType"),
		ID:      fhir.DigStr(doc, "id"),
		Status:  fhir.DigStr(doc, "status"),
		Summary: summarize(doc),
		Updated: fmtTime(fhir.DigStr(doc, "meta", "lastUpdated")),
		Raw:     raw,
		Doc:     doc,
	}, nil
}

type reference struct {
	Type, ID string
	Field    string // top-level element holding the reference, e.g. "basedOn"
}

// references returns every literal reference ("Type/id") inside the resource.
// Logical references (identifier only), contained (#x) and urn: references are skipped.
func (r *Resource) References(base string) []reference {
	var out []reference
	var walk func(field string, v any)
	walk = func(field string, v any) {
		switch t := v.(type) {
		case []any:
			for _, e := range t {
				walk(field, e)
			}
		case map[string]any:
			if s, ok := t["reference"].(string); ok {
				if m := fhir.LiteralRef.FindStringSubmatch(strings.TrimPrefix(s, base+"/")); m != nil {
					out = append(out, reference{Type: m[1], ID: m[2], Field: field})
				}
			}
			for _, e := range t {
				walk(field, e)
			}
		}
	}
	fields := make([]string, 0, len(r.Doc))
	for f := range r.Doc {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	for _, f := range fields {
		walk(f, r.Doc[f])
	}
	return out
}

// searchAll runs a search and follows every page.
// SearchAll runs a search and follows its paging links, returning every resource found.
func SearchAll(ctx context.Context, c *fhir.Client, query string) ([]*Resource, error) {
	var out []*Resource
	for next := c.Base + "/" + query; next != ""; {
		raws, n, err := c.BundlePage(ctx, next)
		if err != nil {
			return nil, err
		}
		for _, raw := range raws {
			r, err := ParseResource(raw)
			if err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		next = n
	}
	return out, nil
}

func chunks[T any](items []T, size int) [][]T {
	var out [][]T
	for len(items) > size {
		out, items = append(out, items[:size]), items[size:]
	}
	if len(items) > 0 {
		out = append(out, items)
	}
	return out
}

// refLabel renders a Reference as "Type/id", falling back to its identifier or display.
func refLabel(v any) string {
	return fhir.FirstNonEmpty(fhir.DigStr(v, "reference"), fhir.DigStr(v, "identifier", "value"), fhir.DigStr(v, "display"))
}

func refLabels(v any) string {
	var out []string
	list, _ := v.([]any)
	for _, e := range list {
		if l := refLabel(e); l != "" && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return strings.Join(out, ", ")
}

func compact(details [][2]string) [][2]string {
	var out [][2]string
	for _, kv := range details {
		if kv[1] != "" {
			out = append(out, kv)
		}
	}
	return out
}

// patientBSN returns the BSN of a Patient resource ("" when it has none).
func patientBSN(doc map[string]any) string {
	ids, _ := doc["identifier"].([]any)
	for _, id := range ids {
		if fhir.DigStr(id, "system") == BSNSystem {
			return fhir.DigStr(id, "value")
		}
	}
	return ""
}

func (r *Resource) BSN() string { return patientBSN(r.Doc) }

// CarePlanConditions resolves CarePlan.addresses to display text, via contained or _included Conditions.
func CarePlanConditions(cp map[string]any, included map[string]any) []string {
	var out []string
	addresses, _ := cp["addresses"].([]any)
	for _, a := range addresses {
		ref := fhir.DigStr(a, "reference")
		label := fhir.DigStr(a, "display")
		if strings.HasPrefix(ref, "#") {
			contained, _ := cp["contained"].([]any)
			for _, res := range contained {
				if fhir.DigStr(res, "id") == ref[1:] {
					label = fhir.FirstNonEmpty(conceptLabel(fhir.Dig(res, "code")), label)
				}
			}
		} else if i := strings.LastIndex(ref, "Condition/"); i >= 0 {
			id := strings.SplitN(ref[i+len("Condition/"):], "/", 2)[0]
			label = fhir.FirstNonEmpty(conceptLabel(included[id]), label, ref)
		}
		if label != "" && !slices.Contains(out, label) {
			out = append(out, label)
		}
	}
	return out
}
