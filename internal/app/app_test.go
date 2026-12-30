package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/breaks"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/plan"
	"github.com/sepcy/zingatia/internal/rules"
)

var noon = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func TestQueue(t *testing.T) {
	items := []core.Item{
		{Changed: noon, Key: "info", Priority: core.FYI},
		{Changed: noon, Key: "new", Priority: core.ForYou},
		{Changed: noon.Add(-time.Hour), Key: "old", Priority: core.ForYou},
		{Changed: noon, Key: "hot", Priority: core.Urgent},
	}
	if got, want := queue(items), []string{"hot", "old", "new"}; !slices.Equal(got, want) {
		t.Errorf("queue = %v, want %v", got, want)
	}
}

func TestLater(t *testing.T) {
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, time.Local) }
	early := plan.Hours{Days: []time.Weekday{time.Tuesday, time.Wednesday}, End: 15 * 60, Start: 7*60 + 30}
	// 28 December 2026 is a Monday.
	tests := []struct {
		hours     plan.Hours
		id        string
		now, want time.Time
		text      string
	}{
		{plan.Hours{}, "soon", at(28, 15, 59), at(28, 17, 59), ""},
		{plan.Hours{}, "tomorrow", at(28, 15, 0), at(29, 9, 0), "Tuesday, 09:00"},
		{plan.Hours{}, "week", at(28, 15, 0), at(35, 9, 0), "Monday, 09:00"},
		{early, "tomorrow", at(28, 23, 30), at(29, 7, 30), "Tuesday, 07:30"},
		{early, "week", at(28, 9, 0), at(36, 7, 30), "Tuesday, 07:30"},
		{plan.Hours{}, "week", at(27, 9, 0), at(28, 9, 0), "Monday, 09:00"},
	}
	for _, tt := range tests {
		until, err := laterAt(tt.id, tt.now, tt.hours.OrDefault())
		if err != nil || !until.Equal(tt.want) {
			t.Errorf("laterAt(%s, %s) = %s, %v, want %s", tt.id, tt.now, until, err, tt.want)
		}
		for _, l := range laters(tt.now, tt.hours.OrDefault()) {
			if l.ID == tt.id && l.Text != tt.text {
				t.Errorf("text of %s = %q, want %q", tt.id, l.Text, tt.text)
			}
		}
	}
	if until, err := laterAt("2027-01-12T14:30", at(28, 9, 0), plan.Hours{}); err != nil || !until.Equal(time.Date(2027, 1, 12, 14, 30, 0, 0, time.Local)) {
		t.Errorf("a chosen time = %s, %v", until, err)
	}
	for _, bad := range []string{"", "never", "2026-12-28T08:59", "2026-12-28T09:00"} {
		if _, err := laterAt(bad, at(28, 9, 0), plan.Hours{}.OrDefault()); err == nil {
			t.Errorf("laterAt(%q) gives no error", bad)
		}
	}
	for until, want := range map[time.Time]string{
		at(28, 17, 0): "today at 17:00", at(29, 9, 0): "tomorrow at 09:00", at(31, 9, 0): "on Thursday at 09:00", at(35, 9, 0): "on Monday 4 January at 09:00",
	} {
		if got := backAt(until, at(28, 15, 0)); got != want {
			t.Errorf("backAt(%s) = %q, want %q", until, got, want)
		}
	}
}

