package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestHelp(t *testing.T) {
	db := filepath.Join(t.TempDir(), "zingatia.db")
	t.Setenv("ZINGATIA_DB", db)
	for _, tt := range []struct{ args, want string }{
		{"--help", "zing snooze <item> <time>"},
		{"-h", "zing init"},
		{"help", "zing init"},
		{"help --help", "zing init"},
		{"help done", "Usage: zing done <item>"},
		{"init --help", "Usage: zing init"},
		{"add -h", "Usage: zing add [tool]"},
		{"digest --help", "Usage: zing digest"},
		{"--json --help", "Usage: zing --json"},
	} {
		var out strings.Builder
		if err := run(context.Background(), strings.Fields(tt.args), &out); err != nil {
			t.Errorf("zing %s: %v", tt.args, err)
		}
		if !strings.Contains(out.String(), tt.want) {
			t.Errorf("zing %s: no %q in:\n%s", tt.args, tt.want, out.String())
		}
	}
	if err := run(context.Background(), []string{"help", "bakery"}, &strings.Builder{}); err == nil || !strings.Contains(err.Error(), "zing --help") {
		t.Errorf("zing help bakery: %v, want an error that names zing --help", err)
	}
	if _, err := os.Stat(db); err == nil {
		t.Error("help made a database")
	}
}

func TestHelpTopicLeavesTexts(t *testing.T) {
	if _, ok := helpTopic([]string{"remind", "Read about", "--help"}); ok {
		t.Error("a flag after a text asks for help")
	}
}

// A new command in main.go or in the guide must also come into the help.
func TestHelpNamesAllCommands(t *testing.T) {
	var names []string
	for _, c := range commands {
		names = append(names, c.name)
	}
	if !slices.IsSorted(names) {
		t.Errorf("the commands are not sorted: %q", names)
	}
	for file, pattern := range map[string]string{
		"main.go":             `(?m)^	case (?:"--version", )?"([^"]+)":$`,
		"../../docs/usage.md": "(?m)^\\| `zing ([a-z-]+)",
	} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		// The functions after this one in main.go have a switch for other words.
		commandPart, _, _ := strings.Cut(string(text), "\nfunc interactive(")
		found := regexp.MustCompile(pattern).FindAllStringSubmatch(commandPart, -1)
		if len(found) < 20 {
			t.Errorf("%s: only %d commands found", file, len(found))
		}
		for _, m := range found {
			if !slices.Contains(names, m[1]) {
				t.Errorf("%s has the command %q, and the help does not", file, m[1])
			}
		}
	}
}
