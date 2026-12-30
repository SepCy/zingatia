package service

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
)

const (
	daemonLabel = "gui/501/io.github.sepcy.zingd"
	watchLabel  = "gui/501/io.github.sepcy.zing-watch"
)

// fakeLaunchd knows which services are loaded. A service stays for slow more questions after bootout.
type fakeLaunchd struct {
	calls  []string
	loaded map[string]bool
	noGUI  bool
	slow   int
	going  map[string]int
}

func (f *fakeLaunchd) run(_ context.Context, args ...string) (string, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	last := args[len(args)-1]
	switch args[0] {
	case "bootout":
		f.going[last] = f.slow
		if f.slow == 0 {
			delete(f.loaded, last)
		}
	case "bootstrap":
		label := args[1] + "/" + strings.TrimSuffix(filepath.Base(last), ".plist")
		if f.loaded[label] {
			return "", errors.New("Bootstrap failed: 5: Input/output error")
		}
		f.loaded[label] = true
	case "print":
		if last == "gui/501" {
			if f.noGUI {
				return "", errors.New("Could not find domain")
			}
			return "", nil
		}
		if !f.loaded[last] {
			return "", &exec.ExitError{}
		}
		if n, ok := f.going[last]; ok {
			if f.going[last]--; n <= 1 {
				delete(f.loaded, last)
				delete(f.going, last)
			}
		}
		return last + " = {\n\tactive count = 1\n\tstate = running\n\n\tendpoints = {\n\t\tstate = active\n", nil
	}
	return "", nil
}

func newMac(t *testing.T) (Manager, *fakeLaunchd, *strings.Builder) {
	m, _, out := newManager(t, "y\n")
	f := &fakeLaunchd{going: map[string]int{}, loaded: map[string]bool{}}
	home := filepath.Dir(m.Bin)
	m.System = Launchd{Launchctl: f.run, Logs: filepath.Join(home, "Logs", "Zingatia"), UID: 501}
	m.UnitDir = filepath.Join(home, "LaunchAgents")
	return m, f, out
}

func TestLaunchdFiles(t *testing.T) {
	m := Manager{
		Bin:    "/opt/my programs",
		Env:    []string{"XDG_DATA_HOME=/my <data> & more"},
		System: Launchd{Logs: "/Users/ana/Library/Logs/Zingatia"},
	}
	for _, u := range m.units() {
		want, err := os.ReadFile(filepath.Join("testdata", u.name))
		if err != nil {
			t.Fatal(err)
		}
		if u.text != string(want) {
			t.Errorf("%s = %s, want %s", u.name, u.text, want)
		}
	}
}

func TestLaunchdInstallThenUninstall(t *testing.T) {
	ctx := context.Background()
	m, f, out := newMac(t)
	if err := m.Install(ctx); err != nil {
		t.Fatal(err)
	}
	daemon, watch := filepath.Join(m.UnitDir, "io.github.sepcy.zingd.plist"), filepath.Join(m.UnitDir, "io.github.sepcy.zing-watch.plist")
	want := []string{"print gui/501",
		"enable " + watchLabel, "print " + watchLabel, "bootstrap gui/501 " + watch,
		"enable " + daemonLabel, "print " + daemonLabel, "bootstrap gui/501 " + daemon}
	if !slices.Equal(f.calls, want) {
		t.Errorf("launchctl calls = %q, want %q", f.calls, want)
	}
	logs := m.System.(Launchd).Logs
	if info, err := os.Stat(logs); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("log folder = %v, %v, want mode 700", info, err)
	}
	if !strings.Contains(out.String(), logs) {
		t.Errorf("the output does not name the log folder: %s", out)
	}

	out.Reset()
	if err := m.Status(ctx); err != nil {
		t.Fatal(err)
	}
	if want := "io.github.sepcy.zing-watch.plist  running  from zing\nio.github.sepcy.zingd.plist       running  from zing\n"; out.String() != want {
		t.Errorf("status = %q, want %q", out, want)
	}

	// launchd can stop a program after bootout ends, and bootstrap fails until then.
	f.calls, f.slow, m.Yes = nil, 2, true
	if err := m.Install(ctx); err != nil {
		t.Errorf("a second install gives %v, want no error", err)
	}
	if !slices.Contains(f.calls, "bootout "+watchLabel) || !slices.Contains(f.calls, "bootout "+daemonLabel) {
		t.Errorf("launchctl calls = %q, want a bootout of both programs", f.calls)
	}

	if err := m.Uninstall(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.loaded) != 0 {
		t.Errorf("uninstall left %v", f.loaded)
	}
	if left, _ := os.ReadDir(m.UnitDir); len(left) != 0 {
		t.Errorf("uninstall left %v", left)
	}
}

