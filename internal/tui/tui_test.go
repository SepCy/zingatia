package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sepcy/zingatia/internal/agent"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/rules"
	"github.com/sepcy/zingatia/internal/ste"
)

var specialKeys = map[string]rune{
	"backspace": tea.KeyBackspace,
	"down":      tea.KeyDown,
	"end":       tea.KeyEnd,
	"enter":     tea.KeyEnter,
	"esc":       tea.KeyEscape,
	"home":      tea.KeyHome,
	"up":        tea.KeyUp,
	"left":      tea.KeyLeft,
	"right":     tea.KeyRight,
}

// testItems are in the order of the store: priority, then the newest first.
func testItems(now time.Time) []core.Item {
	return []core.Item{
		{Key: "sentry:fresh", Kind: core.KindError, Priority: core.Urgent, Source: "sentry", Title: "Fix login", Updated: now.Add(-time.Minute), URL: "https://example.com/fresh"},
		{Key: "gitlab:seen", Kind: core.KindIssue, Priority: core.Urgent, Source: "gitlab", Title: "Deploy failed", Updated: now.Add(-2 * time.Hour), URL: "https://example.com/seen"},
		{Key: "gitlab:review", Kind: core.KindIssue, Priority: core.ForYou, Signals: core.Signals{ReviewRequested: true}, Source: "gitlab", Title: "Review MR", Updated: now.Add(-3 * time.Hour)},
		{Key: "gmail:news", Kind: core.KindMessage, Priority: core.FYI, Source: "gmail", Title: "Newsletter", Updated: now.Add(-4 * time.Hour)},
		{Key: "gmail:lunch", Kind: core.KindMessage, Priority: core.FYI, Source: "gmail", Title: "Lunch", Updated: now.Add(-5 * time.Hour)},
	}
}

