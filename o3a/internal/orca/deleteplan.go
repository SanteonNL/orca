package orca

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// DeleteItem is one row of the delete plan the user reviews before anything is removed.
type DeleteItem struct {
	Res *Resource
	// Allowed is the hard rule: a resource may only ever be deleted when it contains a reference
	// to the ServiceRequest or to one of its Tasks. Everything else (Questionnaires, anything
	// merely referenced BY them) is never deleted, whatever is selected. There are two exceptions:
	// the Patient that the ServiceRequest or its Tasks point at, and a QuestionnaireResponse that
	// one of the Tasks references (see FollowsTasks).
	Allowed bool
	Delete  bool // selected for deletion
	Locked  bool // selection cannot be changed
	// FollowsTasks is set on a QuestionnaireResponse that is referenced by Tasks of the plan
	// ("Task/id" keys): it is deleted exactly when at least one of those Tasks is deleted, and
	// cannot be selected on its own. SyncFollowers keeps Delete in line.
	FollowsTasks []string
	Note         string // why it is (not) selected, or a warning
	Result       string // filled while/after running: "deleted", "FAILED: ...", "not attempted"
}

const noteNotAllowed = "never deleted: has no reference to this ServiceRequest or its Tasks"

// buildDeletePlan decides, per related resource, whether it may be deleted and whether it is
// selected by default.
//
// "The ServiceRequest's resources" are the ServiceRequest itself plus its Task tree: Tasks whose
// focus is the ServiceRequest and Tasks that are partOf such a Task. A related resource is only
// deletable (Allowed) when it is one of those or contains a reference to one of them.
//
//   - ServiceRequest: always deleted.
//   - Its Tasks/subtasks, and QuestionnaireResponses referencing them: deleted by default.
//   - Other resources referencing them (typically the CarePlan, via activity): also selected,
//     with a warning when they are visibly shared.
//   - Exception to the reference rule: the Patient referenced by the ServiceRequest or its
//     Tasks is deletable as well.
//   - Everything deletable is selected by default; <space> in the plan deselects a row.
//   - Everything else: locked, never deleted.
func BuildDeletePlan(rows []*Resource, base string) []*DeleteItem {
	rows = Unique(rows) // a resource shown under several Tasks is still one resource to delete
	inSet := map[string]bool{}
	for _, r := range rows {
		inSet[r.Key()] = true
	}

	// The ServiceRequest plus its Task tree.
	core := map[string]bool{}
	for _, r := range rows {
		if r.Type == "ServiceRequest" && r.Relation == "selected" && r.Raw != nil {
			core[r.Key()] = true
		}
	}
	for grew := true; grew; {
		grew = false
		for _, r := range rows {
			if r.Type != "Task" || r.Raw == nil || core[r.Key()] {
				continue
			}
			for _, ref := range r.References(base) {
				if (ref.Field == "focus" || ref.Field == "partOf") && core[ref.Type+"/"+ref.ID] {
					core[r.Key()], grew = true, true
					break
				}
			}
		}
	}
	referencesCore := func(r *Resource) bool {
		for _, ref := range r.References(base) {
			if core[ref.Type+"/"+ref.ID] {
				return true
			}
		}
		return false
	}

	// Patients the ServiceRequest or its Tasks point at (subject / for).
	corePatients := map[string]bool{}
	for _, r := range rows {
		if !core[r.Key()] {
			continue
		}
		for _, ref := range r.References(base) {
			if ref.Type == "Patient" {
				corePatients[ref.Type+"/"+ref.ID] = true
			}
		}
	}

	// QuestionnaireResponses that Tasks of the ServiceRequest reference (typically as output).
	responseTasks := map[string][]string{}
	for _, r := range rows {
		if r.Type != "Task" || !core[r.Key()] {
			continue
		}
		for _, ref := range r.References(base) {
			if key := ref.Type + "/" + ref.ID; ref.Type == "QuestionnaireResponse" && !slices.Contains(responseTasks[key], r.Key()) {
				responseTasks[key] = append(responseTasks[key], r.Key())
			}
		}
	}

	var plan []*DeleteItem
	for _, r := range rows {
		it := &DeleteItem{Res: r}
		switch {
		case r.Raw == nil:
			it.Locked, it.Note = true, "does not exist"
		case r.Type == "ServiceRequest" && core[r.Key()]:
			it.Allowed, it.Delete, it.Locked = true, true, true
		case r.Type == "Patient" && corePatients[r.Key()]:
			it.Allowed, it.Delete = true, true
			it.Note = "may be shared: <space> to keep"
		case r.Type == "QuestionnaireResponse" && len(responseTasks[r.Key()]) > 0 && !referencesCore(r):
			// Referenced by Tasks of this ServiceRequest: it goes when they go.
			it.Allowed, it.Locked, it.FollowsTasks = true, true, responseTasks[r.Key()]
		case !core[r.Key()] && !referencesCore(r):
			it.Locked, it.Note = true, noteNotAllowed
		case core[r.Key()], r.Type == "QuestionnaireResponse":
			it.Allowed, it.Delete = true, true
		default:
			it.Allowed, it.Delete = true, true
			it.Note = "may be shared: <space> to keep"
			other := 0
			for _, ref := range r.References(base) {
				if r.Type == "CarePlan" && ref.Field == "activity" && !inSet[ref.Type+"/"+ref.ID] {
					other++
				}
			}
			if other > 0 {
				it.Note = fmt.Sprintf("SHARED: %d activity reference(s) to Tasks outside this list — <space> to keep", other)
			}
		}
		plan = append(plan, it)
	}
	SyncFollowers(plan)
	return plan
}

