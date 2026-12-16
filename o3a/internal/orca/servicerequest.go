package orca

import (
	"context"
	"encoding/json"
	"fmt"
	"o3a/internal/fhir"
	"strings"
)

// ServiceRequest is the flattened view of a FHIR ServiceRequest shown in the table.
type ServiceRequest struct {
	ID        string
	Status    string
	Intent    string
	Code      string
	Subject   string
	Requester string
	Performer string
	Reason    string
	// Encounter and WorkflowID tie the request to the source system. A ServiceRequest normally
	// carries at least one of them; see MissingLink.
	Encounter  string // ServiceRequest.encounter: its identifier, else reference or display
	WorkflowID string // the identifier whose system ends in /workflow/workflow-id
	Updated    string
	Raw        json.RawMessage

	Search string // lower-cased haystack for filtering
}

type fhirCoding struct {
	Code    string `json:"code"`
	Display string `json:"display"`
}

type fhirConcept struct {
	Text   string       `json:"text"`
	Coding []fhirCoding `json:"coding"`
}

func (c fhirConcept) label() string {
	if c.Text != "" {
		return c.Text
	}
	for _, cd := range c.Coding {
		if cd.Display != "" {
			return cd.Display
		}
	}
	for _, cd := range c.Coding {
		if cd.Code != "" {
			return cd.Code
		}
	}
	return ""
}

type fhirRef struct {
	Reference  string `json:"reference"`
	Display    string `json:"display"`
	Identifier struct {
		Value string `json:"value"`
	} `json:"identifier"`
}

func ParseServiceRequest(raw json.RawMessage) (*ServiceRequest, error) {
	var r struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Intent string `json:"intent"`
		Meta   struct {
			LastUpdated string `json:"lastUpdated"`
		} `json:"meta"`
		Identifier []struct {
			System string `json:"system"`
			Value  string `json:"value"`
		} `json:"identifier"`
		Encounter       fhirRef       `json:"encounter"`
		Code            fhirConcept   `json:"code"`
		Subject         fhirRef       `json:"subject"`
		Requester       fhirRef       `json:"requester"`
		Performer       []fhirRef     `json:"performer"`
		ReasonReference []fhirRef     `json:"reasonReference"`
		ReasonCode      []fhirConcept `json:"reasonCode"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}

	var performers, reasons []string
	for _, p := range r.Performer {
		if v := fhir.FirstNonEmpty(p.Display, p.Identifier.Value, p.Reference); v != "" {
			performers = append(performers, v)
		}
	}
	for _, rc := range r.ReasonCode {
		if v := rc.label(); v != "" {
			reasons = append(reasons, v)
		}
	}
	for _, rr := range r.ReasonReference {
		if v := fhir.FirstNonEmpty(rr.Display, rr.Reference, rr.Identifier.Value); v != "" {
			reasons = append(reasons, v)
		}
	}

	updated := fmtTime(r.Meta.LastUpdated)

	sr := &ServiceRequest{
		ID:        r.ID,
		Status:    r.Status,
		Intent:    r.Intent,
		Code:      r.Code.label(),
		Subject:   fhir.FirstNonEmpty(r.Subject.Identifier.Value, r.Subject.Reference, r.Subject.Display),
		Requester: fhir.FirstNonEmpty(r.Requester.Display, r.Requester.Identifier.Value, r.Requester.Reference),
		Performer: strings.Join(performers, ", "),
		Reason:    strings.Join(reasons, ", "),
		Encounter: fhir.FirstNonEmpty(r.Encounter.Identifier.Value, r.Encounter.Reference, r.Encounter.Display),
		Updated:   updated,
		Raw:       raw,
	}
	for _, id := range r.Identifier {
		if strings.HasSuffix(strings.ToLower(id.System), workflowIDSystemSuffix) && id.Value != "" {
			sr.WorkflowID = id.Value
			break
		}
	}
	sr.Search = strings.ToLower(strings.Join(sr.Columns(), "\x00"))
	return sr, nil
}

// workflowIDSystemSuffix identifies the workflow id among ServiceRequest.identifier, e.g.
// http://sts.zorgplatform.online/ws/claims/2017/07/workflow/workflow-id.
const workflowIDSystemSuffix = "/workflow/workflow-id"

// MissingLinkText is shown where the encounter / workflow id would be when both are absent.
const MissingLinkText = "⚠ no encounter or workflow id"

// MissingLink reports that the ServiceRequest has neither an encounter nor a workflow id.
func (s *ServiceRequest) MissingLink() bool { return s.Encounter == "" && s.WorkflowID == "" }

// Link renders the encounter and/or workflow id for the list, or the warning when both are absent.
func (s *ServiceRequest) Link() string {
	var parts []string
	if s.Encounter != "" {
		parts = append(parts, "enc: "+s.Encounter)
	}
	if s.WorkflowID != "" {
		parts = append(parts, "wf: "+s.WorkflowID)
	}
	if len(parts) == 0 {
		return MissingLinkText
	}
	return strings.Join(parts, ", ")
}

var SRHeaders = []string{"ID", "STATUS", "INTENT", "CODE", "SUBJECT", "REQUESTER", "PERFORMER", "REASON", "ENCOUNTER / WORKFLOW", "UPDATED"}

// SRLinkColumn is the index of the encounter / workflow id column in SRHeaders and Columns.
const SRLinkColumn = 8

func (s *ServiceRequest) Columns() []string {
	return []string{s.ID, s.Status, s.Intent, s.Code, s.Subject, s.Requester, s.Performer, s.Reason, s.Link(), s.Updated}
}

// FirstServiceRequestPage is the URL of the first page, newest first.
func FirstServiceRequestPage(c *fhir.Client) string {
	return c.Base + "/ServiceRequest?_count=500&_sort=-_lastUpdated"
}

// ServiceRequestPage fetches one search page and returns its resources plus the next page URL ("" when done).
func ServiceRequestPage(ctx context.Context, c *fhir.Client, url string) (items []*ServiceRequest, next string, err error) {
	raws, next, err := c.BundlePage(ctx, url)
	if err != nil {
		return nil, "", err
	}
	for _, raw := range raws {
		sr, err := ParseServiceRequest(raw)
		if err != nil {
			return nil, "", fmt.Errorf("invalid ServiceRequest: %w", err)
		}
		items = append(items, sr)
	}
	return items, next, nil
}
