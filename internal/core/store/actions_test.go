package store

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
)

func TestFind(t *testing.T) {
	st := open(t)
	put(t, st, core.FYI, "gitlab:web!12", "gitlab:web!123", "sentry:SHOP-2AF")
	put(t, st, core.FYI, "gitlab:web!45", "gitlab:web!456")
	if err := st.Done(context.Background(), "gitlab:web!456"); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		query   string
		want    string
		wantErr []string
	}{
		{query: "sentry:SHOP-2AF", want: "sentry:SHOP-2AF"},
		{query: "SHOP-2AF", want: "sentry:SHOP-2AF"},
		{query: "!123", want: "gitlab:web!123"},
		{query: "gitlab:web!12", want: "gitlab:web!12"},
		{query: "!45", want: "gitlab:web!45"},
		{query: "!456", want: "gitlab:web!456"},
		{query: "!12", wantErr: []string{"- gitlab:web!12\n", "- gitlab:web!123\n"}},
		{query: "nothing", wantErr: []string{"nothing"}},
		{query: "", wantErr: []string{"no item"}},
		{query: "%", wantErr: []string{"no item"}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			got, err := st.Find(context.Background(), tt.query)
			if got.Key != tt.want || (err != nil) != (tt.wantErr != nil) {
				t.Fatalf("Find = %q, %v", got.Key, err)
			}
			for _, part := range tt.wantErr {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q has no %q", err, part)
				}
			}
		})
	}
}

func TestDone(t *testing.T) {
	st := open(t)
	put(t, st, core.FYI, "a", "b")
	done(t, st, "a")
	wantShown(t, st, "b")

	put(t, st, core.FYI, "a")
	wantShown(t, st, "b")

	put(t, st, core.Urgent, "a")
	wantShown(t, st, "a", "b")
}

func TestSnooze(t *testing.T) {
	later, earlier := time.Now().Add(time.Hour), time.Now().Add(-time.Second)
	tests := []struct {
		name  string
		until time.Time
		poll  core.Priority
		want  []string
	}{
		{"hides", later, "", nil},
		{"ends", earlier, "", []string{"a"}},
		{"a poll keeps it", later, core.ForYou, nil},
		{"priority goes down", later, core.FYI, nil},
		{"priority goes up", later, core.Urgent, []string{"a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := open(t)
			put(t, st, core.ForYou, "a")
			snooze(t, st, "a", tt.until)
			if tt.poll != "" {
				if err := st.Replace(context.Background(), "", []core.Item{{Key: "a", Priority: tt.poll}}); err != nil {
					t.Fatal(err)
				}
			}
			wantShown(t, st, tt.want...)
		})
	}
}

func TestUndo(t *testing.T) {
	ctx := context.Background()
	later := time.Now().Add(time.Hour)
	st := open(t)
	put(t, st, core.FYI, "a", "b")
	snooze(t, st, "a", later)
	done(t, st, "b")
	done(t, st, "a")
	done(t, st, "a")

	steps := []struct {
		want  Action
		shown []string
	}{
		{Action{Key: "a", Name: "done"}, nil},
		{Action{Key: "b", Name: "done"}, []string{"b"}},
		{Action{Key: "a", Name: "snooze"}, []string{"a", "b"}},
	}
	for _, step := range steps {
		got, found, err := st.Undo(ctx)
		if err != nil || !found || got != step.want {
			t.Fatalf("Undo = %v, %v, %v, want %v", got, found, err, step.want)
		}
		wantShown(t, st, step.shown...)
	}
	if got, found, err := st.Undo(ctx); err != nil || found {
		t.Errorf("Undo of nothing = %v, %v, %v", got, found, err)
	}
}

func TestUndoKeepsHigherPriorityShown(t *testing.T) {
	st := open(t)
	put(t, st, core.FYI, "a")
	snooze(t, st, "a", time.Now().Add(time.Hour))
	done(t, st, "a")
	put(t, st, core.Urgent, "a")
	if _, _, err := st.Undo(context.Background()); err != nil {
		t.Fatal(err)
	}
	wantShown(t, st, "a")
}

func TestOldDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	put(t, old, core.FYI, "a")
	if _, err := old.db.Exec(`DROP TABLE actions; DROP TABLE snoozes`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	wantShown(t, st, "a")
	snooze(t, st, "a", time.Now().Add(time.Hour))
	wantShown(t, st)
}

func put(t *testing.T, st *Store, priority core.Priority, keys ...string) {
	t.Helper()
	var items []core.Item
	for _, k := range keys {
		items = append(items, core.Item{Key: k, Priority: priority})
	}
	if err := st.Upsert(context.Background(), items); err != nil {
		t.Fatal(err)
	}
}

func done(t *testing.T, st *Store, key string) {
	t.Helper()
	if err := st.Done(context.Background(), key); err != nil {
		t.Fatal(err)
	}
}

func snooze(t *testing.T, st *Store, key string, until time.Time) {
	t.Helper()
	if err := st.Snooze(context.Background(), key, until); err != nil {
		t.Fatal(err)
	}
}

func wantShown(t *testing.T, st *Store, want ...string) {
	t.Helper()
	items, err := st.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		got = append(got, it.Key)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("shown = %v, want %v", got, want)
	}
	counts, err := st.Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, n := range counts {
		total += n
	}
	if total != len(want) {
		t.Errorf("count = %d, want %d", total, len(want))
	}
}
