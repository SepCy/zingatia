package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/breaks"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/notify"
)

var changedAt = time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)

func item(key string, p core.Priority) core.Item {
	return core.Item{
		Changed: changedAt, Container: "Mira", Key: key, Kind: core.KindMessage, Priority: p,
		Source: "telegram", Title: "Can you look at <b>this</b>?", Updated: changedAt, URL: "https://t.me/" + key,
	}
}

func reminder(key string, hour bool) core.Item {
	return core.Item{
		Changed: changedAt, Key: key, Kind: core.KindReminder, Priority: core.ForYou, Reminder: core.Reminder{Due: changedAt, Hour: hour},
		Source: core.SourceReminder, Title: "Check the tax ID", Updated: changedAt,
	}
}

func TestPlan(t *testing.T) {
	u1, u2, u3, u4 := item("u1", core.Urgent), item("u2", core.Urgent), item("u3", core.Urgent), item("u4", core.Urgent)
	m1, m2 := item("m1", core.ForYou), item("m2", core.ForYou)
	day, r1 := reminder("day", false), reminder("r1", true)
	at := "At " + changedAt.Local().Format("15:04") + ": Reminder"
	tests := []struct {
		name  string
		items []core.Item
		told  []core.Item
		due   breaks.Kind
		want  []string
	}{
		{"nothing new", nil, nil, breaks.Away, nil},
		{"urgent at once", []core.Item{u1, m1}, nil, "", []string{"Urgent: Telegram Mira [u1] open urgent"}},
		{"urgent told", []core.Item{u1}, []core.Item{u1}, "", nil},
		{"for you waits", []core.Item{m1, m2}, nil, "", nil},
		{"for you at a break", []core.Item{m1}, nil, breaks.Away, []string{"You are back: Telegram Mira [m1] open"}},
		{"several for you", []core.Item{m1, m2}, nil, breaks.Away, []string{"You are back: 2 new items for you [m1 m2]"}},
		{"told for you", []core.Item{m1, m2}, []core.Item{m1}, breaks.Away, []string{"You are back: Telegram Mira [m2] open"}},
		{"after a push", []core.Item{m1, m2}, nil, breaks.Push, []string{"After your push: 2 new items for you [m1 m2]"}},
		{"few urgent", []core.Item{u1, u2}, nil, "", []string{"Urgent: Telegram Mira [u1] open urgent", "Urgent: Telegram Mira [u2] open urgent"}},
		{"a reminder with an hour", []core.Item{r1, day, m1}, nil, "", []string{at + " [r1]"}},
		{"a reminder with an hour told", []core.Item{r1}, []core.Item{r1}, breaks.Away, nil},
		{"a reminder without an hour", []core.Item{day}, nil, breaks.Away, []string{"You are back: Reminder [day]"}},
		{"both at a break", []core.Item{r1, day}, nil, breaks.Push, []string{at + " [r1]", "After your push: Reminder [day]"}},
		{"many with an hour", []core.Item{r1, reminder("r2", true), reminder("r3", true), reminder("r4", true)}, nil, "", []string{"Reminders: 4 new items for you [r1 r2 r3 r4]"}},
		{"many urgent", []core.Item{u1, u2, u3, u4}, nil, "", []string{"4 urgent items [u1 u2 u3 u4] urgent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			told := map[string]bool{}
			for _, it := range tt.told {
				told[pair(it)] = true
			}
			var got []string
			for _, n := range plan(tt.items, told, tt.due) {
				got = append(got, describe(n))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("plan = %q, want %q", got, tt.want)
			}
		})
	}
}

func describe(n notice) string {
	var keys []string
	for _, it := range n.items {
		keys = append(keys, it.Key)
	}
	s := n.note.Summary + " [" + strings.Join(keys, " ") + "]"
	if n.note.Open {
		s += " open"
	}
	if n.note.Urgent {
		s += " urgent"
	}
	return s
}

