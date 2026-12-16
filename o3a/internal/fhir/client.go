// Package fhir is the transport layer: an authenticated FHIR client with a write guard,
// search paging and JSON helpers. It knows nothing about ORCA.
package fhir

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// azToken gets a bearer token for the FHIR store from the Azure CLI (requires `az login`).
func azToken(ctx context.Context, resource string) (string, error) {
	cmd := exec.CommandContext(ctx, "az", "account", "get-access-token",
		"--resource", resource, "--query", "accessToken", "--output", "tsv")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("az account get-access-token failed: %s", msg)
	}
	// TrimSpace also drops the \r a Windows az emits under WSL / Git Bash.
	token := strings.TrimSpace(string(out))
	if token == "" {
		return "", fmt.Errorf("az account get-access-token returned an empty token")
	}
	return token, nil
}

// Client is a read-only FHIR client for one store.
type Client struct {
	Base      string
	TokenFunc func(ctx context.Context, resource string) (string, error)
	HTTP      *http.Client

	// AllowWrites must be set explicitly before the client will send anything that modifies
	// the store. The zero value is read-only, so a client is safe unless someone opts in.
	AllowWrites bool
	// ForbidDelete makes the client refuse every DELETE, whatever AllowWrites says. It is set on
	// the platform store client: o3a may update platform resources, but never delete them.
	ForbidDelete bool
	// UpdateOnly, when set, is an allow-list for every write: the only modifying request this
	// client will send is a PUT of one resource ([type]/[id]) whose type is listed. Creates,
	// patches, deletes, transactions and updates of other types are all refused. It is set on
	// the platform store client to ["CarePlan"]: a platform Task can never be changed in any way.
	UpdateOnly []string

	mu    sync.Mutex
	token string
}

