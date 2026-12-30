package notify

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Idle reads how long the user has not touched the keyboard or the mouse.
type Idle struct {
	Name string
	Read func(ctx context.Context) (time.Duration, error)
}

// IdleSources lists the ways to read the idle time, the most exact first. Each desktop offers a
// different one: GNOME has Mutter, KDE on X11 has the screen saver, and logind knows when a
// desktop locks the screen.
func IdleSources(run Run, now func() time.Time) []Idle {
	return []Idle{
		{"GNOME", func(ctx context.Context) (time.Duration, error) { return mutter(ctx, run) }},
		{"the screen saver", func(ctx context.Context) (time.Duration, error) { return screenSaver(ctx, run) }},
		{"logind", logind(run, now)},
	}
}

func mutter(ctx context.Context, run Run) (time.Duration, error) {
	out, err := run(ctx, "call", "--session", "--dest", "org.gnome.Mutter.IdleMonitor",
		"--object-path", "/org/gnome/Mutter/IdleMonitor/Core", "--method", "org.gnome.Mutter.IdleMonitor.GetIdletime")
	if err != nil {
		return 0, fmt.Errorf("idle: %w", err)
	}
	ms, err := firstNumber(out)
	if err != nil {
		return 0, fmt.Errorf("idle: %w", err)
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// KDE gives milliseconds, like KIdleTime, which it reads. The old GNOME screen saver gave seconds,
// but GNOME now has Mutter, which comes first.
func screenSaver(ctx context.Context, run Run) (time.Duration, error) {
	out, err := run(ctx, "call", "--session", "--dest", "org.freedesktop.ScreenSaver",
		"--object-path", "/org/freedesktop/ScreenSaver", "--method", "org.freedesktop.ScreenSaver.GetSessionIdleTime")
	if err != nil {
		return 0, fmt.Errorf("idle: %w", err)
	}
	ms, err := firstNumber(out)
	if err != nil {
		return 0, fmt.Errorf("idle: %w", err)
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// logind tells only whether the screen is locked, not since when, so the returned function
// remembers the time it first saw the lock.
func logind(run Run, now func() time.Time) func(context.Context) (time.Duration, error) {
	var lockedAt time.Time
	return func(ctx context.Context) (time.Duration, error) {
		locked, err := sessionProperty(ctx, run, "LockedHint")
		if err != nil {
			return 0, err
		}
		if strings.Contains(locked, "true") {
			if lockedAt.IsZero() {
				lockedAt = now()
			}
			return now().Sub(lockedAt), nil
		}
		lockedAt = time.Time{}
		idle, err := sessionProperty(ctx, run, "IdleHint")
		if err != nil {
			return 0, err
		}
		if !strings.Contains(idle, "true") {
			return 0, nil
		}
		since, err := sessionProperty(ctx, run, "IdleSinceHint")
		if err != nil {
			return 0, err
		}
		us, err := firstNumber(since)
		if err != nil {
			return 0, fmt.Errorf("idle: %w", err)
		}
		if us == 0 {
			return 0, nil
		}
		return now().Sub(time.UnixMicro(int64(us))), nil
	}
}

// The session "auto" is the session of the caller or, for a systemd service, the graphical
// session of the user.
func sessionProperty(ctx context.Context, run Run, name string) (string, error) {
	out, err := run(ctx, "call", "--system", "--dest", "org.freedesktop.login1",
		"--object-path", "/org/freedesktop/login1/session/auto", "--method", "org.freedesktop.DBus.Properties.Get",
		"org.freedesktop.login1.Session", name)
	if err != nil {
		return "", fmt.Errorf("idle: %w", err)
	}
	return out, nil
}
