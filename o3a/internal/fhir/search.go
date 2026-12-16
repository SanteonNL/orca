package fhir

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// bundlePage fetches one search page and returns its resources plus the next page URL ("" when done).
func (c *Client) BundlePage(ctx context.Context, target string) (raws []json.RawMessage, next string, err error) {
	body, err := c.Get(ctx, target)
	if err != nil {
		return nil, "", err
	}
	return ParseBundle(body)
}

func ParseBundle(body []byte) (raws []json.RawMessage, next string, err error) {
	var b struct {
		Link []struct {
			Relation string `json:"relation"`
			URL      string `json:"url"`
		} `json:"link"`
		Entry []struct {
			Resource json.RawMessage `json:"resource"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(body, &b); err != nil {
		return nil, "", fmt.Errorf("invalid bundle: %w", err)
	}
	for _, e := range b.Entry {
		if len(e.Resource) > 0 {
			raws = append(raws, e.Resource)
		}
	}
	for _, l := range b.Link {
		if l.Relation == "next" {
			next = l.URL
		}
	}
	return raws, next, nil
}

// HistoryEntry is one version of a resource in a history bundle.
type HistoryEntry struct {
	Method       string          // POST, PUT or DELETE
	ID           string          // logical id of the resource
	VersionID    string          // meta.versionId of this version
	LastModified string          // when this version was written
	Resource     json.RawMessage // the version itself; for a DELETE only a stub (id, meta)
}

// HistoryPage fetches one page of a history interaction (e.g. [base]/Patient/_history) and
// returns its entries plus the next page URL ("" when done). Soft-deleted resources, which a
// search never returns, appear here as DELETE entries.
func (c *Client) HistoryPage(ctx context.Context, target string) (entries []HistoryEntry, next string, err error) {
	body, err := c.Get(ctx, target)
	if err != nil {
		return nil, "", err
	}
	var b struct {
		Link []struct {
			Relation string `json:"relation"`
			URL      string `json:"url"`
		} `json:"link"`
		Entry []struct {
			Request struct {
				Method string `json:"method"`
				URL    string `json:"url"`
			} `json:"request"`
			Response struct {
				LastModified string `json:"lastModified"`
			} `json:"response"`
			Resource json.RawMessage `json:"resource"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(body, &b); err != nil {
		return nil, "", fmt.Errorf("invalid history bundle: %w", err)
	}
	for _, e := range b.Entry {
		var res struct {
			ID   string `json:"id"`
			Meta struct {
				LastUpdated string `json:"lastUpdated"`
				VersionID   string `json:"versionId"`
			} `json:"meta"`
		}
		_ = json.Unmarshal(e.Resource, &res)
		id := res.ID
		if id == "" { // no resource in the entry: take the id from "Type/id[/_history/v]"
			parts := strings.Split(e.Request.URL, "/")
			if len(parts) >= 2 {
				id = parts[1]
			}
		}
		entries = append(entries, HistoryEntry{
			Method:       strings.ToUpper(e.Request.Method),
			ID:           id,
			LastModified: FirstNonEmpty(e.Response.LastModified, res.Meta.LastUpdated),
			VersionID:    res.Meta.VersionID,
			Resource:     e.Resource,
		})
	}
	for _, l := range b.Link {
		if l.Relation == "next" {
			next = l.URL
		}
	}
	return entries, next, nil
}