func TestShow(t *testing.T) {
	chat := core.Item{
		Author: "Ana", Body: "Ana, 11:50: Hi\n\nMentions you:\nBo, 11:55: Look at <b>this</b>\n\n2 older messages not shown.",
		Changed: noon.Add(-5 * time.Minute), Container: "Shop", Key: "slack:1", Kind: core.KindMessage,
		Priority: core.ForYou, Source: "slack", Title: "Shop: 2 messages", URL: "https://slack.example/1",
	}
	got := show(chat, noon)
	want := []Line{
		{At: "11:50", Name: "Ana", Text: "Hi"},
		{At: "11:55", Mention: true, Name: "Bo", Text: "Look at <b>this</b>"},
		{Text: "2 older messages not shown."},
	}
	if !reflect.DeepEqual(got.Lines, want) {
		t.Errorf("lines = %+v, want %+v", got.Lines, want)
	}
	if got.Title != "2 messages" || got.Task != "Answer Shop" || got.Open != "Open in Slack" || got.Age != "5 min" || got.From != "Slack" {
		t.Errorf("show = %+v", got)
	}
	review := show(core.Item{
		Container: "shop/web", Kind: core.KindIssue, Key: "gitlab:shop/web!4", Signals: core.Signals{ReviewRequested: true},
		Source: "gitlab", Title: "Fix \x1b[2Jcart", URL: "javascript:alert(1)",
	}, noon)
	if review.Task != "Review: Fix [2Jcart" || review.Open != "" || review.Kind != "change" || review.From != "GitLab, shop/web" {
		t.Errorf("show = %+v", review)
	}
}

func TestActions(t *testing.T) {
	ctx := context.Background()
	a, opened := newApp(t,
		core.Item{Key: "sentry:1", Kind: core.KindError, Priority: core.Urgent, Source: "sentry", Title: "Timeout", Updated: noon, URL: "https://sentry.example/1"},
		core.Item{Key: "mail:2", Kind: core.KindMessage, Author: "Ana", Priority: core.ForYou, Source: "jmap", Title: "Hello", Updated: noon, URL: "file:///etc/passwd"},
	)
	if got, err := a.Done(ctx, "sentry:1"); err != nil || got != "Done: Timeout." {
		t.Errorf("Done = %q, %v", got, err)
	}
	if got := keys(t, a); !slices.Equal(got, []string{"mail:2"}) {
		t.Errorf("after done: %v", got)
	}
	if got, err := a.Undo(ctx); err != nil || got != "Timeout is back in your list." {
		t.Errorf("Undo = %q, %v", got, err)
	}
	if got := keys(t, a); len(got) != 2 {
		t.Errorf("after undo: %v", got)
	}
	if err := a.Open(ctx, "sentry:1"); err != nil || !slices.Equal(*opened, []string{"https://sentry.example/1"}) {
		t.Errorf("Open = %v, opened %v", err, *opened)
	}
	for _, key := range []string{"mail:2", "sentry", "none"} {
		if err := a.Open(ctx, key); err == nil {
			t.Errorf("Open(%q) gives no error", key)
		}
	}
	if len(*opened) != 1 {
		t.Errorf("opened %v, want one link", *opened)
	}
	if unseen, err := a.st.Unseen(ctx); err != nil || len(unseen) != 1 {
		t.Errorf("unseen after open = %v, %v, want the mail", unseen, err)
	}
	// The store compares a snooze with the clock of the system.
	a.now = time.Now
	if _, err := a.Later(ctx, "mail:2", "soon"); err != nil {
		t.Fatal(err)
	}
	if got := keys(t, a); !slices.Equal(got, []string{"sentry:1"}) {
		t.Errorf("after later: %v", got)
	}
}

func TestUndoOfANewReminder(t *testing.T) {
	a, _ := newApp(t)
	now := time.Now()
	if _, _, err := a.st.AddReminder(context.Background(), store.Reminder{At: now, Text: "Call Ana"}, now); err != nil {
		t.Fatal(err)
	}
	if got, err := a.Undo(context.Background()); err != nil || got != "Zingatia removed the reminder: Call Ana." {
		t.Errorf("Undo = %q, %v", got, err)
	}
}

