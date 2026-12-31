package app

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/share"
)

func TestAnAgentAddsAProject(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	agent := choicesOf(t, a)
	got, err := agent.AddProject(ctx, " Bakery\n\u202e ")
	if err != nil || got.ID != 1 || got.Name != "Bakery" {
		t.Errorf("AddProject = %+v, %v", got, err)
	}
	for name, bad := range map[string]string{"no name": " \n", "a long name": strings.Repeat("a", 61), "the same name": "bakery"} {
		sameChoices(t, a, name, "name", func() error { _, err := agent.AddProject(ctx, bad); return err })
	}
	if got, err := agent.Projects(ctx); err != nil || len(got) != 1 || got[0].ID != 1 || got[0].Name != "Bakery" {
		t.Errorf("Projects = %+v, %v", got, err)
	}
}

func TestAnAgentMovesAnItem(t *testing.T) {
	ctx, a := context.Background(), projectApp(t)
	agent := choicesOf(t, a, "slack")
	shop, api, none := TaskRef{1, "Shop"}, TaskRef{2, "Api"}, TaskRef{}
	for _, tt := range []struct {
		name, key string
		to        TaskRef
		whole     bool
		want      string
		projects  [3]int64
	}{
		{"one item", "gitlab:1", shop, false, "put “gitlab:1” in the project “Shop”. It had no project before.", [3]int64{1, 0, 0}},
		{"its repository", "gitlab:2", api, true, "put all items of “acme/shop” in the project “Api”. They had no project before.", [3]int64{1, 2, 0}},
		{"an item with its own project", "gitlab:1", shop, true,
			"put all items of “acme/shop” in the project “Shop”. They were in the project “Api”. This item was alone in the project “Shop”.", [3]int64{1, 1, 0}},
		{"a full chat", "slack:1", api, true, "put all items of “team” in the project “Api”. They had no project before.", [3]int64{1, 1, 2}},
		{"out of its project", "gitlab:2", none, false, "took “gitlab:2” out of its project. It was in the project “Shop”.", [3]int64{1, 0, 2}},
		{"back", "gitlab:2", shop, false, "put “gitlab:2” in the project “Shop”. It had no project before.", [3]int64{1, 1, 2}},
	} {
		got, err := agent.MoveItem(ctx, tt.key, tt.to, tt.whole)
		if err != nil || got != tt.want {
			t.Errorf("%s: %q, %v, want %q", tt.name, got, err, tt.want)
		}
		if p := projectsIn(t, a); p != tt.projects {
			t.Errorf("%s: projects = %v, want %v", tt.name, p, tt.projects)
		}
	}
	for name, tt := range map[string]struct {
		key  string
		to   TaskRef
		want string
	}{
		"an unknown project": {"gitlab:1", TaskRef{99, "Shop"}, "list_projects"},
		"a wrong name":       {"gitlab:1", TaskRef{2, "Shop"}, "list_projects"},
		"no name":            {"gitlab:1", TaskRef{ID: 2}, "list_projects"},
		"a name alone":       {"gitlab:1", TaskRef{Title: "Api"}, "list_projects"},
		"the same project":   {"gitlab:1", shop, "this project now"},
		"an unknown item":    {"gitlab:9", api, "no item"},
	} {
		for _, whole := range []bool{false, true} {
			sameChoices(t, a, name, tt.want, func() error { _, err := agent.MoveItem(ctx, tt.key, tt.to, whole); return err })
		}
	}
}

