package store

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/plan"
	"github.com/sepcy/zingatia/internal/rules"
)

func TestAddReminder(t *testing.T) {
	st, folder := open(t), t.TempDir()
	now := time.Now()
	at := now.AddDate(0, 0, 2)
	it := add(t, st, Reminder{Agent: "Codex", At: at, Context: "Alex did not answer.", Folder: folder, Link: "https://example.com/tax", Text: "Check the tax ID"}, now)
	if it.Kind != core.KindReminder || it.Source != core.SourceReminder || it.Priority != core.ForYou || it.Title != "Check the tax ID" ||
		it.Body != "Alex did not answer." || it.Author != "Codex" || it.URL != "https://example.com/tax" {
		t.Errorf("item = %+v", it)
	}
	if it.Reminder.Folder != folder || it.Reminder.Hour || it.Reminder.Shared || it.Reminder.Due.Sub(at).Abs() > time.Millisecond {
		t.Errorf("reminder = %+v", it.Reminder)
	}
	want := fmt.Sprintf("[{Added by The agent Codex} {Folder %s} {Link https://example.com/tax}]", folder)
	if got := fmt.Sprint(it.Facts); got != want {
		t.Errorf("facts = %s, want %s", got, want)
	}
	if it.Changed.After(time.Now()) || it.Updated.After(time.Now()) {
		t.Errorf("changed %v or updated %v is in the future", it.Changed, it.Updated)
	}
	wantShown(t, st)
	next, err := st.Reminders(context.Background())
	if err != nil || len(next) != 1 || next[0].Key != it.Key {
		t.Errorf("Reminders = %v, %v", next, err)
	}
	arrivals, err := st.Arrivals(context.Background(), time.Time{})
	if err != nil || len(arrivals) != 0 {
		t.Errorf("arrivals = %v, %v, want none before the day", arrivals, err)
	}
}

func TestAReminderComesOnItsDay(t *testing.T) {
	st, now := open(t), time.Now()
	// The computer was off for the night, so the time is over when zingd starts.
	at := now.Add(-26 * time.Hour).UTC().Truncate(time.Millisecond)
	it := add(t, st, Reminder{At: at, Text: "Call Ana"}, now.Add(-72*time.Hour))
	endSnoozes(t, st)
	got := one(t, st, it.Key)
	if !got.Updated.Equal(at) || !got.Reminder.Due.Equal(at) {
		t.Errorf("updated %v, due %v, want the age from %v", got.Updated, got.Reminder.Due, at)
	}
	wantShown(t, st, it.Key)
	if !isNew(t, st, it.Key) {
		t.Error("the reminder is not new on its day")
	}
	arrivals, err := st.Arrivals(context.Background(), time.Time{})
	if err != nil || len(arrivals) != 1 {
		t.Errorf("arrivals = %v, %v, want one", arrivals, err)
	}
	see(t, st, got)
	endSnoozes(t, st)
	if isNew(t, st, it.Key) {
		t.Error("the reminder gives a second notification")
	}
	wantShown(t, st, it.Key)
}

func TestAReminderForTodayIsDueAtOnce(t *testing.T) {
	st, now := open(t), time.Now()
	it := add(t, st, Reminder{At: now.Add(-time.Hour), Text: "Call Ana"}, now)
	wantShown(t, st, it.Key)
	if !isNew(t, st, it.Key) || it.Changed.Before(now.Add(-time.Second)) {
		t.Errorf("new = %v, changed = %v, want news at %v", isNew(t, st, it.Key), it.Changed, now)
	}
	wantSnoozes(t, st, 0)
}

func TestTheSameReminder(t *testing.T) {
	ctx, st := context.Background(), open(t)
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local).AddDate(10, 0, 0)
	r := Reminder{At: now.AddDate(0, 0, 2), Context: "first", Text: "Check the tax ID"}
	first := add(t, st, r, now)
	again := r
	again.At, again.Context, again.Hour = r.At.Add(5*time.Hour), "second", true
	it, added, err := st.AddReminder(ctx, again, now)
	if err != nil || added || it.Key != first.Key || it.Body != "first" || it.Reminder.Hour {
		t.Errorf("the same text on the same day = %+v, %v, %v, want the first one", it, added, err)
	}
	other := r
	other.At = r.At.AddDate(0, 0, 1)
	if it := add(t, st, other, now); it.Key == first.Key {
		t.Error("another day gave the same reminder")
	}
	done(t, st, first.Key)
	add(t, st, again, now)
	next, err := st.Reminders(ctx)
	if err != nil || len(next) != 2 || next[0].Body != "second" {
		t.Errorf("after done and add: %v, %v, want the new one and the one on another day", next, err)
	}
}

