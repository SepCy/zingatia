package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
)

func TestUndigested(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "z.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	at := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	fyi := core.Item{Changed: at, Key: "fyi", Kind: core.KindIssue, Priority: core.FYI, Source: "gitlab", Updated: at}
	seen, mine := fyi, fyi
	seen.Key = "seen"
	mine.Key, mine.Priority = "mine", core.ForYou
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(step string, want int) {
		t.Helper()
		items, err := st.Undigested(ctx)
		must(err)
		if len(items) != want || (want == 1 && items[0].Key != "fyi") {
			t.Errorf("%s: Undigested() = %v, want %d", step, items, want)
		}
	}
	must(st.Upsert(ctx, []core.Item{fyi, seen, mine}))
	must(st.MarkSeen(ctx, []core.Item{seen}))
	check("new", 1)
	must(st.MarkDigested(ctx, []core.Item{fyi}, at))
	check("told", 0)
	fyi.Changed = at.Add(time.Hour)
	must(st.Upsert(ctx, []core.Item{fyi}))
	check("changed again", 1)

	_, err = st.db.Exec(`DROP TABLE digested`)
	must(err)
	must(st.Close())
	st, err = Open(path)
	must(err)
	check("first run with an old database", 0)
}
