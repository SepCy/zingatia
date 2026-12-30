package store

import (
	"context"
	"database/sql"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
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
