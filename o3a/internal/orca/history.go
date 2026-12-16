package orca

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"o3a/internal/fhir"
)

// Version is one version of a resource from its history.
type Version struct {
	VersionID string
	Change    string // "created", "updated" or "deleted"
	When      string
	Status    string
	Summary   string
	Raw       json.RawMessage // for a deletion only a stub (id, meta)
	Deleted   bool
}

var HistoryHeaders = []string{"VERSION", "CHANGE", "WHEN", "STATUS", "SUMMARY"}

func (v *Version) Columns() []string {
	return []string{v.VersionID, v.Change, v.When, v.Status, v.Summary}
}

// History returns every version of one resource, newest first. The history says what changed
// and when, not who did it: for that see AuditTrail.
func History(ctx context.Context, c *fhir.Client, resourceType, id string) ([]*Version, error) {
	if !fhir.LiteralRef.MatchString(resourceType + "/" + id) {
		return nil, fmt.Errorf("invalid resource reference %q", resourceType+"/"+id)
	}
	var out []*Version
	for next := c.Base + "/" + resourceType + "/" + id + "/_history?_count=200"; next != ""; {
		entries, n, err := c.HistoryPage(ctx, next)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			v := &Version{VersionID: e.VersionID, When: fmtTime(e.LastModified), Raw: e.Resource, Change: "updated"}
			switch e.Method {
			case "DELETE":
				v.Change, v.Deleted = "deleted", true
			case "POST":
				v.Change = "created"
			}
			if r, err := ParseResource(e.Resource); err == nil && !v.Deleted {
				v.Status, v.Summary = r.Status, r.Summary
			}
			out = append(out, v)
		}
		next = n
	}
	// Newest first, whatever order the store used. Version ids are numbers on Azure; fall back
	// to the order received when they are not.
	sort.SliceStable(out, func(i, j int) bool {
		a, errA := strconv.Atoi(out[i].VersionID)
		b, errB := strconv.Atoi(out[j].VersionID)
		return errA == nil && errB == nil && a > b
	})
	if len(out) > 0 && out[len(out)-1].Change == "updated" {
		out[len(out)-1].Change = "created" // the oldest version, also when it was created with PUT
	}
	return out, nil
}

// Change is one difference between two versions of a resource.
type Change struct {
	Path   string // e.g. "status" or "input[0].valueReference.reference"
	Before string // "" when the element was added
	After  string // "" when the element was removed
}

var DiffHeaders = []string{"ELEMENT", "BEFORE", "AFTER"}

func (c Change) Columns() []string { return []string{c.Path, c.Before, c.After} }

// Diff lists what differs between two versions of a resource, element by element.
// meta.versionId and meta.lastUpdated change with every version and are left out. older may
// be nil (the first version): everything then counts as added.
func Diff(older, newer json.RawMessage) []Change {
	before, after := flatten(older), flatten(newer)
	paths := map[string]bool{}
	for p := range before {
		paths[p] = true
	}
	for p := range after {
		paths[p] = true
	}
	var out []Change
	for p := range paths {
		if p == "meta.versionId" || p == "meta.lastUpdated" {
			continue
		}
		if before[p] != after[p] {
			out = append(out, Change{Path: p, Before: before[p], After: after[p]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// flatten turns a JSON document into element path -> value, one entry per leaf.
func flatten(raw json.RawMessage) map[string]string {
	out := map[string]string{}
	if len(raw) == 0 {
		return out
	}
	doc, err := fhir.DecodeExact(raw)
	if err != nil {
		return out
	}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch t := v.(type) {
		case map[string]any:
			for k, e := range t {
				sub := k
				if path != "" {
					sub = path + "." + k
				}
				walk(sub, e)
			}
		case []any:
			for i, e := range t {
				walk(path+"["+strconv.Itoa(i)+"]", e)
			}
		case string:
			out[path] = t
		default:
			b, _ := json.Marshal(t)
			out[path] = string(b)
		}
	}
	walk("", doc)
	return out
}

var AuditHeaders = []string{"RECORDED", "ACTION", "WHAT", "OUTCOME", "WHO", "SOURCE"}

// AuditColumns are the cells of an AuditEvent in an audit trail, matching AuditHeaders.
func (r *Resource) AuditColumns() []string {
	doc := r.Doc
	action := map[string]string{"C": "create", "R": "read", "U": "update", "D": "delete", "E": "execute"}[fhir.DigStr(doc, "action")]
	outcome := map[string]string{"0": "success", "4": "minor failure", "8": "serious failure", "12": "major failure"}[fhir.DigStr(doc, "outcome")]
	what := strings.TrimSpace(fhir.FirstNonEmpty(fhir.DigStr(doc, "type", "display"), fhir.DigStr(doc, "type", "code")) + " " +
		fhir.FirstNonEmpty(fhir.DigStr(doc, "subtype", "display"), fhir.DigStr(doc, "subtype", "code")))
	var who []string
	agents, _ := doc["agent"].([]any)
	for _, a := range agents {
		name := fhir.FirstNonEmpty(fhir.DigStr(a, "who", "display"), fhir.DigStr(a, "name"),
			fhir.DigStr(a, "who", "identifier", "value"), fhir.DigStr(a, "who", "reference"), fhir.DigStr(a, "altId"))
		if name != "" && !slices.Contains(who, name) {
			who = append(who, name)
		}
	}
	source := fhir.FirstNonEmpty(fhir.DigStr(doc, "source", "observer", "display"),
		fhir.DigStr(doc, "source", "observer", "identifier", "value"), fhir.DigStr(doc, "source", "observer", "reference"), fhir.DigStr(doc, "source", "site"))
	return []string{
		fmtTime(fhir.DigStr(doc, "recorded")),
		fhir.FirstNonEmpty(action, fhir.DigStr(doc, "action")),
		what,
		fhir.FirstNonEmpty(outcome, fhir.DigStr(doc, "outcome")),
		strings.Join(who, ", "),
		source,
	}
}

// AuditTrailQuery is the search for the AuditEvents that mention one resource: who read or
// changed it, and when. It contains the resource reference only.
func AuditTrailQuery(resourceType, id string) string {
	return "AuditEvent?entity=" + url.QueryEscape(resourceType+"/"+id)
}
