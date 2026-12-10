// Package fakefhir provides in-memory FHIR stores for tests: an ORCA store with one
// ServiceRequest tree, a platform store with that patient's CarePlans, and helpers to record
// writes and to hold requests in flight. It is only imported from _test files.
//
// # The fake data
//
// All names, BSNs and organisations are made up (the hospital is Faux Care).
//
// ORCA store (Store, StoreRecording):
//
//	ServiceRequest sr-1  active, subject BSN 999990001, encounter ENC-77
//	ServiceRequest sr-2  completed, subject Patient/p2, no encounter or workflow id (shows the warning)
//
//	The related list of sr-2 ("9 related resources"), in display order:
//	  sr-2       the ServiceRequest itself
//	  p2         Patient, BSN 999990002, Jan Jansen; also the subject of sr-1, so SHARED in a delete
//	  cp-1       CarePlan "Zorgplan", referenced by Task.basedOn
//	  t-main     Task, focus sr-2, status accepted, versionId 3, three history versions, AuditEvents ae-1/ae-2
//	  └ t-sub2   Task, partOf t-main, status ready, versionId 5; no platform CarePlan references it
//	  └ t-sub    Task, partOf t-main, completed
//	    └ q-1    Questionnaire "Intake" (Task.input): never deletable
//	    └ qr-1   QuestionnaireResponse (Task.output): deleted together with t-sub
//	    └ qr-gone  referenced, but not in the store: "(not found)"
//	A search for Tasks partOf t-main also returns t-stray, which is not part of it (a store
//	answering too broadly must not widen a delete).
//	Patient/_history has two soft-deleted Patients, p-del-1 (Anna) and p-del-2 (Carla), for purge.
//
// Platform store (Platform, PlatformRecording), patient pf-p1 (found by POST Patient/_search with
// BSN 999990002; the store fails the test when that BSN appears in a URL):
//
//	pf-cp-1      active, Condition c1 (COPD), versionId 7, event-basedOn
//	              https://orca.example/orca/cps/fxc/Task/t-main  (so it shows on the t-main task page)
//	pf-cp-2      draft, contained Condition "Hartfalen", versionId 2, two references: Task/t-x and Task/t-y
//	pf-cp-other  a CarePlan of another patient
//
// Both stores are strict: a request they do not expect fails the test. Add a handler here when
// a feature makes a new request; do not make them answer everything.
package fakefhir

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"o3a/internal/fhir"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Store serves two pages of ServiceRequests and rejects the first (stale) token.
func Store(t testing.TB) *httptest.Server {
	srv, _ := StoreRecording(t)
	return srv
}

// Log records the DELETE requests a fake store received, in order.
type Log struct {
	mu   sync.Mutex
	refs []string
}

func (d *Log) Add(ref string) { d.mu.Lock(); d.refs = append(d.refs, ref); d.mu.Unlock() }

func (d *Log) List() string { d.mu.Lock(); defer d.mu.Unlock(); return strings.Join(d.refs, " ") }

