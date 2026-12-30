package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/rules"
	"github.com/sepcy/zingatia/internal/ste"
)

var (
	rosa     = choices.Place{Name: "Rosa Lim", Source: "telegram"}
	rosaMail = choices.Place{Name: "Rosa <rosa@example.com>", Source: "gmail"}
)

// The rules compare the age of an item with the clock of the system.
func work(t *testing.T) *App {
	now := time.Now()
	a, _ := newApp(t,
		core.Item{Author: "Rosa Lim", Container: rosa.Name, Key: "telegram:1", Kind: core.KindMessage, Priority: core.ForYou, Signals: core.Signals{ToMe: true}, Source: "telegram", Title: "Rosa Lim: Hi", Updated: now},
		core.Item{Author: rosaMail.Name, Container: "inbox", Key: "gmail:1", Kind: core.KindMessage, Priority: core.ForYou, Signals: core.Signals{ToMe: true}, Source: "gmail", Title: "Invoice", Updated: now.Add(-time.Hour)},
		core.Item{Author: "shop@example.com", Container: "inbox", Key: "gmail:2", Kind: core.KindMessage, Priority: core.FYI, Signals: core.Signals{Bulk: true, ToMe: true}, Source: "gmail", Title: "Sale", Updated: now},
		core.Item{Container: "acme/shop", Key: "gitlab:1", Kind: core.KindIssue, Priority: core.ForYou, Signals: core.Signals{AssignedToMe: true}, Source: "gitlab", Title: "Fix it", Updated: now},
		core.Item{Container: "acme/shop-mobile", Key: "gitlab:2", Kind: core.KindIssue, Priority: core.FYI, Source: "gitlab", Title: "Old", Updated: now},
	)
	return a
}

func TestPeople(t *testing.T) {
	ctx, a := context.Background(), work(t)
	s := settings(t, a)
	if len(s.People) != 2 || s.People[0].Name != "Rosa Lim" || s.People[0].Level != "for_you" || s.People[0].Waits != 1 {
		t.Fatalf("people = %+v", s.People)
	}
	must(t, a.Person(ctx, rosa, core.Urgent))
	must(t, a.Join(ctx, rosa, rosaMail))
	must(t, a.Client(ctx, rosaMail, true))
	s = settings(t, a)
	if len(s.People) != 1 || !s.People[0].Client || s.People[0].Waits != 2 || len(s.People[0].Spots) != 2 {
		t.Fatalf("after Join: %+v", s.People)
	}
	if got := lanes(t, a); got != "gitlab:1 for_you, gitlab:2 fyi, gmail:1 urgent, gmail:2 fyi, telegram:1 urgent" {
		t.Errorf("items = %s", got)
	}
	state, err := a.State(ctx)
	must(t, err)
	for _, it := range state.Items {
		if it.Key == "gmail:1" && (it.Person != "Rosa Lim" || it.Task != "Answer Rosa Lim" || !it.Client || it.Place == nil) {
			t.Errorf("mail = %+v", it)
		}
	}
	must(t, a.Split(ctx, rosaMail))
	if s = settings(t, a); len(s.People) != 2 {
		t.Errorf("after Split: %+v", s.People)
	}
	if a.Person(ctx, rosa, "loud") == nil || a.Person(ctx, choices.Place{}, core.Urgent) == nil {
		t.Error("a wrong level or an empty place gives no error")
	}
}

func TestOwnRules(t *testing.T) {
	ctx, a := context.Background(), work(t)
	must(t, a.SuggestProjects(ctx))
	s := settings(t, a)
	if len(s.Projects) != 1 || s.Projects[0].Name != "Shop" || s.Suggested != "" {
		t.Fatalf("projects = %+v, %q", s.Projects, s.Suggested)
	}
	r := choices.Rule{Priority: core.Urgent, Project: s.Projects[0].ID, Source: "gitlab", What: choices.Work}
	try, err := a.TryRule(ctx, r)
	if err != nil || try.Text != "When I get work in GitLab for Shop, tell me at once." || try.Fits != "It fits 1 item now: Fix it." {
		t.Errorf("TryRule = %+v, %v", try, err)
	}
	if got := lanes(t, a); !strings.HasPrefix(got, "gitlab:1 for_you") {
		t.Errorf("TryRule changed the items: %s", got)
	}
	must(t, a.SaveRule(ctx, r))
	if got := lanes(t, a); !strings.HasPrefix(got, "gitlab:1 urgent") {
		t.Errorf("items = %s", got)
	}
	saved := settings(t, a).Own[0].Rule
	saved.Priority = core.FYI
	must(t, a.SaveRule(ctx, saved))
	if s = settings(t, a); len(s.Own) != 1 || s.Own[0].Rule != saved {
		t.Errorf("after a change: %+v", s.Own)
	}
	must(t, a.UndoChoice(ctx))
	if got := lanes(t, a); !strings.HasPrefix(got, "gitlab:1 urgent") {
		t.Errorf("after undo: %s", got)
	}
	must(t, a.DropProject(ctx, r.Project))
	if s = settings(t, a); len(s.Own) != 0 || s.Suggested != "Shop" {
		t.Errorf("after DropProject: %+v, %q", s.Own, s.Suggested)
	}
	for _, bad := range []choices.Rule{{Priority: "loud"}, {Priority: core.Urgent, What: "title"}, {Priority: core.Urgent, What: choices.Person}, {Priority: core.Urgent, Project: 99}} {
		if a.SaveRule(ctx, bad) == nil {
			t.Errorf("SaveRule(%+v) gives no error", bad)
		}
	}
}

