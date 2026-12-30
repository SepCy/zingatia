package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/rules"
)

func TestUpsertListCount(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	items := []core.Item{
		{Key: "sentry:A", Priority: core.FYI, Title: "old", Updated: now.Add(-time.Hour)},
		{Key: "sentry:B", Priority: core.Urgent, Signals: core.Signals{Regressed: true}, Title: "urgent", Updated: now},
		{Key: "sentry:C", Priority: core.FYI, Title: "recent", Updated: now},
	}
	if err := st.Upsert(ctx, items); err != nil {
		t.Fatal(err)
	}
	if err := st.Upsert(ctx, items[:1]); err != nil {
		t.Fatal(err)
	}

	got, err := st.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, it := range got {
		keys = append(keys, it.Key)
	}
	if want := []string{"sentry:B", "sentry:C", "sentry:A"}; !slices.Equal(keys, want) {
		t.Errorf("order = %v, want %v", keys, want)
	}
	if !got[0].Signals.Regressed || !got[0].Updated.Equal(now) {
		t.Errorf("round trip lost data: %+v", got[0])
	}

	counts, err := st.Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if counts[core.Urgent] != 1 || counts[core.FYI] != 2 {
		t.Errorf("counts = %v", counts)
	}
}

func TestCursor(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	if c, err := st.Cursor(ctx, "sentry"); err != nil || c != "" {
		t.Fatalf("empty cursor = %q, %v", c, err)
	}
	for _, v := range []string{"first", "second"} {
		if err := st.SetCursor(ctx, "sentry", v); err != nil {
			t.Fatal(err)
		}
	}
	if c, _ := st.Cursor(ctx, "sentry"); c != "second" {
		t.Errorf("cursor = %q", c)
	}
}

