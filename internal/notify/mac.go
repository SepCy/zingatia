package notify

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/sepcy/zingatia/internal/clean"
)

// mac uses programs that come with macOS. A notification from osascript cannot report a click.
type mac struct {
	run func(ctx context.Context, name string, args ...string) (string, error)
}

// The quotes keep other names out, such as HIDIdleTimeDelta.
var hidIdle = regexp.MustCompile(`"HIDIdleTime" = (\d+)`)

func (mac) Clicks(context.Context) (<-chan uint32, error) {
	return nil, nil
}

func (m mac) IdleSources(func() time.Time) []Idle {
	return []Idle{{"macOS", m.idle}}
}

// Send gives the text as arguments, so AppleScript never reads text from other people as code. The
// constant first argument ends the options: after it, a text that starts with - is not an option.
func (m mac) Send(ctx context.Context, n Note) (uint32, error) {
	_, err := m.run(ctx, "osascript", "-e", "on run argv",
		"-e", "display notification (item 3 of argv) with title (item 1 of argv) subtitle (item 2 of argv)",
		"-e", "end run", "Zingatia", clean.Line(n.Summary), clean.Text(n.Body))
	if err != nil {
		return 0, fmt.Errorf("notify: %w", err)
	}
	return 0, nil
}

func (m mac) idle(ctx context.Context) (time.Duration, error) {
	out, err := m.run(ctx, "ioreg", "-r", "-c", "IOHIDSystem", "-d", "1")
	if err != nil {
		return 0, fmt.Errorf("idle: %w", err)
	}
	match := hidIdle.FindStringSubmatch(out)
	if match == nil {
		return 0, errors.New("idle: ioreg gave no HIDIdleTime")
	}
	ns, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("idle: %w", err)
	}
	return time.Duration(ns), nil
}
