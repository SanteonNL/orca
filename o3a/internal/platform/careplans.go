package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"o3a/internal/fhir"
	"o3a/internal/orca"
)

// CarePlan is a CarePlan from the platform FHIR store.
type CarePlan struct {
	ID         string
	Status     string
	Conditions string // display text of the Conditions it addresses
	OrcaTasks  string // ORCA Task ids from event-basedOn extensions
	TaskIDs    []string
	Patient    string // platform Patient id
	Updated    string
	Raw        json.RawMessage
}

var CarePlanHeaders = []string{"ID", "STATUS", "CONDITION", "ORCA TASK (event-basedOn)", "PLATFORM PATIENT", "UPDATED"}

func (c *CarePlan) Columns() []string {
	return []string{c.ID, c.Status, c.Conditions, c.OrcaTasks, c.Patient, c.Updated}
}

// CarePlansByBSN resolves the platform Patient(s) for a BSN and returns their CarePlans.
// Call it on a client for the PLATFORM store.
//
// The BSN is only ever sent in the body of a POST _search, never in a URL. The paging link
// of that search is deliberately not followed: the server may echo the search parameters
// (and so the BSN) into the link's query string.
func CarePlansByBSN(ctx context.Context, c *fhir.Client, bsn string) (patientIDs []string, plans []*CarePlan, err error) {
	raws, _, err := c.PostSearch(ctx, "Patient", url.Values{
		"identifier": {orca.BSNSystem + "|" + bsn},
		"_elements":  {"id"},
		"_count":     {"100"},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("platform Patient search: %w", err)
	}
	for _, raw := range raws {
		p, err := orca.ParseResource(raw)
		if err != nil {
			return nil, nil, err
		}
		if p.Type == "Patient" && p.ID != "" {
			patientIDs = append(patientIDs, p.ID)
		}
	}

	// From here on only platform Patient ids are used, so plain GETs are fine.
	for _, pid := range patientIDs {
		res, err := orca.SearchAll(ctx, c, "CarePlan?subject="+url.QueryEscape("Patient/"+pid)+"&_include=CarePlan:condition&_count=200")
		if err != nil {
			return nil, nil, fmt.Errorf("platform CarePlan search: %w", err)
		}
		conditions := map[string]any{} // Condition id -> code
		for _, r := range res {
			if r.Type == "Condition" {
				conditions[r.ID] = r.Doc["code"]
			}
		}
		for _, r := range res {
			if r.Type == "CarePlan" {
				plans = append(plans, &CarePlan{
					ID:         r.ID,
					Status:     r.Status,
					Conditions: strings.Join(orca.CarePlanConditions(r.Doc, conditions), ", "),
					OrcaTasks:  strings.Join(eventBasedOnTasks(r.Doc), ", "),
					TaskIDs:    eventBasedOnTasks(r.Doc),
					Patient:    pid,
					Updated:    r.Updated,
					Raw:        r.Raw,
				})
			}
		}
	}
	return patientIDs, plans, nil
}