func StoreRecording(t testing.TB) (*httptest.Server, *Log) {
	t.Helper()
	deletes := &Log{}
	var taskMu sync.Mutex
	mainTask := func(status string) string {
		return `{"resourceType":"Task","id":"t-main","meta":{"versionId":"3"},"status":"` + status + `",
		 "focus":{"reference":"ServiceRequest/sr-2"},"for":{"reference":"Patient/p2"},
		 "basedOn":[{"reference":"CarePlan/cp-1"}]}`
	}
	mainTaskStatus := "accepted"
	const subTask = `{"resourceType":"Task","id":"t-sub","status":"completed",
	 "partOf":[{"reference":"Task/t-main"}],"basedOn":[{"reference":"CarePlan/cp-1"}],
	 "input":[{"valueReference":{"reference":"Questionnaire/q-1"}}],
	 "output":[{"valueReference":{"reference":"QuestionnaireResponse/qr-1"}},
	  {"valueReference":{"reference":"QuestionnaireResponse/qr-gone"}}]}`
	sub2Status := "ready"
	subTask2Now := func() string { // call with taskMu held
		return `{"resourceType":"Task","id":"t-sub2","meta":{"versionId":"5"},"status":"` + sub2Status + `",
		 "focus":{"reference":"ServiceRequest/sr-2"},"partOf":[{"reference":"Task/t-main"}]}`
	}
	purged := map[string]bool{} // hard-deleted resources, as "Type/id"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fresh" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		q := r.URL.Query()
		if r.Method == http.MethodDelete {
			deletes.Add(strings.TrimPrefix(r.URL.RequestURI(), "/"))
			if q.Get("hardDelete") == "true" {
				taskMu.Lock()
				purged[strings.TrimPrefix(r.URL.Path, "/")] = true
				taskMu.Unlock()
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path == "/Patient/_history" {
			// Two pages, deliberately not newest-first. A hard-deleted Patient has no history left.
			taskMu.Lock()
			defer taskMu.Unlock()
			version := func(method, id, at, name string) string {
				if purged["Patient/"+id] {
					return ""
				}
				res := `{"resourceType":"Patient","id":"` + id + `","meta":{"lastUpdated":"` + at + `"}}`
				if method != "DELETE" {
					res = `{"resourceType":"Patient","id":"` + id + `","meta":{"lastUpdated":"` + at + `"},
					 "identifier":[{"system":"http://fhir.nl/fhir/NamingSystem/bsn","value":"9999` + id[len(id)-1:] + `"}],
					 "name":[{"given":["` + name + `"],"family":"Test"}]}`
				}
				return `{"request":{"method":"` + method + `","url":"Patient/` + id + `"},
				 "response":{"lastModified":"` + at + `"},"resource":` + res + `}`
			}
			join := func(entries ...string) string {
				var kept []string
				for _, e := range entries {
					if e != "" {
						kept = append(kept, e)
					}
				}
				return strings.Join(kept, ",")
			}
			if q.Get("ct") == "" {
				fmt.Fprintf(w, `{"type":"history","link":[{"relation":"next","url":"%s/Patient/_history?ct=h2"}],"entry":[%s]}`, srv.URL, join(
					version("POST", "p-del-1", "2026-11-01T10:00:00Z", "Anna"),
					version("DELETE", "p-del-1", "2026-11-03T10:00:00Z", ""),
					version("POST", "p-alive-3", "2026-11-02T10:00:00Z", "Bob"),
					version("PUT", "p-back-4", "2026-11-05T10:00:00Z", "Dirk"))) // restored after its delete
				return
			}
			fmt.Fprintf(w, `{"type":"history","entry":[%s]}`, join(
				version("DELETE", "p-del-2", "2026-11-04T10:00:00Z", ""),
				version("PUT", "p-del-2", "2026-11-02T12:00:00Z", "Carla"),
				version("POST", "p-del-2", "2026-11-01T12:00:00Z", "Carla-old"),
				version("DELETE", "p-back-4", "2026-11-04T09:00:00Z", ""),
				version("POST", "p-back-4", "2026-11-01T09:00:00Z", "Dirk")))
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/Task/t-main/_history" {
			// Three versions, deliberately not newest-first.
			version := func(method, v, at, status, extra string) string {
				return `{"request":{"method":"` + method + `","url":"Task/t-main"},"response":{"lastModified":"` + at + `"},
				 "resource":{"resourceType":"Task","id":"t-main","meta":{"versionId":"` + v + `","lastUpdated":"` + at + `"},
				 "status":"` + status + `","focus":{"reference":"ServiceRequest/sr-2"}` + extra + `}}`
			}
			fmt.Fprint(w, `{"type":"history","entry":[`+
				version("PUT", "2", "2026-11-02T10:00:00Z", "received", `,"owner":{"display":"Faux Care"}`)+`,`+
				version("PUT", "3", "2026-11-03T10:00:00Z", "accepted", `,"owner":{"display":"Faux Care"},"for":{"reference":"Patient/p2"}`)+`,`+
				version("POST", "1", "2026-11-01T10:00:00Z", "requested", ``)+`]}`)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/AuditEvent" && q.Get("_summary") == "" {
			if q.Get("entity") != "Task/t-main" {
				fmt.Fprint(w, `{"entry":[]}`)
				return
			}
			fmt.Fprint(w, `{"entry":[
			 {"resource":{"resourceType":"AuditEvent","id":"ae-2","recorded":"2026-11-03T10:00:00Z","action":"U","outcome":"0",
			  "type":{"display":"RESTful Operation"},"subtype":[{"display":"update"}],
			  "agent":[{"who":{"display":"Dr. A. Jansen"}}],"source":{"observer":{"display":"ORCA"}},
			  "entity":[{"what":{"reference":"Task/t-main"}}]}},
			 {"resource":{"resourceType":"AuditEvent","id":"ae-1","recorded":"2026-11-01T10:00:00Z","action":"C","outcome":"8",
			  "type":{"code":"rest"},"agent":[{"name":"integration-user"}],
			  "entity":[{"what":{"reference":"Task/t-main"}}]}}]}`)
			return
		}
		if r.URL.Path == "/Task/t-main" && (r.Method == http.MethodGet || r.Method == http.MethodPut) {
			taskMu.Lock()
			defer taskMu.Unlock()
			if r.Method == http.MethodPut {
				body, _ := io.ReadAll(r.Body)
				var doc struct{ Status string }
				json.Unmarshal(body, &doc)
				if r.Header.Get("If-Match") != `W/"3"` || r.Header.Get("Content-Type") != "application/fhir+json" {
					w.WriteHeader(http.StatusPreconditionFailed)
					return
				}
				deletes.Add("PUT Task/t-main status=" + doc.Status)
				mainTaskStatus = doc.Status
				// Like a real store, the answer to an update carries the next version. The
				// stored version stays 3, so later updates in the same test match If-Match.
				fmt.Fprint(w, strings.Replace(mainTask(mainTaskStatus), `"versionId":"3"`, `"versionId":"4"`, 1))
				return
			}
			fmt.Fprint(w, mainTask(mainTaskStatus))
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/Task/t-sub" {
			fmt.Fprint(w, subTask)
			return
		}
		if r.URL.Path == "/Task/t-sub2" && (r.Method == http.MethodGet || r.Method == http.MethodPut) {
			taskMu.Lock()
			defer taskMu.Unlock()
			if r.Method == http.MethodPut {
				body, _ := io.ReadAll(r.Body)
				var doc struct{ Status string }
				json.Unmarshal(body, &doc)
				if r.Header.Get("If-Match") != `W/"5"` || r.Header.Get("Content-Type") != "application/fhir+json" {
					w.WriteHeader(http.StatusPreconditionFailed)
					return
				}
				deletes.Add("PUT Task/t-sub2 status=" + doc.Status)
				sub2Status = doc.Status
				fmt.Fprint(w, strings.Replace(subTask2Now(), `"versionId":"5"`, `"versionId":"6"`, 1)) // the next version, as for t-main
				return
			}
			fmt.Fprint(w, subTask2Now())
			return
		}
		if r.Method != http.MethodGet {
			t.Errorf("unexpected %s %s on the ORCA store", r.Method, r.URL.Path)
		}
		if r.URL.Path == "/ServiceRequest" && q.Get("_summary") == "count" {
			fmt.Fprint(w, `{"resourceType":"Bundle","total":2}`) // the patient has one other ServiceRequest
			return
		}
		if q.Get("_summary") == "count" { // the resource browser counting types and children
			total := 0
			switch {
			case r.URL.Path == "/Patient", r.URL.Path == "/Questionnaire":
				total = 1
			case r.URL.Path == "/Task" && (q.Get("focus") == "ServiceRequest/sr-2" || q.Get("patient") == "Patient/p2"):
				total = 2
			case r.URL.Path == "/Task" && q.Get("part-of") == "Task/t-main":
				total = 2
			case r.URL.Path == "/CarePlan" && q.Get("subject") == "Patient/p2":
				total = 1
			}
			fmt.Fprintf(w, `{"resourceType":"Bundle","total":%d}`, total)
			return
		}
		if r.URL.Path == "/Patient/p2" {
			fmt.Fprint(w, `{"resourceType":"Patient","id":"p2",
			 "identifier":[{"system":"http://fhir.nl/fhir/NamingSystem/bsn","value":"999990002"}],
			 "birthDate":"1950-01-02","gender":"male","name":[{"given":["Jan"],"family":"Jansen"}]}`)
			return
		}
		switch r.URL.Path {
		case "/ServiceRequest":
		case "/Task":
			switch {
			case q.Get("focus") == "ServiceRequest/sr-2":
				taskMu.Lock()
				main := mainTask(mainTaskStatus)
				taskMu.Unlock()
				taskMu.Lock()
				sub2 := subTask2Now()
				taskMu.Unlock()
				fmt.Fprint(w, `{"entry":[{"resource":`+main+`},{"resource":`+sub2+`}]}`)
			case strings.Contains(q.Get("part-of"), "Task/t-main"):
				// t-stray claims nothing about t-main: a store answering too broadly must not widen a delete.
				taskMu.Lock()
				sub2 := subTask2Now()
				taskMu.Unlock()
				fmt.Fprint(w, `{"entry":[{"resource":`+subTask+`},{"resource":`+sub2+`},
				 {"resource":{"resourceType":"Task","id":"t-stray","status":"ready","partOf":[{"reference":"Task/t-elsewhere"}]}}]}`)
			default:
				fmt.Fprint(w, `{"entry":[]}`)
			}
			return
		case "/Patient":
			fmt.Fprint(w, `{"entry":[{"resource":{"resourceType":"Patient","id":"p2",
			 "identifier":[{"system":"http://fhir.nl/fhir/NamingSystem/bsn","value":"999990002"}],
			 "birthDate":"1950-01-02","gender":"male","name":[{"given":["Jan"],"family":"Jansen"}]}}]}`)
			return
		case "/CarePlan":
			// Its other activity (Task/t-other) must NOT be pulled in.
			fmt.Fprint(w, `{"entry":[{"resource":{"resourceType":"CarePlan","id":"cp-1","status":"active","title":"Zorgplan",
			 "activity":[{"reference":{"reference":"Task/t-main"}},{"reference":{"reference":"Task/t-other"}}]}}]}`)
			return
		case "/Questionnaire":
			fmt.Fprint(w, `{"entry":[{"resource":{"resourceType":"Questionnaire","id":"q-1","status":"active","title":"Intake",
			 "item":[{"linkId":"1","text":"Rookt u?","type":"boolean","required":true},
			  {"linkId":"2","text":"Klachten","type":"group","item":[
			   {"linkId":"2.1","text":"Hoe benauwd bent u?","type":"choice",
			    "answerOption":[{"valueCoding":{"code":"a","display":"Niet"}},{"valueCoding":{"code":"b","display":"Erg"}}]},
			   {"linkId":"2.2","text":"Gewicht","type":"quantity"}]}]}}]}`)
			return
		case "/QuestionnaireResponse":
			// qr-gone does not exist; qr-1 carries linkIds only, no question text.
			fmt.Fprint(w, `{"entry":[{"resource":{"resourceType":"QuestionnaireResponse","id":"qr-1","status":"completed",
			 "questionnaire":"http://example.org/Questionnaire/intake","subject":{"reference":"Patient/p2"},
			 "item":[{"linkId":"1","answer":[{"valueBoolean":false}]},
			  {"linkId":"2","item":[
			   {"linkId":"2.1","answer":[{"valueCoding":{"code":"b","display":"Erg"}}]},
			   {"linkId":"2.2","answer":[{"valueQuantity":{"value":81.5,"unit":"kg"}}]}]}]}}]}`)
			return
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("ct") == "" {
			fmt.Fprintf(w, `{"resourceType":"Bundle","link":[{"relation":"next","url":"%s/ServiceRequest?ct=2"}],"entry":[
			 {"resource":{"resourceType":"ServiceRequest","id":"sr-1","status":"active","intent":"order",
			  "meta":{"lastUpdated":"2026-11-18T10:00:00Z"},
			  "encounter":{"reference":"Encounter/e1","display":"Opname","identifier":{"system":"urn:oid:1.2.3","value":"ENC-77"}},
			  "code":{"coding":[{"code":"719858009","display":"Telemonitoring"}]},
			  "subject":{"reference":"Patient/p1","identifier":{"value":"999990001"}},
			  "requester":{"identifier":{"value":"URA-1"}},
			  "performer":[{"display":"Faux Care"}],
			  "reasonReference":[{"display":"COPD [x]"}]}}]}`, srv.URL)
			return
		}
		fmt.Fprint(w, `{"resourceType":"Bundle","entry":[
		 {"resource":{"resourceType":"ServiceRequest","id":"sr-2","status":"completed","intent":"order",
		  "subject":{"reference":"Patient/p2"}}}]}`)
	}))
	t.Cleanup(srv.Close)
	return srv, deletes
}

