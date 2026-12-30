package main

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/sepcy/zingatia/internal/service"
)

func TestManageServiceUse(t *testing.T) {
	for _, args := range [][]string{nil, {"--yes"}, {"start"}, {"install", "zingd"}} {
		err := manageService(context.Background(), args, strings.NewReader(""), io.Discard)
		if err != errServiceUse {
			t.Errorf("zing service %q gives %v", args, err)
		}
	}
}

func TestFolders(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "relative")
	t.Setenv("XDG_DATA_HOME", "/my data")
	if got := folders(); !slices.Equal(got, []string{"XDG_DATA_HOME=/my data"}) {
		t.Errorf("folders() = %q", got)
	}
}

func TestNewManager(t *testing.T) {
	t.Setenv("HOME", "/home/ana")
	t.Setenv("XDG_CONFIG_HOME", "")
	tests := []struct {
		goos    string
		mac     bool
		unitDir string
	}{
		{"darwin", true, "/home/ana/Library/LaunchAgents"},
		{"linux", false, "/home/ana/.config/systemd/user"},
	}
	for _, tt := range tests {
		m, err := newManager(tt.goos, strings.NewReader(""), io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		l, mac := m.System.(service.Launchd)
		if mac != tt.mac || m.UnitDir != tt.unitDir {
			t.Errorf("%s: %T in %s, want launchd %v in %s", tt.goos, m.System, m.UnitDir, tt.mac, tt.unitDir)
		}
		if want := "/home/ana/Library/Logs/Zingatia"; mac && l.Logs != want {
			t.Errorf("logs = %s, want %s", l.Logs, want)
		}
	}
}