// A rule can name a project, so a full repository or chat in a different project can change priorities.
func TestAnAgentNeverChangesAPriority(t *testing.T) {
	for _, place := range []struct{ name, key string }{{"repository", "gitlab:1"}, {"chat", "slack:1"}} {
		for _, tt := range []struct {
			name string
			from int64
			rule int64
			to   TaskRef
		}{
			{"a rule on the new project", 0, 2, TaskRef{2, "Api"}},
			{"a rule on the old project", 1, 1, TaskRef{2, "Api"}},
			{"a rule on the old project, to no project", 1, 1, TaskRef{}},
		} {
			t.Run(place.name+", "+tt.name, func(t *testing.T) {
				ctx, a := context.Background(), projectApp(t)
				if tt.from != 0 {
					must(t, a.MoveItem(ctx, place.key, tt.from, false))
				}
				must(t, a.SaveRule(ctx, choices.Rule{Priority: core.Urgent, Project: tt.rule}))
				before, chosen := priorities(t, a), saved(t, a)
				got, err := choicesOf(t, a, "slack").MoveItem(ctx, place.key, tt.to, true)
				if err != nil || !strings.Contains(got, "so only this item moved") || !strings.Contains(got, "in the app") || strings.Contains(got, "all items") {
					t.Errorf("MoveItem = %q, %v", got, err)
				}
				after := saved(t, a)
				if !reflect.DeepEqual(after.Projects, chosen.Projects) || len(after.Items) != 1 {
					t.Errorf("projects = %+v, items = %v, want only one item in a new project", after.Projects, after.Items)
				}
				// The next change of the user applies all rules again.
				must(t, a.Age(ctx, choices.AgeWeek))
				if got := priorities(t, a); !reflect.DeepEqual(got, before) {
					t.Errorf("priorities = %v, want %v", got, before)
				}
				sameChoices(t, a, "a second time", "in the app", func() error {
					_, err := choicesOf(t, a, "slack").MoveItem(ctx, place.key, tt.to, true)
					return err
				})
			})
		}
	}
}

// The agent can know the project that it asks for. It must not find out the old project or a rule on it.
func TestAnAgentDoesNotLearnTheProjectOfAPrivateItem(t *testing.T) {
	ctx := context.Background()
	for _, whole := range []bool{false, true} {
		answers := map[string]bool{}
		for _, from := range []int64{0, 1, 2} {
			for _, rule := range []int64{0, 1, 2} {
				a := projectApp(t)
				must(t, a.MoveItem(ctx, "slack:1", from, false))
				if rule != 0 {
					must(t, a.SaveRule(ctx, choices.Rule{Priority: core.Urgent, Project: rule}))
				}
				before := priorities(t, a)
				got, err := choicesOf(t, a).MoveItem(ctx, "slack:1", TaskRef{2, "Api"}, whole)
				must(t, err)
				answers[got] = true
				if p := projectsIn(t, a)[2]; p != 2 {
					t.Errorf("project = %d, want 2", p)
				}
				if after := priorities(t, a); !reflect.DeepEqual(before, after) {
					t.Errorf("priorities = %v, want %v", after, before)
				}
			}
		}
		if len(answers) != 1 {
			t.Errorf("whole = %t: the answer depends on the old project or a rule: %v", whole, answers)
		}
		for text := range answers {
			if !strings.HasPrefix(text, "put “Private message” in the project “Api”.") || strings.Contains(text, "team") {
				t.Errorf("answer = %q", text)
			}
		}
	}
}

