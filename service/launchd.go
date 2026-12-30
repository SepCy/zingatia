package service

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	agentPrefix = "io.github.sepcy."
	notLoaded   = "not loaded"
	// launchd kills a program that does not stop in 20 s, so a wait of 25 s is enough.
	unloadTries = 250
	unloadWait  = 100 * time.Millisecond
)

// An XML declaration must come first, so the mark is on the second line.
var agentHead = `<?xml version="1.0" encoding="UTF-8"?>
<!-- ` + strings.TrimSpace(strings.TrimPrefix(mark, "#")) + " -->\n"

// KeepAlive starts a program again only after an error. ThrottleInterval is the wait before that.
// launchd has no journal, so each program writes a log file. 63 is the umask 077 as a decimal number.
const agent = `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>EnvironmentVariables</key>
	<dict>
%s	</dict>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
%s	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>StandardErrorPath</key>
	<string>%[4]s</string>
	<key>StandardOutPath</key>
	<string>%[4]s</string>
	<key>ThrottleInterval</key>
	<integer>%[5]d</integer>
	<key>Umask</key>
	<integer>63</integer>
</dict>
</plist>
`

// The output of launchctl print can change between versions of macOS, so only zing service status reads it.
var agentState = regexp.MustCompile(`(?m)^\tstate = (.+)$`)

type Launchd struct {
	Launchctl Launchctl
	Logs      string
	UID       int
}

// Launchctl runs launchctl with the arguments and returns its output. Tests give a fake.
type Launchctl func(ctx context.Context, args ...string) (string, error)

// RunLaunchctl runs the real launchctl.
func RunLaunchctl(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "launchctl", args...).Output()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("zing found no launchctl. Make sure that /bin is in your PATH.")
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return "", fmt.Errorf("launchctl %s: %w: %s", args[0], err, strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return "", fmt.Errorf("launchctl %s: %w", args[0], err)
	}
	return string(out), nil
}

// The domain gui exists only while the user has a desktop session, so it is missing in an SSH login.
func (l Launchd) check(ctx context.Context) error {
	if _, err := l.Launchctl(ctx, "print", l.domain()); err != nil {
		return fmt.Errorf("%w. Log in on the desktop of this Mac, then try again.", err)
	}
	return nil
}

func (l Launchd) logHelp() string {
	return "To read the log, open the files in " + l.Logs + "."
}

// launchd reads each file when it loads it, so it has nothing to reload.
func (Launchd) reload(context.Context) error {
	return nil
}

// kickstart -k stops a program that runs, then starts it.
func (l Launchd) restart(ctx context.Context, units []unit) error {
	for _, u := range units {
		if _, err := l.Launchctl(ctx, "kickstart", "-k", l.target(u.name)); err != nil {
			return err
		}
	}
	return nil
}

func (l Launchd) start(ctx context.Context, dir string, units []unit) error {
	if err := os.MkdirAll(l.Logs, 0o700); err != nil {
		return fmt.Errorf("service: %w", err)
	}
	for _, u := range units {
		target := l.target(u.name)
		// bootstrap fails for a service that the user disabled, and for one that is loaded.
		if _, err := l.Launchctl(ctx, "enable", target); err != nil {
			return err
		}
		if err := l.unload(ctx, target); err != nil {
			return err
		}
		if _, err := l.Launchctl(ctx, "bootstrap", l.domain(), filepath.Join(dir, u.name)); err != nil {
			return err
		}
	}
	return nil
}

func (l Launchd) state(ctx context.Context, name string) (string, error) {
	out, loaded, err := l.print(ctx, l.target(name))
	if err != nil {
		return "", err
	}
	if !loaded {
		return notLoaded, nil
	}
	if match := agentState.FindStringSubmatch(out); match != nil {
		return match[1], nil
	}
	return "loaded", nil
}

func (l Launchd) stop(ctx context.Context, units []unit) error {
	for _, u := range units {
		if err := l.unload(ctx, l.target(u.name)); err != nil {
			return err
		}
	}
	return nil
}

func (l Launchd) units(bin string, env []string) []unit {
	var vars strings.Builder
	for _, pair := range env {
		key, value, _ := strings.Cut(pair, "=")
		fmt.Fprintf(&vars, "\t\t<key>%s</key>\n\t\t<string>%s</string>\n", escape(key), escape(value))
	}
	return []unit{
		l.unit("zing-watch", vars.String(), 10, filepath.Join(bin, "zing"), "watch"),
		l.unit("zingd", vars.String(), 30, filepath.Join(bin, "zingd")),
	}
}

func (l Launchd) domain() string {
	return fmt.Sprintf("gui/%d", l.UID)
}

func (l Launchd) target(name string) string {
	return l.domain() + "/" + strings.TrimSuffix(name, ".plist")
}

// bootout can end before the program stops, and bootstrap fails until launchd forgets the service.
func (l Launchd) unload(ctx context.Context, target string) error {
	_, loaded, err := l.print(ctx, target)
	if err != nil || !loaded {
		return err
	}
	_, bootoutErr := l.Launchctl(ctx, "bootout", target)
	for range unloadTries {
		if _, loaded, err := l.print(ctx, target); err != nil || !loaded {
			return err
		}
		time.Sleep(unloadWait)
	}
	if bootoutErr != nil {
		return bootoutErr
	}
	return fmt.Errorf("launchd did not stop %s. Try again.", target)
}

// print asks launchd for a service. launchctl ends with an error status when the service is not loaded.
func (l Launchd) print(ctx context.Context, target string) (out string, loaded bool, err error) {
	out, err = l.Launchctl(ctx, "print", target)
	var exit *exec.ExitError
	if ctx.Err() == nil && errors.As(err, &exit) {
		return "", false, nil
	}
	return out, err == nil, err
}

func (l Launchd) unit(program, vars string, wait int, args ...string) unit {
	var list strings.Builder
	for _, a := range args {
		fmt.Fprintf(&list, "\t\t<string>%s</string>\n", escape(a))
	}
	label := agentPrefix + program
	text := fmt.Sprintf(agent, vars, label, list.String(), escape(filepath.Join(l.Logs, program+".log")), wait)
	return unit{agentHead, label + ".plist", agentHead + text}
}

func escape(s string) string {
	var b strings.Builder
	// A strings.Builder gives no write error.
	xml.EscapeText(&b, []byte(s))
	return b.String()
}
