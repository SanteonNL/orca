package fhir

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// A client with UpdateOnly lets exactly one kind of write through: PUT [type]/[id] of a listed
// type. Everything else that would modify the store is refused before a request is made.
func TestUpdateOnlyIsAnAllowListForEveryWrite(t *testing.T) {
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL, HTTP: srv.Client(), AllowWrites: true, UpdateOnly: []string{"CarePlan"},
		TokenFunc: func(context.Context, string) (string, error) { return "t", nil }}
	ctx := context.Background()

	for name, req := range map[string]struct{ method, path string }{
		"update of another type":    {http.MethodPut, "/Task/t1"},
		"create":                    {http.MethodPost, "/Task"},
		"create of an allowed type": {http.MethodPost, "/CarePlan"},
		"transaction":               {http.MethodPost, "/"},
		"patch":                     {http.MethodPatch, "/Task/t1"},
		"patch of an allowed type":  {http.MethodPatch, "/CarePlan/c1"},
		"delete":                    {http.MethodDelete, "/CarePlan/c1"},
		"conditional update":        {http.MethodPut, "/CarePlan?identifier=x"},
		"update without an id":      {http.MethodPut, "/CarePlan"},
		"nested path":               {http.MethodPut, "/CarePlan/c1/_history/2"},
		"operation":                 {http.MethodPost, "/CarePlan/c1/$purge-history"},
	} {
		if _, err := c.do(ctx, req.method, c.Base+req.path, []byte(`{}`), nil); !errors.Is(err, ErrUpdateForbidden) {
			t.Errorf("%s (%s %s): err = %v, want ErrUpdateForbidden", name, req.method, req.path, err)
		}
	}
	if len(got) != 0 {
		t.Fatalf("refused writes still reached the store: %v", got)
	}

	// What must keep working: the one allowed write, and reads (GET and POST _search).
	if _, err := c.Update(ctx, "CarePlan", "c1", []byte(`{}`), "3"); err != nil {
		t.Errorf("allowed update: %v", err)
	}
	if _, err := c.Read(ctx, "Task", "t1"); err != nil {
		t.Errorf("read: %v", err)
	}
	if _, _, err := c.PostSearch(ctx, "Patient", url.Values{"identifier": {"x"}}); err != nil {
		t.Errorf("POST _search: %v", err)
	}
	if want := "PUT /CarePlan/c1, GET /Task/t1, POST /Patient/_search"; strings.Join(got, ", ") != want {
		t.Errorf("requests = %v, want %s", got, want)
	}

	// ForbidDelete and the read-only default keep their own errors.
	c.ForbidDelete = true
	if err := c.Delete(ctx, "CarePlan", "c1", false); !errors.Is(err, ErrDeleteForbidden) {
		t.Errorf("delete with ForbidDelete = %v", err)
	}
	c.AllowWrites = false
	if _, err := c.Update(ctx, "CarePlan", "c1", []byte(`{}`), "3"); !errors.Is(err, ErrReadOnly) {
		t.Errorf("update on a read-only client = %v", err)
	}
}

// A non-2xx answer is a StatusError; callers use that to tell "the store said no" from "no answer".
func TestHTTPErrorsAreStatusErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPreconditionFailed)
		w.Write([]byte(`{"issue":"version   conflict"}`))
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL, HTTP: srv.Client(), AllowWrites: true,
		TokenFunc: func(context.Context, string) (string, error) { return "t", nil }}
	_, err := c.Update(context.Background(), "Task", "t1", []byte(`{}`), "3")
	var status *StatusError
	if !errors.As(err, &status) || status.Code != http.StatusPreconditionFailed {
		t.Fatalf("err = %v, want a StatusError 412", err)
	}
	if got := err.Error(); got != `412 Precondition Failed: {"issue":"version conflict"}` {
		t.Errorf("message = %q", got)
	}
}
