package service

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type fake struct {
	calls []string
	fail  string
	state string
}

func (f *fake) run(_ context.Context, args ...string) (string, error) {
	call := strings.Join(args, " ")
	if f.fail != "" && strings.HasPrefix(call, f.fail) {
		return "", errors.New("no bus")
	}
	f.calls = append(f.calls, call)
	return cmp.Or(f.state, "active") + "\n", nil
}

const check = "show --property=Version"

func newManager(t *testing.T, answer string) (Manager, *fake, *strings.Builder) {
	t.Helper()
	root := t.TempDir()
	bin := filepath.Join(root, "my programs")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"zing", "zingd"} {
		if err := os.WriteFile(filepath.Join(bin, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f, out := &fake{}, &strings.Builder{}
	return Manager{
		Bin:     bin,
		In:      strings.NewReader(answer),
		Out:     out,
		System:  Systemd{Systemctl: f.run},
		UnitDir: filepath.Join(root, "systemd", "user"),
	}, f, out
}

func TestInstallThenUninstall(t *testing.T) {
	m, f, out := newManager(t, "y\n")
	m.Env = []string{"XDG_DATA_HOME=/my data"}
	if err := m.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{check, "daemon-reload", "enable zing-watch.service zingd.service", "restart zing-watch.service zingd.service"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("systemctl calls = %q, want %q", f.calls, want)
	}
	for name, line := range map[string]string{
		"zing-watch.service": `ExecStart="` + m.Bin + `/zing" watch`,
		"zingd.service":      `ExecStart="` + m.Bin + `/zingd"`,
	} {
		data, err := os.ReadFile(filepath.Join(m.UnitDir, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range []string{line, `Environment="XDG_DATA_HOME=/my data"`} {
			if !slices.Contains(strings.Split(string(data), "\n"), l) {
				t.Errorf("%s has no line %s:\n%s", name, l, data)
			}
		}
		if !strings.Contains(out.String(), string(data)) {
			t.Errorf("zing did not show %s before it wrote it", name)
		}
	}

	f.calls, m.Yes = nil, true
	if err := m.Install(context.Background()); err != nil {
		t.Errorf("a second install gives %v, want no error", err)
	}

	f.calls = nil
	if err := m.Uninstall(context.Background()); err != nil {
		t.Fatal(err)
	}
	want = []string{"disable --now zing-watch.service zingd.service", "daemon-reload"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("systemctl calls = %q, want %q", f.calls, want)
	}
	if left, _ := os.ReadDir(m.UnitDir); len(left) != 0 {
		t.Errorf("uninstall left %v", left)
	}
}

func TestStartAsksNothing(t *testing.T) {
	m, f, out := newManager(t, "")
	if err := m.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{check, "daemon-reload", "enable zing-watch.service zingd.service", "restart zing-watch.service zingd.service"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("systemctl calls = %q, want %q", f.calls, want)
	}
	if out.String() != "" {
		t.Errorf("start shows %q, want nothing", out)
	}
	if left, _ := os.ReadDir(m.UnitDir); len(left) != 2 {
		t.Errorf("start wrote %v, want two files", left)
	}
}

func TestStartKeepsForeignUnit(t *testing.T) {
	m, f, _ := newManager(t, "")
	writeUnit(t, m, "zingd.service", "[Service]\nExecStart=/mine\n")
	checkError(t, m.Start(context.Background()), "zing did not write")
	if !slices.Equal(f.calls, []string{check}) {
		t.Errorf("systemctl calls = %q", f.calls)
	}
}

func TestRunningAndRestart(t *testing.T) {
	const asks = "show --property=ActiveState --value "
	tests := []struct {
		name    string
		units   []string
		state   string
		running bool
		want    []string
	}{
		{"no unit", nil, "active", false, nil},
		{"both", []string{"zing-watch.service", "zingd.service"}, "active", true, []string{"restart zing-watch.service zingd.service"}},
		{"zingd waits for its next start", []string{"zingd.service"}, "activating", true, []string{"restart zingd.service"}},
		{"only zing watch", []string{"zing-watch.service"}, "active", false, []string{"restart zing-watch.service"}},
		{"stopped", []string{"zingd.service"}, "inactive", false, nil},
		{"failed", []string{"zingd.service"}, "failed", false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, f, _ := newManager(t, "")
			f.state = tt.state
			for _, name := range tt.units {
				// A unit of the user restarts too: zing does not change its file.
				writeUnit(t, m, name, "[Service]\nExecStart=/mine\n")
			}
			running, err := m.Running(context.Background())
			if err != nil || running != tt.running {
				t.Errorf("Running() = %v, %v, want %v", running, err, tt.running)
			}
			f.calls = nil
			if err := m.Restart(context.Background()); err != nil {
				t.Fatal(err)
			}
			calls := slices.DeleteFunc(f.calls, func(c string) bool { return strings.HasPrefix(c, asks) })
			if !slices.Equal(calls, tt.want) {
				t.Errorf("systemctl calls = %q, want %q", calls, tt.want)
			}
		})
	}
}

func TestReady(t *testing.T) {
	m, f, _ := newManager(t, "")
	checkError(t, m.Ready(context.Background()), "")
	f.fail = "show"
	checkError(t, m.Ready(context.Background()), "no bus")
	if err := os.Remove(filepath.Join(m.Bin, "zingd")); err != nil {
		t.Fatal(err)
	}
	checkError(t, m.Ready(context.Background()), "found no program")
}

func TestInstallChangesNothing(t *testing.T) {
	tests := []struct {
		name    string
		answer  string
		prepare func(t *testing.T, m *Manager, f *fake)
		wantErr string
	}{
		{"the user says no", "n\n", nil, ""},
		{"the user presses enter", "\n", nil, ""},
		{"no answer", "", nil, "use --yes"},
		{"no systemd", "y\n", func(_ *testing.T, _ *Manager, f *fake) { f.fail = "show" }, "no bus"},
		{"no zingd", "y\n", func(t *testing.T, m *Manager, _ *fake) {
			if err := os.Remove(filepath.Join(m.Bin, "zingd")); err != nil {
				t.Fatal(err)
			}
		}, "found no program"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, f, _ := newManager(t, tt.answer)
			if tt.prepare != nil {
				tt.prepare(t, &m, f)
			}
			checkError(t, m.Install(context.Background()), tt.wantErr)
			if _, err := os.Stat(m.UnitDir); err == nil {
				t.Error("install made the unit folder")
			}
			if len(f.calls) > 0 && !slices.Equal(f.calls, []string{check}) {
				t.Errorf("systemctl calls = %q", f.calls)
			}
		})
	}
}

func TestForeignUnitStays(t *testing.T) {
	const text = "[Service]\nExecStart=/mine\n"
	tests := []struct {
		name string
		make func(target, path string) error
	}{
		{"file", func(_, path string) error { return os.WriteFile(path, []byte(text), 0o644) }},
		{"link", os.Symlink},
		{"broken link", func(_, path string) error { return os.Symlink("/nowhere", path) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, f, out := newManager(t, "")
			m.Yes = true
			if err := os.MkdirAll(m.UnitDir, 0o755); err != nil {
				t.Fatal(err)
			}
			// The target of the link starts with the mark, but the link itself is not from zing.
			target, path := filepath.Join(m.Bin, "unit"), filepath.Join(m.UnitDir, "zing-watch.service")
			if err := os.WriteFile(target, []byte(mark+text), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := tt.make(target, path); err != nil {
				t.Fatal(err)
			}
			checkError(t, m.Install(context.Background()), "zing did not write "+path)
			if _, err := os.Lstat(filepath.Join(m.UnitDir, "zingd.service")); err == nil {
				t.Error("install wrote zingd.service")
			}
			checkError(t, m.Uninstall(context.Background()), "")
			if _, err := os.Lstat(path); err != nil {
				t.Errorf("uninstall removed the unit of the user: %v", err)
			}
			if !slices.Equal(f.calls, []string{check}) {
				t.Errorf("systemctl calls = %q", f.calls)
			}
			if err := m.Status(context.Background()); err != nil {
				t.Fatal(err)
			}
			want := "zing-watch.service  active  not from zing\nzingd.service       -       not installed\n"
			if !strings.HasSuffix(out.String(), want) {
				t.Errorf("status = %q, want %q", out, want)
			}
		})
	}
}

func TestQuote(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/home/a/zing", `"/home/a/zing"`},
		{"/home/a b/é/zing", `"/home/a b/é/zing"`},
		{`/100%/"x"\y`, `"/100%%/\"x\"\\y"`},
	}
	for _, tt := range tests {
		if got := quote(tt.in); got != tt.want {
			t.Errorf("quote(%s) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

func TestRunSystemctl(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	_, err := RunSystemctl(context.Background(), "daemon-reload")
	checkError(t, err, "needs systemd")

	script := "#!/bin/sh\n[ \"$2\" = bad ] && { echo 'Failed to connect to bus' >&2; exit 1; }\necho \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := RunSystemctl(context.Background(), "enable", "x")
	if err != nil || out != "--user enable x\n" {
		t.Errorf("RunSystemctl = %q, %v", out, err)
	}
	_, err = RunSystemctl(context.Background(), "bad")
	checkError(t, err, "Failed to connect to bus")
}

func writeUnit(t *testing.T, m Manager, name, text string) {
	t.Helper()
	if err := os.MkdirAll(m.UnitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.UnitDir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func checkError(t *testing.T, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Errorf("error %v, want none", err)
	case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
		t.Errorf("error %v, want one with %q", err, want)
	}
}
