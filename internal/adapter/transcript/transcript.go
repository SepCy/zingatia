// Package transcript writes chat messages as text. tui/preview.go reads this form back, to show the
// messages as a conversation.
package transcript

import (
	"fmt"
	"strings"
	"time"
)

func Line(sender string, at, now time.Time, text string) string {
	return fmt.Sprintf("%s, %s: %s", sender, stamp(at, now), paragraph(text))
}

// NotShown counts the messages that the text leaves out. With other, they are older and newer than the
// ones shown.
func NotShown(n int, other bool) string {
	word := "older"
	if other {
		word = "other"
	}
	if n == 1 {
		return fmt.Sprintf("1 %s message not shown.", word)
	}
	return fmt.Sprintf("%d %s messages not shown.", n, word)
}

// A message from today shows the time only. A day name is clear for the last 6 days; after
// that, the name of a day can mean two different days, so the date replaces it.
func stamp(t, now time.Time) string {
	t = t.In(now.Location())
	y, mo, d := now.Date()
	today := time.Date(y, mo, d, 0, 0, 0, 0, now.Location())
	switch {
	case !t.Before(today):
		return t.Format("15:04")
	case !t.Before(today.AddDate(0, 0, -6)):
		return t.Format("Mon 15:04")
	case t.Year() == now.Year():
		return t.Format("2 Jan 15:04")
	default:
		return t.Format("2 Jan 2006 15:04")
	}
}

// A blank line separates two messages, so a message keeps none of its own.
func paragraph(text string) string {
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}
