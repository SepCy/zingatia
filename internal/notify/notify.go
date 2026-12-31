// Package notify shows desktop notifications and reads the idle time. On Linux it uses gdbus, which
// comes with every GNOME, COSMIC and KDE desktop. A D-Bus library would be a new dependency. On macOS
// it uses osascript and ioreg.
package notify

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sepcy/zingatia/internal/clean"
)

// Run calls gdbus with the arguments and returns its output. Tests give a fake.
type Run func(ctx context.Context, args ...string) (string, error)

type Note struct {
	Body    string
	Icon    string
	Open    bool
	Summary string
	Urgent  bool
}

// A notification server that does not answer must not stop the watch loop.
const callTimeout = 5 * time.Second

// In GNOME, a helper program owns the notification service, but the shell itself sends the click.
var clickSenders = []string{"org.freedesktop.Notifications", "org.gnome.Shell"}

var (
	clickLine = regexp.MustCompile(`\.ActionInvoked \(uint32 (\d+), 'default'\)`)
	number    = regexp.MustCompile(`\b(?:uint32|uint64) (\d+)`)
)

// Gdbus runs the gdbus program.
func Gdbus(ctx context.Context, args ...string) (string, error) {
	return command(ctx, "gdbus", args...)
}

func command(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		reason, _, _ := strings.Cut(strings.TrimSpace(string(exit.Stderr)), "\n")
		return "", fmt.Errorf("%s %s: %w: %s", name, args[0], err, reason)
	}
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", name, args[0], err)
	}
	return string(out), nil
}

// Send shows the note and returns its id. A note with Open gets the "default" action: a click on
// it sends ActionInvoked with that id.
func Send(ctx context.Context, run Run, n Note) (uint32, error) {
	actions := "[]"
	if n.Open {
		actions = `["default", "Open"]`
	}
	// 2 is critical: the server keeps the note on the screen until the user closes it.
	urgency := "1"
	if n.Urgent {
		urgency = "2"
	}
	// Without "--", gdbus reads the timeout -1 as an unknown option and sends nothing.
	out, err := run(ctx, "call", "--session", "--dest", "org.freedesktop.Notifications",
		"--object-path", "/org/freedesktop/Notifications", "--method", "org.freedesktop.Notifications.Notify",
		"--", "Zingatia", "0", quote(n.Icon), quote(clean.Line(n.Summary)), quote(markup(clean.Text(n.Body))), actions,
		"{'urgency': <byte "+urgency+">}", "-1")
	if err != nil {
		return 0, fmt.Errorf("notify: %w", err)
	}
	id, err := firstNumber(out)
	if err != nil {
		return 0, fmt.Errorf("notify: %w", err)
	}
	return uint32(id), nil
}

// Clicks sends the id of each note that the user clicks. The channel closes when each gdbus monitor
// stops, for example when ctx ends.
func Clicks(ctx context.Context) (<-chan uint32, error) {
	ids := make(chan uint32)
	var monitors sync.WaitGroup
	for _, sender := range clickSenders {
		cmd := exec.CommandContext(ctx, "gdbus", "monitor", "--session",
			"--dest", sender, "--object-path", "/org/freedesktop/Notifications")
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, fmt.Errorf("notify: %w", err)
		}
		if err := cmd.Start(); err != nil {
			return nil, fmt.Errorf("notify: %w", err)
		}
		monitors.Go(func() {
			defer cmd.Wait()
			readClicks(ctx, out, ids)
		})
	}
	go func() {
		monitors.Wait()
		close(ids)
	}()
	return ids, nil
}

func readClicks(ctx context.Context, out io.Reader, ids chan<- uint32) {
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		id, ok := clicked(lines.Text())
		if !ok {
			continue
		}
		select {
		case ids <- id:
		case <-ctx.Done():
			return
		}
	}
}

func clicked(line string) (uint32, bool) {
	m := clickLine.FindStringSubmatch(line)
	if m == nil {
		return 0, false
	}
	id, err := strconv.ParseUint(m[1], 10, 32)
	return uint32(id), err == nil
}

// gdbus reads each argument as GVariant text, so a quote or a backslash in a title must not end
// the string.
func quote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`)
	return "'" + r.Replace(s) + "'"
}

// Notification servers read the body as markup, so a title could add a link or change the text.
func markup(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func firstNumber(out string) (uint64, error) {
	m := number.FindStringSubmatch(out)
	if m == nil {
		return 0, fmt.Errorf("gdbus gave no number: %q", strings.TrimSpace(out))
	}
	return strconv.ParseUint(m[1], 10, 64)
}
