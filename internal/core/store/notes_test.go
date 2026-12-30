package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
)

func TestNotes(t *testing.T) {
	st, ctx := open(t), context.Background()
	at := time.Date(2027, 1, 11, 9, 0, 0, 0, time.UTC)
	add := func(agent, text string) error {
		return st.AddNote(ctx, Note{Agent: agent, Created: at, Key: "sentry:1", Text: text})
	}
	for range 2 {
		if err := add("Codex", "The bank answers in 40 s."); err != nil {
			t.Fatal(err)
		}
	}
	notes, err := st.Notes(ctx)
	if err != nil || len(notes["sentry:1"]) != 1 || !notes["sentry:1"][0].Created.Equal(at) || notes["sentry:1"][0].Agent != "Codex" {
		t.Fatalf("notes = %+v, %v", notes, err)
	}
	for _, text := range []string{"", strings.Repeat("é", MaxNote+1)} {
		if err := add("Codex", text); err == nil {
			t.Errorf("a note with %d bytes gives no error", len(text))
		}
	}
	if err := add("Codex", strings.Repeat("é", MaxNote)); err != nil {
		t.Error(err)
	}
	for i := range maxNotes - 2 {
		if err := add("Pi", fmt.Sprint("Finding ", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := add("Pi", "One more"); err == nil {
		t.Error("an item has too many notes")
	}
	id := notes["sentry:1"][0].ID
	for _, removed := range []bool{true, false} {
		if err := st.RemoveNote(ctx, id, removed); err != nil {
			t.Fatal(err)
		}
		notes, err := st.Notes(ctx)
		if there := slices.ContainsFunc(notes["sentry:1"], func(n Note) bool { return n.ID == id }); err != nil || there == removed {
			t.Errorf("removed %v: %+v, %v", removed, notes, err)
		}
	}
	if err := st.RemoveNote(ctx, 99, true); err == nil {
		t.Error("an unknown note gives no error")
	}
}

func TestKnown(t *testing.T) {
	st, ctx := open(t), context.Background()
	at := time.Now()
	if err := st.Upsert(ctx, []core.Item{{Key: "a", Source: "gitlab", Updated: at}, {Key: "b", Source: "gitlab", Updated: at}}); err != nil {
		t.Fatal(err)
	}
	if err := st.Done(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	items, err := st.Known(ctx, []string{"a", "none"})
	if err != nil || len(items) != 1 || items[0].Key != "a" {
		t.Errorf("Known = %+v, %v", items, err)
	}
}