func NewClient(base string) *Client {
	return &Client{Base: base, TokenFunc: azToken, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

func (c *Client) bearer(ctx context.Context, refresh bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token == "" || refresh {
		t, err := c.TokenFunc(ctx, c.Base)
		if err != nil {
			return "", err
		}
		c.token = t
	}
	return c.token, nil
}

func (c *Client) Get(ctx context.Context, target string) ([]byte, error) {
	return c.do(ctx, http.MethodGet, target, nil, nil)
}

// postSearch runs a FHIR search as POST [base]/[type]/_search with the parameters in the
// form-encoded body, so sensitive values (BSN) never end up in a URL / query string.
// It returns one page; see the caller for why paging links are not followed blindly.
func (c *Client) PostSearch(ctx context.Context, resourceType string, params url.Values) (raws []json.RawMessage, next string, err error) {
	body, err := c.do(ctx, http.MethodPost, c.Base+"/"+resourceType+"/_search", []byte(params.Encode()),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil {
		return nil, "", err
	}
	return ParseBundle(body)
}

func (c *Client) do(ctx context.Context, method, target string, payload []byte, headers map[string]string) ([]byte, error) {
	// Paging links come from the server; never send the token anywhere but our own store.
	if !strings.HasPrefix(target, c.Base+"/") {
		return nil, fmt.Errorf("refusing to follow link outside the FHIR store: %s", target)
	}
	// Central write guard: only GET and POST .../_search (a read) pass on a read-only client.
	isRead := method == http.MethodGet || (method == http.MethodPost && strings.HasSuffix(target, "/_search"))
	if !isRead && !c.AllowWrites {
		return nil, ErrReadOnly
	}
	if method == http.MethodDelete && c.ForbidDelete {
		return nil, ErrDeleteForbidden
	}
	if !isRead && c.UpdateOnly != nil {
		// Anything but "PUT [type]/[id]" of an allowed type stops here: POST, PATCH, a
		// transaction to the base, a conditional update, an update of another type.
		path, query, _ := strings.Cut(strings.TrimPrefix(target, c.Base+"/"), "?")
		resourceType, id, _ := strings.Cut(path, "/")
		if method != http.MethodPut || query != "" || id == "" || strings.Contains(id, "/") ||
			!slices.Contains(c.UpdateOnly, resourceType) {
			return nil, fmt.Errorf("%w: %s %s", ErrUpdateForbidden, method, path)
		}
	}
	for attempt := 0; ; attempt++ {
		token, err := c.bearer(ctx, attempt > 0)
		if err != nil {
			return nil, err
		}
		var reqBody io.Reader
		if payload != nil {
			reqBody = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, target, reqBody)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/fhir+json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			continue // token expired: fetch a fresh one and retry once
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			msg := strings.Join(strings.Fields(string(body)), " ")
			if len(msg) > 300 {
				msg = msg[:300] + "…"
			}
			return nil, &StatusError{Code: resp.StatusCode, Status: resp.Status, Message: msg}
		}
		return body, nil
	}
}

var ErrReadOnly = errors.New("this store is opened read-only; modifying it is not enabled")

// ErrUpdateForbidden is returned for any write that Client.UpdateOnly does not allow.
var ErrUpdateForbidden = errors.New("this change is never allowed in this store")

// StatusError is a response with a non-2xx HTTP status: the store answered, and said no.
// Any other error from a request (timeout, dropped connection, cancellation) means the store's
// answer is not known.
type StatusError struct {
	Code    int
	Status  string // e.g. "412 Precondition Failed"
	Message string // the (shortened) response body
}

func (e *StatusError) Error() string { return e.Status + ": " + e.Message }

// ErrDeleteForbidden is returned for any DELETE on a client with ForbidDelete set.
var ErrDeleteForbidden = errors.New("deleting from this store is never allowed")

// Delete removes one resource. By default this is a plain FHIR DELETE, like the cleanup
// scripts use: on Azure Health Data Services that is a soft delete, the history is kept.
// With hard set it adds ?hardDelete=true, which also removes the resource's history:
// it cannot be brought back from the store afterwards.
func (c *Client) Delete(ctx context.Context, resourceType, id string, hard bool) error {
	if !LiteralRef.MatchString(resourceType + "/" + id) {
		return fmt.Errorf("refusing to delete: invalid resource reference %q", resourceType+"/"+id)
	}
	target := c.Base + "/" + resourceType + "/" + id
	if hard {
		target += "?hardDelete=true"
	}
	_, err := c.do(ctx, http.MethodDelete, target, nil, nil)
	return err
}

// Read fetches one resource by type and id.
func (c *Client) Read(ctx context.Context, resourceType, id string) (json.RawMessage, error) {
	if !LiteralRef.MatchString(resourceType + "/" + id) {
		return nil, fmt.Errorf("invalid resource reference %q", resourceType+"/"+id)
	}
	return c.Get(ctx, c.Base+"/"+resourceType+"/"+id)
}

// Update replaces one resource with PUT + If-Match on versionID (optimistic locking): the
// store rejects it when the resource changed since it was read. It refuses to run without one.
func (c *Client) Update(ctx context.Context, resourceType, id string, body []byte, versionID string) (json.RawMessage, error) {
	if !LiteralRef.MatchString(resourceType + "/" + id) {
		return nil, fmt.Errorf("invalid resource reference %q", resourceType+"/"+id)
	}
	if versionID == "" {
		return nil, fmt.Errorf("refusing to update %s/%s without a version to lock on", resourceType, id)
	}
	return c.do(ctx, http.MethodPut, c.Base+"/"+resourceType+"/"+id, body, map[string]string{
		"Content-Type": "application/fhir+json",
		"If-Match":     `W/"` + versionID + `"`,
	})
}

// count returns Bundle.total for a search (the query must not contain a BSN).
func (c *Client) Count(ctx context.Context, query string) (int, error) {
	sep := "&"
	if !strings.Contains(query, "?") {
		sep = "?" // a whole type, e.g. "Patient"
	}
	body, err := c.Get(ctx, c.Base+"/"+query+sep+"_summary=count")
	if err != nil {
		return 0, err
	}
	var b struct {
		Total *int `json:"total"`
	}
	if err := json.Unmarshal(body, &b); err != nil || b.Total == nil {
		return 0, fmt.Errorf("search did not return a total")
	}
	return *b.Total, nil
}

var LiteralRef = regexp.MustCompile(`^([A-Z][A-Za-z]+)/([A-Za-z0-9\-.]{1,64})(/_history/.*)?$`)
