package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
)

func TestRunEmptyStore(t *testing.T) {
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	tests := []struct {
		command string
		want    string
	}{
		{"count", "⚑0 ●0 ○0\n"},
		{"digest", "Nothing needs you.\n"},
	}
	for _, tt := range tests {
		var out strings.Builder
		if err := run(context.Background(), []string{tt.command}, &out); err != nil {
			t.Fatal(err)
		}
		if out.String() != tt.want {
			t.Errorf("zing %s = %q, want %q", tt.command, out.String(), tt.want)
		}
	}
}

func TestExplain(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZINGATIA_DB", filepath.Join(dir, "zingatia.db"))
	t.Setenv("ZINGATIA_RULES", "")
	st, err := store.Open(filepath.Join(dir, "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	err = st.Upsert(context.Background(), []core.Item{{
		Container: "web",
		Key:       "sentry:SHOP-2AF",
		Kind:      core.KindError,
		Priority:  core.Urgent,
		Signals:   core.Signals{Env: "production", Regressed: true},
		Source:    "sentry",
		Title:     "Checkout fails",
		Updated:   time.Now(),
	}})
	st.Close()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		rules string
		want  string
	}{
		{"default rules", "", `The rule "regressed on production" (the default rules, line 5) gives the priority urgent.` + "\n"},
		{"no rule matches", "- name: mail\n  when: {kind: message}\n  priority: for_you\n",
			"No rule in rules.yaml matches, so the priority is fyi.\nThe stored priority is urgent. Run zing sync to apply the rules again.\n"},
		{"user rules", "- name: web errors\n  when: {container: web, kind: error}\n  priority: urgent\n",
			`The rule "web errors" (rules.yaml, line 1) gives the priority urgent.` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(dir)
			os.Remove("rules.yaml")
			if tt.rules != "" {
				t.Setenv("ZINGATIA_RULES", "rules.yaml")
				if err := os.WriteFile("rules.yaml", []byte(tt.rules), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var out strings.Builder
			if err := run(context.Background(), []string{"explain", "SHOP"}, &out); err != nil {
				t.Fatal(err)
			}
			got := out.String()
			if !strings.HasPrefix(got, "sentry:SHOP-2AF  Checkout fails\nThe rules read these fields:\n") ||
				!strings.Contains(got, "  env               production\n") ||
				!strings.HasSuffix(got, tt.want) {
				t.Errorf("got:\n%s\nwant the end:\n%s", got, tt.want)
			}
		})
	}
}

func TestExplainErrors(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZINGATIA_DB", filepath.Join(dir, "zingatia.db"))
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("- name: a\n  priority: high\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		args  []string
		rules string
		want  string
	}{
		{"bad rules file", []string{"explain", "x"}, bad, bad + `, line 2, rule "a": Zingatia has no priority "high". Use urgent, for_you or fyi.`},
		{"missing rules file", []string{"explain", "x"}, filepath.Join(dir, "none.yaml"), "rules: open " + filepath.Join(dir, "none.yaml") + ": no such file or directory"},
		{"no item", []string{"explain", "x"}, "", `zing has no item with the key "x".`},
		{"no key", []string{"explain"}, "", "zing explain needs one item key. For example: zing explain SHOP-2AF."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ZINGATIA_RULES", tt.rules)
			err := run(context.Background(), tt.args, &strings.Builder{})
			if err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestCut(t *testing.T) {
	tests := []struct {
		title string
		room  int
		want  string
	}{
		{"Checkout fails", 0, "Checkout fails"},
		{"Checkout fails", 14, "Checkout fails"},
		{"Checkout fails", 9, "Checkout…"},
		{"Line one\nline two", 0, "Line one line two"},
		{"Größenänderung", 5, "Größ…"},
	}
	for _, tt := range tests {
		if got := cut(tt.title, tt.room); got != tt.want {
			t.Errorf("cut(%q, %d) = %q, want %q", tt.title, tt.room, got, tt.want)
		}
	}
}

func TestTitleRoom(t *testing.T) {
	items := []core.Item{{Container: "web", Key: "sentry:A-1"}, {Container: "payments", Key: "gitlab:x!1"}}
	if got := titleRoom(items, 0); got != 0 {
		t.Errorf("no terminal: got %d, want 0", got)
	}
	// 100 - indent 2 - key 10 - container 8 - age 4 - gaps 6
	if got := titleRoom(items, 100); got != 70 {
		t.Errorf("got %d, want 70", got)
	}
	if got := titleRoom(items, 40); got != minTitle {
		t.Errorf("narrow terminal: got %d, want %d", got, minTitle)
	}
}
