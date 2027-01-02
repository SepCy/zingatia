package service

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFolders(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "relative")
	t.Setenv("XDG_DATA_HOME", "/my data")
	if got := folders(); !slices.Equal(got, []string{"XDG_DATA_HOME=/my data"}) {
		t.Errorf("folders() = %q", got)
	}
}

func TestPrograms(t *testing.T) {
	beside, away := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(beside, "zing"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	found := func(string) (string, error) { return "/usr/bin/zing", nil }
	lost := func(string) (string, error) { return "", exec.ErrNotFound }
	for _, tt := range []struct {
		dir      string
		lookPath func(string) (string, error)
		want     string
	}{{beside, found, beside}, {away, found, "/usr/bin"}, {away, lost, away}} {
		if got := programs(tt.dir, tt.lookPath); got != tt.want {
			t.Errorf("programs(%q) = %q, want %q", tt.dir, got, tt.want)
		}
	}
}

func TestSearchPath(t *testing.T) {
	for _, tt := range []struct{ goos, path, want string }{
		{"darwin", "/usr/bin:/bin", "/usr/bin:/bin:/Users/ana/.local/bin:/opt/homebrew/bin:/usr/local/bin"},
		{"darwin", "/usr/local/bin:/bin", "/usr/local/bin:/bin:/Users/ana/.local/bin:/opt/homebrew/bin"},
		{"linux", "/usr/bin", "/usr/bin"},
	} {
		if got := SearchPath(tt.goos, "/Users/ana", tt.path); got != tt.want {
			t.Errorf("SearchPath(%s, %s) = %s, want %s", tt.goos, tt.path, got, tt.want)
		}
	}
}

func TestNew(t *testing.T) {
	t.Setenv("HOME", "/home/ana")
	t.Setenv("XDG_CONFIG_HOME", "")
	// Go gives a different folder when this test runs on a Mac.
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		goos    string
		mac     bool
		unitDir string
	}{
		{"darwin", true, "/home/ana/Library/LaunchAgents"},
		{"linux", false, filepath.Join(config, "systemd", "user")},
	}
	for _, tt := range tests {
		m, err := New(tt.goos, strings.NewReader(""), io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		l, mac := m.System.(Launchd)
		if mac != tt.mac || m.UnitDir != tt.unitDir {
			t.Errorf("%s: %T in %s, want launchd %v in %s", tt.goos, m.System, m.UnitDir, tt.mac, tt.unitDir)
		}
		if want := "/home/ana/Library/Logs/Zingatia"; mac && l.Logs != want {
			t.Errorf("logs = %s, want %s", l.Logs, want)
		}
	}
}
