package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/plan"
)

// Monday 11 January 2027, 10:00 on the clock of the user.
func planned(t *testing.T) *App {
	at := time.Date(2027, 1, 11, 10, 0, 0, 0, time.Local)
	a, _ := newApp(t,
		core.Item{Key: "sentry:1", Kind: core.KindError, Priority: core.Urgent, Source: "sentry", Title: "Timeout", Updated: at},
		core.Item{Author: "Ana", Container: "Ana", Key: "slack:1", Kind: core.KindMessage, Priority: core.ForYou, Signals: core.Signals{ToMe: true}, Source: "slack", Title: "Ana: Hi", Updated: at},
		core.Item{Key: "github:1", Kind: core.KindIssue, Priority: core.FYI, Source: "github", Title: "News", Updated: at},
	)
	a.now = func() time.Time { return at }
	return a
}

func TestCalendar(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	c := calendar(t, a)
	if len(c.Blocks) != 2 || !c.Blocks[0].Suggested || !c.Blocks[0].Urgent || c.Blocks[0].From != 600 || c.Blocks[1].Title != "Answer Ana" || c.Blocks[1].To != 690 || len(c.NoTime) != 0 || !c.AskGoals {
		t.Fatalf("calendar = %+v", c)
	}
	must(t, a.SetGoals(ctx, []Goal{{Blocks: 1, Name: "Export"}}, nil))
	if c = calendar(t, a); c.AskGoals || c.Goals[0].Name != "Export" || c.Blocks[0].Kind != "goal" || c.Blocks[0].From != 600 {
		t.Errorf("with a goal: %+v", c)
	}
	told, err := a.PlanItem(ctx, "sentry:1", "2027-01-11T10:00", 60)
	if err != nil || told != "Timeout: today, 10:00. The goal Export moved to today, 11:00." {
		t.Errorf("PlanItem = %q, %v", told, err)
	}
	if _, err := a.PlanItem(ctx, "sentry:1", "", 0); err == nil {
		t.Error("an item is in the plan two times")
	}
	must(t, a.LinkTask(ctx, 2, 1))
	told, err = a.DoneTask(ctx, 2)
	if err != nil || told != "Done: Timeout." || strings.Contains(lanes(t, a), "sentry") {
		t.Errorf("DoneTask = %q, %v, items %s", told, err, lanes(t, a))
	}
	c = calendar(t, a)
	if done := find(c, "Timeout"); !done.Done || done.Source != "sentry" || done.GoalName != "Export" || c.Goals[0].Done != 1 {
		t.Errorf("after DoneTask: %+v, goals %+v", done, c.Goals)
	}
	if _, err := a.Undo(ctx); err != nil || find(calendar(t, a), "Timeout").Done || !strings.Contains(lanes(t, a), "sentry") {
		t.Errorf("after Undo: %v", err)
	}
	must(t, a.Unplan(ctx, 2))
	c = calendar(t, a)
	if len(c.NoTime) != 1 || c.NoTime[0].Item != "sentry:1" || c.NoTime[0].ID != 0 {
		t.Errorf("after Unplan: %+v", c.NoTime)
	}
	must(t, a.UndoPlan(ctx))
	if c = calendar(t, a); len(c.NoTime) != 0 || find(c, "Timeout").ID != 2 {
		t.Errorf("after UndoPlan: %+v", c)
	}
	must(t, a.SkipItem(ctx, "slack:1"))
	if c = calendar(t, a); len(c.NoTime) != 1 || c.NoTime[0].Title != "Answer Ana" {
		t.Errorf("after SkipItem: %+v", c.NoTime)
	}
}

func TestTasks(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	told, err := a.AddTask(ctx, NewTask{Minutes: 60, Title: "  Write the text "})
	if err != nil || told != "Write the text has no time yet." {
		t.Errorf("AddTask = %q, %v", told, err)
	}
	if told, err = a.PlanTask(ctx, 1); err != nil || told != "Write the text: today, 10:00." {
		t.Errorf("PlanTask = %q, %v", told, err)
	}
	if told, err = a.MoveTask(ctx, 1, "2027-01-12T14:15", 90); err != nil || told != "Write the text: Tuesday, 14:15." {
		t.Errorf("MoveTask = %q, %v", told, err)
	}
	if told, err = a.FreeTime(ctx, 60); err != nil || told != "First free time: today, 10:00." {
		t.Errorf("FreeTime = %q, %v", told, err)
	}
	a.now = func() time.Time { return time.Date(2027, 1, 13, 9, 0, 0, 0, time.Local) }
	if c := calendar(t, a); !slices.ContainsFunc(c.NoTime, func(u Unplanned) bool { return u.Late && u.ID == 1 }) {
		t.Errorf("a task of yesterday is not late: %+v", c.NoTime)
	}
	must(t, a.Unplan(ctx, 1))
	must(t, a.DropTask(ctx, 1))
	if c := calendar(t, a); slices.ContainsFunc(c.NoTime, func(u Unplanned) bool { return u.ID != 0 }) {
		t.Errorf("after DropTask: %+v", c.NoTime)
	}
	for _, bad := range []NewTask{{Minutes: 60}, {Minutes: 60, Start: "soon", Title: "x"}, {Title: "x"}} {
		if _, err := a.AddTask(ctx, bad); err == nil {
			t.Errorf("AddTask(%+v) gives no error", bad)
		}
	}
	if _, err := a.DoneTask(ctx, 99); err == nil {
		t.Error("DoneTask of an unknown task gives no error")
	}
}

