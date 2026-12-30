package notify

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestGdbusError(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\necho 'Error: ServiceUnknown' >&2\necho 'more text' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "gdbus"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, err := Gdbus(context.Background(), "call")
	if want := "gdbus call: exit status 1: Error: ServiceUnknown"; err == nil || err.Error() != want {
		t.Errorf("error = %v, want %s", err, want)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Errorf("error = %v, want it to wrap *exec.ExitError", err)
	}
}

func TestSend(t *testing.T) {
	tests := []struct {
		name string
		note Note
		want []string
	}{
		{"plain", Note{Body: "Fix it", Summary: "For you: GitLab"},
			[]string{"'For you: GitLab'", "'Fix it'", "[]", "{'urgency': <byte 1>}"}},
		{"urgent with a click", Note{Body: "Down", Icon: "file:///z/icon.svg", Open: true, Summary: "Urgent: Sentry", Urgent: true},
			[]string{"'Urgent: Sentry'", "'Down'", `["default", "Open"]`, "{'urgency': <byte 2>}"}},
		{"text from other people", Note{Body: "a<b> & 'c'\x1b[31m\u202e\nd\\", Summary: "x\ny\tz"},
			[]string{"'x y z'", `'a&lt;b&gt; &amp; \'c\'[31m\nd\\'`, "[]", "{'urgency': <byte 1>}"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var args []string
			run := func(_ context.Context, a ...string) (string, error) {
				args = a
				return "(uint32 42,)\n", nil
			}
			id, err := Send(context.Background(), run, tt.note)
			if err != nil {
				t.Fatal(err)
			}
			if id != 42 {
				t.Errorf("id = %d, want 42", id)
			}
			// The arguments after the method are: app, replaced id, icon, summary, body, actions, hints, timeout.
			if got := args[len(args)-5 : len(args)-1]; !slices.Equal(got, tt.want) {
				t.Errorf("arguments = %q, want %q", got, tt.want)
			}
			// gdbus reads the timeout -1 as an option unless "--" ends the options.
			if end := slices.Index(args, "--"); end < 0 || args[end+1] != "Zingatia" || args[end+3] != "'"+tt.note.Icon+"'" {
				t.Errorf("arguments = %q, want --, the app name, 0 and the icon", args)
			}
		})
	}
}

func TestSendErrors(t *testing.T) {
	tests := []struct {
		name string
		out  string
		err  error
	}{
		{"gdbus fails", "", errors.New("exit status 1")},
		{"no id", "()\n", nil},
	}
	for _, tt := range tests {
		run := func(context.Context, ...string) (string, error) { return tt.out, tt.err }
		if _, err := Send(context.Background(), run, Note{}); err == nil {
			t.Errorf("%s: Send gave no error", tt.name)
		}
	}
}

func TestClicked(t *testing.T) {
	tests := []struct {
		line   string
		wantID uint32
		wantOK bool
	}{
		{"/org/freedesktop/Notifications: org.freedesktop.Notifications.ActionInvoked (uint32 12, 'default')", 12, true},
		{"/org/freedesktop/Notifications: org.freedesktop.Notifications.ActionInvoked (uint32 12, 'reply')", 0, false},
		{"/org/freedesktop/Notifications: org.freedesktop.Notifications.NotificationClosed (uint32 12, uint32 2)", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		id, ok := clicked(tt.line)
		if id != tt.wantID || ok != tt.wantOK {
			t.Errorf("clicked(%q) = %d, %v, want %d, %v", tt.line, id, ok, tt.wantID, tt.wantOK)
		}
	}
}

func TestIdleSources(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	since := now.Add(-7 * time.Minute).UnixMicro()
	tests := []struct {
		name    string
		answers map[string]string
		source  int
		want    time.Duration
		wantErr bool
	}{
		{"GNOME", map[string]string{"GetIdletime": "(uint64 65000,)"}, 0, 65 * time.Second, false},
		{"GNOME missing", map[string]string{}, 0, 0, true},
		{"KDE", map[string]string{"GetSessionIdleTime": "(uint32 1500,)"}, 1, 1500 * time.Millisecond, false},
		{"logind active", map[string]string{"LockedHint": "(<false>,)", "IdleHint": "(<false>,)"}, 2, 0, false},
		{"logind idle", map[string]string{"LockedHint": "(<false>,)", "IdleHint": "(<true>,)",
			"IdleSinceHint": "(<uint64 " + strconv.FormatInt(since, 10) + ">,)"}, 2, 7 * time.Minute, false},
		{"logind missing", map[string]string{}, 2, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := fakeBus(tt.answers)
			got, err := IdleSources(run, func() time.Time { return now })[tt.source].Read(context.Background())
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Errorf("idle = %v, %v, want %v, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestLogindLock(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	answers := map[string]string{"LockedHint": "(<true>,)"}
	read := IdleSources(fakeBus(answers), func() time.Time { return now })[2].Read
	steps := []struct {
		locked bool
		after  time.Duration
		want   time.Duration
	}{
		{true, 0, 0},
		{true, 6 * time.Minute, 6 * time.Minute},
		{false, time.Minute, 0},
		{true, time.Minute, 0},
	}
	for i, s := range steps {
		now = now.Add(s.after)
		answers["LockedHint"] = map[bool]string{false: "(<false>,)", true: "(<true>,)"}[s.locked]
		answers["IdleHint"] = "(<false>,)"
		got, err := read(context.Background())
		if err != nil || got != s.want {
			t.Errorf("step %d: idle = %v, %v, want %v", i, got, err, s.want)
		}
	}
}

// fakeBus answers a gdbus call with the text for the last argument that names a method or a property.
func fakeBus(answers map[string]string) Run {
	return func(_ context.Context, args ...string) (string, error) {
		for _, a := range slices.Backward(args) {
			name := a[strings.LastIndex(a, ".")+1:]
			if out, ok := answers[name]; ok {
				return out, nil
			}
		}
		return "", errors.New("unknown method")
	}
}
