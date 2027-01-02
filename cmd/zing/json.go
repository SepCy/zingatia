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

type jsonFlags struct {
	all   bool
	owner bool
}

// printJSON does not mark the items as seen: a program reads them, not the user.
func printJSON(ctx context.Context, st *store.Store, args []string, out io.Writer) error {
	flags, err := parseJSONArgs(args)
	if err != nil {
		return err
	}
	items, err := st.List(ctx)
	if err != nil {
		return err
	}
	// --owner is for a program that shows the items to the user, so it gets the text that an agent must not get.
	if !flags.owner {
		policy, err := config.Sharing()
		if err != nil {
			return err
		}
		items = policy.Items(items)
	}
	unseen, err := st.Unseen(ctx)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(toJSON(items, unseen, flags.all, time.Now()))
}

// Each flag can come one time, in any order.
func parseJSONArgs(args []string) (jsonFlags, error) {
	var flags jsonFlags
	for _, arg := range args {
		switch {
		case arg == "--all" && !flags.all:
			flags.all = true
		case arg == "--owner" && !flags.owner:
			flags.owner = true
		default:
			return jsonFlags{}, fmt.Errorf("zing --json does not know %q. Use zing --json, and add --all or --owner.", strings.Join(args, " "))
		}
	}
	return flags, nil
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
