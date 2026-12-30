package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/sepcy/zingatia/internal/breaks"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/shell"
)

// The screen shows the digest after the kinds of breaks.
var digestRow = len(breaks.Kinds)

var awaySteps = []time.Duration{
	time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 20 * time.Minute, 30 * time.Minute, 45 * time.Minute, time.Hour,
}

// Breaks connects the screen of the b key to the settings and to the shell of the user.
type Breaks struct {
	Addon shell.Addon
	Load  func() (breaks.Settings, error)
	Save  func(old, changed breaks.Settings) error
}

type breaksScreen struct {
	Breaks
	cursor    int
	installed bool
	settings  breaks.Settings
	// times keeps the digest times, so they come back when the user turns the digest on again.
	times []time.Time
	typed string
}

func (m model) openBreaks() model {
	b := m.breaks
	settings, err := b.Load()
	if err != nil {
		m.status, m.warn = err.Error(), true
		return m
	}
	b.cursor, b.installed, b.settings = 0, b.Addon.Installed(), settings
	if len(settings.Digest) > 0 || len(b.times) == 0 {
		b.times = settings.Digest
	}
	m.breaks, m.mode, m.status = b, choosing, ""
	return m
}

func (m model) breaksKey(name string) model {
	b := &m.breaks
	switch name {
	case "b", "esc", "q":
		m.mode, m.status = normal, ""
	case "down", "j":
		b.cursor = min(b.cursor+1, digestRow)
	case "e":
		if b.cursor == digestRow {
			m.mode, m.status = typing, ""
			b.typed = ""
			if len(b.times) > 0 {
				b.typed = breaks.FormatTimes(b.times)
			}
		}
	case "enter", "space":
		return m.toggleBreak()
	case "i":
		return m.installAddon()
	case "left", "h":
		return m.stepAway(-1)
	case "right", "l":
		return m.stepAway(1)
	case "up", "k":
		b.cursor = max(b.cursor-1, 0)
	}
	return m
}

func (m model) toggleBreak() model {
	b := m.breaks
	next := b.settings
	switch {
	case b.cursor < digestRow:
		kind := breaks.Kinds[b.cursor]
		next = next.With(kind, !next.On[kind])
	case len(next.Digest) > 0:
		next.Digest = nil
	case len(b.times) > 0:
		next.Digest = b.times
	default:
		m.status, m.warn = "Press e to give the digest times first.", true
		return m
	}
	return m.saveBreaks(next)
}

func (m model) saveBreaks(next breaks.Settings) model {
	if err := m.breaks.Save(m.breaks.settings, next); err != nil {
		m.status, m.warn = err.Error(), true
		return m
	}
	m.breaks.settings = next
	if len(next.Digest) > 0 {
		m.breaks.times = next.Digest
	}
	m.status, m.warn = "zing saved the change.", false
	return m
}

func (m model) installAddon() model {
	b := m.breaks
	if b.installed || b.Addon.File == "" {
		return m
	}
	if err := b.Addon.Install(); err != nil {
		m.status, m.warn = err.Error(), true
		return m
	}
	m.breaks.installed = true
	m.status, m.warn = fmt.Sprintf("zing added one line to %s. Open a new terminal to use it.", b.Addon.Place()), false
	return m
}

// stepAway goes to the next step, also from a value between two steps that the user wrote in the file.
func (m model) stepAway(direction int) model {
	if m.breaks.cursor != slices.Index(breaks.Kinds, breaks.Away) {
		return m
	}
	next := m.breaks.settings
	i, exact := slices.BinarySearch(awaySteps, next.Away)
	if direction < 0 {
		i--
	} else if exact {
		i++
	}
	if i < 0 || i >= len(awaySteps) {
		return m
	}
	next.Away = awaySteps[i]
	return m.saveBreaks(next)
}

func (m model) timesKey(name, text string) model {
	b := &m.breaks
	switch name {
	case "backspace":
		runes := []rune(b.typed)
		b.typed = string(runes[:max(len(runes)-1, 0)])
	case "enter":
		times, err := breaks.ParseTimes(b.typed)
		if err != nil {
			m.status, m.warn = err.Error(), true
			return m
		}
		next := b.settings
		next.Digest = times
		m = m.saveBreaks(next)
		if !m.warn {
			m.mode = choosing
		}
	case "esc":
		m.mode, m.status = choosing, ""
	default:
		b.typed += clean.Text(text)
	}
	return m
}

func (m model) breaksLines() []string {
	b := m.breaks
	unit := "minutes"
	if b.settings.Away == time.Minute {
		unit = "minute"
	}
	labels := []string{
		fmt.Sprintf("when I come back after  %s  %s", bold.Render(fmt.Sprintf("%d", int(b.settings.Away.Minutes()))), unit),
		"after a commit",
		"after a push",
		"after a test run",
		"in a digest at  " + bold.Render(strings.ReplaceAll(breaks.FormatTimes(b.times), ",", ", ")),
	}
	if len(b.times) == 0 {
		labels[digestRow] = "in a digest"
	}
	if m.mode == typing {
		labels[digestRow] = "in a digest at  " + bold.Render(b.typed) + "▏"
	}
	lines := []string{"", "  " + bold.Render("Tell me about new items"), ""}
	for i, label := range labels {
		on := len(b.settings.Digest) > 0
		if i < digestRow {
			on = b.settings.On[breaks.Kinds[i]]
		}
		bar, box := "  ", dim.Render("[ ]")
		if on {
			box = good.Render("[x]")
		}
		if i == b.cursor {
			bar = lipgloss.NewStyle().Foreground(lake).Render("▌") + " "
		}
		lines = append(lines, bar+box+" "+label)
	}
	lines = append(lines, "", "  "+dim.Render("Urgent items always come at once."))
	return append(lines, b.addonLines()...)
}

func (b breaksScreen) addonLines() []string {
	work := b.settings.On[breaks.Commit] || b.settings.On[breaks.Push] || b.settings.On[breaks.Test]
	switch {
	case b.installed || !work:
		return nil
	case b.Addon.File == "":
		return []string{"", "  " + warn.Render("zing cannot see your commits, pushes and test runs."), "  The add-on is for bash and zsh. See docs/notifications.md."}
	}
	return []string{
		"", "  " + warn.Render("zing cannot see your commits, pushes and test runs yet."),
		"  Press " + bold.Render("i") + " to add one line to " + b.Addon.Place() + ".",
	}
}

func (m model) breaksKeys() string {
	if m.mode == typing {
		return keys("enter", "save", "esc", "cancel") + dim.Render("   for example 9:30,16:00")
	}
	pairs := []string{"↑↓", "move", "space", "on or off"}
	switch m.breaks.cursor {
	case slices.Index(breaks.Kinds, breaks.Away):
		pairs = append(pairs, "←→", "minutes")
	case digestRow:
		pairs = append(pairs, "e", "change the times")
	}
	return keys(append(pairs, "esc", "back")...)
}
