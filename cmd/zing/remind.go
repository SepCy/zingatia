package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
)

const minuteLayout = "2006-01-02 15:04"

func remind(ctx context.Context, st *store.Store, args []string, out io.Writer) error {
	switch len(args) {
	case 0:
		return listReminders(ctx, st, out)
	case 2:
		answer, err := saveReminder(ctx, st, store.Reminder{Text: args[0]}, args[1], time.Now())
		if err != nil {
			return err
		}
		fmt.Fprintln(out, answer)
		return nil
	default:
		return errors.New("zing remind needs a text and a day. For example: zing remind \"Check the tax ID\" tomorrow.")
	}
}

func listReminders(ctx context.Context, st *store.Store, out io.Writer) error {
	items, err := st.Reminders(ctx)
	if err != nil {
		return err
	}
	if !terminal(out) {
		policy, err := config.Sharing()
		if err != nil {
			return err
		}
		items = policy.Items(items)
	}
	if len(items) == 0 {
		fmt.Fprintln(out, "Zingatia has no reminder for a later time.")
		return nil
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	now := time.Now()
	for _, it := range items {
		fmt.Fprintf(w, "  %s\t%s\t%s\n", clean.Line(it.Key), dueText(it.Reminder, now), clean.Line(it.Title))
	}
	return w.Flush()
}

// saveReminder gives the answer with the day, so the user sees a wrong day immediately.
func saveReminder(ctx context.Context, st *store.Store, r store.Reminder, when string, now time.Time) (string, error) {
	chosen, err := st.Choices(ctx)
	if err != nil {
		return "", err
	}
	if r.At, r.Hour, err = parseWhen(when, now, chosen.Hours.OrDefault().Start); err != nil {
		return "", err
	}
	if r.Folder, err = fullPath(r.Folder); err != nil {
		return "", err
	}
	it, added, err := st.AddReminder(ctx, r, now)
	if err != nil {
		return "", err
	}
	day, text := dueText(it.Reminder, now), clean.Line(it.Title)
	if !added {
		return fmt.Sprintf("Zingatia has this reminder already, for %s: %s", day, text), nil
	}
	return fmt.Sprintf("Zingatia reminds you on %s: %s", day, text), nil
}

// parseWhen reads a day, or a day with an hour. A day starts at start, a minute of the day. Today is correct at each time,
// but an hour must not be over.
func parseWhen(text string, now time.Time, start int) (at time.Time, hour bool, err error) {
	year, month, today := now.Date()
	morning := func(days int) time.Time {
		return time.Date(year, month, today+days, 0, start, 0, 0, now.Location())
	}
	bad := fmt.Errorf("zing cannot use the time %q. Use a day such as 2026-12-30, tomorrow or 3d. Or use a time such as 2h or \"2026-12-30 14:00\".", text)
	switch text {
	case "today":
		return morning(0), false, nil
	case "tomorrow":
		return morning(1), false, nil
	}
	if number, isDays := strings.CutSuffix(text, "d"); isDays {
		days, err := strconv.Atoi(number)
		// The store keeps a year of four digits.
		if err != nil || days <= 0 || morning(days).Year() > 9999 {
			return time.Time{}, false, bad
		}
		return morning(days), false, nil
	}
	if day, err := time.ParseInLocation(time.DateOnly, text, now.Location()); err == nil {
		at = time.Date(day.Year(), day.Month(), day.Day(), 0, start, 0, 0, now.Location())
		if at.Before(morning(0)) {
			return time.Time{}, false, fmt.Errorf("The day %s is over. Use today or a later day.", text)
		}
		return at, false, nil
	}
	if at, err = time.ParseInLocation(minuteLayout, text, now.Location()); err != nil {
		wait, err := time.ParseDuration(text)
		if err != nil || wait <= 0 {
			return time.Time{}, false, bad
		}
		return now.Add(wait), true, nil
	}
	// When the clock moves ahead, one hour of that night does not exist. Go then gives a different hour.
	if at.Format(minuteLayout) != text {
		return time.Time{}, false, fmt.Errorf("The time %s does not exist, because the clock changes. Use a different hour.", text)
	}
	if !at.After(now) {
		return time.Time{}, false, fmt.Errorf("The time %s is over. Use a later time.", text)
	}
	return at, true, nil
}

// An agent often writes ~ for the home folder, and only a shell replaces it.
func fullPath(folder string) (string, error) {
	folder = strings.TrimSpace(folder)
	rest, ok := strings.CutPrefix(folder, "~")
	if !ok || rest != "" && rest[0] != '/' {
		if folder == "" {
			return "", nil
		}
		return filepath.Clean(folder), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, rest), nil
}

func dueText(r core.Reminder, now time.Time) string {
	due := r.Due.In(now.Location())
	layout := "Monday 2 January"
	if due.Year() != now.Year() {
		layout += " 2006"
	}
	if r.Hour {
		layout += " at 15:04"
	}
	return due.Format(layout)
}