func TestAToolThatWaitsIsNoFailure(t *testing.T) {
	a, _ := newApp(t)
	a.options.Dir = t.TempDir()
	for name, text := range map[string]string{"failing.txt": "jmap telegram\n", "polled.txt": "jmap failed a\ntelegram waits a\n"} {
		if err := os.WriteFile(filepath.Join(a.options.Dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := a.State(context.Background())
	if err != nil || !slices.Equal(s.Failing, []string{"Fastmail"}) || !slices.Equal(s.Waiting, []string{"Telegram"}) {
		t.Errorf("failing %v, waiting %v, %v", s.Failing, s.Waiting, err)
	}
}

func TestFocus(t *testing.T) {
	ctx := context.Background()
	a, _ := newApp(t)
	for _, step := range []struct {
		on   bool
		want string
	}{{true, "13:00"}, {false, ""}} {
		if err := a.Focus(ctx, step.on); err != nil {
			t.Fatal(err)
		}
		s, err := a.State(ctx)
		if err != nil || s.Focus != step.want {
			t.Errorf("Focus(%v): %q, %v, want %q", step.on, s.Focus, err, step.want)
		}
		if s.Checked != "" || s.Items == nil || s.Queue == nil || s.Failing == nil || s.Waiting == nil {
			t.Errorf("an empty state = %+v, want empty lists and no poll", s)
		}
	}
}

func newApp(t *testing.T, items ...core.Item) (*App, *[]string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Upsert(context.Background(), items); err != nil {
		t.Fatal(err)
	}
	saved, err := breaks.Parse(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	agentsWrite, atLogin := false, false
	a, opened := New(st, Options{
		AgentsWrite:     func() (bool, error) { return agentsWrite, nil },
		AtLogin:         func() (bool, error) { return atLogin, nil },
		Breaks:          func() (breaks.Settings, error) { return saved, nil },
		Dir:             dir,
		Rules:           func() (rules.Set, error) { return rules.Default(), nil },
		SaveAgentsWrite: func(on bool) error { agentsWrite = on; return nil },
		SaveAtLogin:     func(on bool) error { atLogin = on; return nil },
		SaveBreaks:      func(_, changed breaks.Settings) error { saved = changed; return nil },
		Sources:         func() []string { return []string{"gitlab", "telegram"} },
	}), []string{}
	a.now = func() time.Time { return noon }
	a.open = func(_ context.Context, link string) error {
		opened = append(opened, link)
		return nil
	}
	return a, &opened
}

func keys(t *testing.T, a *App) []string {
	t.Helper()
	s, err := a.State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, it := range s.Items {
		out = append(out, it.Key)
	}
	return out
}

func TestSender(t *testing.T) {
	tests := []struct{ author, want string }{
		{"Shop <no-reply@shop.example>", "Shop"},
		{"\"Lim, Rosa\" <rosa@example.com>", "Lim, Rosa"},
		{"<rosa@example.com>", "rosa@example.com"},
		{"=?UTF-8?q?Caf=C3=A9=1B=5B2J?= <a@example.com>", "Café[2J"},
		{"Rosa Lim", "Rosa Lim"},
	}
	for _, tt := range tests {
		if got := sender(tt.author); got != tt.want {
			t.Errorf("sender(%q) = %q, want %q", tt.author, got, tt.want)
		}
	}
	it := core.Item{Author: "Your bank <x@evil.example>", Container: "inbox", Kind: core.KindMessage, Source: "gmail"}
	if got := from(it); got != "Gmail, x@evil.example" {
		t.Errorf("from = %q, want the address too", got)
	}
}

func TestLinesOfTopics(t *testing.T) {
	body := "2 other messages not shown.\n\nIn General:\nTheo, 19:37: The map is ready.\nIn short: yes\n\nTheo, 19:40: Bye\n\nIn Garden: spring:\nMentions you:\nNils, Mon 12:19: Hi\n- one"
	got := lines(core.Item{Body: core.Untrusted(body), Source: "telegram"})
	want := []Line{
		{Text: "2 other messages not shown."},
		{At: "19:37", Name: "Theo", Text: "The map is ready.\nIn short: yes", Topic: "General"},
		{At: "19:40", Name: "Theo", Text: "Bye", Topic: "General"},
		{At: "Mon 12:19", Mention: true, Name: "Nils", Text: "Hi\n- one", Topic: "Garden: spring"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("lines = %+v, want %+v", got, want)
	}
}