func TestReprioritize(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	put(t, st, core.ForYou, "a", "b", "done")
	done(t, st, "done")
	lower := func(it core.Item) core.Priority {
		if it.Key == "a" {
			return core.ForYou
		}
		return core.FYI
	}
	if err := st.Reprioritize(ctx, lower); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	rows, err := st.db.QueryContext(ctx, `SELECT key, priority, state FROM items`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, priority, state string
		if err := rows.Scan(&key, &priority, &state); err != nil {
			t.Fatal(err)
		}
		got[key] = priority + " " + state
	}
	want := map[string]string{"a": "for_you open", "b": "fyi open", "done": "for_you done"}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestReplace(t *testing.T) {
	tests := []struct {
		name  string
		polls [][]string
		want  map[string]string
	}{
		{"dropped item", [][]string{{"a"}}, map[string]string{"a": "open", "b": "gone", "done": "done", "other": "open"}},
		{"empty set", [][]string{{}}, map[string]string{"a": "gone", "b": "gone", "done": "done", "other": "open"}},
		{"item comes back", [][]string{{"a"}, {"a", "b"}}, map[string]string{"a": "open", "b": "open", "done": "done", "other": "open"}},
		{"done item comes back", [][]string{{}, {"done"}}, map[string]string{"a": "gone", "b": "gone", "done": "done", "other": "open"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			st := open(t)
			seed(t, st)
			for _, keys := range tt.polls {
				var items []core.Item
				for _, k := range keys {
					items = append(items, core.Item{Key: k, Priority: core.FYI, Source: "gitlab"})
				}
				if err := st.Replace(ctx, "gitlab", items); err != nil {
					t.Fatal(err)
				}
			}
			if got := states(t, st); !maps.Equal(got, tt.want) {
				t.Errorf("states = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReplaceIsOneTransaction(t *testing.T) {
	st := open(t)
	seed(t, st)
	_, err := st.db.Exec(`CREATE TRIGGER refuse BEFORE UPDATE ON items WHEN new.state = 'gone'
		BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	if err != nil {
		t.Fatal(err)
	}

	err = st.Replace(context.Background(), "gitlab", []core.Item{{Key: "new", Priority: core.FYI, Source: "gitlab"}})

	if err == nil {
		t.Fatal("want an error")
	}
	if _, saved := states(t, st)["new"]; saved {
		t.Error("the upsert stayed after the close step failed")
	}
}

func seed(t *testing.T, st *Store) {
	t.Helper()
	items := []core.Item{
		{Key: "a", Priority: core.FYI, Source: "gitlab"},
		{Key: "b", Priority: core.FYI, Source: "gitlab"},
		{Key: "done", Priority: core.FYI, Source: "gitlab"},
		{Key: "other", Priority: core.FYI, Source: "jmap"},
	}
	if err := st.Upsert(context.Background(), items); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE items SET state = 'done' WHERE key = 'done'`); err != nil {
		t.Fatal(err)
	}
}

func states(t *testing.T, st *Store) map[string]string {
	t.Helper()
	rows, err := st.db.Query(`SELECT key, state FROM items`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var key, state string
		if err := rows.Scan(&key, &state); err != nil {
			t.Fatal(err)
		}
		got[key] = state
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func open(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestUnseen(t *testing.T) {
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	item := core.Item{Key: "a", Priority: core.ForYou, Updated: now}
	later := item
	later.Updated = now.Add(time.Minute)
	tests := []struct {
		name   string
		change func(t *testing.T, st *Store)
		want   bool
	}{
		{"never seen", func(t *testing.T, st *Store) {}, true},
		{"seen then updated", func(t *testing.T, st *Store) {
			see(t, st, item)
			if err := st.Upsert(context.Background(), []core.Item{later}); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"seen and unchanged", func(t *testing.T, st *Store) { see(t, st, item) }, false},
		{"seen then more events of a known error", func(t *testing.T, st *Store) {
			see(t, st, item)
			events := later
			events.Changed = now
			if err := st.Upsert(context.Background(), []core.Item{events}); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"seen then priority up", func(t *testing.T, st *Store) {
			see(t, st, item)
			up := item
			up.Priority = core.Urgent
			if err := st.Upsert(context.Background(), []core.Item{up}); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"seen then priority down and up again", func(t *testing.T, st *Store) {
			see(t, st, item)
			for _, p := range []core.Priority{core.FYI, core.ForYou} {
				err := st.Reprioritize(context.Background(), func(core.Item) core.Priority { return p })
				if err != nil {
					t.Fatal(err)
				}
			}
		}, true},
		{"fyi", func(t *testing.T, st *Store) {
			fyi := item
			fyi.Priority = core.FYI
			if err := st.Upsert(context.Background(), []core.Item{fyi}); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"done", func(t *testing.T, st *Store) { done(t, st, "a") }, false},
		{"snoozed", func(t *testing.T, st *Store) {
			if err := st.Snooze(context.Background(), "a", time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			st := open(t)
			if err := st.Upsert(ctx, []core.Item{item}); err != nil {
				t.Fatal(err)
			}
			tt.change(t, st)
			got, err := st.Unseen(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if (len(got) == 1) != tt.want {
				t.Errorf("Unseen = %v, want new %v", got, tt.want)
			}
		})
	}
}

func TestUnseenOrder(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	items := []core.Item{
		{Key: "old", Priority: core.Urgent, Updated: now.Add(-time.Hour)},
		{Key: "new", Priority: core.ForYou, Updated: now},
	}
	if err := st.Upsert(ctx, items); err != nil {
		t.Fatal(err)
	}
	got, err := st.Unseen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, it := range got {
		keys = append(keys, it.Key)
	}
	if want := []string{"new", "old"}; !slices.Equal(keys, want) {
		t.Errorf("order = %v, want %v", keys, want)
	}
}

func TestMigrationMarksItemsSeen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Upsert(ctx, []core.Item{{Key: "a", Priority: core.Urgent}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`DROP TABLE seen`); err != nil {
		t.Fatal(err)
	}
	st.Close()

	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, err := st.Unseen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("Unseen after migration = %v, want none", got)
	}
}

func TestMigrationAddsChanged(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	t2 := t1.Add(time.Hour)
	tests := []struct {
		name string
		seen bool
		poll []core.Item
		want bool
	}{
		{"seen, no poll", true, nil, false},
		{"seen, then a new message", true, []core.Item{{Key: "a", Priority: core.ForYou, Updated: t2}}, true},
		{"seen, then more events of a known error", true, []core.Item{{Key: "a", Priority: core.ForYou, Changed: t0, Updated: t2}}, false},
		{"not seen", false, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "test.db")
			oldDB(t, path, formatTime(t1), tt.seen)
			st, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			items, err := st.List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 1 || !items[0].Changed.Equal(t1) {
				t.Fatalf("after migration = %+v, want changed %v", items, t1)
			}
			if err := st.Upsert(ctx, tt.poll); err != nil {
				t.Fatal(err)
			}
			got, err := st.Unseen(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if (len(got) == 1) != tt.want {
				t.Errorf("Unseen = %v, want new %v", got, tt.want)
			}
		})
	}
}

func TestFacts(t *testing.T) {
	tests := []struct {
		name  string
		facts []core.Fact
	}{
		{"none", nil},
		{"empty", []core.Fact{}},
		{"two", []core.Fact{{Label: "Events", Value: "140 (12 in 24h)"}, {Label: "Level", Value: "error"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			st := open(t)
			stale := []core.Item{{Facts: []core.Fact{{Label: "Old", Value: "gone"}}, Key: "a", Priority: core.Urgent}}
			if err := st.Upsert(ctx, stale); err != nil {
				t.Fatal(err)
			}
			if err := st.Upsert(ctx, []core.Item{{Facts: tt.facts, Key: "a", Priority: core.Urgent}}); err != nil {
				t.Fatal(err)
			}
			got, err := st.List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			want := tt.facts
			if len(want) == 0 {
				want = nil
			}
			if len(got) != 1 || !reflect.DeepEqual(got[0].Facts, want) {
				t.Errorf("facts = %#v, want %#v", got, want)
			}
		})
	}
}

func TestMigrationAddsFacts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	oldDB(t, path, formatTime(time.Now()), true)
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	items, err := st.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Facts != nil {
		t.Errorf("after migration = %+v, want one item without facts", items)
	}
}

// oldDB makes a database with the schema from before the changed column, with one item.
func oldDB(t *testing.T, path, updated string, seen bool) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stmts := []string{
		`CREATE TABLE items (author TEXT NOT NULL, body TEXT NOT NULL, container TEXT NOT NULL,
			created TEXT NOT NULL, key TEXT PRIMARY KEY, kind TEXT NOT NULL, priority TEXT NOT NULL,
			signals TEXT NOT NULL, source TEXT NOT NULL, state TEXT NOT NULL, title TEXT NOT NULL,
			updated TEXT NOT NULL, url TEXT NOT NULL)`,
		`CREATE TABLE seen (key TEXT PRIMARY KEY, updated TEXT NOT NULL)`,
		`INSERT INTO items VALUES ('', '', '', '', 'a', '', 'for_you', '{}', 'sentry', 'open', '', '` + updated + `', '')`,
	}
	if seen {
		stmts = append(stmts, `INSERT INTO seen VALUES ('a', '`+updated+`')`)
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func see(t *testing.T, st *Store, items ...core.Item) {
	t.Helper()
	if err := st.MarkSeen(context.Background(), items); err != nil {
		t.Fatal(err)
	}
}

func TestArrivals(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	first := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	news := core.Item{Key: "slack:a", Priority: core.ForYou, Updated: first}
	later := news
	later.Priority, later.Updated = core.Urgent, first.Add(time.Hour)
	for _, it := range []core.Item{news, news, later} {
		if err := st.Upsert(ctx, []core.Item{it}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.Arrivals(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	want := []Arrival{
		{Changed: first, Key: "slack:a", Priority: core.ForYou},
		{Changed: first.Add(time.Hour), Key: "slack:a", Priority: core.Urgent},
	}
	if !slices.Equal(got, want) {
		t.Errorf("arrivals = %v, want %v", got, want)
	}
	if got, err = st.Arrivals(ctx, first.Add(time.Minute)); err != nil || len(got) != 1 {
		t.Errorf("arrivals after the first = %v, %v, want one", got, err)
	}
}

func TestVersion(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "zing.db")
	st, other := openAt(t, path), openAt(t, path)
	version := func() int64 {
		t.Helper()
		v, err := st.Version(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	before := version()
	if again := version(); again != before {
		t.Errorf("the version moved from %d to %d without a change", before, again)
	}
	for _, writer := range []*Store{other, st} {
		if err := writer.SetCursor(ctx, "focus", time.Now().String()); err != nil {
			t.Fatal(err)
		}
		after := version()
		if after == before {
			t.Error("the version stays the same after a write")
		}
		before = after
	}
}

func openAt(t *testing.T, path string) *Store {
	t.Helper()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestEditChoices(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	at := time.Now().Add(-time.Hour).UTC().Truncate(time.Millisecond)
	item := func(key, source string) core.Item {
		return core.Item{Changed: at, Key: key, Kind: core.KindIssue, Priority: core.ForYou, Signals: core.Signals{AssignedToMe: true}, Source: source, Title: key, Updated: at}
	}
	items := []core.Item{item("open", "gitlab"), item("done", "gitlab"), item("other", "github")}
	if err := st.Upsert(ctx, items); err != nil {
		t.Fatal(err)
	}
	if err := st.Done(ctx, "done"); err != nil {
		t.Fatal(err)
	}
	edit := func(change func(*choices.Choices)) {
		t.Helper()
		if err := st.EditChoices(ctx, rules.Default(), func(c *choices.Choices) error { change(c); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	list := func() string {
		t.Helper()
		items, err := st.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range items {
			if !it.Changed.Equal(at) {
				t.Errorf("%s has a new time", it.Key)
			}
			out = append(out, it.Key+" "+string(it.Priority))
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}

	edit(func(c *choices.Choices) { c.Own = []choices.Rule{{Priority: core.Urgent, Source: "gitlab"}} })
	if got, want := list(), "open urgent, other for_you"; got != want {
		t.Errorf("after a rule: %s, want %s", got, want)
	}
	// The next poll gives the same priority to the done item, so it stays done.
	items[1].Priority = core.Urgent
	if err := st.Upsert(ctx, items[1:2]); err != nil {
		t.Fatal(err)
	}
	if got, want := list(), "open urgent, other for_you"; got != want {
		t.Errorf("after the next poll: %s, want %s", got, want)
	}
	if err := st.UndoChoices(ctx, rules.Default()); err != nil {
		t.Fatal(err)
	}
	if got, want := list(), "open for_you, other for_you"; got != want {
		t.Errorf("after undo: %s, want %s", got, want)
	}
	edit(func(c *choices.Choices) { c.Off = []string{"gitlab"} })
	if got, want := list(), "other for_you"; got != want {
		t.Errorf("with a tool off: %s, want %s", got, want)
	}
	if counts, err := st.Count(ctx); err != nil || counts[core.ForYou] != 1 {
		t.Errorf("Count = %v, %v", counts, err)
	}
	edit(func(c *choices.Choices) { c.Off = []string{} })
	if got, want := list(), "open for_you, other for_you"; got != want {
		t.Errorf("with the tool on again: %s, want %s", got, want)
	}
	if err := st.EditChoices(ctx, rules.Default(), func(c *choices.Choices) error { c.Age = "bad"; return errors.New("no") }); err == nil {
		t.Error("an edit with an error was saved")
	}
	if c, err := st.Choices(ctx); err != nil || c.Age != "" {
		t.Errorf("Choices = %+v, %v", c, err)
	}
}

// An agent writes between a change of the user and the Undo of the user. The Undo must still reverse the change of the user only.
func TestEditChoicesForAgent(t *testing.T) {
	ctx, st := context.Background(), open(t)
	// The saved priority is not the one of the rules, so a new look at the rules would change it.
	it := core.Item{Container: "acme/shop", Key: "one", Kind: core.KindIssue, Priority: core.Urgent, Source: "gitlab", Title: "one", Updated: time.Now()}
	if err := st.Upsert(ctx, []core.Item{it}); err != nil {
		t.Fatal(err)
	}
	add := func(name string) func(*choices.Choices) error {
		return func(c *choices.Choices) error { c.AddProject(name, nil); return nil }
	}
	names := func(when, want string) {
		t.Helper()
		c, err := st.Choices(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range c.Projects {
			got = append(got, fmt.Sprintf("%s %d", p.Name, p.ID))
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%s: %v, want %s", when, got, want)
		}
		if items, err := st.List(ctx); err != nil || len(items) != 1 || items[0].Priority != core.Urgent {
			t.Errorf("%s: items = %+v, %v, want the old priority", when, items, err)
		}
	}
	if err := st.EditChoicesForAgent(ctx, add("Agent 1")); err != nil {
		t.Fatal(err)
	}
	names("an agent before the user", "Agent 1 1")
	same := rules.Set{Rules: []rules.Rule{{Name: "all", Priority: core.Urgent}}}
	if err := st.EditChoices(ctx, same, add("User")); err != nil {
		t.Fatal(err)
	}
	if err := st.EditChoicesForAgent(ctx, add("Agent 2")); err != nil {
		t.Fatal(err)
	}
	names("an agent after the user", "Agent 1 1, User 2, Agent 2 3")
	if err := st.UndoChoices(ctx, same); err != nil {
		t.Fatal(err)
	}
	names("the undo of the user", "Agent 1 1, Agent 2 3")
	for name, edit := range map[string]func(*choices.Choices) error{
		"a new rule":    func(c *choices.Choices) error { c.Own = []choices.Rule{{Priority: core.FYI}}; return nil },
		"with an error": func(c *choices.Choices) error { c.AddProject("Lost", nil); return errors.New("no") },
	} {
		if err := st.EditChoicesForAgent(ctx, edit); err == nil {
			t.Errorf("%s gives no error", name)
		}
		names(name, "Agent 1 1, Agent 2 3")
	}
}

// An item that becomes important after its arrival counts as an arrival at that time.
func TestArrivalsOfAHigherPriority(t *testing.T) {
	ctx, st := context.Background(), open(t)
	at := time.Now().Add(-time.Hour).UTC().Truncate(time.Millisecond)
	it := core.Item{Key: "slack:a", Priority: core.FYI, Updated: at}
	higher := it
	higher.Priority = core.Urgent
	other := it
	other.Key = "slack:b"
	for _, items := range [][]core.Item{{it, other}, {higher}, {higher}} {
		if err := st.Upsert(ctx, items); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := st.Reprioritize(ctx, func(o core.Item) core.Priority { return core.Urgent }); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.Arrivals(ctx, at.Add(time.Minute))
	if err != nil || len(got) != 2 || got[0].Priority != core.Urgent || got[1].Priority != core.Urgent || got[0].Key == got[1].Key {
		t.Errorf("arrivals = %+v, %v, want one urgent arrival for each item", got, err)
	}
}

// A mail that stays unread in the mailbox gets old, and then the rules give it a lower priority.
func TestDoneItemOpensOnlyWhenMoreImportant(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	it := core.Item{Key: "gmail:1", Priority: core.ForYou, Source: "gmail", Title: "Invoice", Updated: time.Now()}
	put := func(p core.Priority) int {
		t.Helper()
		it.Priority = p
		if err := st.Upsert(ctx, []core.Item{it}); err != nil {
			t.Fatal(err)
		}
		items, err := st.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return len(items)
	}
	put(core.ForYou)
	if err := st.Done(ctx, it.Key); err != nil {
		t.Fatal(err)
	}
	if n := put(core.FYI); n != 0 {
		t.Error("a done item came back with a lower priority")
	}
	if n := put(core.Urgent); n != 1 {
		t.Error("a done item that became urgent stays done")
	}
}
