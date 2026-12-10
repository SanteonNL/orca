package orca

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"o3a/internal/fakefhir"
	"o3a/internal/fhir"
	"strings"
	"testing"
)

func TestClientPagesAndRefreshesToken(t *testing.T) {
	c := fakefhir.Client(fakefhir.Store(t))
	var all []*ServiceRequest
	for url := FirstServiceRequestPage(c); url != ""; {
		items, next, err := ServiceRequestPage(context.Background(), c, url)
		if err != nil {
			t.Fatal(err)
		}
		all, url = append(all, items...), next
	}
	if len(all) != 2 {
		t.Fatalf("got %d ServiceRequests, want 2", len(all))
	}
	got := strings.Join(all[0].Columns()[:8], "|")
	want := "sr-1|active|order|Telemonitoring|999990001|URA-1|Faux Care|COPD [x]"
	if got != want {
		t.Errorf("row 1 = %q, want %q", got, want)
	}
	if all[1].Subject != "Patient/p2" {
		t.Errorf("subject fallback = %q", all[1].Subject)
	}
	if _, err := c.Get(context.Background(), "https://evil.example/ServiceRequest"); err == nil {
		t.Error("followed a link outside the store")
	}
}

func TestDeletePlanOnlyAllowsResourcesReferencingTheServiceRequest(t *testing.T) {
	res := func(relation, raw string) *Resource {
		r, err := ParseResource([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		r.Relation = relation
		return r
	}
	rows := []*Resource{
		res("selected", `{"resourceType":"ServiceRequest","id":"sr","subject":{"reference":"Patient/p"}}`),
		res("", `{"resourceType":"Patient","id":"p"}`),
		// A Patient only the unrelated Task points at: the exception does not cover it.
		res("", `{"resourceType":"Patient","id":"bystander"}`),
		res("", `{"resourceType":"Task","id":"main","focus":{"reference":"ServiceRequest/sr"},"for":{"reference":"Patient/p"}}`),
		res("", `{"resourceType":"Task","id":"sub","partOf":[{"reference":"Task/main"}]}`),
		// A Task that is only referenced, e.g. as someone's input: not part of the tree.
		res("", `{"resourceType":"Task","id":"stranger","focus":{"reference":"ServiceRequest/other"},"for":{"reference":"Patient/bystander"},
		  "output":[{"valueReference":{"reference":"QuestionnaireResponse/qr-stranger"}}]}`),
		res("", `{"resourceType":"CarePlan","id":"cp","activity":[{"reference":{"reference":"Task/main"}}]}`),
		res("", `{"resourceType":"CarePlan","id":"cp-unrelated","subject":{"reference":"Patient/p"}}`),
		res("", `{"resourceType":"QuestionnaireResponse","id":"qr-linked","basedOn":[{"reference":"ServiceRequest/sr"}]}`),
		res("", `{"resourceType":"QuestionnaireResponse","id":"qr-loose","subject":{"reference":"Patient/p"}}`),
		// Referenced by Task/out (below) as its output, without pointing back at anything.
		res("", `{"resourceType":"QuestionnaireResponse","id":"qr-output"}`),
		res("", `{"resourceType":"Task","id":"out","partOf":[{"reference":"Task/main"}],
		  "output":[{"valueReference":{"reference":"QuestionnaireResponse/qr-output"}}]}`),
		// Referenced only by the unrelated Task: stays out of reach.
		res("", `{"resourceType":"QuestionnaireResponse","id":"qr-stranger"}`),
		res("", `{"resourceType":"Questionnaire","id":"q"}`),
	}
	rows[4].Depth = 1           // Related() marks subtasks with their tree depth
	want := map[string][2]bool{ // key -> {Allowed, Delete by default}
		"ServiceRequest/sr":                 {true, true},
		"Patient/p":                         {true, true}, // the exception to the reference rule
		"Patient/bystander":                 {false, false},
		"Task/main":                         {true, true},
		"Task/sub":                          {true, true},
		"Task/stranger":                     {false, false},
		"CarePlan/cp":                       {true, true},
		"CarePlan/cp-unrelated":             {false, false},
		"QuestionnaireResponse/qr-linked":   {true, true},
		"QuestionnaireResponse/qr-loose":    {false, false},
		"QuestionnaireResponse/qr-output":   {true, true}, // follows Task/out
		"Task/out":                          {true, true},
		"QuestionnaireResponse/qr-stranger": {false, false},
		"Questionnaire/q":                   {false, false},
	}
	plan := BuildDeletePlan(rows, "https://store.example")
	for _, it := range plan {
		w := want[it.Res.Key()]
		if it.Allowed != w[0] || it.Delete != w[1] {
			t.Errorf("%s: allowed=%v delete=%v, want allowed=%v delete=%v", it.Res.Key(), it.Allowed, it.Delete, w[0], w[1])
		}
		if !it.Allowed && !it.Locked {
			t.Errorf("%s: not allowed but not locked", it.Res.Key())
		}
		it.Delete = true // force-select everything
	}
	// A response that follows a Task is never deleted without it, even when force-selected.
	for _, it := range plan {
		if it.Res.Key() == "Task/out" {
			it.Delete = false
		}
	}
	for _, it := range DeleteOrder(plan) {
		if it.Res.Key() == "QuestionnaireResponse/qr-output" || it.Res.Key() == "Task/out" {
			t.Errorf("%s deleted although Task/out is kept", it.Res.Key())
		}
	}
	for _, it := range plan {
		it.Delete = true
	}
	var got []string
	for _, it := range DeleteOrder(plan) {
		got = append(got, it.Res.Key())
	}
	if g, w := strings.Join(got, " "), "Task/sub Task/main Task/out QuestionnaireResponse/qr-linked QuestionnaireResponse/qr-output ServiceRequest/sr CarePlan/cp Patient/p"; g != w {
		t.Errorf("force-selected delete order = %q, want %q", g, w)
	}
}

func TestServiceRequestEncounterOrWorkflowID(t *testing.T) {
	parse := func(body string) *ServiceRequest {
		sr, err := ParseServiceRequest([]byte(`{"resourceType":"ServiceRequest","id":"x",` + body + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return sr
	}
	const wf = `"identifier":[{"system":"urn:oid:1.2.3","value":"other"},
	  {"system":"http://sts.zorgplatform.online/ws/claims/2017/07/workflow/workflow-id","value":"WF-9"}]`
	for name, c := range map[string]struct {
		body    string
		link    string
		missing bool
	}{
		"encounter identifier":      {`"encounter":{"reference":"Encounter/e1","identifier":{"value":"ENC-77"}}`, "enc: ENC-77", false},
		"encounter reference only":  {`"encounter":{"reference":"Encounter/e1"}`, "enc: Encounter/e1", false},
		"workflow id":               {wf, "wf: WF-9", false},
		"both":                      {`"encounter":{"display":"Opname"},` + wf, "enc: Opname, wf: WF-9", false},
		"neither":                   {`"status":"active"`, MissingLinkText, true},
		"other identifier is no wf": {`"identifier":[{"system":"urn:oid:1.2.3","value":"other"}]`, MissingLinkText, true},
		"empty workflow id is none": {`"identifier":[{"system":"http://x/workflow/workflow-id","value":""}]`, MissingLinkText, true},
	} {
		sr := parse(c.body)
		if sr.Link() != c.link || sr.MissingLink() != c.missing {
			t.Errorf("%s: link %q missing %v, want %q %v", name, sr.Link(), sr.MissingLink(), c.link, c.missing)
		}
		if got := sr.Columns()[SRLinkColumn]; got != c.link || SRHeaders[SRLinkColumn] != "ENCOUNTER / WORKFLOW" {
			t.Errorf("%s: column %d = %q", name, SRLinkColumn, got)
		}
		hasWarning := false
		for _, kv := range sr.Details() {
			hasWarning = hasWarning || kv[0] == "Warning"
		}
		if hasWarning != c.missing {
			t.Errorf("%s: warning in details = %v", name, hasWarning)
		}
	}
}

// A Questionnaire (or response) referenced by several Tasks is listed under each of them, but
// it stays one resource: counted once and deleted once.
func TestSharedQuestionnaireIsListedUnderEveryTask(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/Task" && q.Get("focus") == "ServiceRequest/sr":
			fmt.Fprint(w, `{"entry":[{"resource":{"resourceType":"Task","id":"a","focus":{"reference":"ServiceRequest/sr"},
			 "input":[{"valueReference":{"reference":"Questionnaire/q"}}]}}]}`)
		case r.URL.Path == "/Task" && q.Get("part-of") == "Task/a":
			fmt.Fprint(w, `{"entry":[
			 {"resource":{"resourceType":"Task","id":"b","partOf":[{"reference":"Task/a"}],
			  "input":[{"valueReference":{"reference":"Questionnaire/q"}}],
			  "output":[{"valueReference":{"reference":"QuestionnaireResponse/r"}}]}},
			 {"resource":{"resourceType":"Task","id":"c","partOf":[{"reference":"Task/a"}],
			  "input":[{"valueReference":{"reference":"Questionnaire/q"}}, {"valueReference":{"reference":"Questionnaire/q"}}]}}]}`)
		case r.URL.Path == "/Questionnaire":
			fmt.Fprint(w, `{"entry":[{"resource":{"resourceType":"Questionnaire","id":"q","title":"Intake"}}]}`)
		case r.URL.Path == "/QuestionnaireResponse":
			fmt.Fprint(w, `{"entry":[{"resource":{"resourceType":"QuestionnaireResponse","id":"r"}}]}`)
		default:
			fmt.Fprint(w, `{"entry":[]}`)
		}
	}))
	defer srv.Close()
	c := &fhir.Client{Base: srv.URL, HTTP: srv.Client(), TokenFunc: func(context.Context, string) (string, error) { return "t", nil }}
	sr, err := ParseServiceRequest([]byte(`{"resourceType":"ServiceRequest","id":"sr"}`))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Related(context.Background(), c, sr)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, fmt.Sprintf("%d:%s", r.Depth, r.Key()))
	}
	// q under a, b and c (once each, also where a Task references it twice); r only under b.
	want := "0:ServiceRequest/sr 0:Task/a 1:Questionnaire/q 1:Task/b 2:Questionnaire/q 2:QuestionnaireResponse/r 1:Task/c 2:Questionnaire/q"
	if g := strings.Join(got, " "); g != want {
		t.Errorf("rows:\n got %s\nwant %s", g, want)
	}
	if n := len(Unique(rows)); n != 6 {
		t.Errorf("unique resources = %d, want 6", n)
	}

	// The delete plan has every resource once.
	seen := map[string]int{}
	for _, it := range BuildDeletePlan(rows, c.Base) {
		seen[it.Res.Key()]++
	}
	for key, n := range seen {
		if n != 1 {
			t.Errorf("%s is in the delete plan %d times", key, n)
		}
	}
	if len(seen) != 6 {
		t.Errorf("delete plan has %d resources, want 6", len(seen))
	}
}

