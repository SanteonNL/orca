package orca

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"o3a/internal/fhir"
)

// This file describes how the resources of a store hang together, for browsing it top-down.
//
// FHIR has no containment: a child points at its parent (a Condition at its Patient), so the
// tree is not stored anywhere. It is defined here instead: which types are starting points,
// and for each type which other types point at it and through which search parameter.

// RootType is a resource type browsing starts from: one that does not hang under another.
type RootType struct {
	Type string
	What string // one line on what it is
}

// RootTypes are the top-level types, in display order.
var RootTypes = []RootType{
	{"Patient", "the subject of nearly everything: requests, plans, tasks, clinical data"},
	{"Organization", "care providers; their practitioner roles hang under them"},
	{"Practitioner", "people; their practitioner roles hang under them"},
	{"PlanDefinition", "templates for care plans, shared by all patients"},
	{"Questionnaire", "question lists, shared by all patients; their responses hang under them"},
	{"AuditEvent", "log of who did what (can be very large)"},
	{"SearchParameter", "custom searches defined on the store"},
}

// ChildLink says that resources of type Child point at their parent through search parameter
// Param, so "the parent's children of that type" is the search Child?Param=<parent>.
type ChildLink struct {
	Child string
	Param string
	// Canonical: the child refers to the parent by its canonical url (Questionnaire,
	// PlanDefinition) instead of by "Type/id".
	Canonical bool
}

// childLinks is the hierarchy: parent type -> the types that hang under it.
var childLinks = map[string][]ChildLink{
	"Patient": {
		{Child: "ServiceRequest", Param: "subject"},
		{Child: "CarePlan", Param: "subject"},
		{Child: "Task", Param: "patient"},
		{Child: "Condition", Param: "subject"},
		{Child: "Observation", Param: "subject"},
		{Child: "Flag", Param: "subject"},
		{Child: "QuestionnaireResponse", Param: "subject"},
	},
	"ServiceRequest": {{Child: "Task", Param: "focus"}},
	"CarePlan":       {{Child: "Task", Param: "based-on"}},
	"Task":           {{Child: "Task", Param: "part-of"}},
	"Organization":   {{Child: "PractitionerRole", Param: "organization"}},
	"Practitioner":   {{Child: "PractitionerRole", Param: "practitioner"}},
	"Questionnaire":  {{Child: "QuestionnaireResponse", Param: "questionnaire", Canonical: true}},
	"PlanDefinition": {{Child: "CarePlan", Param: "instantiates-canonical", Canonical: true}},
}

// Children is one group of child resources of a parent: a search, not yet run.
type Children struct {
	Type  string // the child type
	Via   string // the search parameter pointing at the parent
	Query string // e.g. "Task?focus=ServiceRequest%2Fsr-1"; contains ids or canonical urls only
}

// ChildrenOf returns the groups of resources that hang under r according to the hierarchy.
func ChildrenOf(r *Resource) []Children {
	var out []Children
	for _, link := range childLinks[r.Type] {
		value := r.Key()
		if link.Canonical {
			// Stores differ in what they put in the child: the canonical url when the parent
			// has one, otherwise the plain reference.
			value = fhir.FirstNonEmpty(fhir.DigStr(r.Doc, "url"), r.Key())
		}
		out = append(out, Children{Type: link.Child, Via: link.Param,
			Query: link.Child + "?" + link.Param + "=" + url.QueryEscape(value)})
	}
	return out
}

// Outgoing is a resource that r itself points at (its subject, requester, input, ...).
type Outgoing struct {
	Type, ID string
	Via      string // the element of r holding the reference
}

func (o Outgoing) Key() string { return o.Type + "/" + o.ID }

// OutgoingOf returns the distinct literal references of r, in the order of its elements.
func OutgoingOf(r *Resource, base string) []Outgoing {
	var out []Outgoing
	seen := map[string]bool{}
	for _, ref := range r.References(base) {
		key := ref.Type + "/" + ref.ID
		if seen[key] || key == r.Key() {
			continue
		}
		seen[key] = true
		out = append(out, Outgoing{Type: ref.Type, ID: ref.ID, Via: ref.Field})
	}
	return out
}

// GenericHeaders and GenericColumns list any resource without type-specific knowledge.
var GenericHeaders = []string{"ID", "STATUS", "SUMMARY", "UPDATED"}

func (r *Resource) GenericColumns() []string {
	return []string{r.ID, r.Status, r.Summary, r.Updated}
}

// DetailsOf returns the label/value pairs for any resource: the type's own details where o3a
// knows the type, a generic set otherwise.
func DetailsOf(r *Resource) [][2]string {
	switch r.Type {
	case "ServiceRequest":
		if sr, err := ParseServiceRequest(r.Raw); err == nil {
			return sr.Details()
		}
	case "Patient":
		return r.PatientDetails()
	case "Task":
		return r.TaskDetails()
	case "CarePlan":
		return r.CarePlanDetails("")
	case "Questionnaire":
		return r.QuestionnaireDetails()
	case "QuestionnaireResponse":
		return r.ResponseDetails()
	}
	doc := r.Doc
	return compact([][2]string{
		{"ID", r.ID},
		{"Status", r.Status},
		{"Summary", r.Summary},
		{"Subject", refLabel(doc["subject"])},
		{"Code", conceptLabel(doc["code"])},
		{"URL", fhir.DigStr(doc, "url")},
		{"Recorded", fmtTime(fhir.DigStr(doc, "recorded"))},
		{"Updated", r.Updated},
		{"Version", fhir.DigStr(doc, "meta", "versionId")},
	})
}

// FirstResourcePage is the URL of the first page of a search ("Patient", or
// "Task?focus=ServiceRequest%2Fx"), newest first.
func FirstResourcePage(c *fhir.Client, query string) string {
	sep := "&"
	if !strings.Contains(query, "?") {
		sep = "?"
	}
	return c.Base + "/" + query + sep + "_count=200&_sort=-_lastUpdated"
}

// ResourcePage fetches one search page of any type and returns its resources plus the next
// page URL ("" when done).
func ResourcePage(ctx context.Context, c *fhir.Client, pageURL string) (resources []*Resource, next string, err error) {
	raws, next, err := c.BundlePage(ctx, pageURL)
	if err != nil {
		return nil, "", err
	}
	for _, raw := range raws {
		r, err := ParseResource(raw)
		if err != nil {
			return nil, "", err
		}
		resources = append(resources, r)
	}
	return resources, next, nil
}

// ReadResource fetches one resource by type and id.
func ReadResource(ctx context.Context, c *fhir.Client, resourceType, id string) (*Resource, error) {
	raw, err := c.Read(ctx, resourceType, id)
	if err != nil {
		return nil, fmt.Errorf("reading %s/%s: %w", resourceType, id, err)
	}
	return ParseResource(raw)
}
