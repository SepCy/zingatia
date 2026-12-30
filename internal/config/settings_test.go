package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLoadSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	for _, key := range []string{"ZT_PLAIN", "ZT_QUOTED", "ZT_SHELL"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	t.Setenv("ZT_SET", "from the environment")
	if err := LoadSettings(); err != nil {
		t.Fatalf("a missing file gives %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "zingatia"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "zingatia", "env")
	text := "# a comment\n\nZT_PLAIN = a=b\nZT_QUOTED=\"two words\"\nZT_SHELL=$HOME`id`\nZT_SET=from the file\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadSettings(); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"ZT_PLAIN": "a=b", "ZT_QUOTED": "two words", "ZT_SET": "from the environment", "ZT_SHELL": "$HOME`id`",
	} {
		if got := os.Getenv(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if err := os.WriteFile(path, []byte("A=1\nglpat-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := LoadSettings()
	if err == nil || !strings.Contains(err.Error(), "line 2") || strings.Contains(err.Error(), "secret") {
		t.Errorf("error = %v, want the line number without the line", err)
	}
}

func TestDBPath(t *testing.T) {
	tests := []struct {
		name, db, data, want string
	}{
		{"ZINGATIA_DB wins", "/x/y.db", "/data", "/x/y.db"},
		{"XDG_DATA_HOME", "", "/data", "/data/zingatia/zingatia.db"},
		{"a relative XDG_DATA_HOME does not count", "", "data", "/home/ana/.local/share/zingatia/zingatia.db"},
		{"the home folder", "", "", "/home/ana/.local/share/zingatia/zingatia.db"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", "/home/ana")
			t.Setenv("XDG_DATA_HOME", tt.data)
			t.Setenv("ZINGATIA_DB", tt.db)
			if got := DBPath(); got != tt.want {
				t.Errorf("DBPath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEditSettings(t *testing.T) {
	tests := []struct {
		name, text, want string
		changes          map[string]string
	}{
		{"an empty file gets sorted lines", "", "A=1\nB=2\n", map[string]string{"B": "2", "A": "1"}},
		{"comments and other values stay", "# mine\n\nA = old\nB='keep me'\n", "# mine\n\nA=new\nB='keep me'\n", map[string]string{"A": "new"}},
		{"a commented name is not a setting", "#A=1\n", "#A=1\nA=2\n", map[string]string{"A": "2"}},
		{"no line break at the end", "B=1", "B=1\nA=2\n", map[string]string{"A": "2"}},
		{"each line with the name changes", "A=1\nA=2\n", "A=3\nA=3\n", map[string]string{"A": "3"}},
		{"outer quotes survive", "", "A=\"\"x\"\"\n", map[string]string{"A": `"x"`}},
		{"special characters stay", "", "A=a=b$c#d\n", map[string]string{"A": "a=b$c#d"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := editSettings(tt.text, tt.changes)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			settings, err := parseSettings(got)
			if err != nil {
				t.Fatal(err)
			}
			for key, want := range tt.changes {
				if settings[key] != want {
					t.Errorf("%s = %q after a read, want %q", key, settings[key], want)
				}
			}
		})
	}
}

func TestSaveSettings(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	dir := filepath.Join(root, "zingatia")
	path := filepath.Join(dir, "env")
	if err := SaveSettings(map[string]string{"A": "1"}); err != nil {
		t.Fatal(err)
	}
	checkMode(t, dir, 0o700)
	checkMode(t, path, 0o600)

	dotfile := filepath.Join(root, "dotfile")
	if err := os.Rename(path, dotfile); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dotfile, path); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{dotfile, dir} {
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := SaveSettings(map[string]string{"A": "2"}); err != nil {
		t.Fatal(err)
	}
	checkMode(t, dir, 0o700)
	checkMode(t, dotfile, 0o600)
	if target, err := os.Readlink(path); err != nil || target != dotfile {
		t.Errorf("the link is %q, %v, want %q", target, err, dotfile)
	}
	if data, _ := os.ReadFile(dotfile); string(data) != "A=2\n" {
		t.Errorf("the file holds %q", data)
	}
	if left, _ := filepath.Glob(filepath.Join(root, "*.tmp*")); len(left) != 0 {
		t.Errorf("temporary files stay: %v", left)
	}
}

func checkMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s has the mode %o, want %o", path, got, want)
	}
}

func TestUnfinished(t *testing.T) {
	tests := []struct {
		name  string
		env   map[string]string
		files []string
		want  map[string]string
	}{
		{"nothing is set", nil, nil, nil},
		{"no logins", map[string]string{
			"GMAIL_CLIENT_ID": "a", "GMAIL_CLIENT_SECRET": "b", "OUTLOOK_CLIENT_ID": "c", "TELEGRAM_APP_HASH": "d", "TELEGRAM_APP_ID": "1",
		}, nil, map[string]string{"gmail": "zing add gmail", "outlook": "zing add outlook", "telegram": "zing add telegram"}},
		{"all logins", map[string]string{
			"GMAIL_CLIENT_ID": "a", "GMAIL_CLIENT_SECRET": "b", "OUTLOOK_CLIENT_ID": "c", "TELEGRAM_APP_HASH": "d", "TELEGRAM_APP_ID": "1",
		}, []string{"gmail.token", "outlook.token", "telegram.session"}, nil},
		{"one half of a pair", map[string]string{
			"GMAIL_CLIENT_SECRET": "b", "SENTRY_ORG": "acme", "TELEGRAM_APP_ID": "1",
		}, nil, map[string]string{"gmail": "GMAIL_CLIENT_ID", "sentry": "SENTRY_TOKEN", "telegram": "TELEGRAM_APP_HASH"}},
		{"no chat to read", map[string]string{
			"TELEGRAM_APP_HASH": "d", "TELEGRAM_APP_ID": "1", "TELEGRAM_WATCH": "listed",
		}, []string{"telegram.session"}, map[string]string{"telegram": "TELEGRAM_CHATS"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, key := range []string{
				"GMAIL_CLIENT_ID", "GMAIL_CLIENT_SECRET", "OUTLOOK_CLIENT_ID", "SENTRY_ORG", "SENTRY_TOKEN",
				"TELEGRAM_APP_HASH", "TELEGRAM_APP_ID", "TELEGRAM_CHATS", "TELEGRAM_WATCH",
			} {
				t.Setenv(key, tt.env[key])
			}
			t.Setenv("ZINGATIA_DB", filepath.Join(dir, "zingatia.db"))
			for _, name := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got := Unfinished()
			if len(got) != len(tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
			for id, want := range tt.want {
				if got[id] == nil || !strings.Contains(got[id].Error(), want) {
					t.Errorf("%s: got %v, want %q", id, got[id], want)
				}
			}
		})
	}
}

// A value from the shell or from Docker wins over the file, so zing must know where a value comes from.
func TestFromEnvironment(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "zingatia"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "zingatia", "env"), []byte("GITLAB_URL=https://gitlab.com\nJMAP_TOKEN=t\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITLAB_TOKEN", "from-the-shell")
	t.Setenv("JMAP_TOKEN", "")
	t.Setenv("GITLAB_URL", "")
	os.Unsetenv("JMAP_TOKEN")
	os.Unsetenv("GITLAB_URL")
	// The second load must not count the values of the first one as values of the shell.
	for range 2 {
		if err := LoadSettings(); err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]bool{"GITLAB_TOKEN": true, "GITLAB_URL": false, "JMAP_TOKEN": false, "NOT_SET": false} {
			if got := FromEnvironment(key); got != want {
				t.Errorf("FromEnvironment(%s) = %v, want %v", key, got, want)
			}
		}
	}
}

func TestRefreshSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	for _, key := range []string{"ZT_GONE", "ZT_NEW"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	t.Setenv("ZT_SHELL", "shell")
	path := filepath.Join(dir, "zingatia", "env")
	write := func(text string, at time.Time) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), 0o600), os.Chtimes(path, at, at)); err != nil {
			t.Fatal(err)
		}
	}
	first := time.Now().Add(-time.Hour)
	write("ZT_GONE=a\nZT_SHELL=file\n", first)
	if err := LoadSettings(); err != nil {
		t.Fatal(err)
	}
	// A login that runs has values that the file does not have yet.
	if err := errors.Join(Setenv("ZT_NEW", "draft"), RefreshSettings()); err != nil || os.Getenv("ZT_NEW") != "draft" {
		t.Errorf("without a change of the file: %q, %v", os.Getenv("ZT_NEW"), err)
	}
	write("ZT_NEW=b\nZT_SHELL=file\n", first.Add(time.Minute))
	if err := RefreshSettings(); err != nil {
		t.Fatal(err)
	}
	_, gone := os.LookupEnv("ZT_GONE")
	if gone || os.Getenv("ZT_NEW") != "b" || os.Getenv("ZT_SHELL") != "shell" {
		t.Errorf("gone %v, new %q, shell %q", gone, os.Getenv("ZT_NEW"), os.Getenv("ZT_SHELL"))
	}
}

// go test -race finds a missing lock.
func TestSettingsFromTwoGoroutines(t *testing.T) {
	t.Setenv("ZT_BOTH", "")
	var both sync.WaitGroup
	both.Go(func() {
		for range 1000 {
			if err := Setenv("ZT_BOTH", "a"); err != nil {
				t.Error(err)
			}
		}
	})
	both.Go(func() {
		for range 1000 {
			FromEnvironment("ZT_BOTH")
		}
	})
	both.Wait()
}