// A project that has only hidden items can have the name of what the user hides.
func TestAnAgentDoesNotSeeAHiddenProject(t *testing.T) {
	ctx, a := context.Background(), projectApp(t)
	must(t, a.MoveItem(ctx, "gitlab:1", 1, false))
	must(t, a.MoveItem(ctx, "gitlab:2", 2, true))
	policy, err := share.New(nil, []string{"acme/shop"})
	must(t, err)
	agent := NewAgentChoices(a.st, policy)
	if got, err := agent.Projects(ctx); err != nil || len(got) != 0 {
		t.Errorf("Projects = %+v, %v, want none", got, err)
	}
	sameChoices(t, a, "a hidden item", "no item", func() error { _, err := agent.MoveItem(ctx, "gitlab:1", TaskRef{}, false); return err })
	_, hidden := agent.MoveItem(ctx, "slack:1", TaskRef{1, "Shop"}, false)
	_, missing := agent.MoveItem(ctx, "slack:1", TaskRef{9, "Shop"}, false)
	if hidden == nil || missing == nil || hidden.Error() != missing.Error() {
		t.Errorf("hidden: %v, missing: %v, want the same error", hidden, missing)
	}
	// If a private item made the project visible, the list would change when the agent moves the item, and tell its old project.
	must(t, a.MoveItem(ctx, "slack:1", 1, false))
	if got, err := agent.Projects(ctx); err != nil || len(got) != 0 {
		t.Errorf("Projects with a private item = %+v, %v, want none", got, err)
	}
	if agent.policy, err = share.New([]string{"slack"}, []string{"acme/shop"}); err != nil {
		t.Fatal(err)
	}
	if got, err := agent.Projects(ctx); err != nil || len(got) != 1 || got[0].Name != "Shop" {
		t.Errorf("Projects = %+v, %v, want the project with an item that the agent can read", got, err)
	}
}

func TestTheUserUndoesTheirOwnChoiceAfterAnAgent(t *testing.T) {
	ctx, a := context.Background(), projectApp(t)
	must(t, a.MoveItem(ctx, "slack:1", 1, false))
	_, err := choicesOf(t, a).MoveItem(ctx, "gitlab:1", TaskRef{2, "Api"}, true)
	must(t, err)
	must(t, a.UndoChoice(ctx))
	if got, want := projectsIn(t, a), [3]int64{2, 2, 0}; got != want {
		t.Errorf("projects = %v, want %v", got, want)
	}
}

