package orca

import (
	"context"
	"fmt"
	"net/url"
	"o3a/internal/fhir"
	"slices"
	"sort"
	"strings"
)

// Related collects everything connected to a ServiceRequest:
//
//  1. Tasks whose focus is the ServiceRequest, and (recursively) their subtasks via Task.partOf;
//  2. every resource literally referenced by the ServiceRequest or one of those Tasks
//     (Patient, CarePlan, Questionnaire, QuestionnaireResponse, Condition, ...).
//
// The result is in display order: a tree, in which a Questionnaire or QuestionnaireResponse is
// repeated under every Task that references it. Use Unique where each resource must count once.
//
// References are followed one hop only: a CarePlan's other activities (Tasks of
// other ServiceRequests of the same patient) are deliberately not pulled in.
func Related(ctx context.Context, c *fhir.Client, sr *ServiceRequest) ([]*Resource, error) {
	self, err := ParseResource(sr.Raw)
	if err != nil {
		return nil, err
	}
	self.Relation = "selected"
	seen := map[string]bool{self.Key(): true}

	// All Tasks: those with focus = this ServiceRequest, plus (recursively) anything that is
	// partOf one of them. Subtasks usually carry the same focus, so the first search tends to
	// return main Tasks and subtasks alike; the tree is built from Task.partOf afterwards.
	tasks, err := SearchAll(ctx, c, "Task?focus="+url.QueryEscape("ServiceRequest/"+sr.ID)+"&_count=200")
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		seen[t.Key()] = true
	}
	for level := tasks; len(level) > 0; {
		var nextLevel []*Resource
		for _, chunk := range chunks(level, 20) {
			keys := make([]string, len(chunk))
			for i, t := range chunk {
				keys[i] = t.Key()
			}
			subs, err := SearchAll(ctx, c, "Task?part-of="+url.QueryEscape(strings.Join(keys, ","))+"&_count=200")
			if err != nil {
				return nil, err
			}
			for _, sub := range subs {
				if seen[sub.Key()] || !partOfAny(sub, seen, c.Base) {
					continue // already collected, or the Task itself does not confirm the search
				}
				seen[sub.Key()] = true
				tasks = append(tasks, sub)
				nextLevel = append(nextLevel, sub)
			}
		}
		level = nextLevel
	}

	// Build the tree: a Task whose partOf points at another collected Task is its child.
	isTask := map[string]bool{}
	for _, t := range tasks {
		isTask[t.Key()] = true
	}
	children := map[string][]*Resource{}
	var roots []*Resource
	for _, t := range tasks {
		parent := ""
		for _, ref := range t.References(c.Base) {
			if key := ref.Type + "/" + ref.ID; ref.Field == "partOf" && isTask[key] && key != t.Key() {
				parent = key
				break
			}
		}
		if parent == "" {
			t.Relation = "Task.focus → this ServiceRequest"
			roots = append(roots, t)
		} else {
			t.Relation = "part of " + parent
			children[parent] = append(children[parent], t)
		}
	}

	// Flatten so subtasks directly follow their parent.
	core := []*Resource{self}
	placed := map[string]bool{}
	var addTree func(t *Resource, depth int)
	addTree = func(t *Resource, depth int) {
		if placed[t.Key()] {
			return
		}
		placed[t.Key()] = true
		t.Depth = depth
		core = append(core, t)
		for _, sub := range children[t.Key()] {
			addTree(sub, depth+1)
		}
	}
	for _, t := range roots {
		addTree(t, 0)
	}
	for _, t := range tasks { // partOf cycles: never drop a Task
		addTree(t, 0)
	}

	// One hop of forward references from the ServiceRequest and its Tasks.
	relations := map[string][]string{} // "Type/id" -> ["Task.basedOn", ...]
	idsByType := map[string][]string{}
	tasksOf := map[string][]*Resource{} // Questionnaire / QuestionnaireResponse key -> the Tasks it hangs under
	for _, r := range core {
		for _, ref := range r.References(c.Base) {
			key := ref.Type + "/" + ref.ID
			if seen[key] {
				continue
			}
			if _, ok := relations[key]; !ok {
				idsByType[ref.Type] = append(idsByType[ref.Type], ref.ID)
			}
			if r.Type == "Task" && (ref.Type == "Questionnaire" || ref.Type == "QuestionnaireResponse") &&
				(len(tasksOf[key]) == 0 || tasksOf[key][len(tasksOf[key])-1] != r) {
				tasksOf[key] = append(tasksOf[key], r) // listed under every Task that references it
			}
			if rel := r.Type + "." + ref.Field; !slices.Contains(relations[key], rel) {
				relations[key] = append(relations[key], rel)
			}
		}
	}
	types := make([]string, 0, len(idsByType))
	for t := range idsByType {
		types = append(types, t)
	}
	sort.Strings(types)

	out := core
	for _, typ := range types {
		found := map[string]bool{}
		for _, ids := range chunks(idsByType[typ], 50) {
			res, err := SearchAll(ctx, c, typ+"?_id="+url.QueryEscape(strings.Join(ids, ","))+"&_count=200")
			if err != nil {
				return nil, fmt.Errorf("fetching %s: %w", typ, err)
			}
			for _, r := range res {
				if rel, ok := relations[r.Key()]; ok && !found[r.ID] {
					found[r.ID] = true
					r.Relation = "referenced by " + strings.Join(rel, ", ")
					out = append(out, r)
				}
			}
		}
		for _, id := range idsByType[typ] {
			if !found[id] {
				out = append(out, &Resource{Type: typ, ID: id, Status: "(not found)",
					Relation: "referenced by " + strings.Join(relations[typ+"/"+id], ", ")})
			}
		}
	}

	rank := func(r *Resource) int {
		switch r.Type {
		case "ServiceRequest":
			return 0
		case "Patient":
			return 1
		case "CarePlan":
			return 2
		case "Task":
			return 3
		}
		return 4
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })

	// Questionnaires and QuestionnaireResponses belong to a Task (its input / output): list them
	// as children directly under that Task, one level deeper, like subtasks. One that several
	// Tasks reference is listed under each of them, so the same resource can occur more than
	// once in the result (as separate copies, each with the depth of its own place in the tree).
	under := map[string][]*Resource{}
	var ordered []*Resource
	for _, r := range out {
		for _, task := range tasksOf[r.Key()] {
			child := *r
			child.Depth = task.Depth + 1
			under[task.Key()] = append(under[task.Key()], &child)
		}
	}
	for _, r := range out {
		if len(tasksOf[r.Key()]) > 0 {
			continue
		}
		ordered = append(ordered, r)
		ordered = append(ordered, under[r.Key()]...)
	}
	return ordered, nil
}

// partOfAny reports whether the Task's own partOf points at one of the given resources.
func partOfAny(task *Resource, keys map[string]bool, base string) bool {
	for _, ref := range task.References(base) {
		if ref.Field == "partOf" && keys[ref.Type+"/"+ref.ID] {
			return true
		}
	}
	return false
}

// Unique returns the resources without the repeats Related adds for display, keeping the first
// occurrence of each.
func Unique(rows []*Resource) []*Resource {
	seen := map[string]bool{}
	var out []*Resource
	for _, r := range rows {
		if !seen[r.Key()] {
			seen[r.Key()] = true
			out = append(out, r)
		}
	}
	return out
}