func TestWorkAndAge(t *testing.T) {
	ctx, a := context.Background(), work(t)
	s := settings(t, a)
	if len(s.Work) != len(rules.Default().Rules) {
		t.Fatalf("work = %+v", s.Work)
	}
	for _, l := range s.Work {
		if l.Text == "" {
			t.Errorf("the page has no text for the default rule %q", l.ID)
		}
	}
	must(t, a.Work(ctx, "assigned to me", core.Urgent))
	must(t, a.Age(ctx, choices.AgeWeek))
	if s = settings(t, a); s.Work[2].Level != "urgent" || s.Age != choices.AgeWeek {
		t.Errorf("work = %+v, age %q", s.Work, s.Age)
	}
	must(t, a.Tool(ctx, "gitlab", false))
	if s = settings(t, a); s.Tools[0].On || strings.Contains(lanes(t, a), "gitlab") {
		t.Errorf("tools = %+v, items %s", s.Tools, lanes(t, a))
	}
	file, err := rules.Parse("/home/ana/rules.yaml", []byte("- name: all\n  priority: fyi\n"))
	must(t, err)
	a.options.Rules = func() (rules.Set, error) { return file, nil }
	if s = settings(t, a); s.RulesFile != "/home/ana/rules.yaml" || s.Work[0].Name != "all" {
		t.Errorf("with a rules file: %+v", s)
	}
	if a.Work(ctx, "all", core.Urgent) == nil {
		t.Error("Work changes a rule of the file")
	}
}

func TestBreaks(t *testing.T) {
	ctx, a := context.Background(), work(t)
	must(t, a.Break(ctx, "push", false))
	must(t, a.DigestAt(ctx, "09:00", true))
	must(t, a.DigestAt(ctx, "12:00", false))
	s := settings(t, a)
	if s.Breaks[2].On || !s.Breaks[1].On || !slices.Equal(s.Digest, []string{"09:00", "17:00"}) {
		t.Errorf("breaks = %+v, digest %v", s.Breaks, s.Digest)
	}
	must(t, a.Break(ctx, "digest", false))
	if s = settings(t, a); len(s.Digest) != 0 || s.Breaks[4].On {
		t.Errorf("digest = %v", s.Digest)
	}
	if a.Break(ctx, "lunch", true) == nil || a.DigestAt(ctx, "9 o'clock", true) == nil {
		t.Error("a wrong break or time gives no error")
	}
}

// The page expects lists, and the texts of Go must be as simple as the texts of the page.
func TestSettingsForThePage(t *testing.T) {
	a, _ := newApp(t)
	data, err := json.Marshal(settings(t, a))
	must(t, err)
	if strings.Contains(string(data), "null") {
		t.Errorf("the settings have null: %s", data)
	}
	var texts []string
	for _, w := range workRules {
		texts = append(texts, w.name+".", w.text+".")
	}
	for _, m := range []map[string]string{toolTexts, whatNames} {
		for _, text := range m {
			texts = append(texts, text+".")
		}
	}
	for _, text := range texts {
		for _, p := range ste.Check(text) {
			t.Errorf("%q: %v", text, p)
		}
	}
}

func lanes(t *testing.T, a *App) string {
	t.Helper()
	s, err := a.State(context.Background())
	must(t, err)
	var out []string
	for _, it := range s.Items {
		out = append(out, it.Key+" "+it.Lane)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func settings(t *testing.T, a *App) Settings {
	t.Helper()
	s, err := a.Settings(context.Background())
	must(t, err)
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestAtLogin(t *testing.T) {
	a, _ := newApp(t)
	if settings(t, a).AtLogin {
		t.Error("the app starts at login before the user says yes")
	}
	must(t, a.AtLogin(context.Background(), true))
	if !settings(t, a).AtLogin {
		t.Error("the choice is lost")
	}
}

func TestAutomaticMail(t *testing.T) {
	ctx := context.Background()
	mail := core.Item{Author: "Shop <no-reply@shop.example>", Container: "inbox", Key: "gmail:1", Kind: core.KindMessage, Signals: core.Signals{ToMe: true}, Source: "gmail", Title: "Your receipt", Updated: time.Now()}
	mail.Priority = rules.Default().Prioritize(mail)
	a, _ := newApp(t, mail)
	show := func() Item {
		t.Helper()
		s, err := a.State(ctx)
		must(t, err)
		return s.Items[0]
	}
	it := show()
	if it.Lane != "fyi" || it.Task != "Your receipt" || it.Person != "Shop" || !it.Mail || it.Place == nil {
		t.Fatalf("item = %+v", it)
	}
	if people := settings(t, a).People; len(people) != 0 {
		t.Errorf("a program is in the list of people: %+v", people)
	}
	must(t, a.Person(ctx, *it.Place, core.ForYou))
	if got := show().Lane; got != "for_you" {
		t.Errorf("after always show: %s", got)
	}
	must(t, a.UndoChoice(ctx))
	if got := show().Lane; got != "fyi" {
		t.Errorf("after undo: %s", got)
	}
}