func TestGoalsOfANewWeek(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	must(t, a.CloseGoals(ctx))
	if calendar(t, a).AskGoals {
		t.Error("the question about goals comes again")
	}
	must(t, a.SetGoals(ctx, []Goal{{Name: "Export"}}, nil))
	a.now = func() time.Time { return time.Date(2027, 1, 18, 9, 0, 0, 0, time.Local) }
	old, err := a.OldGoals(ctx)
	if err != nil || len(old) != 1 || old[0].Name != "Export" || !calendar(t, a).AskGoals {
		t.Errorf("OldGoals = %+v, %v", old, err)
	}
	a.now = func() time.Time { return time.Date(2027, 1, 16, 9, 0, 0, 0, time.Local) }
	if c := calendar(t, a); c.Week != "2027-01-18" || c.AskGoals {
		t.Errorf("on Saturday: week %s, question %v", c.Week, c.AskGoals)
	}
}

func TestHours(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	if c := calendar(t, a); c.Hours.Start != 540 || c.Hours.End != 1020 || len(c.Hours.Days) != 5 {
		t.Errorf("hours at the start = %+v", c.Hours)
	}
	// Today is Monday, 10:00.
	late := plan.Hours{Days: []time.Weekday{time.Monday, time.Saturday}, End: 22 * 60, Start: 13 * 60}
	must(t, a.Hours(ctx, late))
	c := calendar(t, a)
	if c.Hours.Start != 780 || find(c, "Answer Ana").From != 780 {
		t.Errorf("with other hours: %+v", c)
	}
	if s, err := a.Settings(ctx); err != nil || s.Hours.End != 1320 {
		t.Errorf("Settings = %+v, %v", s.Hours, err)
	}
	if told, err := a.FreeTime(ctx, 60); err != nil || told != "First free time: today, 13:00." {
		t.Errorf("FreeTime = %q, %v", told, err)
	}
	// A change of the plan must not lose the hours.
	if told, err := a.PlanItem(ctx, "slack:1", "", 0); err != nil || told != "Answer Ana: today, 13:00." {
		t.Errorf("PlanItem = %q, %v", told, err)
	}
	if err := a.Hours(ctx, plan.Hours{End: 1020, Start: 540}); err == nil {
		t.Error("no work day gives no error")
	}
	must(t, a.UndoChoice(ctx))
	if c := calendar(t, a); c.Hours.Start != 540 {
		t.Errorf("after UndoChoice: %+v", c.Hours)
	}
}

func TestCalendarForThePage(t *testing.T) {
	a, _ := newApp(t)
	data, err := json.Marshal(calendar(t, a))
	must(t, err)
	if strings.Contains(string(data), "null") {
		t.Errorf("the calendar has null: %s", data)
	}
}

func calendar(t *testing.T, a *App) Calendar {
	t.Helper()
	c, err := a.Calendar(context.Background())
	must(t, err)
	return c
}

func find(c Calendar, title string) Block {
	for _, b := range c.Blocks {
		if b.Title == title {
			return b
		}
	}
	return Block{}
}

func TestNotDoneOpensTheItem(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	if _, err := a.PlanItem(ctx, "slack:1", "", 0); err != nil {
		t.Fatal(err)
	}
	id := find(calendar(t, a), "Answer Ana").ID
	// The item is hidden, so the page does not know it.
	if _, err := a.Later(ctx, "slack:1", "soon"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DoneTask(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Done(ctx, "sentry:1"); err != nil {
		t.Fatal(err)
	}
	must(t, a.NotDone(ctx, id))
	if b := find(calendar(t, a), "Answer Ana"); b.Done || b.ID != id {
		t.Errorf("the task after NotDone = %+v", b)
	}
	if slices.Contains(keys(t, a), "slack:1") {
		t.Error("the item forgot that it is hidden until later")
	}
	a.now = func() time.Time { return time.Now().AddDate(1, 0, 0) }
	if told, err := a.Undo(ctx); err != nil || !strings.Contains(told, "Timeout") {
		t.Errorf("Undo = %q, %v, want the item that was finished last", told, err)
	}
	if told, err := a.Undo(ctx); err != nil || !strings.Contains(told, "is back") || !slices.Contains(keys(t, a), "slack:1") {
		t.Errorf("the second Undo = %q, %v, want the hidden item", told, err)
	}
}