func TestLaunchdWithoutDesktop(t *testing.T) {
	m, f, _ := newMac(t)
	f.noGUI = true
	checkError(t, m.Install(context.Background()), "Log in on the desktop")
	if _, err := os.Stat(m.UnitDir); err == nil {
		t.Error("install made the LaunchAgents folder")
	}
}

func TestLaunchdForeignFileStays(t *testing.T) {
	m, f, _ := newMac(t)
	m.Yes = true
	if err := os.MkdirAll(m.UnitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(m.UnitDir, "io.github.sepcy.zingd.plist")
	if err := os.WriteFile(path, []byte("<plist/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	checkError(t, m.Install(context.Background()), "zing did not write "+path)
	checkError(t, m.Uninstall(context.Background()), "")
	if _, err := os.Stat(path); err != nil {
		t.Errorf("uninstall removed the file of the user: %v", err)
	}
	if !slices.Equal(f.calls, []string{"print gui/501"}) {
		t.Errorf("launchctl calls = %q", f.calls)
	}
}

func TestLaunchdStates(t *testing.T) {
	tests := []struct {
		name string
		out  string
		err  error
		want string
	}{
		{"running", "x = {\n\tstate = running\n", nil, "running"},
		{"stopped", "x = {\n\tstate = not running\n", nil, "not running"},
		{"another format", "x", nil, "loaded"},
		{"not loaded", "", &exec.ExitError{}, "not loaded"},
	}
	for _, tt := range tests {
		l := Launchd{Launchctl: func(context.Context, ...string) (string, error) { return tt.out, tt.err }}
		if got, err := l.state(context.Background(), "x.plist"); got != tt.want || err != nil {
			t.Errorf("%s: state = %q, %v, want %q", tt.name, got, err, tt.want)
		}
	}
}

func TestLaunchdNeverStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := Launchd{Launchctl: func(context.Context, ...string) (string, error) { return "", nil }}
		checkError(t, l.unload(context.Background(), "gui/501/x"), "did not stop gui/501/x")
	})
}

func TestRunLaunchctl(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	_, err := RunLaunchctl(context.Background(), "print", "gui/501")
	checkError(t, err, "found no launchctl")

	script := "#!/bin/sh\n[ \"$1\" = bad ] && { echo 'Bootstrap failed: 5' >&2; exit 5; }\necho \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "launchctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := RunLaunchctl(context.Background(), "enable", "x")
	if err != nil || out != "enable x\n" {
		t.Errorf("RunLaunchctl = %q, %v", out, err)
	}
	_, err = RunLaunchctl(context.Background(), "bad")
	checkError(t, err, "Bootstrap failed: 5")
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Errorf("error = %v, want it to wrap *exec.ExitError", err)
	}
}

func TestLaunchdRestart(t *testing.T) {
	var calls []string
	l := Launchd{UID: 501, Launchctl: func(_ context.Context, args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		return "", nil
	}}
	if err := l.restart(context.Background(), l.units("/bin", nil)); err != nil {
		t.Fatal(err)
	}
	if want := []string{"kickstart -k " + watchLabel, "kickstart -k " + daemonLabel}; !slices.Equal(calls, want) {
		t.Errorf("launchctl calls = %q, want %q", calls, want)
	}
}
