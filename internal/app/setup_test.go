package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sepcy/zingatia/internal/connect"
)

// newSetup gives an app without a tool, with a fake background service and one agent.
func newSetup(t *testing.T) (*App, *[]string) {
	t.Helper()
	a, _ := newApp(t)
	calls, running := &[]string{}, false
	start := func(name string) func(context.Context) error {
		return func(context.Context) error {
			*calls, running = append(*calls, name), true
			return nil
		}
	}
	a.options.Background = Background{
		Elsewhere: func() bool { return false },
		Ready:     func(context.Context) error { return nil },
		Restart:   start("restart"),
		Running:   func(context.Context) (bool, error) { return running, nil },
		Start:     start("start"),
	}
	a.options.LookPath = func(name string) (string, error) {
		if name == "codex" {
			return "/bin/codex", nil
		}
		return "", errors.New("not found")
	}
	a.options.Run = func(_ context.Context, name string, args ...string) (string, error) {
		*calls = append(*calls, name+" "+strings.Join(args, " "))
		return "", nil
	}
	a.options.Session = connect.NewSession(func(context.Context, string) error { return nil })
	a.options.Sources = func() []string { return []string{"gitlab"} }
	a.options.Zing = "/opt/my tools/zing"
	return a, calls
}

func gitlab(t *testing.T, a *App) SetupTool {
	t.Helper()
	s, err := a.Setup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s.Tools[slices.IndexFunc(s.Tools, func(o SetupTool) bool { return o.ID == "gitlab" })]
}

func TestSetupReadsUntilTheNewZingdAnswers(t *testing.T) {
	a, calls := newSetup(t)
	write := func(line string) {
		if err := os.WriteFile(filepath.Join(a.options.Dir, "polled.txt"), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := gitlab(t, a); !got.Connected || got.State != toolReading {
		t.Errorf("before the first poll: %+v", got)
	}
	write("gitlab ok old\n")
	if got := gitlab(t, a).State; got != toolReady {
		t.Errorf("after a poll: %q", got)
	}
	if err := a.RunBackground(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := gitlab(t, a).State; got != toolReading {
		t.Errorf("after a start: %q", got)
	}
	write("gitlab waits new\n")
	if got := gitlab(t, a).State; got != toolReading {
		t.Errorf("GitLab asks to wait: %q", got)
	}
	write("gitlab failed new\n")
	if got := gitlab(t, a).State; got != toolFailed {
		t.Errorf("after a failure: %q", got)
	}
	if err := a.RunBackground(context.Background()); err != nil || !slices.Equal(*calls, []string{"start"}) {
		t.Errorf("a second start: %v, calls %q", err, *calls)
	}
}

func TestBackgroundStates(t *testing.T) {
	tests := []struct {
		name      string
		running   bool
		err       error
		elsewhere bool
		want      string
	}{
		{"runs", true, nil, false, zingdRuns},
		{"stopped", false, nil, false, zingdStopped},
		{"in Docker", false, nil, true, zingdElsewhere},
		{"no systemd", false, errors.New("no systemctl"), false, zingdMissing},
	}
	for _, tt := range tests {
		a, calls := newSetup(t)
		a.options.Background.Running = func(context.Context) (bool, error) { return tt.running, tt.err }
		a.options.Background.Elsewhere = func() bool { return tt.elsewhere }
		if got := a.background(context.Background()); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
		if tt.elsewhere {
			if err := a.RunBackground(context.Background()); err == nil || len(*calls) > 0 {
				t.Errorf("%s: a second zingd starts: %v, %q", tt.name, err, *calls)
			}
		}
	}
}

func TestAddToAgent(t *testing.T) {
	a, calls := newSetup(t)
	s, err := a.Setup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := "codex mcp add zing -- '/opt/my tools/zing' mcp"; len(s.Agents) != 1 || s.Agents[0].Command != want {
		t.Errorf("agents = %+v, want %q", s.Agents, want)
	}
	if got, err := a.AddToAgent(context.Background(), "codex"); err != nil || got != "Codex has Zingatia now." {
		t.Errorf("add = %q, %v", got, err)
	}
	if want := []string{"codex mcp add zing -- /opt/my tools/zing mcp"}; !slices.Equal(*calls, want) {
		t.Errorf("calls = %q, want %q", *calls, want)
	}
	for _, id := range []string{"claude", "rm"} {
		if _, err := a.AddToAgent(context.Background(), id); err == nil {
			t.Errorf("%s: an agent that is not there gives no error", id)
		}
	}
	a.options.Run = func(context.Context, string, ...string) (string, error) {
		return "MCP server zing already exists", errors.New("exit 1")
	}
	if got, err := a.AddToAgent(context.Background(), "codex"); err != nil || got != "Codex already has Zingatia." {
		t.Errorf("a second add = %q, %v", got, err)
	}
	a.options.Run = func(context.Context, string, ...string) (string, error) { return "tok-secret", errors.New("exit 1") }
	if _, err := a.AddToAgent(context.Background(), "codex"); err == nil || strings.Contains(err.Error(), "tok-secret") {
		t.Errorf("a failure = %v", err)
	}
}

func TestSetupIsFirstOnlyWithoutTools(t *testing.T) {
	a, _ := newSetup(t)
	if s, err := a.Setup(context.Background()); err != nil || s.First {
		t.Errorf("with a tool: first = %v, %v", s.First, err)
	}
}
