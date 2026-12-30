package main

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core/store"
	planner "github.com/sepcy/zingatia/internal/plan"
)

func TestPlanTools(t *testing.T) {
	session, st := connectMCP(t, true)
	ctx := context.Background()
	err := st.EditPlan(ctx, func(p *planner.Plan) error {
		return p.SetGoals([]planner.Goal{{Name: "Release"}}, time.Now())
	})
	if err != nil {
		t.Fatal(err)
	}
	at := planner.Day(time.Now()).AddDate(0, 0, 2).Add(10 * time.Hour)
	var got mcpPlanned
	callMCP(t, session, "add_task", map[string]any{"minutes": 120, "start": at.Format(minuteLayout), "title": "Write the invoice"}, &got)
	if want := "Zingatia planned “Write the invoice” for " + at.Format("Monday 2 January 2006") + ", 10:00 to 12:00."; got.Message != want || got.Number != 1 || got.Title != "Write the invoice" {
		t.Errorf("add_task = %+v, want %q", got, want)
	}
	next := at.AddDate(0, 0, 1)
	callMCP(t, session, "change_task", map[string]any{"goal": 1, "minutes": 60, "number": got.Number, "start": next.Format("2006-01-02T15:04"), "title": got.Title}, &got)
	if want := "Zingatia moved “Write the invoice” to " + next.Format("Monday 2 January 2006") + ", 10:00 to 11:00. It belongs to the goal “Release”."; got.Message != want {
		t.Errorf("change_task = %q, want %q", got.Message, want)
	}
	callMCP(t, session, "add_task", map[string]any{"title": "Later"}, &got)
	if got.Message != "Zingatia added “Later” without a time." || got.Number != 2 {
		t.Errorf("add_task without a time = %+v", got)
	}
	var plan mcpPlan
	callMCP(t, session, "get_plan", map[string]any{}, &plan)
	var block mcpBlock
	for _, b := range plan.Blocks {
		if b.Title == "Write the invoice" {
			block = b
		}
	}
	if block.Number != 1 || block.Goal != 1 || len(plan.Goals) != 1 || plan.Goals[0].Number != 1 {
		t.Errorf("get_plan: block %+v, goals %+v", block, plan.Goals)
	}
	found := false
	for _, task := range plan.NoTime {
		found = found || task.Number == 2 && task.Title == "Later" && task.Goal == 0 && task.Minutes == 60
	}
	if !found {
		t.Errorf("get_plan: no time %+v", plan.NoTime)
	}
	for name, tt := range map[string]struct {
		tool string
		args map[string]any
		want string
	}{
		"a bad time":           {"add_task", map[string]any{"start": "Wednesday", "title": "x"}, "Wednesday"},
		"a day alone":          {"add_task", map[string]any{"start": at.Format(time.DateOnly), "title": "x"}, "hour"},
		"a time is over":       {"add_task", map[string]any{"start": "2020-01-01 10:00", "title": "x"}, "over"},
		"a long title":         {"add_task", map[string]any{"title": strings.Repeat("a", 201)}, "200"},
		"a wrong title":        {"change_task", map[string]any{"minutes": 30, "number": 1, "title": "Later"}, "get_plan"},
		"a part of a key":      {"plan_item", map[string]any{"key": "42"}, "full key"},
		"an item with no key":  {"plan_item", map[string]any{"key": "nope"}, "no item"},
		"a bad time of a item": {"plan_item", map[string]any{"key": "telegram:42", "start": "soon"}, "soon"},
	} {
		samePlan(t, st, name, func() {
			if text := mcpError(t, session, tt.tool, tt.args); !strings.Contains(text, tt.want) {
				t.Errorf("%s gave %q, want %q", name, text, tt.want)
			}
		})
	}
}

// No answer names the sender of a private message, and no answer tells that a hidden item exists.
func TestPlanToolsKeepPrivateText(t *testing.T) {
	st, session := privatePlan(t)
	day := planner.Day(time.Now()).AddDate(0, 0, 1)
	call := func(tool string, args map[string]any) string {
		t.Helper()
		out := rawMCP(t, session, tool, args)
		checkPrivate(t, tool, strings.ReplaceAll(out, "gitlab:acme/hidden#2", "the question"))
		return out
	}
	if out := call("plan_item", map[string]any{"key": "telegram:42", "start": day.Format(time.DateOnly) + " 10:00"}); !strings.Contains(out, "Private message") {
		t.Errorf("plan_item = %s", out)
	}
	call("plan_item", map[string]any{"key": "telegram:42"})
	call("plan_item", map[string]any{"key": "gitlab:acme/hidden#2"})
	call("plan_item", map[string]any{"key": "gitlab:acme/app#1"})
	call("add_task", map[string]any{"title": "Mail ZEBRA@example.com"})
	p, err := st.Plan(context.Background())
	if err != nil || len(p.Tasks) != 3 || p.Tasks[0].Title != "Answer Mira" {
		t.Fatalf("tasks = %+v, %v: the user must see the full title", p.Tasks, err)
	}
	if out := call("change_task", map[string]any{"minutes": 60, "number": 1, "title": "Answer Mira"}); !strings.Contains(out, `"isError":true`) {
		t.Errorf("a guess of the private title works: %s", strings.ReplaceAll(out, "Mira", "?"))
	}
	if out := call("change_task", map[string]any{"minutes": 60, "number": 1, "title": "Private message"}); !strings.Contains(out, "10:00 to 11:00") {
		t.Errorf("change_task = %s", out)
	}
	if out := call("change_task", map[string]any{"minutes": 30, "number": 3, "title": "Mail [email]"}); strings.Contains(out, `"isError":true`) {
		t.Errorf("change_task = %s", out)
	}
}