func TestAnAgentPutsATaskInAProject(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	agent := agentOf(a)
	must(t, a.AddProject(ctx, "Shop"))
	must(t, a.AddProject(ctx, "Api"))
	must(t, a.SetGoals(ctx, []Goal{{Blocks: 1, Name: "Export", Project: 1}}, nil))
	if _, err := a.AddTask(ctx, NewTask{Goal: 1, Minutes: 60, Start: "2027-01-13T09:00", Title: "Write"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PlanItem(ctx, "slack:1", "2027-01-14T09:00", 30); err != nil {
		t.Fatal(err)
	}
	ref := TaskRef{2, "Write"}
	c, err := agent.SetProject(ctx, ref, 2)
	if want := "put “Write” in the project “Api”. It belongs to no goal now."; err != nil || c.Text(plain) != want {
		t.Errorf("SetProject = %q, %v, want %q", c.Text(plain), err, want)
	}
	if got, want := calendar(t, a).AgentChange, "Codex "+c.Text(plain); got != want {
		t.Errorf("AgentChange = %q, want %q", got, want)
	}
	u, err := agent.Undo(ctx)
	if want := "reversed the last change of an agent. “Write” has its old project again."; err != nil || u.Text(plain) != want {
		t.Errorf("Undo = %q, %v, want %q", u.Text(plain), err, want)
	}
	if b := find(calendar(t, a), "Write"); b.Project != 1 || b.Goal != 1 {
		t.Errorf("after the undo: %+v", b)
	}
	c, err = agent.SetProject(ctx, ref, 0)
	if want := "took “Write” out of its project. It belongs to no goal now."; err != nil || c.Text(plain) != want {
		t.Errorf("SetProject = %q, %v, want %q", c.Text(plain), err, want)
	}
	for name, tt := range map[string]struct {
		ref     TaskRef
		project int64
		want    string
	}{
		"an unknown project":  {ref, 9, "project"},
		"the same project":    {ref, 0, "nothing"},
		"a wrong title":       {TaskRef{2, "Call"}, 1, "get_plan"},
		"the time of a goal":  {TaskRef{1, "Export"}, 2, "goal"},
		"the task of an item": {TaskRef{3, "Answer Ana"}, 1, "key"},
		"a task that is gone": {TaskRef{8, "Write"}, 1, "get_plan"},
	} {
		unchanged(t, a, name, tt.want, func() error { _, err := agent.SetProject(ctx, tt.ref, tt.project); return err })
	}
}

func TestAnAgentStartsAFocus(t *testing.T) {
	ctx := context.Background()
	at := func(day, hour, minute int) time.Time { return time.Date(2027, 1, day, hour, minute, 0, 0, time.Local) }
	for _, tt := range []struct {
		name, until string
		now, want   time.Time
	}{
		{"without a time", "", at(11, 14, 30), at(11, 15, 30)},
		{"until an hour", "16:00", at(11, 14, 30), at(11, 16, 0)},
		{"after midnight", "00:30", at(11, 23, 30), at(12, 0, 30)},
		{"a length", "90m", at(11, 14, 30), at(11, 16, 0)},
		{"4 hours", "4h", at(11, 14, 30), at(11, 18, 30)},
		{"until 4 hours later", " 18:30 ", at(11, 14, 30), at(11, 18, 30)},
	} {
		a := planned(t)
		a.now = func() time.Time { return tt.now }
		got, err := choicesOf(t, a).StartFocus(ctx, tt.until)
		if want := "started a focus until " + tt.want.Format("Monday 2 January 2006, 15:04") + ". Only urgent items and reminders with an hour give a notification before that."; err != nil || got != want {
			t.Errorf("%s: %q, %v, want %q", tt.name, got, err, want)
		}
		if until, err := a.st.Focus(ctx); err != nil || !until.Equal(tt.want) {
			t.Errorf("%s: focus = %s, %v, want %s", tt.name, until, err, tt.want)
		}
	}
	a := planned(t)
	a.now = func() time.Time { return at(11, 14, 30) }
	agent := choicesOf(t, a)
	must(t, a.Focus(ctx, true))
	for name, tt := range map[string]struct{ until, want string }{
		"5 hours":               {"5h", "4 hours"},
		"a second too long":     {"4h0m1s", "4 hours"},
		"until 5 hours later":   {"19:30", "4 hours"},
		"a time that is over":   {"14:00", "4 hours"},
		"now":                   {"14:30", "4 hours"},
		"a length of 0":         {"0m", "16:00"},
		"a negative length":     {"-1h", "16:00"},
		"a word":                {"tomorrow", "16:00"},
		"an hour that is wrong": {"25:00", "16:00"},
	} {
		if got, err := agent.StartFocus(ctx, tt.until); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %q, %v, want %q", name, got, err, tt.want)
		}
		if until, err := a.st.Focus(ctx); err != nil || !until.Equal(at(11, 15, 30)) {
			t.Errorf("%s changed the focus of the user: %s, %v", name, until, err)
		}
	}
	// The user must see which focus the agent replaces.
	got, err := agent.StartFocus(ctx, "15:00")
	if want := "started a focus until Monday 11 January 2027, 15:00. Only urgent items and reminders with an hour give a notification before that. It replaces the focus until 15:30."; err != nil || got != want {
		t.Errorf("StartFocus = %q, %v, want %q", got, err, want)
	}
}

// In the night of the summer time, the hour from 02:00 to 03:00 does not exist.
func TestAFocusUntilAnHourThatDoesNotExist(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	must(t, err)
	a := planned(t)
	a.now = func() time.Time { return time.Date(2027, 3, 28, 1, 30, 0, 0, paris) }
	if got, err := choicesOf(t, a).StartFocus(context.Background(), "02:30"); err == nil || !strings.Contains(err.Error(), "16:00") {
		t.Errorf("StartFocus = %q, %v", got, err)
	}
}

func TestAnAgentStopsAFocus(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	agent := choicesOf(t, a)
	if _, err := agent.StopFocus(ctx); err == nil || !strings.Contains(err.Error(), "no focus") {
		t.Errorf("StopFocus without a focus: %v", err)
	}
	must(t, a.Focus(ctx, true))
	got, err := agent.StopFocus(ctx)
	if want := "stopped the focus until 11:00."; err != nil || got != want {
		t.Errorf("StopFocus = %q, %v, want %q", got, err, want)
	}
	if s, err := a.State(ctx); err != nil || s.Focus != "" {
		t.Errorf("focus = %q, %v", s.Focus, err)
	}
	// The end of an old focus stays in the store.
	must(t, a.Focus(ctx, true))
	now := a.now()
	a.now = func() time.Time { return now.Add(2 * time.Hour) }
	if _, err := agent.StopFocus(ctx); err == nil {
		t.Error("StopFocus after the end of the focus gives no error")
	}
}

// The user can stop a focus of an agent in the app, as each other focus.
func TestTheUserStopsTheFocusOfAnAgent(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	if _, err := choicesOf(t, a).StartFocus(ctx, "12:00"); err != nil {
		t.Fatal(err)
	}
	if s, err := a.State(ctx); err != nil || s.Focus != "12:00" {
		t.Errorf("focus = %q, %v, want it in the app", s.Focus, err)
	}
	must(t, a.Focus(ctx, false))
	if s, err := a.State(ctx); err != nil || s.Focus != "" {
		t.Errorf("focus = %q, %v", s.Focus, err)
	}
}

// projectApp has two issues of one repository, one chat, and the projects Shop (1) and Api (2).
func projectApp(t *testing.T) *App {
	t.Helper()
	at := time.Now()
	a, _ := newApp(t,
		core.Item{Container: "acme/shop", Key: "gitlab:1", Kind: core.KindIssue, Priority: core.FYI, Source: "gitlab", Title: "gitlab:1", Updated: at},
		core.Item{Container: "acme/shop", Key: "gitlab:2", Kind: core.KindIssue, Priority: core.FYI, Source: "gitlab", Title: "gitlab:2", Updated: at},
		core.Item{Container: "team", Key: "slack:1", Kind: core.KindMessage, Priority: core.FYI, Source: "slack", Title: "team: hello", Updated: at})
	must(t, a.AddProject(context.Background(), "Shop"))
	must(t, a.AddProject(context.Background(), "Api"))
	return a
}

func choicesOf(t *testing.T, a *App, shared ...string) *AgentChoices {
	t.Helper()
	policy, err := share.New(shared, nil)
	must(t, err)
	return &AgentChoices{app: a, policy: policy}
}

func saved(t *testing.T, a *App) choices.Choices {
	t.Helper()
	c, err := a.st.Choices(context.Background())
	must(t, err)
	return c
}

// projectsIn gives the projects of gitlab:1, gitlab:2 and slack:1.
func projectsIn(t *testing.T, a *App) [3]int64 {
	t.Helper()
	items, err := a.st.Known(context.Background(), []string{"gitlab:1", "gitlab:2", "slack:1"})
	must(t, err)
	at, c := map[string]int64{}, saved(t, a)
	for _, it := range items {
		at[it.Key] = c.ProjectOf(it)
	}
	return [3]int64{at["gitlab:1"], at["gitlab:2"], at["slack:1"]}
}

func priorities(t *testing.T, a *App) map[string]core.Priority {
	t.Helper()
	items, err := a.st.List(context.Background())
	must(t, err)
	out := map[string]core.Priority{}
	for _, it := range items {
		out[it.Key] = it.Priority
	}
	return out
}

// sameChoices runs a call that must fail with this text and must keep the choices as they are.
func sameChoices(t *testing.T, a *App, name, want string, run func() error) {
	t.Helper()
	before := saved(t, a)
	if err := run(); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s: error = %v, want %q", name, err, want)
	}
	if after := saved(t, a); !reflect.DeepEqual(before, after) {
		t.Errorf("%s changed the choices: %+v, want %+v", name, after, before)
	}
}
