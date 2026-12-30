package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/digest"
)

type jsonItem struct {
	Age           string         `json:"age"`
	Author        string         `json:"author"`
	BodyUntrusted core.Untrusted `json:"body_untrusted"`
	Container     string         `json:"container"`
	Facts         []core.Fact    `json:"facts"`
	Key           string         `json:"key"`
	New           bool           `json:"new"`
	Priority      core.Priority  `json:"priority"`
	Source        string         `json:"source"`
	Title         string         `json:"title"`
	Updated       string         `json:"updated"`
	URL           string         `json:"url"`
}

// printJSON does not mark the items as seen: a program reads them, not the user.
func printJSON(ctx context.Context, st *store.Store, args []string, out io.Writer) error {
	all, err := parseJSONArgs(args)
	if err != nil {
		return err
	}
	policy, err := config.Sharing()
	if err != nil {
		return err
	}
	items, err := st.List(ctx)
	if err != nil {
		return err
	}
	unseen, err := st.Unseen(ctx)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(toJSON(policy.Items(items), unseen, all, time.Now()))
}

func parseJSONArgs(args []string) (bool, error) {
	switch {
	case len(args) == 0:
		return false, nil
	case len(args) == 1 && args[0] == "--all":
		return true, nil
	default:
		return false, fmt.Errorf("zing --json does not know %q. Use zing --json or zing --json --all.", strings.Join(args, " "))
	}
}

// The result and the facts are never nil, so an empty list is [] and not null.
func toJSON(items, unseen []core.Item, all bool, now time.Time) []jsonItem {
	isNew := make(map[string]bool, len(unseen))
	for _, it := range unseen {
		isNew[it.Key] = true
	}
	out := make([]jsonItem, 0, len(items))
	for _, it := range items {
		if it.Priority == core.FYI && !all {
			continue
		}
		facts := it.Facts
		if facts == nil {
			facts = []core.Fact{}
		}
		out = append(out, jsonItem{
			Age:           digest.Age(it.Updated, now),
			Author:        it.Author,
			BodyUntrusted: it.Body,
			Container:     it.Container,
			Facts:         facts,
			Key:           it.Key,
			New:           isNew[it.Key],
			Priority:      it.Priority,
			Source:        it.Source,
			Title:         it.Title,
			Updated:       it.Updated.UTC().Format(time.RFC3339),
			URL:           it.URL,
		})
	}
	return out
}