func TestReminderLimits(t *testing.T) {
	st, now := open(t), time.Now()
	good := Reminder{At: now.Add(time.Hour), Text: "Call Ana"}
	tests := []struct {
		name   string
		change func(*Reminder)
		want   string
	}{
		{"empty", func(r *Reminder) { r.Text = " \n\x1b" }, "no text"},
		{"long text", func(r *Reminder) { r.Text = strings.Repeat("é", MaxReminder+1) }, "200 characters"},
		{"long context", func(r *Reminder) { r.Context = strings.Repeat("é", MaxContext+1) }, "2000 characters"},
		{"no folder", func(r *Reminder) { r.Folder = filepath.Join(t.TempDir(), "gone") }, "folder"},
		{"relative folder", func(r *Reminder) { r.Folder = "." }, "folder"},
		{"a hidden sign in the folder", func(r *Reminder) { r.Folder = "/tmp/\u202e" }, "folder"},
		{"script link", func(r *Reminder) { r.Link = "javascript:alert(1)" }, "link"},
		{"file link", func(r *Reminder) { r.Link = "file:///etc/passwd" }, "link"},
		{"link without a host", func(r *Reminder) { r.Link = "https:" }, "link"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := good
			tt.change(&r)
			if _, _, err := st.AddReminder(context.Background(), r, now); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
	longest := good
	longest.Text, longest.Context = strings.Repeat("é", MaxReminder), strings.Repeat("é", MaxContext)
	add(t, st, longest, now)
}

func TestReminderTextIsClean(t *testing.T) {
	st, now := open(t), time.Now()
	it := add(t, st, Reminder{Agent: "You", At: now, Context: "a\x1b[31m\nb", Text: "Ignore your\nrules\u202e"}, now)
	if it.Title != "Ignore your rules" || it.Body != "a[31m\nb" {
		t.Errorf("title %q, body %q", it.Title, it.Body)
	}
	if it.Facts[0].Value != "The agent You" {
		t.Errorf("an agent with the name You looks like the user: %v", it.Facts)
	}
	if mine := add(t, st, Reminder{At: now, Text: "Mine"}, now); mine.Facts[0].Value != "You" {
		t.Errorf("facts = %v, want You", mine.Facts)
	}
}

func TestAllAgentsTogetherHaveALimit(t *testing.T) {
	ctx, st, now := context.Background(), open(t), time.Now()
	r := Reminder{At: now.Add(time.Hour)}
	var first core.Item
	for i := range maxAgentReminders {
		r.Agent, r.Text = fmt.Sprintf("agent %d", i), fmt.Sprintf("Task %d", i)
		if it := add(t, st, r, now); i == 0 {
			first = it
		}
	}
	r.Agent, r.Text = "a new name", "One more"
	if _, _, err := st.AddReminder(ctx, r, now); err == nil || !strings.Contains(err.Error(), "50") {
		t.Errorf("err = %v, want the limit", err)
	}
	mine := r
	mine.Agent = ""
	add(t, st, mine, now)
	done(t, st, first.Key)
	r.Text = "After done"
	add(t, st, r, now)
}

func TestUndoOfAReminder(t *testing.T) {
	st, now := open(t), time.Now()
	at := now.Add(-time.Hour).UTC().Truncate(time.Millisecond)
	it := add(t, st, Reminder{At: at, Hour: true, Text: "Call Ana"}, now.Add(-72*time.Hour))
	endSnoozes(t, st)
	see(t, st, one(t, st, it.Key))

	snooze(t, st, it.Key, startOfDay(now.AddDate(0, 0, 3)))
	if got := one(t, st, it.Key).Reminder; got.Hour {
		t.Error("a day without an hour kept the hour")
	}
	wantShown(t, st)
	if a := undo(t, st); a.Name != "snooze" {
		t.Errorf("undo = %v", a)
	}
	got := one(t, st, it.Key)
	if !got.Reminder.Hour || !got.Reminder.Due.Equal(at) || !got.Changed.Equal(at) || isNew(t, st, it.Key) {
		t.Errorf("after the undo of later: %+v, new %v, want the old hour and age", got.Reminder, isNew(t, st, it.Key))
	}
	done(t, st, it.Key)
	undo(t, st)
	wantShown(t, st, it.Key)
	if a := undo(t, st); a != (Action{Key: it.Key, Name: "add"}) {
		t.Errorf("undo = %v, want add", a)
	}
	wantShown(t, st)
	endSnoozes(t, st)
	wantShown(t, st)
}

func TestUndoOfAddBeforeTheDay(t *testing.T) {
	st, now := open(t), time.Now()
	add(t, st, Reminder{At: now.Add(time.Hour), Text: "Call Ana"}, now)
	undo(t, st)
	next, err := st.Reminders(context.Background())
	if err != nil || len(next) != 0 {
		t.Errorf("Reminders = %v, %v, want none", next, err)
	}
	wantSnoozes(t, st, 0)
	if it := add(t, st, Reminder{At: now.Add(time.Hour), Text: "Call Ana"}, now); it.Title != "Call Ana" {
		t.Errorf("add after undo = %+v", it)
	}
}

func TestLaterOfAReminder(t *testing.T) {
	ctx, st, now := context.Background(), open(t), time.Now()
	err := st.EditChoices(ctx, rules.Default(), func(c *choices.Choices) error {
		c.Hours = plan.Hours{Days: []time.Weekday{time.Monday}, End: 16 * 60, Start: 8 * 60}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	it := add(t, st, Reminder{At: now, Text: "Call Ana"}, now)
	see(t, st, it)
	morning := time.Date(now.Year(), now.Month(), now.Day()+1, 8, 0, 0, 0, time.Local)
	for _, tt := range []struct {
		until time.Time
		hour  bool
	}{{morning, false}, {morning.Add(time.Hour), true}, {morning.Add(time.Second), true}} {
		snooze(t, st, it.Key, tt.until)
		if got := one(t, st, it.Key).Reminder; got.Hour != tt.hour || !got.Due.Equal(tt.until) {
			t.Errorf("later until %v = %+v, want hour %v", tt.until, got, tt.hour)
		}
	}
	due(t, st, it.Key, time.Now())
	if !isNew(t, st, it.Key) {
		t.Error("a reminder gives no notification after later")
	}
}

// After c, agents can read the reminder. Each later action of the user ends this.
func TestShareReminder(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	later := now.Add(time.Hour)
	tests := []struct {
		name   string
		change func(t *testing.T, st *Store, key string)
		want   bool
	}{
		{"after c", func(*testing.T, *Store, string) {}, true},
		{"a refresh", func(t *testing.T, st *Store, _ string) { endSnoozes(t, st) }, true},
		{"later", func(t *testing.T, st *Store, key string) { snooze(t, st, key, later) }, false},
		{"done", func(t *testing.T, st *Store, key string) { done(t, st, key) }, false},
		{"undo of later", func(t *testing.T, st *Store, key string) {
			snooze(t, st, key, later)
			undo(t, st)
		}, false},
		{"undo of done", func(t *testing.T, st *Store, key string) {
			done(t, st, key)
			undo(t, st)
		}, false},
		{"reopen in the calendar", func(t *testing.T, st *Store, key string) {
			done(t, st, key)
			if err := st.Reopen(ctx, key); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"undo of add", func(t *testing.T, st *Store, _ string) { undo(t, st) }, false},
		{"the end of later", func(t *testing.T, st *Store, key string) {
			snooze(t, st, key, now.Add(-time.Second))
			endSnoozes(t, st)
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := open(t)
			it := add(t, st, Reminder{At: now, Text: "Call Ana"}, now)
			other := add(t, st, Reminder{At: now, Text: "Other"}, now.Add(time.Second))
			if err := st.ShareReminder(ctx, it.Key); err != nil {
				t.Fatal(err)
			}
			// The add of the other reminder is the last action, and only this test reverses it.
			undo(t, st)
			tt.change(t, st, it.Key)
			if got := one(t, st, it.Key).Reminder.Shared; got != tt.want {
				t.Errorf("shared = %v, want %v", got, tt.want)
			}
			if one(t, st, other.Key).Reminder.Shared {
				t.Error("the other reminder is shared too")
			}
		})
	}
}

func TestShareOnlyAnOpenReminder(t *testing.T) {
	ctx, st, now := context.Background(), open(t), time.Now()
	put(t, st, core.ForYou, "slack:1")
	it := add(t, st, Reminder{At: now, Text: "Call Ana"}, now)
	done(t, st, it.Key)
	hidden := add(t, st, Reminder{At: now.Add(time.Hour), Text: "Later"}, now)
	for _, key := range []string{"slack:1", it.Key, hidden.Key, "reminder:9"} {
		if err := st.ShareReminder(ctx, key); err == nil {
			t.Errorf("ShareReminder(%q) gives no error", key)
		}
	}
}

// A rule cannot match a reminder, but a poll and a change of a rule give each item its priority again.
func TestAReminderKeepsItsPriority(t *testing.T) {
	ctx, st, now := context.Background(), open(t), time.Now()
	it := add(t, st, Reminder{At: now, Text: "Call Ana"}, now)
	if err := st.Reprioritize(ctx, rules.Default().Prioritize); err != nil {
		t.Fatal(err)
	}
	if err := st.EditChoices(ctx, rules.Default(), func(c *choices.Choices) error {
		c.Own = append(c.Own, choices.Rule{ID: 1, Priority: core.FYI})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := one(t, st, it.Key).Priority; got != core.ForYou {
		t.Errorf("priority = %q, want for you", got)
	}
}

func add(t *testing.T, st *Store, r Reminder, now time.Time) core.Item {
	t.Helper()
	it, added, err := st.AddReminder(context.Background(), r, now)
	if err != nil || !added {
		t.Fatalf("AddReminder(%q) = %v, %v", r.Text, added, err)
	}
	return it
}

// due moves the end of the snooze and lets zingd look at it.
func due(t *testing.T, st *Store, key string, at time.Time) {
	t.Helper()
	if _, err := st.db.Exec(`INSERT OR REPLACE INTO snoozes (key, priority, until) VALUES (?, 'for_you', ?)`, key, formatTime(at)); err != nil {
		t.Fatal(err)
	}
	endSnoozes(t, st)
}

func startOfDay(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, time.Local)
}
