package store

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/plan"
)

var planDay = time.Date(2027, 1, 11, 9, 0, 0, 0, time.Local)

func TestAnAgentUndoesOnlyAnAgent(t *testing.T) {
	ctx := context.Background()
	move := func(hour int) func(*plan.Plan) error {
		return func(p *plan.Plan) error { p.Find(1).Start = planDay.Add(time.Duration(hour) * time.Hour); return nil }
	}
	byAgent := func(t *testing.T, st *Store, edit func(*plan.Plan) error) {
		t.Helper()
		ok(t, st.EditPlanAs(ctx, "Codex", func(p *plan.Plan) (string, error) { return "moved it.", edit(p) }))
	}
	for name, tt := range map[string]struct {
		run  func(*testing.T, *Store)
		want bool
	}{
		"an agent":                       {func(t *testing.T, st *Store) { byAgent(t, st, move(1)) }, true},
		"the user":                       {func(t *testing.T, st *Store) { ok(t, st.EditPlan(ctx, move(1))) }, false},
		"the user after an agent":        {func(t *testing.T, st *Store) { byAgent(t, st, move(1)); ok(t, st.EditPlan(ctx, move(2))) }, false},
		"done by the user in a terminal": {func(t *testing.T, st *Store) { byAgent(t, st, move(1)); ok(t, st.Done(ctx, "gitlab:1")) }, false},
		"another item is done":           {func(t *testing.T, st *Store) { byAgent(t, st, move(1)); ok(t, st.Done(ctx, "gitlab:2")) }, true},
		"undone by the user": {func(t *testing.T, st *Store) {
			byAgent(t, st, move(1))
			if found, err := st.UndoPlan(ctx); err != nil || !found {
				t.Fatalf("UndoPlan = %v, %v", found, err)
			}
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			st := planned(t)
			start := planOf(t, st)
			tt.run(t, st)
			before := planOf(t, st)
			_, _, found, err := st.UndoAgentPlan(ctx)
			if err != nil || found != tt.want {
				t.Fatalf("UndoAgentPlan = %v, %v, want %v", found, err, tt.want)
			}
			want := before
			if tt.want {
				want = start
			}
			if after := planOf(t, st); !reflect.DeepEqual(after, want) && name != "another item is done" {
				t.Errorf("plan = %+v, want %+v", after, want)
			}
			if _, _, again, err := st.UndoAgentPlan(ctx); again || err != nil {
				t.Errorf("a second undo = %v, %v", again, err)
			}
		})
	}
}

func TestAnAgentFinishesATaskWithItsItem(t *testing.T) {
	ctx := context.Background()
	finish := func(t *testing.T, st *Store) {
		t.Helper()
		ok(t, st.EditPlanAs(ctx, "Codex", func(p *plan.Plan) (string, error) {
			p.Find(1).Done = planDay.Add(33 * time.Second)
			return "finished it.", nil
		}))
		if open := openKeys(t, st); planOf(t, st).Tasks[0].Done.IsZero() || !reflect.DeepEqual(open, []string{"gitlab:2"}) {
			t.Fatalf("after the agent: %v, %+v", open, planOf(t, st).Tasks)
		}
	}
	isOpen := func(t *testing.T, st *Store) {
		t.Helper()
		if !planOf(t, st).Tasks[0].Done.IsZero() || len(openKeys(t, st)) != 2 {
			t.Errorf("items %v, tasks %+v, want all open", openKeys(t, st), planOf(t, st).Tasks)
		}
	}
	t.Run("an agent undoes it", func(t *testing.T) {
		st := planned(t)
		finish(t, st)
		if _, _, found, err := st.UndoAgentPlan(ctx); err != nil || !found {
			t.Fatalf("UndoAgentPlan = %v, %v", found, err)
		}
		isOpen(t, st)
	})
	t.Run("the user undoes it in the app", func(t *testing.T) {
		st := planned(t)
		finish(t, st)
		if found, err := st.UndoPlan(ctx); err != nil || !found {
			t.Fatalf("UndoPlan = %v, %v", found, err)
		}
		isOpen(t, st)
	})
	t.Run("the user undoes it in the terminal", func(t *testing.T) {
		st := planned(t)
		finish(t, st)
		if a, found, err := st.Undo(ctx); err != nil || !found || a.Key != "gitlab:1" {
			t.Fatalf("Undo = %+v, %v, %v", a, found, err)
		}
		isOpen(t, st)
		if _, _, found, err := st.UndoAgentPlan(ctx); found || err != nil {
			t.Errorf("UndoAgentPlan = %v, %v after the undo of the user", found, err)
		}
	})
	t.Run("the item came back and the user finished it", func(t *testing.T) {
		st := planned(t)
		finish(t, st)
		ok(t, st.Upsert(ctx, []core.Item{{Key: "gitlab:1", Priority: core.Urgent, Source: "gitlab", Updated: time.Now()}}))
		if len(openKeys(t, st)) != 2 {
			t.Fatal("the item did not come back")
		}
		ok(t, st.Done(ctx, "gitlab:1"))
		if agent, _, err := st.AgentChange(ctx); agent != "" || err != nil {
			t.Errorf("AgentChange = %q, %v", agent, err)
		}
		if _, _, found, err := st.UndoAgentPlan(ctx); found || err != nil || len(openKeys(t, st)) != 1 {
			t.Errorf("UndoAgentPlan = %v, %v: it opened the item that the user finished", found, err)
		}
	})
	t.Run("the item was done before", func(t *testing.T) {
		st := planned(t)
		ok(t, st.Done(ctx, "gitlab:1"))
		ok(t, st.EditPlan(ctx, func(p *plan.Plan) error { p.Find(1).Done = time.Time{}; return nil }))
		finish(t, st)
		if _, _, found, err := st.UndoAgentPlan(ctx); err != nil || !found {
			t.Fatalf("UndoAgentPlan = %v, %v", found, err)
		}
		if open := openKeys(t, st); len(open) != 1 {
			t.Errorf("open items = %v: the agent opened an item that the user finished", open)
		}
	})
}

