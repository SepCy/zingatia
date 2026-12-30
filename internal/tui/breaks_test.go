package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/sepcy/zingatia/internal/breaks"
	"github.com/sepcy/zingatia/internal/shell"
	"github.com/sepcy/zingatia/internal/ste"
)

func TestBreaksKeys(t *testing.T) {
	const standard = "5m away,commit,push,test 12:00,17:00"
	tests := []struct {
		name       string
		keys       []string
		want       string
		wantStatus string
		wantWarn   bool
		wantMode   mode
	}{
		{name: "open", keys: []string{"b"}, want: standard, wantMode: choosing},
		{name: "close", keys: []string{"b", "esc"}, want: standard},
		{name: "q goes back to the list", keys: []string{"b", "q"}, want: standard},
		{name: "commit off", keys: []string{"b", "j", " "}, want: "5m away,push,test 12:00,17:00", wantStatus: "zing saved the change.", wantMode: choosing},
		{name: "commit off and on", keys: []string{"b", "down", "enter", "enter"}, want: standard, wantStatus: "zing saved the change.", wantMode: choosing},
		{name: "more minutes", keys: []string{"b", "l", "right"}, want: "15m away,commit,push,test 12:00,17:00", wantStatus: "zing saved the change.", wantMode: choosing},
		{name: "the fewest minutes", keys: []string{"b", "h", "h", "h", "h"}, want: "1m away,commit,push,test 12:00,17:00", wantStatus: "zing saved the change.", wantMode: choosing},
		{name: "minutes only on their row", keys: []string{"b", "j", "l"}, want: standard, wantMode: choosing},
		{name: "digest off", keys: []string{"b", "j", "j", "j", "j", "j", " "}, want: "5m away,commit,push,test off", wantStatus: "zing saved the change.", wantMode: choosing},
		{name: "digest off and on", keys: []string{"b", "j", "j", "j", "j", " ", " "}, want: standard, wantStatus: "zing saved the change.", wantMode: choosing},
		{name: "new times", keys: []string{"b", "j", "j", "j", "j", "e", "backspace", "5", "enter"}, want: "5m away,commit,push,test 12:00,17:05", wantStatus: "zing saved the change.", wantMode: choosing},
		{name: "a wrong time", keys: []string{"b", "j", "j", "j", "j", "e", "x", "enter"}, want: standard, wantStatus: `"17:00x" is not a time.`, wantWarn: true, wantMode: typing},
		{name: "cancel", keys: []string{"b", "j", "j", "j", "j", "e", "x", "esc"}, want: standard, wantMode: choosing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, saved := breaksModel(t)
			m = press(t, m, tt.keys...)
			v := saved.Values()
			if got := v["ZINGATIA_AWAY"] + " " + v["ZINGATIA_BREAKS"] + " " + v["ZINGATIA_DIGEST"]; got != tt.want {
				t.Errorf("saved %q, want %q", got, tt.want)
			}
			if !strings.HasPrefix(m.status, tt.wantStatus) || (tt.wantStatus == "" && m.status != "") || m.warn != tt.wantWarn || m.mode != tt.wantMode {
				t.Errorf("status %q (warn %v, mode %v), want %q (warn %v, mode %v)", m.status, m.warn, m.mode, tt.wantStatus, tt.wantWarn, tt.wantMode)
			}
		})
	}
}

func TestBreaksSaveFails(t *testing.T) {
	m, saved := breaksModel(t)
	m.breaks.Save = func(breaks.Settings, breaks.Settings) error { return errors.New("zing cannot write the file.") }
	m = press(t, m, "b", "j", " ")
	if !m.warn || !m.breaks.settings.On[breaks.Commit] || !saved.On[breaks.Commit] {
		t.Errorf("after a failure, warn is %v and the screen shows %v", m.warn, m.breaks.settings.On)
	}
}

func TestBreaksAddon(t *testing.T) {
	m, _ := breaksModel(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	file := filepath.Join(home, ".zshrc")
	m.breaks.Addon = shell.Addon{File: file, Script: "/data/integrations/zsh/zing.zsh"}
	m = press(t, m, "b")
	if view := ansi.Strip(m.render()); !strings.Contains(view, "Press i to add one line to ~/.zshrc.") {
		t.Errorf("the screen does not offer the add-on:\n%s", view)
	}
	m = press(t, m, "i", "i")
	text, err := os.ReadFile(file)
	if err != nil || strings.Count(string(text), "\n") != 1 {
		t.Errorf("the file is %q, %v, want one line", text, err)
	}
	if view := ansi.Strip(m.render()); strings.Contains(view, "Press i") || !strings.Contains(view, "Open a new terminal") {
		t.Errorf("the screen still offers the add-on:\n%s", view)
	}
}

func TestBreaksView(t *testing.T) {
	for _, size := range [][2]int{{120, 30}, {80, 24}, {40, 16}, {20, 5}} {
		m, _ := breaksModel(t)
		m = press(t, m, "b")
		m.width, m.height = size[0], size[1]
		lines := strings.Split(m.render(), "\n")
		if len(lines) != size[1] {
			t.Errorf("%v: the view has %d lines", size, len(lines))
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w > size[0] {
				t.Errorf("%v: a line is %d cells wide: %q", size, w, ansi.Strip(l))
			}
		}
	}
	m, _ := breaksModel(t)
	m = press(t, m, "b")
	for _, l := range m.breaksLines() {
		if problems := ste.Check(ansi.Strip(l)); len(problems) > 0 {
			t.Errorf("%q breaks STE: %v", ansi.Strip(l), problems)
		}
	}
	t.Log("\n" + ansi.Strip(m.render()))
}

// breaksModel gives a model with settings in memory.
func breaksModel(t *testing.T) (model, *breaks.Settings) {
	t.Helper()
	m, _ := testModel(t)
	saved, err := breaks.Parse(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	m.breaks.Load = func() (breaks.Settings, error) { return saved, nil }
	m.breaks.Save = func(_, changed breaks.Settings) error { saved = changed; return nil }
	return m, &saved
}
