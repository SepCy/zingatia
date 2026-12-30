package main

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/core/store"
	planner "github.com/sepcy/zingatia/internal/plan"
	"github.com/sepcy/zingatia/internal/rules"
)

func TestProjectTools(t *testing.T) {
	session, st := connectMCP(t, true)
	var added mcpProjectAdded
	callMCP(t, session, "add_project", map[string]any{"name": "Bakery"}, &added)
	if added.Message != "Zingatia added the project “Bakery”." || added.Number != 1 || added.Name != "Bakery" {
		t.Errorf("add_project = %+v", added)
	}
	callMCP(t, session, "add_project", map[string]any{"name": "Shop"}, &added)
	var list mcpProjects
	callMCP(t, session, "list_projects", map[string]any{}, &list)
	if want := []mcpProject{{Name: "Bakery", Number: 1}, {Name: "Shop", Number: 2}}; !reflect.DeepEqual(list.Projects, want) {
		t.Errorf("list_projects = %+v, want %+v", list.Projects, want)
	}
	var got mcpMessage
	callMCP(t, session, "set_project", map[string]any{"key": "gitlab:a/b#7", "project": 1, "project_name": "Bakery"}, &got)
	if want := "Zingatia put “Bump deps” in the project “Bakery”. It had no project before."; got.Message != want {
		t.Errorf("set_project = %q, want %q", got.Message, want)
	}
	var items mcpItems
	callMCP(t, session, "list_items", map[string]any{"all": true}, &items)
	if len(items.Items) != 2 || items.Items[0].Project != 0 || items.Items[1].Project != 1 {
		t.Errorf("list_items = %+v", items.Items)
	}
	var task mcpPlanned
	callMCP(t, session, "add_task", map[string]any{"title": "Write"}, &task)
	callMCP(t, session, "set_project", map[string]any{"number": task.Number, "project": 2, "project_name": "Shop", "title": "Write"}, &got)
	if want := "Zingatia put “Write” in the project “Shop”."; got.Message != want {
		t.Errorf("set_project = %q, want %q", got.Message, want)
	}
	for name, tt := range map[string]struct {
		args map[string]any
		want string
	}{
		"an unknown project of a task": {map[string]any{"number": 1, "project": 9, "project_name": "Shop", "title": "Write"}, "list_projects"},
		"an unknown project":           {map[string]any{"key": "gitlab:a/b#7", "project": 9, "project_name": "Shop"}, "list_projects"},
		"no item and no task":          {map[string]any{"project": 1, "project_name": "Bakery"}, "key"},
		"an item and a task":           {map[string]any{"key": "gitlab:a/b#7", "number": 1, "project": 1, "project_name": "Bakery", "title": "Write"}, "key"},
		"a full task":                  {map[string]any{"number": 1, "project": 1, "project_name": "Bakery", "title": "Write", "whole": true}, "whole"},
		"no project":                   {map[string]any{"key": "gitlab:a/b#7"}, "project"},
		"a part of a key":              {map[string]any{"key": "42", "project": 1, "project_name": "Bakery"}, "full key"},
	} {
		before := savedChoices(t, st)
		samePlan(t, st, name, func() {
			if text := mcpError(t, session, "set_project", tt.args); !strings.Contains(text, tt.want) {
				t.Errorf("%s gave %q, want %q", name, text, tt.want)
			}
		})
		if after := savedChoices(t, st); !reflect.DeepEqual(before, after) {
			t.Errorf("%s changed the choices: %+v", name, after)
		}
	}
}

// No answer tells the project of a private item, and no answer tells that a hidden item exists.
func TestProjectToolsKeepPrivateText(t *testing.T) {
	st, session := privatePlan(t)
	ctx := context.Background()
	err := st.EditChoices(ctx, rules.Default(), func(c *choices.Choices) error {
		c.AddProject("Client ZEBRA@example.com", []choices.Place{{Name: "Mira", Source: "telegram"}})
		c.AddProject("Zebra", []choices.Place{{Name: "acme/hidden", Source: "gitlab"}})
		c.AddProject("Shop", nil)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(tool string, args map[string]any) string {
		t.Helper()
		out := rawMCP(t, session, tool, args)
		checkPrivate(t, tool, strings.ReplaceAll(out, "gitlab:acme/hidden#2", "the question"))
		return out
	}
	if out := call("list_projects", nil); !strings.Contains(out, "Client [email]") || !strings.Contains(out, "Shop") {
		t.Errorf("list_projects = %s", out)
	}
	var items mcpItems
	callMCP(t, session, "list_items", map[string]any{"all": true}, &items)
	for _, it := range items.Items {
		if it.Project != 0 {
			t.Errorf("list_items gives a project: %+v", it)
		}
	}
	shop := func(more map[string]any) map[string]any {
		more["project"], more["project_name"] = 3, "Shop"
		return more
	}
	first := call("set_project", shop(map[string]any{"key": "telegram:42"}))
	if !strings.Contains(first, "“Private message” in the project “Shop”") || first != call("set_project", shop(map[string]any{"key": "telegram:42"})) {
		t.Errorf("set_project = %s, want the same answer also when nothing changes", first)
	}
	if out := call("set_project", shop(map[string]any{"key": "gitlab:acme/hidden#2", "whole": true})); !strings.Contains(out, "no item") {
		t.Errorf("set_project for a hidden item = %s", out)
	}
	if out := call("set_project", shop(map[string]any{"key": "gitlab:acme/app#1", "whole": true})); !strings.Contains(out, "all items of “acme/app”") {
		t.Errorf("set_project = %s", out)
	}
	call("set_project", map[string]any{"key": "gitlab:acme/app#1", "project": 1, "project_name": "Client [email]"})
	call("add_project", map[string]any{"name": "ZEBRA@example.com"})
	call("undo_plan", nil)
	if c := savedChoices(t, st); c.Items["telegram:42"] != 3 || c.Items["gitlab:acme/app#1"] != 1 {
		t.Errorf("items = %v", c.Items)
	}
	err = st.EditPlan(ctx, func(p *planner.Plan) error {
		p.Tasks = append(p.Tasks, planner.Task{ID: 90, Item: "gitlab:acme/hidden#2", Kind: planner.Work, Minutes: 60, Title: "ZEBRA"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if out := call("set_project", shop(map[string]any{"number": 90, "title": "ZEBRA"})); !strings.Contains(out, "No task has this number") {
		t.Errorf("set_project for a hidden task = %s", out)
	}
}

func savedChoices(t *testing.T, st *store.Store) choices.Choices {
	t.Helper()
	c, err := st.Choices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c
}
