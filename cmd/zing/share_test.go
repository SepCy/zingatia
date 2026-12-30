package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
)

// A new command that prints items without the filter must fail here, so this test runs each command that can print them.
func TestNoCommandGivesPrivateTextToAPipe(t *testing.T) {
	st := privateStore(t)
	st.Close()
	for _, args := range [][]string{nil, {"--json"}, {"--json", "--all"}, {"count"}, {"digest"}, {"plan"}, {"explain", "telegram:42"}, {"explain", "gitlab:acme/app#1"}, {"snooze", "telegram:42", "1h"}, {"undo"}, {"done", "telegram:42"}} {
		var out strings.Builder
		if err := run(context.Background(), args, &out); err != nil {
			t.Fatalf("zing %q: %v", args, err)
		}
		checkPrivate(t, "zing "+strings.Join(args, " "), out.String())
	}
	var out strings.Builder
	if err := run(context.Background(), []string{"explain", "gitlab:acme/hidden#2"}, &out); err == nil || out.String() != "" {
		t.Errorf("zing explain of a hidden item = %q, %v", out.String(), err)
	}
}

func TestMCPKeepsPrivateText(t *testing.T) {
	st := privateStore(t)
	policy, err := config.Sharing()
	if err != nil {
		t.Fatal(err)
	}
	session := connectTo(t, st, policy, true)
	for _, call := range []struct {
		tool string
		args map[string]any
	}{
		{"list_items", map[string]any{"all": true}},
		{"get_plan", map[string]any{}},
		{"add_note", map[string]any{"key": "gitlab:acme/hidden#2", "text": "Hello"}},
		{"get_item", map[string]any{"key": "telegram:42"}},
		{"get_item", map[string]any{"key": "gitlab:acme/app#1"}},
		{"get_item", map[string]any{"key": "gitlab:acme/hidden#2"}},
		{"get_item", map[string]any{"key": "gitlab"}},
		{"get_item", map[string]any{"key": "acme"}},
		{"done", map[string]any{"key": "gitlab:acme/hidden#2"}},
		{"done", map[string]any{"key": "telegram:42"}},
	} {
		checkPrivate(t, call.tool, strings.ReplaceAll(rawMCP(t, session, call.tool, call.args), `gitlab:acme/hidden#2`, "the question"))
	}
	items, err := st.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Key == "telegram:42" {
			t.Error("done did not work for a private item")
		}
	}
	if len(items) != 2 {
		t.Errorf("%d items stay, want the issue and the hidden issue", len(items))
	}
}

func privateStore(t *testing.T) *store.Store {
	t.Helper()
	t.Setenv("ZINGATIA_AGENT_HIDE", "acme/hidden")
	t.Setenv("ZINGATIA_AGENT_SHARE", "")
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	t.Setenv("ZINGATIA_RULES", "")
	st, err := store.Open(config.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Now()
	err = st.Upsert(context.Background(), []core.Item{
		{Author: "Mira", Body: "ZEBRA", Container: "Mira", Facts: []core.Fact{{Label: "Chat", Value: "ZEBRA"}}, Key: "telegram:42",
			Kind: core.KindMessage, Priority: core.Urgent, Source: "telegram", Title: "Mira: ZEBRA", Updated: now, URL: "https://t.me/mira"},
		{Author: "ana", Body: "Use glpat-ZEBRA123", Container: "acme/app", Key: "gitlab:acme/app#1",
			Kind: core.KindIssue, Priority: core.ForYou, Source: "gitlab", Title: "Mail ZEBRA@example.com", Updated: now},
		{Author: "ana", Body: "ZEBRA", Container: "acme/hidden", Key: "gitlab:acme/hidden#2",
			Kind: core.KindIssue, Priority: core.ForYou, Source: "gitlab", Title: "ZEBRA", Updated: now},
	})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func checkPrivate(t *testing.T, name, out string) {
	t.Helper()
	for _, bad := range []string{"zebra", "mira", "acme/hidden"} {
		if strings.Contains(strings.ToLower(out), bad) {
			t.Errorf("%s gives %q: %s", name, bad, out)
		}
	}
}
