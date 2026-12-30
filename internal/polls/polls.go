// Package polls reads what zingd wrote about its last poll.
package polls

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/clean"
)

// Stale is the age of a poll that means that zingd does not run, because it polls every few minutes.
const Stale = 15 * time.Minute

// Last gives the time of the last poll and the sources that failed in it. zingd writes failing.txt after each poll, so
// its time is the time of the poll.
func Last(dir string) (time.Time, []string) {
	path := filepath.Join(dir, "failing.txt")
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return info.ModTime(), nil
	}
	return info.ModTime(), strings.Fields(clean.Text(string(data)))
}

// An Answer is the last answer of one tool. Process is the zingd that wrote it.
type Answer struct {
	OK      bool
	Process string
	// Waits is true when the tool only wants fewer requests. A later poll works without a change.
	Waits bool
}

// Answers reads the line of each tool in polled.txt: "<tool> ok|failed|waits <process>". zingd writes it when a tool answers.
func Answers(dir string) map[string]Answer {
	text, _ := os.ReadFile(filepath.Join(dir, "polled.txt"))
	answers := map[string]Answer{}
	for _, line := range strings.Split(string(text), "\n") {
		if fields := strings.Fields(line); len(fields) == 3 {
			answers[fields[0]] = Answer{OK: fields[1] == "ok", Process: fields[2], Waits: fields[1] == "waits"}
		}
	}
	return answers
}