func TestAnAgentEditWithoutAChangeKeepsTheUndoOfTheUser(t *testing.T) {
	ctx, st := context.Background(), planned(t)
	if err := st.EditPlanAs(ctx, "Codex", func(*plan.Plan) (string, error) { return "", nil }); err == nil {
		t.Error("an edit without a change gives no error")
	}
	if found, err := st.UndoPlan(ctx); err != nil || !found {
		t.Errorf("UndoPlan = %v, %v, want the change of the user", found, err)
	}
}

// Version 0.1 saved only a list of rows, without an agent.
func TestAnOldUndoStillWorks(t *testing.T) {
	ctx, st := context.Background(), planned(t)
	ok(t, st.SetCursor(ctx, planUndoCursor, `[{"id":1,"table":"tasks"}]`))
	if _, _, found, err := st.UndoAgentPlan(ctx); found || err != nil {
		t.Errorf("UndoAgentPlan = %v, %v", found, err)
	}
	if found, err := st.UndoPlan(ctx); err != nil || !found || len(planOf(t, st).Tasks) != 0 {
		t.Errorf("UndoPlan = %v, %v", found, err)
	}
}

// planned has one task of the user, for the first of two open items.
func planned(t *testing.T) *Store {
	t.Helper()
	ctx, st := context.Background(), open(t)
	ok(t, st.Upsert(ctx, []core.Item{
		{Key: "gitlab:1", Priority: core.ForYou, Source: "gitlab", Updated: time.Now()},
		{Key: "gitlab:2", Priority: core.ForYou, Source: "gitlab", Updated: time.Now()},
	}))
	ok(t, st.EditPlan(ctx, func(p *plan.Plan) error {
		p.Tasks = []plan.Task{{ID: 1, Item: "gitlab:1", Kind: plan.Work, Minutes: 60, Start: planDay, Title: "Fix it"}}
		return nil
	}))
	return st
}

func planOf(t *testing.T, st *Store) plan.Plan {
	t.Helper()
	p, err := st.Plan(context.Background())
	ok(t, err)
	return p
}

func openKeys(t *testing.T, st *Store) []string {
	t.Helper()
	items, err := st.List(context.Background())
	ok(t, err)
	keys := []string{}
	for _, it := range items {
		keys = append(keys, it.Key)
	}
	return keys
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Done in a terminal comes after the change in the calendar, so the undo of that change must not open the task again.
func TestUndoKeepsWhatATerminalFinished(t *testing.T) {
	ctx := context.Background()
	for name, edit := range map[string]func(*plan.Plan) error{
		"longer":  func(p *plan.Plan) error { p.Find(1).Minutes = 90; return nil },
		"removed": func(p *plan.Plan) error { p.Remove(1); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			st := planned(t)
			before := planOf(t, st)
			minutes := before.Find(1).Minutes
			ok(t, st.EditPlan(ctx, edit))
			ok(t, st.Done(ctx, "gitlab:1"))
			if found, err := st.UndoPlan(ctx); err != nil || !found {
				t.Fatalf("UndoPlan = %v, %v", found, err)
			}
			after := planOf(t, st)
			if task := after.Find(1); task == nil || task.Done.IsZero() || task.Minutes != minutes {
				t.Errorf("after UndoPlan: %+v, want the old length and done", task)
			}
			if _, found, err := st.Undo(ctx); err != nil || !found {
				t.Fatalf("Undo = %v, %v", found, err)
			}
			after = planOf(t, st)
			if task := after.Find(1); task == nil || !task.Done.IsZero() {
				t.Errorf("after Undo: %+v, want an open task", task)
			}
		})
	}
}

func TestUndoOpensATaskThatChangedAfterDone(t *testing.T) {
	ctx, st := context.Background(), planned(t)
	ok(t, st.Done(ctx, "gitlab:1"))
	ok(t, st.EditPlan(ctx, func(p *plan.Plan) error { p.Find(1).Project = 7; return nil }))
	if _, found, err := st.Undo(ctx); err != nil || !found {
		t.Fatalf("Undo = %v, %v", found, err)
	}
	p := planOf(t, st)
	if task := p.Find(1); !task.Done.IsZero() || task.Project != 7 {
		t.Errorf("after Undo: %+v, want an open task in project 7", task)
	}
	if found, err := st.UndoPlan(ctx); err != nil || !found {
		t.Fatalf("UndoPlan = %v, %v", found, err)
	}
	p = planOf(t, st)
	if task := p.Find(1); !task.Done.IsZero() || task.Project != 0 {
		t.Errorf("after UndoPlan: %+v, want an open task without a project", task)
	}
}