// SyncFollowers sets Delete on every item that follows Tasks: deleted when at least one of the
// Tasks referencing it is deleted, kept otherwise. Call it after changing a selection.
func SyncFollowers(plan []*DeleteItem) {
	deleted := map[string]bool{}
	for _, it := range plan {
		if len(it.FollowsTasks) == 0 && it.Delete && it.Allowed {
			deleted[it.Res.Key()] = true
		}
	}
	for _, it := range plan {
		if len(it.FollowsTasks) == 0 {
			continue
		}
		var with []string
		for _, task := range it.FollowsTasks {
			if deleted[task] {
				with = append(with, task)
			}
		}
		it.Delete = len(with) > 0
		if it.Delete {
			it.Note = "deleted with " + strings.Join(with, ", ") + ", which references it"
		} else {
			it.Note = "kept: " + strings.Join(it.FollowsTasks, ", ") + " (which references it) is kept"
		}
	}
}

// deleteOrder returns the selected items in a safe order: referencing resources before the
// ones they reference (subtasks, Tasks, responses, ..., ServiceRequest, CarePlan, Patient last).
func DeleteOrder(plan []*DeleteItem) []*DeleteItem {
	rank := func(it *DeleteItem) int {
		switch it.Res.Type {
		case "Task":
			return 0
		case "QuestionnaireResponse":
			return 1
		case "ServiceRequest":
			return 3
		case "CarePlan":
			return 4
		case "Patient":
			return 5
		}
		return 2
	}
	SyncFollowers(plan) // a follower is never deleted without one of its Tasks
	var out []*DeleteItem
	for _, it := range plan {
		if it.Delete && it.Allowed && it.Res.Raw != nil { // Allowed is re-checked here on purpose
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if ri, rj := rank(out[i]), rank(out[j]); ri != rj {
			return ri < rj
		}
		return out[i].Res.Depth > out[j].Res.Depth // deepest subtasks first
	})
	return out
}

// writeBackup saves the JSON of every resource about to be deleted and returns the directory.
func WriteBackup(root, env, tenant, srID string, items []*DeleteItem) (string, error) {
	dir := filepath.Join(root, fmt.Sprintf("%s_%s_%s_o3a-delete_%s", time.Now().Format("20060102_150405"), env, tenant, srID))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for _, it := range items {
		var buf bytes.Buffer
		if err := json.Indent(&buf, it.Res.Raw, "", "  "); err != nil {
			buf.Reset()
			buf.Write(it.Res.Raw)
		}
		name := filepath.Join(dir, it.Res.Type+"_"+it.Res.ID+".json")
		if err := os.WriteFile(name, buf.Bytes(), 0o600); err != nil {
			return "", err
		}
	}
	return dir, nil
}
