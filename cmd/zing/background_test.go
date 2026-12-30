package main

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/service"
	"github.com/sepcy/zingatia/internal/shell"
)

// fakeSystem stands in for systemctl. After a restart, started does the work of zingd.
type fakeSystem struct {
	calls   []string
	fail    string
	started func()
	state   string
}

func (f *fakeSystem) run(_ context.Context, args ...string) (string, error) {
	f.calls = append(f.calls, args[0])
	if args[0] == f.fail {
		return "", errors.New("zing found no systemctl")
	}
	if args[0] == "restart" && f.started != nil {
		f.started()
	}
	return f.state, nil
}

func TestFinish(t *testing.T) {
	const (
		running = "active"
		where   = "They appear on the desktop of this computer"
	)
	// Ready asks systemctl one time before the question, and Start asks again.
	start := []string{"show", "show", "daemon-reload", "enable", "restart"}
	gitlab := []string{"gitlab"}
	tests := []struct {
		name    string
		input   string
		changed []string
		file    string
		stop    string
		state   string
		fail    string
		other   bool
		files   map[string]string
		items   int
		calls   []string
		want    []string
		not     []string
	}{
		{
			name: "Enter starts the service and shows the list", input: "\n", changed: gitlab,
			files: map[string]string{"polled.txt": "gitlab ok new\n", "status.txt": "x\n"}, items: 2, calls: start,
			want: []string{"with desktop notifications? (y or n, press Enter for yes) ", "To see the list now, press Enter.", "  GitLab: 2 items.\n", "FOR YOU\n", "Item 1", "Item 2", where, "Urgent items come at once.", "  zing\n"},
			not:  []string{"ExecStart", "[Service]", "still reads", "zing doctor"},
		},
		{
			name: "an empty list", input: "y\n", changed: gitlab,
			files: map[string]string{"polled.txt": "gitlab ok new\n", "status.txt": "x\n"}, calls: start,
			want: []string{"Nothing needs you.", where},
		},
		{
			name: "a long list", input: "\n", changed: gitlab,
			files: map[string]string{"polled.txt": "gitlab ok new\n", "status.txt": "x\n"}, items: 13, calls: start,
			want: []string{"The number of other items is 3."},
		},
		{
			name: "a slow first poll", input: "\n", changed: gitlab,
			files: map[string]string{"status.txt": "x\n"}, items: 1, calls: start,
			want: []string{"Item 1", "Zingatia still reads GitLab. The first time can take some minutes.", where},
		},
		{
			name: "a slow first poll without an item", input: "\n", changed: gitlab,
			files: map[string]string{"status.txt": "x\n"}, calls: start,
			want: []string{"Zingatia still reads GitLab."},
			not:  []string{"Nothing needs you."},
		},
		{
			name: "zingd does not start", input: "\n", changed: gitlab, calls: start,
			want: []string{"zingd does not answer yet.", "  zing doctor\n"},
			not:  []string{"Nothing needs you.", "still reads"},
		},
		{
			name: "a source that fails", input: "\n", changed: gitlab,
			files: map[string]string{"polled.txt": "gitlab failed new\n", "status.txt": "x\n"}, calls: start,
			want: []string{"  GitLab: zingd cannot read it now.", "zingd cannot read GitLab now.", "  zing doctor\n"},
			not:  []string{"Nothing needs you."},
		},
		{
			name: "an old zingd ends a poll", input: "\n", changed: gitlab,
			files: map[string]string{"polled.txt": "gitlab ok old\n", "status.txt": "x\n"}, items: 1, calls: start,
			want: []string{"Zingatia still reads GitLab."},
			not:  []string{"GitLab: 1 item."},
		},
		{
			name: "dots during a wait", input: "\n", changed: gitlab, stop: "slow",
			files: map[string]string{"status.txt": "x\n"}, items: 1, calls: start,
			want: []string{"press Enter.\n  .", ".\n\nFOR YOU", "Zingatia still reads GitLab."},
		},
		{
			name: "Enter ends the wait", input: "\n\n", changed: gitlab, stop: "enter",
			files: map[string]string{"status.txt": "x\n"}, items: 1, calls: start,
			want: []string{"Item 1", "Zingatia still reads GitLab."},
		},
		{
			name: "Ctrl+C ends the wait", input: "\n", changed: gitlab, stop: "ctrl+c",
			files: map[string]string{"status.txt": "x\n"}, items: 1, calls: start,
			want: []string{"Item 1", "Zingatia still reads GitLab.", where},
		},
		{
			name: "a new tool on a service that runs: zing waits for it only", changed: gitlab, state: running,
			file:  "GITLAB_TOKEN=tok-good\nSENTRY_ORG=acme\nSENTRY_TOKEN=tok-good\n",
			files: map[string]string{"polled.txt": "gitlab ok new\nsentry ok old\n", "status.txt": "x\n"}, items: 1, calls: []string{"show", "show", "show", "show", "restart"},
			want: []string{"  GitLab: 1 item.\n", "Item 1", where},
			not:  []string{"still reads", "Sentry"},
		},
		{
			name: "a service that runs starts again without a question", changed: gitlab, state: running,
			files: map[string]string{"polled.txt": "gitlab ok new\n", "status.txt": "x\n"}, items: 1, calls: []string{"show", "show", "show", "show", "restart"},
			want: []string{"with the new settings", "Item 1", where},
			not:  []string{"(y or n"},
		},
		{
			name: "a service that runs stays as it is without a change", state: running, items: 1, calls: []string{"show", "show"},
			want: []string{"Item 1", where},
			not:  []string{"(y or n", "zing doctor"},
		},
		{
			name: "no", input: "n\n", changed: gitlab, calls: []string{"show"},
			want: []string{"  zing sync\n", "  zingd\n", "  zing watch\n", "  zing service install\n"},
			not:  []string{where},
		},
		{
			name: "no systemd", changed: gitlab, fail: "show", calls: []string{"show"},
			want: []string{"zing cannot run Zingatia in the background. zing found no systemctl", "  zing sync\n", "  zingd\n", "  zing watch\n"},
			not:  []string{"(y or n", where, "zing service install"},
		},
		{
			name: "a zingd outside the service", input: "\n", changed: gitlab, other: true, calls: []string{"show"},
			want: []string{"zingd already runs, but not as a service.", "zing does not start a second zingd."},
			not:  []string{"(y or n", where},
		},
		{
			name: "systemd refuses the start", input: "\n", changed: gitlab, fail: "enable", calls: start[:4],
			want: []string{"zing cannot run Zingatia in the background.", "  zing sync\n"},
			not:  []string{where},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newSettings(t, cmp.Or(tt.file, "GITLAB_TOKEN=tok-good\n"))
			f := &fakeSystem{fail: tt.fail, state: tt.state}
			// A fast zingd writes its files before systemctl returns, with the real time.
			f.started = func() {
				for name, text := range tt.files {
					writeData(t, name, text)
				}
			}
			// The files of an older zingd prove nothing.
			writeData(t, "polled.txt", "gitlab ok old\nsentry ok old\n")
			for _, name := range []string{"failing.txt", "status.txt"} {
				writeData(t, name, "old\n")
				earlier := time.Now().Add(-time.Hour)
				os.Chtimes(filepath.Join(filepath.Dir(config.DBPath()), name), earlier, earlier)
			}
			addItems(t, tt.items)
			p, out := newPrompter(t, tt.input)
			p.manager = newFakeManager(t, f)
			p.elsewhere = func() bool { return tt.other }
			switch tt.stop {
			case "ctrl+c", "enter":
				// The wait must end by the key, not by the limit.
				p.patience = time.Hour
			case "slow":
				p.patience = 1500 * time.Millisecond
			}
			if tt.stop == "ctrl+c" {
				p.interrupt = func(ctx context.Context) (context.Context, context.CancelFunc) {
					ctx, cancel := context.WithCancel(ctx)
					cancel()
					return ctx, cancel
				}
			}
			if tt.state == running {
				for _, name := range []string{"zing-watch.service", "zingd.service"} {
					if err := os.WriteFile(filepath.Join(p.manager.UnitDir, name), []byte("[Service]\n"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := p.finish(context.Background(), tt.changed); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(f.calls, tt.calls) {
				t.Errorf("systemctl calls = %q, want %q", f.calls, tt.calls)
			}
			for _, w := range tt.want {
				if !strings.Contains(out.String(), w) {
					t.Errorf("the output does not have %q:\n%s", w, out)
				}
			}
			for _, w := range tt.not {
				if strings.Contains(out.String(), w) {
					t.Errorf("the output has %q:\n%s", w, out)
				}
			}
		})
	}
}

func newFakeManager(t *testing.T, f *fakeSystem) service.Manager {
	t.Helper()
	bin, units := t.TempDir(), t.TempDir()
	for _, name := range []string{"zing", "zingd"} {
		if err := os.WriteFile(filepath.Join(bin, name), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return service.Manager{Bin: bin, Out: &strings.Builder{}, System: service.Systemd{Systemctl: f.run}, UnitDir: units}
}

func addItems(t *testing.T, n int) {
	t.Helper()
	st, err := store.Open(config.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var items []core.Item
	for i := range n {
		id := string(rune('1' + i))
		items = append(items, core.Item{Key: "gitlab:" + id, Kind: core.KindIssue, Priority: core.ForYou, Source: "gitlab", Title: "Item " + id, Updated: time.Now()})
	}
	if err := st.Upsert(context.Background(), items); err != nil {
		t.Fatal(err)
	}
}

func TestOfferAddon(t *testing.T) {
	tests := []struct {
		name    string
		command string
		input   string
		old     string
		noShell bool
		asks    bool
		adds    bool
	}{
		{name: "Enter adds the line", command: "zing init", input: "\n", asks: true, adds: true},
		{name: "no", command: "zing init", input: "n\n", asks: true},
		{name: "the line is there", command: "zing init", old: ". ~/x/integrations/bash/zing.bash\n"},
		{name: "zing add does not ask", command: "zing add"},
		{name: "no add-on for this shell", command: "zing init", noShell: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, out := newPrompter(t, tt.input)
			p.command = tt.command
			file := filepath.Join(t.TempDir(), ".bashrc")
			if err := os.WriteFile(file, []byte(tt.old), 0o600); err != nil {
				t.Fatal(err)
			}
			if !tt.noShell {
				p.addon = shell.Addon{File: file, Script: "/data/integrations/bash/zing.bash"}
			}
			if err := p.offerAddon(); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(out.String(), "a commit, a push or a test run?"); got != tt.asks {
				t.Errorf("zing asks: %v, want %v:\n%s", got, tt.asks, out)
			}
			text, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(text) != tt.old; got != tt.adds {
				t.Errorf("zing changed the file: %v, want %v: %q", got, tt.adds, text)
			}
		})
	}
}
