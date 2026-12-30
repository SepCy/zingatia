package main

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/ste"
)

func TestParseWhen(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	at := func(year int, month time.Month, day, hour, minute int) time.Time {
		return time.Date(year, month, day, hour, minute, 0, 0, paris)
	}
	now := at(2026, 12, 28, 10, 15)
	spring := at(2027, 3, 27, 22, 0)
	tests := []struct {
		text string
		now  time.Time
		want time.Time
		hour bool
	}{
		{"2026-12-30", now, at(2026, 12, 30, 8, 30), false},
		{"2026-12-30 14:00", now, at(2026, 12, 30, 14, 0), true},
		{"2026-12-30 08:30", now, at(2026, 12, 30, 8, 30), true},
		{"2026-12-28", now, at(2026, 12, 28, 8, 30), false},
		{"today", now, at(2026, 12, 28, 8, 30), false},
		{"tomorrow", now, at(2026, 12, 29, 8, 30), false},
		{"3d", now, at(2026, 12, 31, 8, 30), false},
		{"2h", now, now.Add(2 * time.Hour), true},
		{"30m", now, now.Add(30 * time.Minute), true},
		{"2026-12-28 10:16", now, at(2026, 12, 28, 10, 16), true},
		// The clock moves one hour ahead in the night, and the work day still starts at the same time.
		{"tomorrow", spring, at(2027, 3, 28, 8, 30), false},
		{"5h", spring, at(2027, 3, 28, 4, 0), true},
		{"2027-03-28 03:30", spring, at(2027, 3, 28, 3, 30), true},
		{"2027-03-28 02:30", spring, time.Time{}, false},
		{"2026-12-28 10:15", now, time.Time{}, false},
		{"2026-12-28 09:00", now, time.Time{}, false},
		{"2026-12-27", now, time.Time{}, false},
		{"2026-02-30", now, time.Time{}, false},
		{"0d", now, time.Time{}, false},
		{"-1d", now, time.Time{}, false},
		{"0m", now, time.Time{}, false},
		{"-2h", now, time.Time{}, false},
		{"9999999d", now, time.Time{}, false},
		{"", now, time.Time{}, false},
		{"next Friday", now, time.Time{}, false},
		{"30.12.2026", now, time.Time{}, false},
	}
	for _, tt := range tests {
		got, hour, err := parseWhen(tt.text, tt.now, 8*60+30)
		if !got.Equal(tt.want) || hour != tt.hour || (err != nil) != tt.want.IsZero() {
			t.Errorf("parseWhen(%q) = %v, %v, %v, want %v, %v", tt.text, got, hour, err, tt.want, tt.hour)
		}
	}
}

func TestDueText(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		due  time.Time
		hour bool
		want string
	}{
		{time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC), false, "Wednesday 30 December"},
		{time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC), true, "Wednesday 30 December at 14:00"},
		{time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC), false, "Monday 4 January 2027"},
	}
	for _, tt := range tests {
		if got := dueText(core.Reminder{Due: tt.due, Hour: tt.hour}, now); got != tt.want {
			t.Errorf("dueText(%v) = %q, want %q", tt.due, got, tt.want)
		}
	}
}

func TestRemind(t *testing.T) {
	ctx := context.Background()
	t.Setenv("ZINGATIA_AGENT_HIDE", "")
	t.Setenv("ZINGATIA_AGENT_SHARE", "all")
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	tests := []struct {
		args    []string
		want    string
		wantErr string
	}{
		{args: []string{"remind"}, want: `^Zingatia has no reminder for a later time\.\n$`},
		{args: []string{"remind", "Check the tax ID", "3d"}, want: `^Zingatia reminds you on \w+ \d+ \w+( \d{4})?: Check the tax ID\n$`},
		{args: []string{"remind", "Check the tax ID", "3d"}, want: `^Zingatia has this reminder already, for \w+ \d+ \w+( \d{4})?: Check the tax ID\n$`},
		{args: []string{"remind", "Call Ana", "2h"}, want: `^Zingatia reminds you on .+ at \d\d:\d\d: Call Ana\n$`},
		{args: []string{"remind"}, want: `(?s)^  reminder:2 +\w+ \d+ \w+.* at \d\d:\d\d +Call Ana\n  reminder:1 +\w+ \d+ \w+.*Check the tax ID\n$`},
		{args: []string{"count"}, want: `●0`},
		{args: []string{"remind", "Water", "today"}, want: `^Zingatia reminds you on `},
		{args: []string{"undo"}, want: `^zing reversed the add action for reminder:3\.\n$`},
		{args: []string{"done", "reminder:2"}, want: `done`},
		{args: []string{"remind"}, want: `^  reminder:1 [^\n]+\n$`},
		{args: []string{"remind", "Check the tax ID"}, wantErr: "needs a text and a day"},
		{args: []string{"remind", "Check", "tax", "tomorrow"}, wantErr: "needs a text and a day"},
		{args: []string{"remind", "Check", "soon"}, wantErr: "soon"},
		{args: []string{"remind", " ", "tomorrow"}, wantErr: "no text"},
	}
	for _, tt := range tests {
		var out strings.Builder
		err := run(ctx, tt.args, &out)
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("zing %q: err = %v, want %q", tt.args, err, tt.wantErr)
			}
			continue
		}
		if err != nil || !regexp.MustCompile(tt.want).MatchString(out.String()) {
			t.Errorf("zing %q = %q, %v, want %s", tt.args, out.String(), err, tt.want)
		}
		if problems := ste.Check(out.String()); len(problems) > 0 && tt.args[0] == "remind" && len(tt.args) == 3 {
			t.Errorf("%q breaks STE: %v", out.String(), problems)
		}
	}
}

func TestListShowsTheRemindersAfterUrgent(t *testing.T) {
	ctx := context.Background()
	t.Setenv("ZINGATIA_AGENT_HIDE", "")
	t.Setenv("ZINGATIA_AGENT_SHARE", "all")
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	st, err := store.Open(config.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	if _, _, err := st.AddReminder(ctx, store.Reminder{At: now, Text: "Call Ana"}, now); err != nil {
		t.Fatal(err)
	}
	err = st.Upsert(ctx, []core.Item{
		{Key: "slack:1", Kind: core.KindMessage, Priority: core.ForYou, Source: "slack", Title: "Hello", Updated: now.Add(time.Second)},
		{Key: "slack:2", Kind: core.KindMessage, Priority: core.Urgent, Source: "slack", Title: "Help", Updated: now},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := run(ctx, nil, &out); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?s)^URGENT\n.*Help.*\nREMINDERS\n.*Call Ana.*\nFOR YOU\n.*Hello`).MatchString(out.String()) {
		t.Errorf("list = %s", out.String())
	}
	out.Reset()
	if err := run(ctx, []string{"explain", "reminder:1"}, &out); err != nil || !strings.Contains(out.String(), "A reminder is always for you.") {
		t.Errorf("explain = %s, %v", out.String(), err)
	}
}