// Platform is a platform FHIR store. It fails the test if the BSN ever shows up in a URL,
// and only answers the Patient search when it arrives as a form-encoded POST _search.
// Its CarePlans can be read by id and updated with PUT + If-Match; updates are kept.
func Platform(t testing.TB) *httptest.Server {
	srv, _ := PlatformRecording(t)
	return srv
}

func PlatformRecording(t testing.TB) (*httptest.Server, *Log) {
	t.Helper()
	const bsn = "999990002"
	puts := &Log{}
	var mu sync.Mutex
	plans := map[string]string{
		"pf-cp-1": `{"resourceType":"CarePlan","id":"pf-cp-1","meta":{"versionId":"7"},"status":"active",
		  "subject":{"reference":"Patient/pf-p1"},"addresses":[{"reference":"Condition/c1"}],
		  "extension":[{"url":"http://example.org/other","valueDecimal":1.50},
		   {"url":"http://hl7.org/fhir/StructureDefinition/event-basedOn",
		    "valueReference":{"reference":"https://orca.example/orca/cps/fxc/Task/t-main","type":"Task","display":"Task t-main"}}]}`,
		"pf-cp-2": `{"resourceType":"CarePlan","id":"pf-cp-2","meta":{"versionId":"2"},"status":"draft",
		  "subject":{"reference":"Patient/pf-p1"},
		  "extension":[{"url":"http://hl7.org/fhir/StructureDefinition/event-basedOn","valueReference":{"reference":"Task/t-x"}},
		   {"url":"http://hl7.org/fhir/StructureDefinition/event-basedOn","valueReference":{"reference":"Task/t-y"}}],
		  "contained":[{"resourceType":"Condition","id":"k","code":{"text":"Hartfalen"}}],
		  "addresses":[{"reference":"#k"}]}`,
		// Belongs to somebody else: never in pf-p1's search results.
		"pf-cp-other": `{"resourceType":"CarePlan","id":"pf-cp-other","meta":{"versionId":"1"},"status":"active",
		  "subject":{"reference":"Patient/somebody-else"}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.String(), bsn) || strings.Contains(r.RequestURI, bsn) {
			t.Errorf("BSN leaked into a request URL: %s %s", r.Method, r.URL.Path)
		}
		mu.Lock()
		defer mu.Unlock()
		id := strings.TrimPrefix(r.URL.Path, "/CarePlan/")
		switch {
		case r.URL.Path == "/Patient/_search":
			if r.Method != http.MethodPost || r.URL.RawQuery != "" ||
				r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				t.Errorf("Patient search must be a form POST without query string, got %s ?%s", r.Method, r.URL.RawQuery)
			}
			if got := r.PostFormValue("identifier"); got != "http://fhir.nl/fhir/NamingSystem/bsn|"+bsn {
				t.Errorf("identifier in POST body = %q", got)
			}
			// A next link echoing the BSN, as a server might produce: it must not be followed.
			fmt.Fprintf(w, `{"link":[{"relation":"next","url":"http://%s/Patient?identifier=%s&ct=x"}],
			 "entry":[{"resource":{"resourceType":"Patient","id":"pf-p1"}}]}`, r.Host, bsn)
		case r.Method == http.MethodGet && r.URL.Query().Get("_summary") == "count": // the resource browser counting
			total := 0
			switch {
			case r.URL.Path == "/Patient":
				total = 1
			case r.URL.Path == "/CarePlan" && r.URL.Query().Get("subject") == "Patient/pf-p1":
				total = 2
			}
			fmt.Fprintf(w, `{"resourceType":"Bundle","total":%d}`, total)
		case r.Method == http.MethodGet && (r.URL.Path == "/Patient" || r.URL.Path == "/Patient/pf-p1"):
			patient := `{"resourceType":"Patient","id":"pf-p1","name":[{"given":["Jan"],"family":"Jansen"}]}`
			if r.URL.Path == "/Patient" {
				patient = `{"entry":[{"resource":` + patient + `}]}`
			}
			fmt.Fprint(w, patient)
		case r.URL.Path == "/CarePlan" && r.Method == http.MethodGet && r.URL.Query().Get("subject") == "Patient/pf-p1":
			included := ""
			if r.URL.Query().Get("_include") != "" { // the Condition comes along only when asked for
				included = `,{"resource":{"resourceType":"Condition","id":"c1","code":{"coding":[{"display":"COPD"}]}}}`
			}
			fmt.Fprint(w, `{"entry":[{"resource":`+plans["pf-cp-1"]+`},{"resource":`+plans["pf-cp-2"]+`}`+included+`]}`)
		case plans[id] != "" && r.Method == http.MethodGet:
			fmt.Fprint(w, plans[id])
		case plans[id] != "" && r.Method == http.MethodPut:
			var cur struct{ Meta struct{ VersionID string } }
			json.Unmarshal([]byte(plans[id]), &cur)
			if r.Header.Get("If-Match") != `W/"`+cur.Meta.VersionID+`"` || r.Header.Get("Content-Type") != "application/fhir+json" {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			body, _ := io.ReadAll(r.Body)
			puts.Add("CarePlan/" + id)
			// Like a real store: the update becomes the next version. Only the version text is
			// changed, so the rest of the stored resource stays exactly as it was sent.
			next := ""
			if n, err := strconv.Atoi(cur.Meta.VersionID); err == nil {
				next = strconv.Itoa(n + 1)
			}
			plans[id] = strings.Replace(string(body), `"versionId":"`+cur.Meta.VersionID+`"`, `"versionId":"`+next+`"`, 1)
			fmt.Fprint(w, plans[id])
		case strings.HasPrefix(r.URL.Path, "/CarePlan/") && r.Method == http.MethodGet:
			w.WriteHeader(http.StatusNotFound) // a CarePlan id the store does not have
		default:
			t.Errorf("unexpected platform request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, puts
}

func Client(srv *httptest.Server) *fhir.Client {
	calls := 0
	return &fhir.Client{Base: srv.URL, HTTP: srv.Client(), TokenFunc: func(context.Context, string) (string, error) {
		calls++
		if calls == 1 {
			return "stale", nil
		}
		return "fresh", nil
	}}
}

// Blocking wraps a fake store: requests whose path matches block() hang until the client
// gives up, and every such abort is reported on the aborted channel.
func Blocking(t testing.TB, inner *httptest.Server, block func(r *http.Request) bool) (*httptest.Server, chan string) {
	t.Helper()
	aborted := make(chan string, 16)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if block(r) {
			// Drain the body first: Go's server only notices a dropped connection once it has.
			io.Copy(io.Discard, r.Body)
			select {
			case <-r.Context().Done():
				aborted <- r.URL.Path
			case <-time.After(20 * time.Second):
				t.Errorf("request %s was never cancelled", r.URL.Path)
			}
			return
		}
		// Not blocked: replay against the normal fake store.
		req, _ := http.NewRequest(r.Method, inner.URL+r.URL.RequestURI(), r.Body)
		req.Header = r.Header.Clone()
		resp, err := inner.Client().Do(req)
		if err != nil {
			t.Errorf("proxy: %v", err)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		body, _ := io.ReadAll(resp.Body)
		// The fake store puts its own URL in paging links: point them back at this proxy.
		fmt.Fprint(w, strings.ReplaceAll(string(body), inner.URL, "http://"+r.Host))
	}))
	t.Cleanup(srv.Close)
	return srv, aborted
}

func ExpectAbort(t testing.TB, aborted chan string, path string) {
	t.Helper()
	select {
	case got := <-aborted:
		if got != path {
			t.Errorf("aborted request = %s, want %s", got, path)
		}
	case <-time.After(5 * time.Second):
		t.Errorf("request to %s was not aborted on the wire", path)
	}
}
