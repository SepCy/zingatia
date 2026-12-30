package choices

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/rules"
)

var (
	rosa  = Place{Name: "Rosa Lim", Source: "telegram"}
	mail  = Place{Name: "Rosa <rosa@example.com>", Source: "gmail"}
	shop  = Place{Name: "acme/shop", Source: "gitlab"}
	fresh = time.Now().Add(-time.Hour)
)

func example() *Choices {
	c := &Choices{Projects: []Project{{ID: 90, Name: "Shop", Places: []Place{shop, rosa}}, {ID: 91, Name: "Empty"}}}
	c.Know(rosa, "").Level = core.Urgent
	c.Join(rosa, mail)
	return c
}

func TestRules(t *testing.T) {
	chat := core.Item{Container: rosa.Name, Kind: core.KindMessage, Signals: core.Signals{ToMe: true}, Source: rosa.Source, Updated: fresh}
	group := chat
	group.Signals = core.Signals{MentionsMe: true}
	old := chat
	old.Updated = time.Now().Add(-5 * 24 * time.Hour)
	letter := core.Item{Author: mail.Name, Container: "inbox", Kind: core.KindMessage, Source: mail.Source, Updated: fresh}
	work := core.Item{Container: shop.Name, Kind: core.KindIssue, Signals: core.Signals{AssignedToMe: true}, Source: shop.Source, Updated: fresh}
	other := work
	other.Container = "acme/site"
	id := example().HumanAt(rosa).ID
	tests := []struct {
		change func(*Choices)
		item   core.Item
		name   string
		want   core.Priority
	}{
		{nil, chat, "the level of a person", core.Urgent},
		{nil, letter, "the same person in a mail", core.Urgent},
		{nil, group, "a group with the name of the person keeps the default rule", core.ForYou},
		{nil, old, "an old message", core.FYI},
		{func(c *Choices) { c.Age = AgeWeek }, old, "an old message with a longer time", core.Urgent},
		{func(c *Choices) { c.Age = AgeNever }, old, "an old message that never gets old", core.Urgent},
		{func(c *Choices) { c.Own = []Rule{{Person: id, Priority: core.FYI, What: Person}} }, chat, "an own rule wins over the person", core.FYI},
		{func(c *Choices) { c.Own = []Rule{{Person: id, Priority: core.FYI, Source: "gmail", What: Person}} }, chat, "an own rule for another tool", core.Urgent},
		{func(c *Choices) { c.Own = []Rule{{Priority: core.Urgent, Project: 90, What: Work}} }, work, "work in a project", core.Urgent},
		{func(c *Choices) { c.Own = []Rule{{Priority: core.Urgent, Project: 90, What: Work}} }, other, "work in another project", core.ForYou},
		{func(c *Choices) { c.Own = []Rule{{Priority: core.Urgent, Project: 91}} }, work, "a project without places fits nothing", core.ForYou},
		{func(c *Choices) { c.Own = []Rule{{Priority: core.Urgent, Project: 7}} }, work, "a project that is gone fits nothing", core.ForYou},
		{func(c *Choices) { c.Own = []Rule{{Priority: core.Urgent, What: Error}} }, work, "a rule for errors", core.ForYou},
		{func(c *Choices) { c.Priorities = map[string]core.Priority{"assigned to me": core.FYI} }, work, "a changed default rule", core.FYI},
	}
	for _, tt := range tests {
		c := example()
		if tt.change != nil {
			tt.change(c)
		}
		if got := c.Rules(rules.Default()).Prioritize(tt.item); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
}

// The default rules stay as they are, and a rules file of the user keeps its own priorities.
func TestRulesOfAFile(t *testing.T) {
	set, err := rules.Parse("rules.yaml", []byte("- name: assigned to me\n  when: {assigned_to_me: true, updated_within: 1h}\n  priority: urgent\n"))
	if err != nil {
		t.Fatal(err)
	}
	c := Choices{Age: AgeNever, Priorities: map[string]core.Priority{"assigned to me": core.FYI}}
	if got := c.Rules(set).Rules[0]; got.Priority != core.Urgent || got.Within != time.Hour {
		t.Errorf("the rule of the file changed: %+v", got)
	}
	c.Rules(rules.Default())
	if got := rules.Default().Rules[2]; got.Priority != core.ForYou || got.Within != defaultAge {
		t.Errorf("the default rule changed: %+v", got)
	}
}

func TestJoinAndSplit(t *testing.T) {
	c := &Choices{}
	c.Know(mail, "").Client = true
	from := c.HumanAt(mail).ID
	c.Own = []Rule{{Person: from, What: Person}}
	c.Know(rosa, "").Level = core.ForYou
	c.Join(rosa, mail)
	h := c.HumanAt(mail)
	if len(c.People) != 1 || h.Name != rosa.Name || !h.Client || h.Level != core.ForYou || c.Own[0].Person != h.ID {
		t.Fatalf("after Join: %+v", c)
	}
	c.Join(rosa, mail)
	if len(h.Places) != 2 {
		t.Errorf("a second Join added a place: %+v", h.Places)
	}
	c.Split(mail)
	if len(c.People) != 2 || c.HumanAt(mail).ID == c.HumanAt(rosa).ID || c.HumanAt(mail).Level != core.ForYou {
		t.Errorf("after Split: %+v", c.People)
	}
}

func TestPut(t *testing.T) {
	c := example()
	c.Put(shop, 91)
	if got := c.ProjectAt(shop); got != 91 {
		t.Errorf("project = %d, want 91", got)
	}
	c.Put(shop, 0)
	if got := c.ProjectAt(shop); got != 0 {
		t.Errorf("project = %d, want 0", got)
	}
}

func TestMove(t *testing.T) {
	c := example()
	one := core.Item{Container: shop.Name, Key: "gitlab:1", Source: shop.Source}
	two := core.Item{Container: shop.Name, Key: "gitlab:2", Source: shop.Source}
	reminder := core.Item{Key: "reminder:1", Source: core.SourceReminder}
	want := func(step string, first, second, third int64) {
		t.Helper()
		if a, b, r := c.ProjectOf(one), c.ProjectOf(two), c.ProjectOf(reminder); a != first || b != second || r != third {
			t.Errorf("%s: projects = %d, %d, %d, want %d, %d, %d", step, a, b, r, first, second, third)
		}
	}
	want("start", 90, 90, 0)
	c.Move(one, 91, true)
	want("only one", 91, 90, 0)
	c.Move(two, 0, true)
	want("one without a project", 91, 0, 0)
	c.Move(one, 90, true)
	want("the project of its place", 90, 0, 0)
	if len(c.Items) != 1 {
		t.Errorf("exceptions = %v", c.Items)
	}
	c.Move(one, 91, false)
	want("all, but not the other exception", 91, 0, 0)
	c.Move(two, 90, false)
	want("all, without its own exception", 90, 90, 0)
	c.Move(reminder, 91, false)
	want("a reminder has no place", 90, 90, 91)
	if got := c.ProjectAt(Place{Source: core.SourceReminder}); got != 0 {
		t.Errorf("all reminders are in the project %d", got)
	}
	c.DropProject(91)
	want("a project that is gone", 90, 90, 0)
	if len(c.Items) != 0 {
		t.Errorf("exceptions = %v", c.Items)
	}
}

func TestSuggest(t *testing.T) {
	got := Suggest([]Place{shop, {Name: "acme/shop-mobile", Source: "gitlab"}, {Name: "shop", Source: "sentry"}, {Name: "acme/site", Source: "github"}, {Name: "shop", Source: "slack"}, {Source: "github"}}, nil)
	if len(got) != 1 || got[0].Name != "Shop" || len(got[0].Places) != 3 {
		t.Errorf("Suggest = %+v", got)
	}
}

// A company has one product with its own name, and a second company has two products.
func TestSuggestByOwner(t *testing.T) {
	var places []Place
	owners := map[Place]string{}
	for _, name := range []string{"bakery/bakery", "bakery/hours", "bakery/forks/ana-3", "studio-one/till", "studio-one/site.dev", "racer/racer"} {
		places = append(places, Place{Name: name, Source: "gitlab"})
	}
	for name, owner := range map[string]string{"front_app": "bakery", "front_jobs": "Bakery", "oven": "bakery", "till_api": "studio", "till_web": "studio", "racer": "studio"} {
		p := Place{Name: name, Source: "sentry"}
		places, owners[p] = append(places, p), owner
	}
	got := map[string]int{}
	for _, p := range Suggest(places, owners) {
		got[p.Name] = len(p.Places)
	}
	if want := map[string]int{"Bakery": 6, "Racer": 2, "Till": 3}; !maps.Equal(got, want) {
		t.Errorf("groups = %v, want %v", got, want)
	}
}

func TestOwner(t *testing.T) {
	tests := []struct{ name, source, url, want string }{
		{"acme/shop", "github", "https://github.com/acme/shop/issues/1", "acme"},
		{"shop", "sentry", "https://acme.sentry.io/issues/1/", "acme"},
		{"shop", "sentry", "https://sentry.io/organizations/acme/issues/1/", "acme"},
		{"shop", "sentry", "https://errors.example/organizations/acme/issues/1/", "acme"},
		{"shop", "sentry", "https://errors.example/issues/1/", ""},
		{"shop", "sentry", "https://acme.sentry.io.example/issues/1/", ""},
		{"shop", "sentry", "", ""},
	}
	for _, tt := range tests {
		if got := Owner(core.Item{Container: tt.name, Source: tt.source, URL: tt.url}); got != tt.want {
			t.Errorf("Owner(%s, %s) = %q, want %q", tt.name, tt.url, got, tt.want)
		}
	}
}

func TestColorsOfProjects(t *testing.T) {
	c := Choices{}
	for range Colors {
		c.AddProject("x", nil)
	}
	c.Projects = slices.Delete(c.Projects, 2, 3)
	if p := c.AddProject("new", nil); p.Color != 2 || p.ID == 0 {
		t.Errorf("a free colour is not used: %+v", p)
	}
	if p := c.AddProject("one more", nil); p.Color != 0 {
		t.Errorf("with all colours in use: %+v", p)
	}
}
