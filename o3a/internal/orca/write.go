package orca

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"o3a/internal/fhir"
)

// This file holds what every modifying feature shares, in this package and in platform: the
// status update, how an unanswered write is reported, and the one way patient data is written
// to disk (WriteJSON, only for the backup of a hard delete or purge into the configured
// backupDir). Updates and soft deletes keep no local copy: the store's history has every
// earlier version.

// ErrOutcomeUnknown wraps an error that leaves it open whether the store applied a change: the
// request was sent, but no answer came back (timeout, dropped connection, cancellation).
var ErrOutcomeUnknown = errors.New("the store did not confirm the change")

// WriteJSON writes JSON to dir/name, indented when it parses. Only backups of hard deletes and
// purges use it, into the configured backupDir.
func WriteJSON(dir, name string, raw []byte) error {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		buf.Reset()
		buf.Write(raw)
	}
	return os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o600)
}

// SubjectPatientID returns the id of the Patient a resource's subject references ("" when none).
func SubjectPatientID(doc map[string]any) string {
	ref := fhir.DigStr(doc, "subject", "reference")
	i := strings.LastIndex(ref, "Patient/")
	if i < 0 {
		return ""
	}
	return strings.SplitN(ref[i+len("Patient/"):], "/", 2)[0]
}

// UpdateStatus changes the status of one resource. The resource is read fresh and written back
// with If-Match, so one that changed in the meantime is not overwritten; nothing but the
// status is touched. It returns the status the resource had and the version it has now ("" when
// the store did not say); the previous version stays in the store's history.
//
// An error means nothing was changed, unless it wraps ErrOutcomeUnknown: then the update was
// sent and may or may not have been applied.
func UpdateStatus(ctx context.Context, c *fhir.Client, resourceType, id, status string, statuses []string) (previous, version string, err error) {
	ref := resourceType + "/" + id
	if !slices.Contains(statuses, status) {
		return "", "", fmt.Errorf("%q is not a %s status", status, resourceType)
	}
	raw, err := c.Read(ctx, resourceType, id)
	if err != nil {
		return "", "", fmt.Errorf("reading %s: %w", ref, err)
	}
	doc, err := fhir.DecodeExact(raw)
	if err != nil {
		return "", "", err
	}
	if fhir.DigStr(doc, "resourceType") != resourceType || fhir.DigStr(doc, "id") != id {
		return "", "", fmt.Errorf("the store did not return %s", ref)
	}
	previous = fhir.DigStr(doc, "status")
	if previous == status {
		return previous, "", fmt.Errorf("%s already has status %s", ref, status)
	}
	doc["status"] = status
	planned, err := fhir.EncodeExact(doc)
	if err != nil {
		return previous, "", err
	}
	after, err := c.Update(ctx, resourceType, id, planned, fhir.DigStr(doc, "meta", "versionId"))
	if err != nil {
		// A refusal by the client itself or an HTTP error status is a definite "no". Anything
		// else happened after the request went out, so the store may have applied it.
		var rejected *fhir.StatusError
		if errors.As(err, &rejected) || errors.Is(err, fhir.ErrReadOnly) || errors.Is(err, fhir.ErrUpdateForbidden) {
			return previous, "", err
		}
		return previous, "", fmt.Errorf("%w: %v", ErrOutcomeUnknown, err)
	}
	return previous, VersionOf(after), nil
}

// VersionOf returns meta.versionId of a resource ("" when it has none or does not parse).
func VersionOf(raw json.RawMessage) string {
	var doc struct {
		Meta struct {
			VersionID string `json:"versionId"`
		} `json:"meta"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	return doc.Meta.VersionID
}