func TestSummaryBody(t *testing.T) {
	var items []core.Item
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		items = append(items, item(k, core.ForYou))
	}
	got := summary(items, "You are back").note.Body
	want := strings.Repeat("Telegram Mira: Can you look at <b>this</b>?\n", 5) + "And 2 more."
	if got != want {
		t.Errorf("summary body = %q, want %q", got, want)
	}
}

func TestPair(t *testing.T) {
	it := item("tg:1\t2", core.Urgent)
	it.Changed = time.Date(2026, 12, 18, 10, 30, 0, 500, time.FixedZone("EAT", 3*3600))
	if got, want := pair(it), "tg:1 2\t2026-12-18T07:30:00Z"; got != want {
		t.Errorf("pair = %q, want %q", got, want)
	}
}

func TestCameBack(t *testing.T) {
	tests := []struct {
		name  string
		idles []time.Duration
		want  []bool
	}{
		{"always active", []time.Duration{0, 10 * time.Second, 0}, []bool{false, false, false}},
		{"short pause", []time.Duration{4 * time.Minute, time.Second}, []bool{false, false}},
		{"back from a break", []time.Duration{5 * time.Minute, 6 * time.Minute, time.Second, 0}, []bool{false, false, true, false}},
		{"still away", []time.Duration{6 * time.Minute, 7 * time.Minute}, []bool{false, false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := 0
			w := &watcher{breaks: chosen(t, ""), idle: func(context.Context) (time.Duration, error) {
				d := tt.idles[i]
				i++
				return d, nil
			}}
			var got []bool
			for range tt.idles {
				got = append(got, w.cameBack(context.Background()))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("cameBack = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCameBackWithoutIdle(t *testing.T) {
	failing := &watcher{idle: func(context.Context) (time.Duration, error) { return 0, errors.New("no idle") }}
	for _, w := range []*watcher{{}, failing} {
		if w.cameBack(context.Background()) {
			t.Error("cameBack = true without an idle time")
		}
	}
}

func TestLock(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name    string
		age     time.Duration
		held    bool
		wantErr error
	}{
		{"free", 0, false, nil},
		{"busy", time.Second, true, errBusy},
		{"stale", 3 * time.Minute, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "announced.lock")
			if tt.held {
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
				old := now.Add(-tt.age)
				if err := os.Chtimes(path, old, old); err != nil {
					t.Fatal(err)
				}
			}
			unlock, err := lock(path, func() time.Time { return now })
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("lock error = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			unlock()
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the lock stays after unlock: %v", err)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st := openStore(t, dir, item("tg:urgent", core.Urgent), item("tg:mine", core.ForYou), item("tg:told", core.Urgent))
	path := filepath.Join(dir, "announced.tsv")
	if err := os.WriteFile(path, []byte(pair(item("tg:told", core.Urgent))+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var sent []string
	idle := 6 * time.Minute
	w := &watcher{
		dir:  dir,
		idle: func(context.Context) (time.Duration, error) { return idle, nil },
		now:  time.Now,
		send: func(_ context.Context, n notify.Note) (uint32, error) {
			sent = append(sent, n.Summary)
			return uint32(len(sent)), nil
		},
		sent:     map[uint32]core.Item{},
		settings: always(chosen(t, "")),
		st:       st,
	}
	steps := []struct {
		name string
		idle time.Duration
		want []string
	}{
		{"urgent at once", 6 * time.Minute, []string{"Urgent: Telegram Mira"}},
		{"nothing twice", 7 * time.Minute, nil},
		{"for you at the break", 0, []string{"You are back: Telegram Mira"}},
		{"all told", 0, nil},
	}
	for _, s := range steps {
		sent, idle = nil, s.idle
		if err := w.check(ctx); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(sent, s.want) {
			t.Errorf("%s: sent %q, want %q", s.name, sent, s.want)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"tg:told", "tg:urgent", "tg:mine"} {
		if !strings.Contains(string(data), key+"\t2026-12-18T09:30:00Z\n") {
			t.Errorf("announced.tsv = %q, want a line for %s", data, key)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "announced.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("check left the lock: %v", err)
	}
}

func TestCheckKeepsTheBreak(t *testing.T) {
	tests := []struct {
		name    string
		busy    bool
		sendErr error
	}{
		{"the send fails", false, errors.New("exit status 1")},
		{"the lock is busy", true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			lockDir := filepath.Join(dir, "announced.lock")
			idle, sendErr, sent := 6*time.Minute, tt.sendErr, 0
			w := &watcher{
				dir:  dir,
				idle: func(context.Context) (time.Duration, error) { return idle, nil },
				now:  time.Now,
				send: func(context.Context, notify.Note) (uint32, error) {
					if sendErr != nil {
						return 0, sendErr
					}
					sent++
					return 1, nil
				},
				sent:     map[uint32]core.Item{},
				settings: always(chosen(t, "")),
				st:       openStore(t, dir, item("tg:mine", core.ForYou)),
			}
			if err := w.check(context.Background()); err != nil {
				t.Fatal(err)
			}
			idle = 0
			if tt.busy {
				if err := os.Mkdir(lockDir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.check(context.Background()); !errors.Is(err, tt.sendErr) {
				t.Fatalf("check = %v, want %v", err, tt.sendErr)
			}
			if tt.busy {
				if err := os.Remove(lockDir); err != nil {
					t.Fatal(err)
				}
			}
			sendErr = nil
			if err := w.check(context.Background()); err != nil {
				t.Fatal(err)
			}
			if sent != 1 {
				t.Errorf("sent %d notifications after the failure, want 1", sent)
			}
		})
	}
}

func TestDigest(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st := openStore(t, dir, item("gl:1", core.FYI))
	settings := chosen(t, "")
	settings.Digest = settings.Digest[:1]
	var now time.Time
	var idle time.Duration
	var sendErr error
	var sent []string
	w := &watcher{
		dir:  dir,
		idle: func(context.Context) (time.Duration, error) { return idle, nil },
		now:  func() time.Time { return now },
		send: func(_ context.Context, n notify.Note) (uint32, error) {
			if sendErr != nil {
				return 0, sendErr
			}
			sent = append(sent, n.Summary)
			return 1, nil
		},
		sent:     map[uint32]core.Item{},
		settings: always(settings),
		st:       st,
	}
	failed := errors.New("exit status 1")
	told := []string{"Digest: 1 new for information"}
	steps := []struct {
		name    string
		add     string
		at      time.Time
		idle    time.Duration
		sendErr error
		want    []string
	}{
		{"first run", "", time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC), 0, nil, nil},
		{"before noon", "", time.Date(2026, 12, 19, 11, 59, 0, 0, time.UTC), 0, nil, nil},
		{"away at noon", "", time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC), 6 * time.Minute, nil, nil},
		{"the send fails", "", time.Date(2026, 12, 19, 12, 10, 0, 0, time.UTC), 0, failed, nil},
		{"back", "", time.Date(2026, 12, 19, 12, 11, 0, 0, time.UTC), 0, nil, told},
		{"told once", "", time.Date(2026, 12, 19, 12, 12, 0, 0, time.UTC), 0, nil, nil},
		{"nothing new the next day", "", time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC), 0, nil, nil},
		{"new item waits", "gl:2", time.Date(2026, 12, 20, 12, 5, 0, 0, time.UTC), 0, nil, nil},
		{"only the new item", "", time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC), 0, nil, told},
	}
	for _, s := range steps {
		if s.add != "" {
			if err := st.Upsert(ctx, []core.Item{item(s.add, core.FYI)}); err != nil {
				t.Fatal(err)
			}
		}
		now, idle, sendErr, sent = s.at, s.idle, s.sendErr, nil
		if err := w.check(ctx); !errors.Is(err, s.sendErr) {
			t.Fatalf("%s: check = %v, want %v", s.name, err, s.sendErr)
		}
		if !slices.Equal(sent, s.want) {
			t.Errorf("%s: sent %q, want %q", s.name, sent, s.want)
		}
	}
}

func TestCheckAtAWorkBreak(t *testing.T) {
	tests := []struct {
		name  string
		work  string
		kinds string
		idles []time.Duration
		want  []string
	}{
		{"no break", "", "", []time.Duration{0, 0}, nil},
		{"a commit", "commit\n", "", []time.Duration{0, 0}, []string{"After your commit: Telegram Mira"}},
		{"a commit and a push", "commit\npush\n", "", []time.Duration{0, 0}, []string{"After your push: Telegram Mira"}},
		{"the user turned commits off", "commit\n", "away,push,test", []time.Duration{0, 0}, nil},
		{"only the push counts", "commit\npush\ntest\n", "push", []time.Duration{0, 0}, []string{"After your push: Telegram Mira"}},
		{"the user turned the return off", "", "commit", []time.Duration{6 * time.Minute, 0}, nil},
		{"no return, so the tests count at once", "test\n", "test", []time.Duration{6 * time.Minute, 7 * time.Minute}, []string{"After your test run: Telegram Mira"}},
		{"the tests end while the user is away", "test\n", "", []time.Duration{6 * time.Minute, 7 * time.Minute}, nil},
		{"the user comes back after the tests", "test\n", "", []time.Duration{6 * time.Minute, 0}, []string{"You are back: Telegram Mira"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			i := 0
			var sent []string
			w := &watcher{
				dir:  dir,
				idle: func(context.Context) (time.Duration, error) { i++; return tt.idles[i-1], nil },
				now:  time.Now,
				send: func(_ context.Context, n notify.Note) (uint32, error) {
					sent = append(sent, n.Summary)
					return 1, nil
				},
				sent:     map[uint32]core.Item{},
				settings: always(chosen(t, tt.kinds)),
				st:       openStore(t, dir, item("m1", core.ForYou)),
			}
			signal := filepath.Join(dir, "break")
			if tt.work != "" {
				if err := os.WriteFile(signal, []byte(tt.work), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for range tt.idles {
				if err := w.check(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			if !slices.Equal(sent, tt.want) {
				t.Errorf("sent %q, want %q", sent, tt.want)
			}
			if _, err := os.Stat(signal); err == nil {
				t.Error("the break file is still there, so the next check sees the same break again")
			}
		})
	}
}

// The user changes the settings while zing watch runs.
func TestCheckReadsTheSettingsAgain(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	now := time.Date(2026, 12, 18, 15, 30, 0, 0, time.UTC)
	settings, broken := chosen(t, ""), error(nil)
	var sent []string
	w := &watcher{
		dir: dir,
		now: func() time.Time { return now },
		send: func(_ context.Context, n notify.Note) (uint32, error) {
			sent = append(sent, n.Summary)
			return 1, nil
		},
		sent:     map[uint32]core.Item{},
		settings: func() (breaks.Settings, error) { return settings, broken },
		st:       openStore(t, dir, item("gl:1", core.FYI), item("m1", core.ForYou)),
	}
	if err := w.st.SetCursor(ctx, digestCursor, now.Add(-time.Hour).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	check := func(name string, want ...string) {
		t.Helper()
		sent = nil
		if err := w.check(ctx); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(sent, want) {
			t.Errorf("%s: sent %q, want %q", name, sent, want)
		}
	}
	commit := func() {
		if err := os.WriteFile(filepath.Join(dir, "break"), []byte("commit\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check("the start")
	settings = settings.With(breaks.Commit, false)
	settings.Digest = []time.Time{time.Date(0, 1, 1, 15, 0, 0, 0, time.UTC), time.Date(0, 1, 1, 16, 0, 0, 0, time.UTC)}
	commit()
	check("commits off, and a digest time that is over today")
	broken = errors.New("a wrong line")
	commit()
	check("a broken file keeps the last choice")
	settings, broken = settings.With(breaks.Commit, true), nil
	commit()
	check("commits on again", "After your commit: Telegram Mira")
	now = now.Add(30 * time.Minute)
	check("the next digest time", "Digest: 1 new for information")
}

func TestCheckInAFocus(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	var sent []string
	w := &watcher{
		dir: dir,
		now: func() time.Time { return now },
		send: func(_ context.Context, n notify.Note) (uint32, error) {
			sent = append(sent, n.Summary)
			return 1, nil
		},
		sent:     map[uint32]core.Item{},
		settings: always(chosen(t, "")),
		st:       openStore(t, dir, item("gl:1", core.FYI), item("m1", core.ForYou), item("u1", core.Urgent)),
	}
	if err := w.st.SetCursor(ctx, digestCursor, now.Add(-time.Hour).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if err := w.st.SetFocus(ctx, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "break"), []byte("commit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		name string
		at   time.Time
		want []string
	}{
		{"the start", now, []string{"Urgent: Telegram Mira"}},
		{"the last minute", now.Add(59 * time.Minute), nil},
		{"the end", now.Add(time.Hour), []string{"After your commit: Telegram Mira", "Digest: 1 new for information"}},
	} {
		now, sent = step.at, nil
		if err := w.check(ctx); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(sent, step.want) {
			t.Errorf("%s: sent %q, want %q", step.name, sent, step.want)
		}
	}
}

// The user chose the minute of a reminder with an hour, so a focus does not hold it back.
func TestReminderInAFocus(t *testing.T) {
	ctx, dir, now := context.Background(), t.TempDir(), time.Now()
	var sent []string
	w := &watcher{
		dir: dir,
		now: func() time.Time { return now },
		send: func(_ context.Context, n notify.Note) (uint32, error) {
			sent = append(sent, n.Body)
			return 1, nil
		},
		sent:     map[uint32]core.Item{},
		settings: always(chosen(t, "")),
		st:       openStore(t, dir),
	}
	for _, r := range []store.Reminder{
		{At: now.Add(-time.Minute), Hour: true, Text: "Call Ana"},
		{At: now.Add(-time.Minute), Text: "Check the tax ID"},
	} {
		if _, _, err := w.st.AddReminder(ctx, r, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.st.SetFocus(ctx, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := w.st.EndSnoozes(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "break"), []byte("commit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		name string
		at   time.Time
		want []string
	}{
		{"in the focus", now, []string{"Call Ana"}},
		{"nothing twice", now, nil},
		{"after the focus", now.Add(time.Hour), []string{"Check the tax ID"}},
		{"nothing after that", now.Add(time.Hour), nil},
	} {
		now, sent = step.at, nil
		if err := w.check(ctx); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(sent, step.want) {
			t.Errorf("%s: sent %q, want %q", step.name, sent, step.want)
		}
	}
}

// zing watch and zingd look at the same time, in any order. The user must hear a reminder one time.
func TestReminderTellsOnce(t *testing.T) {
	ctx, dir, now := context.Background(), t.TempDir(), time.Now()
	var sent []string
	w := &watcher{
		dir: dir,
		now: func() time.Time { return now },
		send: func(_ context.Context, n notify.Note) (uint32, error) {
			sent = append(sent, n.Body)
			return 1, nil
		},
		sent:     map[uint32]core.Item{},
		settings: always(chosen(t, "")),
		st:       openStore(t, dir),
	}
	if _, _, err := w.st.AddReminder(ctx, store.Reminder{At: now.Add(-time.Minute), Hour: true, Text: "Call Ana"}, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := w.check(ctx); err != nil {
			t.Fatal(err)
		}
		if err := w.st.EndSnoozes(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(sent, []string{"Call Ana"}) {
		t.Errorf("sent %q, want one notification", sent)
	}
}

// chosen gives the default settings, with other breaks when kinds is not empty.
func chosen(t *testing.T, kinds string) breaks.Settings {
	t.Helper()
	s, err := breaks.Parse(func(key string) string {
		if key == "ZINGATIA_BREAKS" {
			return kinds
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func always(s breaks.Settings) func() (breaks.Settings, error) {
	return func() (breaks.Settings, error) { return s, nil }
}

func TestClickOnTheDigest(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	for _, app := range []string{"", "/opt/zing-app"} {
		dir := filepath.Join(dir, "x"+filepath.Base(app))
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		var note notify.Note
		var started []string
		starts := 0
		w := &watcher{
			app: app,
			dir: dir,
			now: func() time.Time { return now },
			send: func(_ context.Context, n notify.Note) (uint32, error) {
				note = n
				return 7, nil
			},
			sent:     map[uint32]core.Item{},
			settings: always(chosen(t, "")),
			st:       openStore(t, dir, item("gl:1", core.FYI)),
			start: func(path string, args ...string) error {
				started = append([]string{path}, args...)
				starts++
				return nil
			},
		}
		if err := w.st.SetCursor(ctx, digestCursor, now.Add(-time.Hour).Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
		if err := w.check(ctx); err != nil {
			t.Fatal(err)
		}
		if last, err := w.st.LastDigest(ctx); err != nil || !slices.Equal(last.Keys, []string{"gl:1"}) {
			t.Errorf("app %q: LastDigest() = %+v, %v", app, last, err)
		}
		for range 2 {
			if err := w.click(ctx, 7); err != nil {
				t.Fatal(err)
			}
		}
		if starts > 1 {
			t.Errorf("app %q: a double signal started the app %d times", app, starts)
		}
		var want []string
		if app != "" {
			want = []string{app, "--digest"}
		}
		if note.Open != (app != "") || !slices.Equal(started, want) {
			t.Errorf("app %q: Open = %v, started %q, want %q", app, note.Open, started, want)
		}
	}
}

func TestDigestNote(t *testing.T) {
	var items []core.Item
	for i, c := range []string{"a", "b", "a", "c", "d", "e", "f", "f"} {
		it := item(strconv.Itoa(i), core.FYI)
		it.Container, it.Title = c, c+": Title "+c
		items = append(items, it)
	}
	got := digestNote(items)
	want := "Telegram a: 2 new\nTelegram b: Title b\nTelegram c: Title c\nTelegram d: Title d\nTelegram e: Title e\nAnd 2 more."
	if got.Body != want || got.Summary != "Digest: 8 new for information" || got.Urgent {
		t.Errorf("digestNote = %+v, want the body %q", got, want)
	}
}

func TestWriteIcon(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	uri, err := writeIcon(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(uri, "file:///") || !strings.HasSuffix(uri, "/my%20data/icon.svg") {
		t.Errorf("icon = %q, want a file URI", uri)
	}
	data, err := os.ReadFile(filepath.Join(dir, "icon.svg"))
	if err != nil || !strings.HasPrefix(string(data), "<svg") {
		t.Errorf("icon.svg = %.20q, %v, want an SVG", data, err)
	}
}

func TestCheckLockBusy(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir, item("tg:urgent", core.Urgent))
	if err := os.Mkdir(filepath.Join(dir, "announced.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	w := &watcher{dir: dir, now: time.Now, settings: always(chosen(t, "")), st: st, send: func(context.Context, notify.Note) (uint32, error) {
		t.Error("check sent a notification while another process held the lock")
		return 0, nil
	}}
	if err := w.check(context.Background()); err != nil {
		t.Errorf("check = %v, want no error", err)
	}
}

func TestClick(t *testing.T) {
	ctx := context.Background()
	it := item("tg:urgent", core.Urgent)
	st := openStore(t, t.TempDir(), it)
	var opened []string
	w := &watcher{
		open: func(_ context.Context, url string) error {
			opened = append(opened, url)
			return nil
		},
		sent: map[uint32]core.Item{7: it},
		st:   st,
	}
	for _, id := range []uint32{3, 7, 7} {
		if err := w.click(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"https://t.me/tg:urgent"}; !slices.Equal(opened, want) {
		t.Errorf("opened %q, want %q", opened, want)
	}
	unseen, err := st.Unseen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(unseen) != 0 {
		t.Errorf("unseen = %v, want none after the click", unseen)
	}
}

func openStore(t *testing.T, dir string, items ...core.Item) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Upsert(context.Background(), items); err != nil {
		t.Fatal(err)
	}
	return st
}
