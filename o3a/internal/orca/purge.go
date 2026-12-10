package orca

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"o3a/internal/fhir"
)

// DeletedPatient is a Patient that was soft-deleted: gone from every search, but its history
// (and with it all its data) is still in the store until it is hard-deleted.
type DeletedPatient struct {
	ID          string
	DeletedAt   string
	Summary     string          // BSN and name of the last version before the delete
	LastVersion json.RawMessage // nil when the history holds no earlier version
}

var DeletedPatientHeaders = []string{"PURGE", "ID", "PATIENT (last version)", "DELETED", "RESULT"}

// DeletedPatients finds the soft-deleted Patients of a store by walking the Patient history:
// a Patient is soft-deleted when the newest entry of its history is a DELETE. progress is
// called with the number of history entries read so far.
//
// The history holds every version of every Patient, so this reads more than a search would;
// it does not rely on the order in which the store returns the entries.
func DeletedPatients(ctx context.Context, c *fhir.Client, progress func(scanned int)) ([]*DeletedPatient, error) {
	type state struct {
		newest       time.Time // newest entry of any kind
		newestDelete bool
		deletedAt    string
		lastVersion  time.Time // newest entry that still has content
		lastRaw      json.RawMessage
	}
	seen := map[string]*state{}
	scanned := 0
	for next := c.Base + "/Patient/_history?_count=500"; next != ""; {
		entries, n, err := c.HistoryPage(ctx, next)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.ID == "" {
				continue
			}
			at, _ := time.Parse(time.RFC3339, e.LastModified)
			st := seen[e.ID]
			if st == nil {
				st = &state{}
				seen[e.ID] = st
			}
			isDelete := e.Method == "DELETE"
			if st.newest.IsZero() || at.After(st.newest) {
				st.newest, st.newestDelete, st.deletedAt = at, isDelete, e.LastModified
			}
			if !isDelete && len(e.Resource) > 0 && (st.lastRaw == nil || at.After(st.lastVersion)) {
				st.lastVersion, st.lastRaw = at, e.Resource
			}
		}
		scanned += len(entries)
		if progress != nil {
			progress(scanned)
		}
		next = n
	}

	var out []*DeletedPatient
	for id, st := range seen {
		if !st.newestDelete {
			continue
		}
		p := &DeletedPatient{ID: id, DeletedAt: fmtTime(st.deletedAt), LastVersion: st.lastRaw,
			Summary: "(no earlier version in the history)"}
		if st.lastRaw != nil {
			if r, err := ParseResource(st.lastRaw); err == nil {
				p.Summary = r.Summary
			}
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := seen[out[i].ID].newest, seen[out[j].ID].newest
		if !a.Equal(b) {
			return a.After(b) // most recently deleted first
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// WritePurgeBackup saves the last version of every Patient about to be purged and returns the
// directory. After the purge these files are the only copy left.
func WritePurgeBackup(root, env, tenant string, patients []*DeletedPatient) (string, error) {
	dir := filepath.Join(root, fmt.Sprintf("%s_%s_%s_o3a-purge-patients", time.Now().Format("20060102_150405"), env, tenant))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for _, p := range patients {
		if p.LastVersion == nil {
			continue
		}
		if err := WriteJSON(dir, "Patient_"+p.ID+".json", p.LastVersion); err != nil {
			return "", err
		}
	}
	return dir, nil
}
