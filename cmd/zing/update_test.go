package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeInstaller writes each step in calls. The app is on the computer when hasApp is true.
type fakeInstaller struct {
	installer
	calls  []string
	hasApp bool
	text   strings.Builder
}

func newFake(answer string) *fakeInstaller {
	f := &fakeInstaller{}
	f.installer = installer{
		app: func() []string {
			if f.hasApp {
				return []string{"/opt/zing-app"}
			}
			return nil
		},
		in: strings.NewReader(answer),
		install: func(_ context.Context, version string) error {
			f.calls = append(f.calls, "install "+version)
			f.hasApp = true
			return nil
		},
		newest:  func(context.Context) (string, error) { return "0.4.0", nil },
		out:     &f.text,
		place:   func() error { return nil },
		restart: func(context.Context) error { f.calls = append(f.calls, "restart"); return nil },
		start: func(path string, args ...string) error {
			f.calls = append(f.calls, strings.Join(append([]string{"start", path}, args...), " "))
			return nil
		},
		version: "0.3.0",
	}
	return f
}

func TestOpenApp(t *testing.T) {
	tests := []struct {
		name   string
		answer string
		hasApp bool
		yes    bool
		want   []string
	}{
		{"the app is there", "", true, false, []string{"start /opt/zing-app"}},
		{"yes", "y\n", false, false, []string{"install 0.3.0", "start /opt/zing-app"}},
		{"no", "n\n", false, false, nil},
		{"--yes", "", false, true, []string{"install 0.3.0", "start /opt/zing-app"}},
	}
	for _, tt := range tests {
		f := newFake(tt.answer)
		f.hasApp = tt.hasApp
		if err := f.openApp(t.Context(), tt.yes); err != nil {
			t.Errorf("%s: %v", tt.name, err)
		}
		if !slices.Equal(f.calls, tt.want) {
			t.Errorf("%s: calls = %q, want %q", tt.name, f.calls, tt.want)
		}
	}
}

func TestUpdate(t *testing.T) {
	tests := []struct {
		name    string
		answer  string
		version string
		yes     bool
		want    []string
	}{
		{"yes", "y\n", "0.3.0", false, []string{"install 0.4.0", "restart"}},
		{"no", "n\n", "0.3.0", false, nil},
		{"--yes", "", "0.3.0", true, []string{"install 0.4.0", "restart"}},
		{"the newest version", "", "0.4.0", true, nil},
		{"a newer beta", "", "0.5.0-beta.1", true, nil},
	}
	for _, tt := range tests {
		f := newFake(tt.answer)
		f.version = tt.version
		if err := f.update(t.Context(), tt.yes); err != nil {
			t.Errorf("%s: %v", tt.name, err)
		}
		if !slices.Equal(f.calls, tt.want) {
			t.Errorf("%s: calls = %q, want %q", tt.name, f.calls, tt.want)
		}
	}
}

func TestInstallerChangesNothing(t *testing.T) {
	source := newFake("y\n")
	source.version = "devel"
	elsewhere := newFake("y\n")
	elsewhere.place = func() error { return errors.New("another folder") }
	silent := newFake("")
	for name, f := range map[string]*fakeInstaller{"a build from source": source, "another folder": elsewhere, "no answer": silent} {
		if err := f.openApp(t.Context(), false); err == nil {
			t.Errorf("%s: zing app gives no error", name)
		}
		if err := f.update(t.Context(), false); err == nil {
			t.Errorf("%s: zing update gives no error", name)
		}
		if len(f.calls) > 0 {
			t.Errorf("%s: calls = %q", name, f.calls)
		}
	}
}

func TestAppCommand(t *testing.T) {
	home := t.TempDir()
	if got := appCommand("linux", home, "/opt/zing-app"); !slices.Equal(got, []string{"/opt/zing-app"}) {
		t.Errorf("Linux: %q", got)
	}
	if got := appCommand("linux", home, ""); got != nil {
		t.Errorf("Linux without the app: %q", got)
	}
	path := filepath.Join(home, "Applications", "Zingatia.app")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := appCommand("darwin", home, ""); !slices.Equal(got, []string{"/usr/bin/open", path}) {
		t.Errorf("macOS: %q", got)
	}
}