func TestTaskDetailsShowStatusReason(t *testing.T) {
	find := func(raw, label string) (string, bool) {
		r, err := ParseResource([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		for _, kv := range r.TaskDetails() {
			if kv[0] == label {
				return kv[1], true
			}
		}
		return "", false
	}
	for name, c := range map[string]struct{ raw, want string }{
		"text":    {`{"resourceType":"Task","id":"t","status":"rejected","statusReason":{"text":"Patient declined"}}`, "Patient declined"},
		"display": {`{"resourceType":"Task","id":"t","status":"on-hold","statusReason":{"coding":[{"code":"x","display":"Waiting for intake"}]}}`, "Waiting for intake"},
		"code":    {`{"resourceType":"Task","id":"t","status":"failed","statusReason":{"coding":[{"code":"timeout"}]}}`, "timeout"},
	} {
		if got, ok := find(c.raw, "Status reason"); !ok || got != c.want {
			t.Errorf("%s: status reason = %q (present %v), want %q", name, got, ok, c.want)
		}
	}
	// Without a status reason the line is left out, like every other empty field.
	if _, ok := find(`{"resourceType":"Task","id":"t","status":"accepted"}`, "Status reason"); ok {
		t.Error("an empty status reason is shown")
	}
}

func TestDiffListsChangedElements(t *testing.T) {
	older := []byte(`{"resourceType":"Task","id":"t","meta":{"versionId":"1","lastUpdated":"2026-01-01T00:00:00Z"},
	 "status":"requested","priority":"routine","input":[{"valueReference":{"reference":"Questionnaire/q"}}],"note":[{"text":"a"},{"text":"b"}]}`)
	newer := []byte(`{"resourceType":"Task","id":"t","meta":{"versionId":"2","lastUpdated":"2026-01-02T00:00:00Z"},
	 "status":"accepted","input":[{"valueReference":{"reference":"Questionnaire/q2"}}],"note":[{"text":"a"}],"owner":{"display":"X"},"restriction":{"repetitions":2}}`)
	var got []string
	for _, c := range Diff(older, newer) {
		got = append(got, c.Path+": "+c.Before+" -> "+c.After)
	}
	want := []string{
		"input[0].valueReference.reference: Questionnaire/q -> Questionnaire/q2", // changed inside a list
		"note[1].text: b -> ",            // removed
		"owner.display:  -> X",           // added
		"priority: routine -> ",          // removed
		"restriction.repetitions:  -> 2", // a number
		"status: requested -> accepted",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("diff:\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	// versionId and lastUpdated always differ and are not reported; identical versions give nothing.
	if d := Diff(older, older); len(d) != 0 {
		t.Errorf("diff of a version with itself: %v", d)
	}
	// Without an older version everything counts as added.
	if d := Diff(nil, []byte(`{"resourceType":"Task","status":"draft"}`)); len(d) != 2 || d[1].Path != "status" || d[1].Before != "" || d[1].After != "draft" {
		t.Errorf("diff against nothing: %v", d)
	}
}