func TestVisible(t *testing.T) {
	now := time.Now()
	fresh := map[string]bool{"sentry:fresh": true, "gitlab:review": true}
	tests := []struct {
		name    string
		filter  string
		showAll bool
		want    []string
	}{
		{"by section, newest first, fyi folded", "", false, []string{"sentry:fresh", "gitlab:seen", "gitlab:review"}},
		{"show all", "", true, []string{"sentry:fresh", "gitlab:seen", "gitlab:review", "gmail:news", "gmail:lunch"}},
		{"filter finds fyi", "LUNCH", false, []string{"gmail:lunch"}},
		{"filter by source", "gitlab", false, []string{"gitlab:seen", "gitlab:review"}},
		{"filter keeps the sections", "i", false, []string{"sentry:fresh", "gitlab:seen", "gitlab:review", "gmail:news", "gmail:lunch"}},
		{"filter without match", "nothing", false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := model{items: testItems(now), fresh: fresh, filter: tt.filter, showAll: tt.showAll}
			var got []string
			for _, it := range m.visible() {
				got = append(got, it.Key)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("visible() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestKeys(t *testing.T) {
	tests := []struct {
		name       string
		keys       []string
		want       string
		wantStatus string
		wantGone   string
		wantOpened string
		wantWarn   bool
	}{
		{name: "start on the first item", want: "sentry:fresh"},
		{name: "down", keys: []string{"j"}, want: "gitlab:seen"},
		{name: "up at the top", keys: []string{"up"}, want: "sentry:fresh"},
		{name: "number", keys: []string{"3"}, want: "gitlab:review"},
		{name: "number without item", keys: []string{"9"}, want: "sentry:fresh"},
		{name: "end", keys: []string{"G"}, want: "gitlab:review"},
		{name: "end with all", keys: []string{"a", "end"}, want: "gmail:lunch"},
		{name: "hide fyi again", keys: []string{"a", "G", "a"}, want: "gitlab:review"},
		{name: "done goes to the next", keys: []string{"d"}, want: "gitlab:seen", wantStatus: "zing marked sentry:fresh as done. Press u to undo.", wantGone: "sentry:fresh"},
		{name: "done on the last goes up", keys: []string{"G", "d"}, want: "gitlab:seen", wantGone: "gitlab:review"},
		{name: "undo selects the item again", keys: []string{"d", "u"}, want: "sentry:fresh", wantStatus: "zing reversed the done action for sentry:fresh."},
		{name: "undo of fyi shows all", keys: []string{"a", "G", "d", "a", "u"}, want: "gmail:lunch"},
		{name: "undo without action", keys: []string{"u"}, want: "sentry:fresh", wantStatus: "zing has no action to undo."},
		{name: "snooze", keys: []string{"s", "2"}, want: "gitlab:seen", wantStatus: "sentry:fresh stays hidden until ", wantGone: "sentry:fresh"},
		{name: "snooze tomorrow", keys: []string{"j", "s", "3"}, want: "gitlab:review", wantGone: "gitlab:seen"},
		{name: "snooze cancel", keys: []string{"s", "esc", "j"}, want: "gitlab:seen"},
		{name: "filter", keys: []string{"/", "n", "e", "w", "s", "enter"}, want: "gmail:news"},
		{name: "filter keys are text", keys: []string{"/", "d", "q", "esc"}, want: "sentry:fresh"},
		{name: "filter backspace", keys: []string{"/", "l", "x", "backspace", "u", "n", "c", "h"}, want: "gmail:lunch"},
		{name: "esc clears the filter", keys: []string{"/", "lunch", "enter", "esc"}, want: "sentry:fresh"},
		{name: "open", keys: []string{"enter"}, want: "sentry:fresh", wantOpened: "https://example.com/fresh", wantStatus: "zing opened sentry:fresh in the browser."},
		{name: "open without link", keys: []string{"3", "o"}, want: "gitlab:review", wantStatus: "gitlab:review has no link to open.", wantWarn: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, st := testModel(t)
			var opened string
			m.open = func(_ context.Context, url string) error {
				opened = url
				return nil
			}
			m = press(t, m, tt.keys...)
			if m.selected != tt.want {
				t.Errorf("selected %q, want %q", m.selected, tt.want)
			}
			if !strings.HasPrefix(m.status, tt.wantStatus) || m.warn != tt.wantWarn {
				t.Errorf("status %q (warn %v), want %q (warn %v)", m.status, m.warn, tt.wantStatus, tt.wantWarn)
			}
			if problems := ste.Check(m.status); len(problems) > 0 {
				t.Errorf("status %q breaks STE: %v", m.status, problems)
			}
			if opened != tt.wantOpened {
				t.Errorf("opened %q, want %q", opened, tt.wantOpened)
			}
			if tt.wantGone != "" {
				items, err := st.List(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				if slices.ContainsFunc(items, func(it core.Item) bool { return it.Key == tt.wantGone }) {
					t.Errorf("%s is still in the list", tt.wantGone)
				}
			}
		})
	}
}

func TestQuit(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		m, _ := testModel(t)
		_, cmd := m.Update(keyMsg(key))
		if cmd == nil {
			t.Fatalf("%s gave no command", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s does not quit", key)
		}
	}
}

func TestSelectMarksSeen(t *testing.T) {
	m, st := testModel(t)
	unseen := func() []string {
		items, err := st.Unseen(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, it := range items {
			keys = append(keys, it.Key)
		}
		return keys
	}
	if got := unseen(); !slices.Equal(got, []string{"gitlab:review"}) {
		t.Errorf("after start, unseen = %q, want only gitlab:review", got)
	}
	m = press(t, m, "3")
	if got := unseen(); len(got) != 0 {
		t.Errorf("after select, unseen = %q, want none", got)
	}
	if !m.fresh["gitlab:review"] {
		t.Error("a seen item must stay fresh until zing ui stops")
	}
}

func TestView(t *testing.T) {
	now := time.Now()
	evil := core.Item{
		Author:    "Mallory\x1b[2J",
		Body:      "hello there\x1b]0;pwned\x07\u202eevil\r\n\n\n\nbye",
		Container: "chat\x1b[H",
		Key:       "telegram:1",
		Priority:  core.Urgent,
		Source:    "telegram",
		Title:     "Title with\x07\nbreak",
		Updated:   now,
	}
	tests := []struct {
		name   string
		items  []core.Item
		width  int
		height int
		want   []string
	}{
		{"wide", []core.Item{evil}, 120, 30, []string{"↵ reply in Telegram", "hello there", "Title with break", "Mallory"}},
		{"narrow", []core.Item{evil}, 60, 30, []string{"hello there", "Title with break"}},
		{"tiny", []core.Item{evil}, 20, 5, nil},
		{"empty", nil, 80, 24, []string{"Nothing needs you."}},
		{"only fyi", []core.Item{{Key: "gmail:1", Priority: core.FYI, Updated: now}}, 80, 24, []string{"Nothing needs you.", "For information: 1 more"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newModel(context.Background(), nil, rules.Default(), t.TempDir(), testAgent(t, "claude"))
			m.width, m.height = tt.width, tt.height
			m = m.loaded(loadedMsg{items: tt.items})
			out := m.render()
			plain := ansi.Strip(out)
			for _, w := range tt.want {
				if !strings.Contains(plain, w) {
					t.Errorf("view has no %q:\n%s", w, plain)
				}
			}
			for _, bad := range []string{"\x1b[2J", "\x1b]0;", "\x1b[H", "\u202e", "\r"} {
				if strings.Contains(out, bad) {
					t.Errorf("view has the text %q from another person", bad)
				}
			}
			lines := strings.Split(out, "\n")
			if len(lines) != tt.height {
				t.Errorf("view has %d lines, want %d", len(lines), tt.height)
			}
			for _, l := range lines {
				if w := ansi.StringWidth(l); w > tt.width {
					t.Errorf("line is %d cells wide, more than %d: %q", w, tt.width, ansi.Strip(l))
				}
			}
		})
	}
}

func TestLongList(t *testing.T) {
	now := time.Now()
	sources := []string{"gitlab", "sentry", "telegram", "gmail"}
	var items []core.Item
	for i := range 60 {
		items = append(items, core.Item{
			Container: "team/project",
			Kind:      core.KindIssue,
			Key:       fmt.Sprintf("%s:%d", sources[i%4], i),
			Priority:  core.Priorities[i/25],
			Source:    sources[i%4],
			Title:     fmt.Sprintf("Item %02d has a long title that does not fit on one line of the list", i),
			Updated:   now.Add(-time.Duration(i) * time.Hour),
		})
	}
	tests := []struct {
		name   string
		keys   []string
		width  int
		height int
		want   string
	}{
		{"start at 80", nil, 80, 50, "Item 00"},
		{"start at 120", nil, 120, 50, "Item 00"},
		{"start at 160", nil, 160, 50, "Item 00"},
		{"short screen", nil, 80, 12, "Item 00"},
		{"end of the list", []string{"a", "G"}, 80, 24, "Item 59"},
		{"status line", []string{"j", "d"}, 120, 24, "Item 02"},
		{"filter", []string{"/", "has a long title", "enter"}, 80, 24, "Item 00"},
		{"tiny", nil, 20, 3, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := storeModel(t, items, items[3:])
			m = press(t, m, tt.keys...)
			m.width, m.height = tt.width, tt.height
			lines := strings.Split(ansi.Strip(m.render()), "\n")
			if len(lines) != tt.height {
				t.Fatalf("view has %d lines, want %d", len(lines), tt.height)
			}
			for _, l := range lines {
				if w := ansi.StringWidth(l); w > tt.width {
					t.Errorf("line is %d cells wide, more than %d: %q", w, tt.width, l)
				}
			}
			if last := lines[len(lines)-1]; tt.width >= 80 && !strings.HasSuffix(strings.TrimRight(last, " "), "q quit") {
				t.Errorf("last line %q does not end with the keys", last)
			}
			cursor := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "▌") })
			if tt.want != "" && (cursor < 0 || !strings.Contains(lines[cursor], tt.want)) {
				t.Errorf("cursor is not on %q:\n%s", tt.want, strings.Join(lines, "\n"))
			}
		})
	}
}

// The end of a snooze is news without a new event, so the user must see the item again.
func TestAnItemThatComesBackIsSeenAgain(t *testing.T) {
	ctx := context.Background()
	m, st := testModel(t)
	if err := st.Snooze(ctx, "sentry:fresh", time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := st.EndSnoozes(ctx); err != nil {
		t.Fatal(err)
	}
	if unseen, err := st.Unseen(ctx); err != nil || !slices.Contains(keysOf(unseen), "sentry:fresh") {
		t.Fatalf("unseen = %v, %v, want sentry:fresh", keysOf(unseen), err)
	}
	run(t, m, m.load())
	if unseen, err := st.Unseen(ctx); err != nil || slices.Contains(keysOf(unseen), "sentry:fresh") {
		t.Errorf("unseen = %v, %v: the cursor is on sentry:fresh", keysOf(unseen), err)
	}
}

func TestReloadKeepsSelection(t *testing.T) {
	m, st := testModel(t)
	m = press(t, m, "3")
	news := core.Item{Key: "sentry:new", Priority: core.Urgent, Source: "sentry", Title: "New error", Updated: time.Now()}
	if err := st.Upsert(context.Background(), []core.Item{news}); err != nil {
		t.Fatal(err)
	}
	m = run(t, m, m.load())
	if m.selected != "gitlab:review" || m.visible()[m.cursor].Key != "gitlab:review" {
		t.Errorf("after reload, selected %q at %d, want gitlab:review", m.selected, m.cursor)
	}
	if m.visible()[0].Key != "sentry:new" {
		t.Errorf("first item %q, want the new item sentry:new", m.visible()[0].Key)
	}
}

// testModel gives a model on a new store. Only gitlab:review and sentry:fresh are new to the user.
func testModel(t *testing.T) (model, *store.Store) {
	t.Helper()
	items := testItems(time.Now())
	return storeModel(t, items, items[1:2])
}

// storeModel gives a model on a new store with the items. The user saw only the seen items.
func storeModel(t *testing.T, items, seen []core.Item) (model, *store.Store) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Upsert(ctx, items); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkSeen(ctx, seen); err != nil {
		t.Fatal(err)
	}
	m := newModel(ctx, st, rules.Default(), t.TempDir(), testAgent(t, "claude"))
	m.open = func(context.Context, string) error {
		t.Error("the test opened a browser")
		return nil
	}
	return run(t, m, m.load()), st
}

// press sends the keys. A key name of more than one letter that is not a special key is typed letter by letter.
func press(t *testing.T, m model, keys ...string) model {
	t.Helper()
	for _, k := range keys {
		names := []string{k}
		if _, special := specialKeys[k]; !special && k != "ctrl+c" && len(k) > 1 {
			names = strings.Split(k, "")
		}
		for _, name := range names {
			next, cmd := m.Update(keyMsg(name))
			m = run(t, next.(model), cmd)
		}
	}
	return m
}

func keyMsg(name string) tea.KeyPressMsg {
	if name == "ctrl+c" {
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	if code, ok := specialKeys[name]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

// run does the commands at once, as the program would, and gives the messages to the model.
func run(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case nil, tea.QuitMsg:
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			next, more := m.Update(msg)
			m = next.(model)
			queue = append(queue, more)
		}
	}
	return m
}

func TestMatches(t *testing.T) {
	it := core.Item{
		Author:    "Leo",
		Body:      "Leo, 10:08: Some changes made to the Docs quickstart.",
		Container: "Acme Shop",
		Key:       "telegram:-1000000000777",
		Source:    "telegram",
		Title:     "Acme Shop: 34 unread",
	}
	tests := []struct {
		filter string
		want   bool
	}{
		{"", true},
		{"leo", true},
		{"acme", true},
		{"docs", true},
		{"QUICKSTART", true},
		{"invoice", false},
	}
	for _, tt := range tests {
		t.Run(tt.filter, func(t *testing.T) {
			if got := matches(it, tt.filter); got != tt.want {
				t.Errorf("matches(%q) = %v, want %v", tt.filter, got, tt.want)
			}
		})
	}
}

func testAgent(t *testing.T, command string) agent.Agent {
	t.Helper()
	ag, ok := agent.Find(command)
	if !ok {
		t.Fatalf("no agent %q", command)
	}
	return ag
}
