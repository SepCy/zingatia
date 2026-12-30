package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
)

func TestEndSnoozes(t *testing.T) {
	old := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Millisecond)
	until := time.Now().Add(-time.Minute).UTC().Truncate(time.Millisecond)
	recent := until.Add(30 * time.Second)
	message := core.Item{Key: "a", Kind: core.KindMessage, Priority: core.ForYou, Source: "slack", Updated: old}
	raised, news := message, message
	raised.Priority = core.Urgent
	news.Updated = recent
	tests := []struct {
		name        string
		change      func(t *testing.T, st *Store)
		wantNew     bool
		wantChanged time.Time
	}{
		{"the end is news", func(t *testing.T, st *Store) { snooze(t, st, "a", until) }, true, until},
		{"a later message keeps its time", func(t *testing.T, st *Store) {
			snooze(t, st, "a", until)
			upsertItems(t, st, news)
		}, true, recent},
		{"the time is not over", func(t *testing.T, st *Store) { snooze(t, st, "a", time.Now().Add(time.Hour)) }, false, old},
		{"no snooze", func(*testing.T, *Store) {}, false, old},
		{"undo before the end", func(t *testing.T, st *Store) {
			snooze(t, st, "a", time.Now().Add(time.Hour))
			undo(t, st)
		}, false, old},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := open(t)
			upsertItems(t, st, message)
			see(t, st, message)
			tt.change(t, st)
			endSnoozes(t, st)
			got := one(t, st, "a")
			if !got.Changed.Equal(tt.wantChanged) {
				t.Errorf("changed = %v, want %v", got.Changed, tt.wantChanged)
			}
			if !got.Updated.Equal(old) && tt.name != "a later message keeps its time" {
				t.Errorf("updated = %v, want the time of the message %v", got.Updated, old)
			}
			if isNew(t, st, "a") != tt.wantNew {
				t.Errorf("new = %v, want %v", !tt.wantNew, tt.wantNew)
			}
			// The user sees the item one time, and the next refresh must not bring it back.
			see(t, st, got)
			endSnoozes(t, st)
			if isNew(t, st, "a") {
				t.Error("the item is new again after the user saw it")
			}
		})
	}
}

// An item that came back early because it is urgent gave its notification then.
func TestEndOfASnoozeThatEndedEarly(t *testing.T) {
	ctx, st := context.Background(), open(t)
	at := time.Now().Add(-time.Hour)
	it := core.Item{Key: "a", Priority: core.ForYou, Updated: at}
	upsertItems(t, st, it)
	see(t, st, it)
	snooze(t, st, "a", time.Now().Add(time.Hour))
	it.Priority = core.Urgent
	upsertItems(t, st, it)
	if !isNew(t, st, "a") {
		t.Fatal("the urgent item is not new")
	}
	early := one(t, st, "a")
	if early.Changed.After(time.Now()) {
		t.Fatalf("changed = %v is in the future", early.Changed)
	}
	see(t, st, early)
	it.Updated = time.Now().Add(time.Second)
	upsertItems(t, st, it)
	if !isNew(t, st, "a") {
		t.Error("a new message before the end of the snooze is not new")
	}
	see(t, st, one(t, st, "a"))
	if _, err := st.db.ExecContext(ctx, `UPDATE snoozes SET until = ?`, formatTime(time.Now().Add(-time.Second))); err != nil {
		t.Fatal(err)
	}
	before := one(t, st, "a").Changed
	endSnoozes(t, st)
	if got := one(t, st, "a").Changed; !got.Equal(before) || isNew(t, st, "a") {
		t.Errorf("the end of a snooze that hides nothing gave news: changed %v, want %v", got, before)
	}
	wantSnoozes(t, st, 0)
}

func TestEndSnoozesOfManyItems(t *testing.T) {
	st := open(t)
	put(t, st, core.ForYou, "a", "b", "c", "d")
	for _, key := range []string{"a", "b", "d"} {
		see(t, st, core.Item{Key: key, Updated: time.Now()})
	}
	snooze(t, st, "a", time.Now().Add(-time.Hour))
	snooze(t, st, "b", time.Now().Add(time.Hour))
	snooze(t, st, "d", time.Now().Add(-time.Hour))
	done(t, st, "d")
	endSnoozes(t, st)
	wantShown(t, st, "a", "c")
	wantSnoozes(t, st, 1)
}

