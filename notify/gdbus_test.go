package notify

import (
	"context"
	"slices"
	"testing"
	"time"
)

// These are the exact commands for Linux, so a change for another system cannot change them.
func TestGdbusCommands(t *testing.T) {
	var got []string
	run := func(_ context.Context, args ...string) (string, error) {
		got = args
		return "(uint32 7,)", nil
	}
	note := Note{Body: "Down", Icon: "file:///z/icon.svg", Open: true, Summary: "Urgent: Sentry", Urgent: true}
	if _, err := Send(context.Background(), run, note); err != nil {
		t.Fatal(err)
	}
	want := []string{"call", "--session", "--dest", "org.freedesktop.Notifications",
		"--object-path", "/org/freedesktop/Notifications", "--method", "org.freedesktop.Notifications.Notify",
		"--", "Zingatia", "0", "'file:///z/icon.svg'", "'Urgent: Sentry'", "'Down'", `["default", "Open"]`,
		"{'urgency': <byte 2>}", "-1"}
	if !slices.Equal(got, want) {
		t.Errorf("send = %q, want %q", got, want)
	}

	idle := [][]string{
		{"call", "--session", "--dest", "org.gnome.Mutter.IdleMonitor", "--object-path", "/org/gnome/Mutter/IdleMonitor/Core",
			"--method", "org.gnome.Mutter.IdleMonitor.GetIdletime"},
		{"call", "--session", "--dest", "org.freedesktop.ScreenSaver", "--object-path", "/org/freedesktop/ScreenSaver",
			"--method", "org.freedesktop.ScreenSaver.GetSessionIdleTime"},
		{"call", "--system", "--dest", "org.freedesktop.login1", "--object-path", "/org/freedesktop/login1/session/auto",
			"--method", "org.freedesktop.DBus.Properties.Get", "org.freedesktop.login1.Session", "IdleHint"},
	}
	for i, source := range IdleSources(run, time.Now) {
		if _, err := source.Read(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, idle[i]) {
			t.Errorf("%s = %q, want %q", source.Name, got, idle[i])
		}
	}
}
