package store

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/plan"
)

func TestPlan(t *testing.T) {
	ctx, st := context.Background(), open(t)
	at := time.Date(2027, 1, 11, 9, 0, 0, 0, time.Local)
	read := func() plan.Plan {
		t.Helper()
		p, err := st.Plan(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	edit := func(change func(*plan.Plan) error) {
		t.Helper()
		if err := st.EditPlan(ctx, change); err != nil {
			t.Fatal(err)
		}
	}
	undo := func(want plan.Plan) {
		t.Helper()
		if ok, err := st.UndoPlan(ctx); err != nil || !ok {
			t.Fatalf("UndoPlan = %v, %v", ok, err)
		}
		if got := read(); !reflect.DeepEqual(got, want) {
			t.Errorf("after undo: %+v, want %+v", got, want)
		}
	}

	empty := read()
	edit(func(p *plan.Plan) error {
		p.Skipped["sentry:1"] = plan.Day(at)
		if err := p.SetGoals([]plan.Goal{{Blocks: 1, Name: "Export", Project: 3}}, at); err != nil {
			return err
		}
		_, _, err := p.Add(plan.Task{Goal: 1, Item: "gitlab:1", Kind: plan.Work, Minutes: 60, Title: "Fix it"}, at)
		return err
	})
	first := read()
	if len(first.Goals) != 1 || !first.Goals[0].Week.Equal(plan.Day(at)) || len(first.Tasks) != 2 || !first.Tasks[0].Start.Equal(at) || !first.Tasks[1].Start.IsZero() || len(first.Skipped) != 1 {
		t.Fatalf("plan = %+v", first)
	}
	edit(func(p *plan.Plan) error {
		p.Remove(1)
		delete(p.Skipped, "sentry:1")
		p.Find(2).Start = at
		return nil
	})
	undo(first)
	if ok, err := st.UndoPlan(ctx); ok || err != nil {
		t.Errorf("a second UndoPlan = %v, %v", ok, err)
	}
	if err := st.EditPlan(ctx, func(p *plan.Plan) error { p.Tasks = nil; return errors.New("no") }); err == nil || len(read().Tasks) != 2 {
		t.Error("an edit with an error was saved")
	}
	edit(func(p *plan.Plan) error { *p = plan.Plan{}; return nil })
	undo(first)
	edit(func(p *plan.Plan) error { *p = plan.Plan{}; return nil })
	if got := read(); !reflect.DeepEqual(got, empty) {
		t.Errorf("an empty plan = %+v", got)
	}
}

// Done in the terminal and Done in the calendar are the same thing.
func TestDoneOfAnItemEndsItsTask(t *testing.T) {
	ctx, st := context.Background(), open(t)
	if err := st.Upsert(ctx, []core.Item{{Key: "gitlab:1", Priority: core.ForYou, Source: "gitlab", Updated: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	err := st.EditPlan(ctx, func(p *plan.Plan) error {
		p.Tasks = []plan.Task{
			{Done: time.Date(2027, 1, 4, 9, 0, 0, 0, time.Local), ID: 1, Item: "gitlab:1", Kind: plan.Work, Minutes: 30, Title: "old"},
			{ID: 2, Item: "gitlab:1", Kind: plan.Work, Minutes: 30, Title: "new"},
			{ID: 3, Kind: plan.Work, Minutes: 30, Title: "other"},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	done := func() (out [3]bool) {
		p, err := st.Plan(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for i, task := range p.Tasks {
			out[i] = !task.Done.IsZero()
		}
		return out
	}
	if err := st.Done(ctx, "gitlab:1"); err != nil || done() != [3]bool{true, true, false} {
		t.Errorf("after Done: %v, %v", done(), err)
	}
	if _, _, err := st.Undo(ctx); err != nil || done() != [3]bool{true, false, false} {
		t.Errorf("after Undo: %v, %v", done(), err)
	}
}

func TestGoalsAsked(t *testing.T) {
	ctx, st := context.Background(), open(t)
	week := time.Date(2027, 1, 11, 0, 0, 0, 0, time.Local)
	if err := st.SetGoalsAsked(ctx, week); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		week time.Time
		want bool
	}{{week, true}, {week.AddDate(0, 0, 7), false}} {
		if got, err := st.GoalsAsked(ctx, tt.week); got != tt.want || err != nil {
			t.Errorf("GoalsAsked(%s) = %v, %v", tt.week, got, err)
		}
	}
}

func TestAnEditWithoutAChangeHasNoUndo(t *testing.T) {
	ctx, st := context.Background(), open(t)
	add := func(p *plan.Plan) error {
		p.Tasks = append(p.Tasks, plan.Task{ID: 1, Kind: plan.Work, Minutes: 30, Title: "Write"})
		return nil
	}
	for _, edit := range []func(*plan.Plan) error{add, func(*plan.Plan) error { return nil }} {
		if err := st.EditPlan(ctx, edit); err != nil {
			t.Fatal(err)
		}
	}
	found, err := st.UndoPlan(ctx)
	p, errPlan := st.Plan(ctx)
	if err != nil || errPlan != nil || found || len(p.Tasks) != 1 {
		t.Errorf("UndoPlan = %v, %v, tasks %+v, want no undo of the older change", found, err, p.Tasks)
	}
}

// A database of an earlier version has tasks without a project.
func TestMigrationAddsTheProjectOfATask(t *testing.T) {
	ctx, path := context.Background(), filepath.Join(t.TempDir(), "old.db")
	old, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2027, 1, 11, 9, 0, 0, 0, time.Local)
	add := func(st *Store, project int64) error {
		return st.EditPlan(ctx, func(p *plan.Plan) error {
			_, _, err := p.Add(plan.Task{Kind: plan.Work, Minutes: 60, Project: project, Title: "Write"}, at)
			return err
		})
	}
	if err := add(old, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := old.db.Exec(`ALTER TABLE tasks DROP COLUMN project`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := add(st, 4); err != nil {
		t.Fatal(err)
	}
	p, err := st.Plan(ctx)
	if err != nil || len(p.Tasks) != 2 || p.Tasks[0].Project != 0 || p.Tasks[1].Project != 4 {
		t.Errorf("tasks = %+v, %v", p.Tasks, err)
	}
}
