package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/sepcy/zingatia/internal/app"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/share"
)

const planDays = 7

// printPlan shows the calendar of the desktop app for the next days, with the same suggestions.
func printPlan(ctx context.Context, st *store.Store, args []string, out io.Writer) error {
	if len(args) > 0 {
		return errors.New("zing plan takes no other words. Change your plan in the desktop app.")
	}
	cal, err := readCalendar(ctx, st)
	if err != nil {
		return err
	}
	var name planName = func(_ string, _ bool, title string) (string, bool) { return title, true }
	if !terminal(out) {
		policy, err := config.Sharing()
		if err != nil {
			return err
		}
		if name, err = planNames(ctx, st, policy); err != nil {
			return err
		}
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	empty := true
	heading := func(text string) {
		if !empty {
			fmt.Fprintln(w)
		}
		empty = false
		fmt.Fprintln(w, strings.ToUpper(text))
	}
	today, err := time.Parse(time.DateOnly, cal.Today)
	if err != nil {
		return err
	}
	slices.SortStableFunc(cal.Blocks, func(a, b app.Block) int { return a.From - b.From })
	for i := range planDays {
		day := today.AddDate(0, 0, i)
		first := true
		for _, b := range cal.Blocks {
			title, ok := name(b.Key, b.Imported, b.Title)
			if !ok || b.Day != day.Format(time.DateOnly) {
				continue
			}
			if first {
				heading(day.Format("Monday 2 January"))
				first = false
			}
			fmt.Fprintf(w, "  %s to %s\t%s\t%s\n", clock(b.From), clock(b.To), cut(title, planRoom(out)), planState(b))
		}
	}
	first := true
	for _, u := range cal.NoTime {
		title, ok := name(u.Item, false, u.Title)
		if !ok {
			continue
		}
		if first {
			heading("No time yet")
			first = false
		}
		fmt.Fprintf(w, "  %d min\t%s\t\n", u.Minutes, cut(title, planRoom(out)))
	}
	for i, g := range cal.Goals {
		if i == 0 {
			heading("Goals this week")
		}
		title, _ := name("", false, g.Name)
		fmt.Fprintf(w, "  %d of %d done\t%s\t\n", g.Done, g.All, cut(title, planRoom(out)))
	}
	if empty {
		fmt.Fprintln(w, "Your plan is empty. Add a task in the desktop app.")
	}
	return w.Flush()
}

func readCalendar(ctx context.Context, st *store.Store) (app.Calendar, error) {
	return app.New(st, app.Options{Dir: filepath.Dir(config.DBPath())}).Calendar(ctx)
}

// planName takes the key of the item of a task, or an empty key for work of the user. It gives false for a hidden item.
type planName func(key string, imported bool, title string) (string, bool)

// planNames gives the title that an agent may see. An agent also reads through a pipe, so zing plan uses it there. A task
// keeps the title of its item after the item is gone. Then nobody knows if the title is private.
func planNames(ctx context.Context, st *store.Store, policy share.Policy) (planName, error) {
	items, err := st.List(ctx)
	if err != nil {
		return nil, err
	}
	byKey := map[string]core.Item{}
	for _, it := range items {
		byKey[it.Key] = it
	}
	p, err := st.Plan(ctx)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, t := range p.Tasks {
		if t.Item != "" {
			keys = append(keys, t.Item)
		}
	}
	// The list has no item that is done, gone or hidden for some time. Such an item can still be one that the agent must not know about.
	known, err := st.Known(ctx, keys)
	if err != nil {
		return nil, err
	}
	away := map[string]core.Item{}
	for _, it := range known {
		away[it.Key] = it
	}
	return func(key string, imported bool, title string) (string, bool) {
		if imported {
			meeting := core.Item{Kind: core.KindMessage, Source: share.Calendar}
			if _, ok := policy.Item(meeting); !ok || !policy.Readable(meeting) {
				return share.PrivateMeeting, ok
			}
			return share.Redact(title), true
		}
		if key == "" {
			return share.Redact(title), true
		}
		it, ok := byKey[key]
		if !ok {
			it, ok = away[key]
			if !ok {
				source, _, _ := strings.Cut(key, ":")
				it = core.Item{Key: key, Source: source}
			}
			_, ok = policy.Item(it)
			return "Finished item", ok
		}
		seen, ok := policy.Item(it)
		if !ok || !policy.Readable(it) {
			return seen.Title, ok
		}
		return share.Redact(title), true
	}, nil
}

func planState(b app.Block) string {
	switch {
	case b.Done:
		return "Done"
	case b.Suggested && b.Urgent:
		return "Suggested, urgent"
	case b.Suggested:
		return "Suggested"
	case b.Kind == "meeting":
		return "Meeting"
	}
	return ""
}

// The other two columns use at most 40 characters of the line.
func planRoom(out io.Writer) int {
	if w := width(out); w > 0 {
		return max(w-40, minTitle)
	}
	return 0
}

func clock(minute int) string {
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}