// The night with the computer off: the time of the undone action is over when the user reverses it.
func TestUndoOfDoneAfterTheEndOfTheSnooze(t *testing.T) {
	st := open(t)
	put(t, st, core.ForYou, "a")
	see(t, st, core.Item{Key: "a", Updated: time.Now().Add(-time.Hour)})
	snooze(t, st, "a", time.Now().Add(-time.Minute))
	done(t, st, "a")
	undo(t, st)
	endSnoozes(t, st)
	wantShown(t, st, "a")
	if !isNew(t, st, "a") {
		t.Error("the item came back without news")
	}
}

// The end of a snooze is not an arrival: the message came in before.
func TestTheEndOfASnoozeIsNoArrival(t *testing.T) {
	ctx, st := context.Background(), open(t)
	it := core.Item{Key: "a", Priority: core.FYI, Updated: time.Now().Add(-2 * time.Hour)}
	upsertItems(t, st, it)
	it.Priority = core.ForYou
	upsertItems(t, st, it)
	before, err := st.Arrivals(ctx, time.Time{})
	if err != nil || len(before) != 2 {
		t.Fatalf("arrivals = %v, %v, want 2", before, err)
	}
	snooze(t, st, "a", time.Now().Add(time.Millisecond))
	time.Sleep(5 * time.Millisecond)
	endSnoozes(t, st)
	upsertItems(t, st, it)
	if after, err := st.Arrivals(ctx, time.Time{}); err != nil || len(after) != 2 {
		t.Errorf("arrivals = %v, %v, want the same 2", after, err)
	}
}

// Before this version, no program removed the snoozes that were over. They must not all give a notification.
func TestMigrationDropsOldSnoozes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	old := openAt(t, path)
	put(t, old, core.ForYou, "over", "waits")
	see(t, old, core.Item{Key: "over", Updated: time.Now()}, core.Item{Key: "waits", Updated: time.Now()})
	snooze(t, old, "over", time.Now().Add(-time.Hour))
	snooze(t, old, "waits", time.Now().Add(time.Hour))
	if _, err := old.db.Exec(`DROP TABLE reminders; ALTER TABLE actions DROP COLUMN reminder_hour`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	st := openAt(t, path)
	wantSnoozes(t, st, 1)
	endSnoozes(t, st)
	wantShown(t, st, "over")
	if isNew(t, st, "over") {
		t.Error("an old snooze gives news after the migration")
	}
	undo(t, st)
	wantShown(t, st, "over", "waits")
}

func upsertItems(t *testing.T, st *Store, items ...core.Item) {
	t.Helper()
	if err := st.Upsert(context.Background(), items); err != nil {
		t.Fatal(err)
	}
}

func endSnoozes(t *testing.T, st *Store) {
	t.Helper()
	if err := st.EndSnoozes(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func undo(t *testing.T, st *Store) Action {
	t.Helper()
	a, found, err := st.Undo(context.Background())
	if err != nil || !found {
		t.Fatalf("Undo = %v, %v, %v", a, found, err)
	}
	return a
}

func one(t *testing.T, st *Store, key string) core.Item {
	t.Helper()
	items, err := st.Known(context.Background(), []string{key})
	if err != nil || len(items) != 1 {
		t.Fatalf("Known(%q) = %v, %v", key, items, err)
	}
	return items[0]
}

func isNew(t *testing.T, st *Store, key string) bool {
	t.Helper()
	items, err := st.Unseen(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Key == key {
			return true
		}
	}
	return false
}

func wantSnoozes(t *testing.T, st *Store, want int) {
	t.Helper()
	var got int
	if err := st.db.QueryRow(`SELECT count(*) FROM snoozes`).Scan(&got); err != nil || got != want {
		t.Errorf("%d snoozes stay, %v, want %d", got, err, want)
	}
}
