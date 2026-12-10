package orca

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"o3a/internal/fhir"
)

// TaskDeletePlan builds the plan for deleting one ORCA Task: the Task itself, every Task that
// is, directly or through other Tasks, partOf it, and the QuestionnaireResponses those Tasks
// reference. None of that can be left behind, so every item is fixed: nothing in this plan can
// be deselected.
//
// Everything is read fresh from the store (c must be the ORCA client), so subtasks created
// after the page was loaded are included. Only Tasks and QuestionnaireResponses ever appear.
func TaskDeletePlan(ctx context.Context, c *fhir.Client, taskID string) ([]*DeleteItem, error) {
	raw, err := c.Read(ctx, "Task", taskID)
	if err != nil {
		return nil, fmt.Errorf("reading Task/%s: %w", taskID, err)
	}
	root, err := ParseResource(raw)
	if err != nil {
		return nil, err
	}
	if root.Type != "Task" || root.ID != taskID {
		return nil, fmt.Errorf("the store returned %s instead of Task/%s", root.Key(), taskID)
	}
	root.Relation = "selected"

	seen := map[string]bool{root.Key(): true}
	children := map[string][]*Resource{}
	for level := []*Resource{root}; len(level) > 0; {
		var nextLevel []*Resource
		inLevel := map[string]bool{}
		for _, t := range level {
			inLevel[t.Key()] = true
		}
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
				if sub.Type != "Task" || seen[sub.Key()] {
					continue
				}
				// Only trust the search as far as the resource itself confirms it.
				parent := ""
				for _, ref := range sub.References(c.Base) {
					if key := ref.Type + "/" + ref.ID; ref.Field == "partOf" && inLevel[key] {
						parent = key
						break
					}
				}
				if parent == "" {
					continue
				}
				seen[sub.Key()] = true
				sub.Relation = "part of " + parent
				children[parent] = append(children[parent], sub)
				nextLevel = append(nextLevel, sub)
			}
		}
		level = nextLevel
	}

	// Parent first, its subtasks below it; DeleteOrder turns that around (deepest first).
	var plan []*DeleteItem
	var add func(t *Resource, depth int)
	add = func(t *Resource, depth int) {
		t.Depth = depth
		note := "deleted with it: " + t.Relation
		if depth == 0 {
			note = "the selected Task"
		}
		plan = append(plan, &DeleteItem{Res: t, Allowed: true, Delete: true, Locked: true, Note: note})
		for _, sub := range children[t.Key()] {
			add(sub, depth+1)
		}
	}
	add(root, 0)

	// QuestionnaireResponses referenced by the Tasks being deleted, listed under their Task.
	referencedBy := map[string][]string{}
	var ids []string
	for _, it := range plan {
		for _, ref := range it.Res.References(c.Base) {
			if ref.Type != "QuestionnaireResponse" {
				continue
			}
			key := ref.Type + "/" + ref.ID
			if _, ok := referencedBy[key]; !ok {
				ids = append(ids, ref.ID)
			}
			if !slices.Contains(referencedBy[key], it.Res.Key()) {
				referencedBy[key] = append(referencedBy[key], it.Res.Key())
			}
		}
	}
	responses := map[string]*Resource{} // by key; a reference to a response that no longer exists is skipped
	for _, chunk := range chunks(ids, 50) {
		found, err := SearchAll(ctx, c, "QuestionnaireResponse?_id="+url.QueryEscape(strings.Join(chunk, ","))+"&_count=200")
		if err != nil {
			return nil, fmt.Errorf("reading QuestionnaireResponses: %w", err)
		}
		for _, r := range found {
			if r.Type == "QuestionnaireResponse" && referencedBy[r.Key()] != nil {
				responses[r.Key()] = r
			}
		}
	}
	var out []*DeleteItem
	placed := map[string]bool{}
	for _, it := range plan {
		out = append(out, it)
		for _, ref := range it.Res.References(c.Base) {
			key := ref.Type + "/" + ref.ID
			if r := responses[key]; r != nil && !placed[key] {
				placed[key] = true
				r.Depth = it.Res.Depth + 1
				out = append(out, &DeleteItem{Res: r, Allowed: true, Locked: true, FollowsTasks: referencedBy[key]})
			}
		}
	}
	SyncFollowers(out)
	return out, nil
}
