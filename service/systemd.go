package service

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// A user unit cannot wait for the network, which belongs to the system manager. zingd does not
// need it: a failed poll only waits for the next poll. UMask and NoNewPrivileges work without the
// user namespaces that some distributions block.
const daemonUnit = mark + `[Unit]
Description=Zingatia: collect the items from the sources

[Service]
ExecStart=%s
%sNoNewPrivileges=yes
Restart=on-failure
RestartSec=30
UMask=0077

[Install]
WantedBy=default.target
`

// zing watch starts the browser, and the browser gets the limits of the unit. So the unit has no
// hardening, and KillMode=process keeps the browser open when zing watch stops.
const watchUnit = mark + `[Unit]
Description=Zingatia: show desktop notifications
After=graphical-session.target
PartOf=graphical-session.target

[Service]
ExecStart=%s watch
%sKillMode=process
Restart=on-failure
RestartSec=10

[Install]
WantedBy=graphical-session.target
`

type Systemd struct {
	Systemctl Systemctl
}

// Systemctl runs systemctl --user with the arguments and returns its output. Tests give a fake.
type Systemctl func(ctx context.Context, args ...string) (string, error)

// RunSystemctl runs the real systemctl.
func RunSystemctl(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...).Output()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("zing found no systemctl. zing service needs systemd. Without it, start zingd and zing watch yourself.")
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return "", fmt.Errorf("systemctl --user %s: %w: %s", args[0], err, strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return "", fmt.Errorf("systemctl --user %s: %w", args[0], err)
	}
	return string(out), nil
}

// Without this check, a computer with no user manager would keep two files that nothing reads.
func (s Systemd) check(ctx context.Context) error {
	_, err := s.Systemctl(ctx, "show", "--property=Version")
	return err
}

func (Systemd) logHelp() string {
	return "To read the log, run journalctl --user -u zingd -u zing-watch."
}

func (s Systemd) start(ctx context.Context, _ string, units []unit) error {
	if err := s.reload(ctx); err != nil {
		return err
	}
	for _, args := range [][]string{{"enable"}, {"restart"}} {
		if _, err := s.Systemctl(ctx, append(args, names(units)...)...); err != nil {
			return err
		}
	}
	return nil
}

func (s Systemd) reload(ctx context.Context) error {
	_, err := s.Systemctl(ctx, "daemon-reload")
	return err
}

func (s Systemd) restart(ctx context.Context, units []unit) error {
	_, err := s.Systemctl(ctx, append([]string{"restart"}, names(units)...)...)
	return err
}

func (s Systemd) state(ctx context.Context, name string) (string, error) {
	out, err := s.Systemctl(ctx, "show", "--property=ActiveState", "--value", name)
	return strings.TrimSpace(out), err
}

func (s Systemd) stop(ctx context.Context, units []unit) error {
	_, err := s.Systemctl(ctx, append([]string{"disable", "--now"}, names(units)...)...)
	return err
}

func names(units []unit) []string {
	var out []string
	for _, u := range units {
		out = append(out, u.name)
	}
	return out
}

func (Systemd) units(bin string, env []string) []unit {
	var lines strings.Builder
	for _, pair := range env {
		lines.WriteString("Environment=" + quote(pair) + "\n")
	}
	return []unit{
		{mark, "zing-watch.service", fmt.Sprintf(watchUnit, quote(filepath.Join(bin, "zing")), lines.String())},
		{mark, "zingd.service", fmt.Sprintf(daemonUnit, quote(filepath.Join(bin, "zingd")), lines.String())},
	}
}

// systemd reads the same escapes as Go in quotes, and % starts a specifier such as %h.
func quote(s string) string {
	return strings.ReplaceAll(strconv.Quote(s), "%", "%%")
}
