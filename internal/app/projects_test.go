package app

import (
	"context"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/core"
)

func TestProjectOfATask(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	must(t, a.AddProject(ctx, "Shop"))
	must(t, a.AddProject(ctx, "Api"))
	s, err := a.Settings(ctx)
	must(t, err)
	shop, api := s.Projects[0], s.Projects[1]
	if shop.Color == api.Color {
		t.Errorf("two projects have the colour %d", shop.Color)
	}
	add := func(n NewTask) {
		t.Helper()
		_, err := a.AddTask(ctx, n)
		must(t, err)
	}
	project := func(title string) int64 {
		t.Helper()
		return find(calendar(t, a), title).Project
	}
	must(t, a.SetGoals(ctx, []Goal{{Name: "Export", Project: shop.ID}, {Name: "Read"}}, nil))
	add(NewTask{Minutes: 60, Project: api.ID, Start: "free", Title: "Own"})
	add(NewTask{Goal: 1, Minutes: 60, Project: api.ID, Start: "free", Title: "Goal"})
	add(NewTask{Goal: 2, Minutes: 60, Project: api.ID, Start: "free", Title: "Free goal"})
	if own, goal, free := project("Own"), project("Goal"), project("Free goal"); own != api.ID || goal != shop.ID || free != api.ID {
		t.Errorf("projects = %d, %d, %d", own, goal, free)
	}
	// A task cannot be in one project and work for the goal of a different one.
	id := find(calendar(t, a), "Goal").ID
	must(t, a.TaskProject(ctx, id, api.ID))
	if b := find(calendar(t, a), "Goal"); b.Project != api.ID || b.Goal != 0 {
		t.Errorf("after TaskProject: %+v", b)
	}
	must(t, a.UndoPlan(ctx))
	if b := find(calendar(t, a), "Goal"); b.Project != shop.ID || b.Goal != 1 {
		t.Errorf("after UndoPlan: %+v", b)
	}
	must(t, a.LinkTask(ctx, find(calendar(t, a), "Own").ID, 1))
	if got := project("Own"); got != shop.ID {
		t.Errorf("after LinkTask: %d", got)
	}
	if err := a.TaskProject(ctx, id, 99); err == nil {
		t.Error("an unknown project gives no error")
	}
	if _, err := a.AddTask(ctx, NewTask{Minutes: 60, Project: 99, Title: "x"}); err == nil {
		t.Error("a new task with an unknown project gives no error")
	}
}

func TestADoneItemKeepsItsProject(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	must(t, a.AddProject(ctx, "Shop"))
	s, err := a.Settings(ctx)
	must(t, err)
	must(t, a.Put(ctx, choices.Place{Name: "Ana", Source: "slack"}, s.Projects[0].ID))
	_, err = a.PlanItem(ctx, "slack:1", "", 0)
	must(t, err)
	_, err = a.Done(ctx, "slack:1")
	must(t, err)
	if b := find(calendar(t, a), "Answer Ana"); !b.Done || b.Project != s.Projects[0].ID {
		t.Errorf("block = %+v", b)
	}
}

func TestMoveItem(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2027, 1, 11, 10, 0, 0, 0, time.Local)
	item := func(key, source, container, author string, kind core.Kind) core.Item {
		return core.Item{Author: author, Container: container, Key: key, Kind: kind, Priority: core.ForYou, Source: source, Title: key, Updated: at}
	}
	a, _ := newApp(t, item("gitlab:1", "gitlab", "acme/shop", "", core.KindIssue), item("gitlab:2", "gitlab", "acme/shop", "", core.KindIssue),
		item("gmail:1", "gmail", "inbox", "Ana <ana@acme.example>", core.KindMessage), item("reminder:1", core.SourceReminder, "", "", core.KindReminder),
		item("slack:1", "slack", "team", "", core.KindMessage))
	a.now = func() time.Time { return at }
	must(t, a.AddProject(ctx, "Shop"))
	must(t, a.AddProject(ctx, "Api"))
	set, err := a.Settings(ctx)
	must(t, err)
	shop, api := set.Projects[0].ID, set.Projects[1].ID
	shown := func(key string) Item {
		t.Helper()
		s, err := a.State(ctx)
		must(t, err)
		for _, it := range s.Items {
			if it.Key == key {
				return it
			}
		}
		t.Fatalf("no item %s", key)
		return Item{}
	}
	for key, want := range map[string]string{"gitlab:1": "acme/shop", "gmail:1": "Ana <ana@acme.example>", "reminder:1": "", "slack:1": ""} {
		if got := shown(key).Whole; got != want {
			t.Errorf("%s: Whole = %q, want %q", key, got, want)
		}
	}
	must(t, a.MoveItem(ctx, "gitlab:1", shop, false))
	must(t, a.MoveItem(ctx, "gitlab:2", api, true))
	must(t, a.MoveItem(ctx, "reminder:1", api, false))
	must(t, a.MoveItem(ctx, "slack:1", shop, false))
	if one, two := shown("gitlab:1"), shown("gitlab:2"); one.Project != shop || one.Alone || two.Project != api || !two.Alone {
		t.Errorf("projects = %d %t, %d %t", one.Project, one.Alone, two.Project, two.Alone)
	}
	if r, s := shown("reminder:1"), shown("slack:1"); r.Project != api || s.Project != shop || s.Alone {
		t.Errorf("reminder = %d, chat = %d %t", r.Project, s.Project, s.Alone)
	}
	must(t, a.UndoChoice(ctx))
	if got := shown("slack:1").Project; got != 0 {
		t.Errorf("after the undo, the chat has the project %d", got)
	}
	_, err = a.PlanItem(ctx, "gitlab:2", "", 0)
	must(t, err)
	_, err = a.Done(ctx, "gitlab:2")
	must(t, err)
	if b := find(calendar(t, a), "gitlab:2"); !b.Done || b.Project != api {
		t.Errorf("a finished item: %+v", b)
	}
	must(t, a.DropProject(ctx, api))
	if got := shown("reminder:1"); got.Project != 0 || got.Alone {
		t.Errorf("without its project: %d %t", got.Project, got.Alone)
	}
	if a.MoveItem(ctx, "gitlab:1", api, true) == nil || a.MoveItem(ctx, "gitlab:9", shop, true) == nil {
		t.Error("an unknown project or item gives no error")
	}
}

// With some projects, the window still offers the groups that are left.
func TestSuggestTheOtherProjects(t *testing.T) {
	ctx := context.Background()
	item := func(key, source, container, url string) core.Item {
		return core.Item{Container: container, Key: key, Kind: core.KindIssue, Priority: core.ForYou, Source: source, Title: key, URL: url}
	}
	a, _ := newApp(t, item("1", "gitlab", "bakery/bakery", ""), item("2", "sentry", "front_app", "https://bakery.sentry.io/issues/1/"),
		item("3", "gitlab", "acme/shop", ""), item("4", "gitlab", "acme/shop-web", ""))
	must(t, a.AddProject(ctx, "shop"))
	s, err := a.Settings(ctx)
	must(t, err)
	if s.Suggested != "Bakery, Shop" {
		t.Errorf("Suggested = %q", s.Suggested)
	}
	must(t, a.SuggestProjects(ctx))
	s, err = a.Settings(ctx)
	must(t, err)
	if len(s.Projects) != 2 || s.Projects[0].Name != "shop" || s.Projects[1].Name != "Bakery" || s.Suggested != "" {
		t.Errorf("projects = %+v, suggested %q", s.Projects, s.Suggested)
	}
	for _, p := range s.Places {
		if p.Project == 0 {
			t.Errorf("%s has no project", p.Name)
		}
	}
}