func TestPlanToolsFinishAndUndo(t *testing.T) {
	st, session := privatePlan(t)
	call := func(tool string, args map[string]any, want string) {
		t.Helper()
		out := rawMCP(t, session, tool, args)
		checkPrivate(t, tool, strings.ReplaceAll(out, "gitlab:acme/hidden#2", "the question"))
		if !strings.Contains(out, want) {
			t.Errorf("%s = %s, want %q", tool, out, want)
		}
	}
	private := map[string]any{"number": 1, "title": "Private message"}
	call("undo_plan", nil, "isError")
	call("skip_item", map[string]any{"key": "telegram:42"}, "skipped “Private message”")
	call("undo_plan", nil, "suggest the item again")
	call("skip_item", map[string]any{"key": "gitlab:acme/hidden#2"}, "no item")
	call("plan_item", map[string]any{"key": "telegram:42"}, "“Private message”")
	call("undo_plan", nil, "“Private message” is not in the plan now")
	call("plan_item", map[string]any{"key": "telegram:42"}, "“Private message”")
	call("unplan_task", private, "took “Private message” out of")
	call("undo_plan", nil, "“Private message” is on ")
	call("finish_task", private, "finished “Private message”")
	call("get_plan", nil, "")
	call("undo_plan", nil, "“Private message” is on ")
	call("add_goal", map[string]any{"title": "Mail ZEBRA@example.com"}, "added the goal “Mail [email]”")
	call("change_goal", map[string]any{"hours": 1.5, "number": 1, "title": "Mail [email]"}, "Its time is ")
	call("add_goal", map[string]any{"hours": 6, "title": "Release"}, "3 hours")
	if items, err := st.List(context.Background()); err != nil || len(items) != 3 {
		t.Errorf("items = %+v, %v, want all of them open", items, err)
	}
	// The user can have a task for an item that the agent must not know about.
	err := st.EditPlan(context.Background(), func(p *planner.Plan) error {
		p.Tasks = append(p.Tasks, planner.Task{ID: 90, Item: "gitlab:acme/hidden#2", Kind: planner.Work, Minutes: 60, Title: "ZEBRA"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"change_task", "finish_task", "unplan_task"} {
		args := map[string]any{"number": 90, "title": "ZEBRA"}
		if tool == "change_task" {
			args["minutes"] = 30
		}
		samePlan(t, st, tool, func() { call(tool, args, "No task has this number") })
	}
}

// A hidden item that is done, or away for some time, is not in the list of items. The agent must still not know about it.
func TestPlanHidesItemsThatAreAway(t *testing.T) {
	st, session := privatePlan(t)
	ctx := context.Background()
	at := planner.Day(time.Now()).AddDate(0, 0, 1).Add(10 * time.Hour)
	err := st.EditPlan(ctx, func(p *planner.Plan) error {
		p.Tasks = append(p.Tasks,
			planner.Task{ID: 90, Item: "gitlab:acme/hidden#2", Kind: planner.Work, Minutes: 60, Start: at, Title: "ZEBRA"},
			planner.Task{ID: 91, Kind: planner.Meeting, Minutes: 60, Start: at.Add(2 * time.Hour), Title: "Interview ZEBRA", UID: "u1"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Snooze(ctx, "gitlab:acme/hidden#2", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var plan mcpPlan
	callMCP(t, session, "get_plan", map[string]any{}, &plan)
	var titles []string
	for _, b := range plan.Blocks {
		if b.Number > 0 {
			titles = append(titles, b.Title)
		}
	}
	if want := []string{"Private meeting"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("get_plan shows %q, want %q", titles, want)
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Arguments: map[string]any{"number": 90, "title": "Finished item"}, Name: "finish_task"})
	if err != nil || !res.IsError {
		t.Errorf("an agent finished a task of a hidden item: %+v, %v", res, err)
	}
}

func privatePlan(t *testing.T) (*store.Store, *mcp.ClientSession) {
	t.Helper()
	st := privateStore(t)
	policy, err := config.Sharing()
	if err != nil {
		t.Fatal(err)
	}
	return st, connectTo(t, st, policy, true)
}

func samePlan(t *testing.T, st *store.Store, name string, run func()) {
	t.Helper()
	before, err := st.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	run()
	if after, err := st.Plan(context.Background()); err != nil || !reflect.DeepEqual(before, after) {
		t.Errorf("%s changed the plan: %+v, %v", name, after, err)
	}
}
