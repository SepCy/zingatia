package plan

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// Monday 11 January 2027.
func on(day, hour, minute int) time.Time {
	return time.Date(2027, 1, day, hour, minute, 0, 0, time.UTC)
}

func block(kind Kind, start time.Time, minutes int) Task {
	return Task{Kind: kind, Minutes: minutes, Start: start, Title: "x"}
}

func TestFree(t *testing.T) {
	tests := []struct {
		minutes int
		name    string
		now     time.Time
		tasks   []Task
		urgent  bool
		want    time.Time
	}{
		{60, "an empty day, before work", on(11, 7, 0), nil, false, on(11, 9, 0)},
		{60, "the next quarter", on(11, 10, 1), nil, false, on(11, 10, 15)},
		{60, "exactly on a quarter", on(11, 10, 15), nil, false, on(11, 10, 15)},
		{60, "too late today", on(11, 16, 1), nil, false, on(12, 9, 0)},
		{60, "Friday evening", on(15, 18, 0), nil, false, on(18, 9, 0)},
		{60, "Sunday", on(17, 10, 0), nil, false, on(18, 9, 0)},
		{60, "a gap that is too small", on(11, 9, 0), []Task{block(Work, on(11, 9, 30), 60), block(Meeting, on(11, 11, 0), 30)}, false, on(11, 11, 30)},
		{30, "a gap that is large enough", on(11, 9, 0), []Task{block(Work, on(11, 9, 30), 60)}, false, on(11, 9, 0)},
		{60, "tasks at the same time", on(11, 9, 0), []Task{block(Work, on(11, 9, 0), 180), block(Work, on(11, 9, 30), 30)}, false, on(11, 12, 0)},
		{60, "90 minutes stay empty", on(11, 9, 0), []Task{block(Work, on(11, 9, 0), 360)}, false, on(12, 9, 0)},
		{60, "urgent work uses them", on(11, 9, 0), []Task{block(Work, on(11, 9, 0), 360)}, true, on(11, 15, 0)},
		{60, "goal time is not free", on(11, 9, 0), []Task{block(GoalTime, on(11, 9, 0), 90)}, false, on(11, 10, 30)},
		{60, "urgent work takes goal time", on(11, 9, 0), []Task{block(GoalTime, on(11, 9, 0), 90)}, true, on(11, 9, 0)},
		{60, "a task without a time", on(11, 9, 0), []Task{block(Work, time.Time{}, 90)}, false, on(11, 9, 0)},
		{60, "a meeting before work", on(11, 7, 0), []Task{block(Meeting, on(11, 7, 0), 150)}, false, on(11, 9, 30)},
	}
	for _, tt := range tests {
		p := Plan{Tasks: tt.tasks}
		if got, ok := p.Free(tt.minutes, tt.now, tt.urgent); !ok || !got.Equal(tt.want) {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
	if _, ok := (&Plan{}).Free(9*60, on(11, 9, 0), true); ok {
		t.Error("a task of 9 hours found a time")
	}
}

// The clocks of New York change on Sunday 14 March 2027.
func TestFreeAfterAClockChange(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	got, _ := (&Plan{}).Free(60, time.Date(2027, 3, 12, 18, 0, 0, 0, zone), false)
	if want := time.Date(2027, 3, 15, 9, 0, 0, 0, zone); !got.Equal(want) {
		t.Errorf("Free = %s, want %s", got, want)
	}
}

func TestGoals(t *testing.T) {
	now := on(11, 8, 0)
	p := &Plan{}
	if err := p.SetGoals([]Goal{{Blocks: 2, Name: "Export"}, {Name: "Dark mode"}}, now); err != nil {
		t.Fatal(err)
	}
	if len(p.Tasks) != 2 || !p.Tasks[1].Start.Equal(on(11, 10, 30)) || p.Goals[0].ID == p.Goals[1].ID {
		t.Fatalf("plan = %+v", p)
	}
	id, moved, err := p.Add(block(Work, on(11, 9, 30), 60), now)
	if err != nil || len(moved) != 1 || !moved[0].Start.Equal(on(11, 12, 0)) {
		t.Errorf("Add moved %+v, %v", moved, err)
	}
	p.Find(id).Goal = p.Goals[0].ID
	if done, all := p.Progress(p.Goals[0].ID); done != 0 || all != 1 {
		t.Errorf("Progress = %d of %d", done, all)
	}
	goals := p.GoalsOf(p.Hours.Week(now))
	goals[0].Blocks, goals[0].Name = 1, "Order export"
	if err := p.SetGoals(goals[:1], now); err != nil {
		t.Fatal(err)
	}
	if len(p.Goals) != 1 || len(p.Tasks) != 2 || p.Find(id).Goal != goals[0].ID {
		t.Errorf("after a change: %+v", p)
	}
	if got := p.Unfinished(on(18, 0, 0)); len(got) != 1 || got[0].Name != "Order export" {
		t.Errorf("Unfinished = %+v", got)
	}
	p.Find(id).Done = now
	if got := p.Unfinished(on(18, 0, 0)); len(got) != 0 {
		t.Errorf("Unfinished after Done = %+v", got)
	}
	if err := p.SetGoals(nil, now); err != nil || len(p.Tasks) != 1 || p.Tasks[0].Goal != 0 {
		t.Errorf("without goals: %+v, %v", p, err)
	}
	if p.SetGoals([]Goal{{}}, now) == nil || p.SetGoals([]Goal{{Blocks: 9, Name: "x"}}, now) == nil {
		t.Error("a wrong goal gives no error")
	}
}

func TestRoom(t *testing.T) {
	p := &Plan{}
	// 6.5 hours of a day are for work: 4 blocks of 90 minutes.
	if got := p.Room(on(11, 8, 0)); got != 5*4*90 {
		t.Errorf("Room = %d", got)
	}
	if err := p.SetGoals([]Goal{{Blocks: 2, Name: "Export"}}, on(11, 8, 0)); err != nil {
		t.Fatal(err)
	}
	if got := p.Room(on(11, 8, 0)); got != 5*4*90 {
		t.Errorf("Room with goals = %d", got)
	}
	if got := p.Room(on(15, 18, 0)); got != 0 {
		t.Errorf("Room on Friday evening = %d", got)
	}
	if got := p.Room(on(16, 8, 0)); got != 5*4*90 {
		t.Errorf("Room on Saturday = %d", got)
	}
}

func TestWeek(t *testing.T) {
	for day, want := range map[int]int{10: 11, 11: 11, 15: 11, 16: 18, 17: 18, 18: 18} {
		if got := (Hours{}).Week(on(day, 15, 0)); !got.Equal(on(want, 0, 0)) {
			t.Errorf("Week of day %d = %s", day, got)
		}
	}
	saturday := Hours{Days: []time.Weekday{time.Monday, time.Saturday}, End: 1020, Start: 540}
	for day, want := range map[int]int{15: 11, 16: 11, 17: 18} {
		if got := saturday.Week(on(day, 15, 0)); !got.Equal(on(want, 0, 0)) {
			t.Errorf("Week of day %d with work on Saturday = %s", day, got)
		}
	}
}

func TestFreeInTheHoursOfTheUser(t *testing.T) {
	late := Hours{Days: []time.Weekday{time.Tuesday, time.Saturday}, End: 22 * 60, Start: 13 * 60}
	short := Hours{Days: []time.Weekday{time.Monday}, End: 12 * 60, Start: 10 * 60}
	tests := []struct {
		hours   Hours
		minutes int
		name    string
		now     time.Time
		tasks   []Task
		want    time.Time
	}{
		{late, 60, "not a work day", on(11, 9, 0), nil, on(12, 13, 0)},
		{late, 60, "in the evening", on(12, 20, 0), nil, on(12, 20, 0)},
		{late, 60, "work on Saturday", on(12, 21, 30), nil, on(16, 13, 0)},
		{late, 60, "90 minutes stay empty", on(12, 13, 0), []Task{block(Work, on(12, 13, 0), 420)}, on(16, 13, 0)},
		{short, 90, "a short day keeps less time empty", on(11, 8, 0), nil, on(11, 10, 0)},
	}
	for _, tt := range tests {
		p := Plan{Hours: tt.hours, Tasks: tt.tasks}
		if got, ok := p.Free(tt.minutes, tt.now, false); !ok || !got.Equal(tt.want) {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
	p := Plan{Hours: late}
	if got := p.Suggest([]Need{{"a", 60, false}}, on(11, 9, 0)); len(got) != 1 || !got[0].Start.Equal(on(12, 13, 0)) {
		t.Errorf("Suggest = %+v", got)
	}
	// Two days of 9 hours, and 90 minutes of each stay empty.
	if got := p.Room(on(11, 9, 0)); got != 2*5*90 {
		t.Errorf("Room = %d", got)
	}
}

func TestCheckHours(t *testing.T) {
	monday := []time.Weekday{time.Monday}
	for _, good := range []Hours{{Days: monday, End: 24 * 60}, {Days: monday, End: 600, Start: 540}} {
		if err := good.Check(); err != nil {
			t.Errorf("Check(%+v) = %v", good, err)
		}
	}
	for _, bad := range []Hours{{}, {End: 600, Start: 540}, {Days: monday, End: 540, Start: 540}, {Days: monday, End: 585, Start: 540}, {Days: monday, End: 1500}, {Days: monday, End: 600, Start: -15}, {Days: monday, End: 600, Start: 7}, {Days: []time.Weekday{7}, End: 600}, {Days: []time.Weekday{1, 1}, End: 600}} {
		if bad.Check() == nil {
			t.Errorf("Check(%+v) gives no error", bad)
		}
	}
}

func TestSuggest(t *testing.T) {
	now := on(11, 9, 0)
	p := &Plan{Skipped: map[string]time.Time{"no": now, "yesterday": on(10, 9, 0)}, Tasks: []Task{{ID: 1, Item: "planned", Kind: Work, Minutes: 60, Start: on(11, 9, 0), Title: "x"}}}
	got := p.Suggest([]Need{{"hot", 60, true}, {"planned", 60, false}, {"no", 30, false}, {"yesterday", 30, false}, {"a", 30, false}, {"b", 30, false}, {"c", 30, false}, {"d", 30, false}}, now)
	if len(got) != maxSuggestions || got[0].Item != "hot" || !got[0].Start.Equal(on(11, 10, 0)) || got[1].Item != "yesterday" || !got[1].Start.Equal(on(11, 11, 0)) {
		t.Errorf("Suggest = %+v", got)
	}
	if len(p.Tasks) != 1 {
		t.Error("Suggest changed the plan")
	}
}

func TestWrongTasks(t *testing.T) {
	p, now := &Plan{}, on(11, 9, 0)
	for _, bad := range []Task{{Kind: Work, Minutes: 60}, {Kind: "party", Minutes: 60, Title: "x"}, {Kind: Work, Title: "x"}, block(Work, on(11, 23, 30), 60)} {
		if _, _, err := p.Add(bad, now); err == nil {
			t.Errorf("Add(%+v) gives no error", bad)
		}
	}
	if _, _, err := p.Add(Task{Item: "a", Kind: Work, Minutes: 30, Title: "x"}, now); err != nil {
		t.Error(err)
	}
	if _, _, err := p.Add(Task{Item: "a", Kind: Work, Minutes: 30, Title: "x"}, now); err == nil {
		t.Error("an item is in the plan two times")
	}
	if _, err := p.Move(99, now, 30, now); err == nil {
		t.Error("Move of an unknown task gives no error")
	}
}

func TestImport(t *testing.T) {
	now := time.Date(2027, 1, 11, 10, 0, 0, 0, time.Local)
	at := func(day, hour int) time.Time { return time.Date(2027, 1, day, hour, 0, 0, 0, time.Local) }
	meeting := func(uid string, start time.Time) Task {
		return Task{Kind: Meeting, Minutes: 60, Start: start, Title: "Call", UID: uid}
	}
	p := &Plan{Skipped: map[string]time.Time{}}
	for _, one := range []Task{meeting("a", at(8, 9)), meeting("a", at(12, 9)), meeting("a", at(13, 9)), meeting("b", at(12, 14)), {Kind: Meeting, Minutes: 60, Start: at(12, 16), Title: "By hand"}, {Kind: GoalTime, Minutes: 90, Start: at(13, 11), Title: "Export"}} {
		if _, _, err := p.Add(one, at(8, 8)); err != nil {
			t.Fatal(err)
		}
	}
	// The file moved the meeting of the 13th, cancelled c, and does not know b.
	moved := p.Import([]Task{meeting("a", at(12, 9)), meeting("a", at(13, 11))}, []string{"a", "c"}, now)
	var got []string
	for _, one := range p.Tasks {
		got = append(got, fmt.Sprintf("%d %s%s %s", one.ID, one.Title, one.UID, one.Start.Format("02 15")))
	}
	want := []string{"1 Calla 08 09", "2 Calla 12 09", "4 Callb 12 14", "5 By hand 12 16", "6 Export 11 10", "7 Calla 13 11"}
	if !slices.Equal(got, want) || len(moved) != 1 || moved[0].ID != 6 {
		t.Errorf("tasks = %q, want %q, moved %+v", got, want, moved)
	}
}

func TestNoTaskInThePast(t *testing.T) {
	now := on(12, 22, 35)
	tests := []struct {
		name  string
		start time.Time
		wrong bool
	}{
		{"yesterday", on(11, 11, 0), true},
		{"earlier today", on(12, 11, 0), true},
		{"it ends now", on(12, 21, 35), true},
		{"it runs now", on(12, 22, 30), false},
		{"later", on(13, 9, 0), false},
		{"no time", time.Time{}, false},
	}
	for _, tt := range tests {
		p := &Plan{}
		if _, _, err := p.Add(block(Work, tt.start, 60), now); (err != nil) != tt.wrong {
			t.Errorf("Add, %s: %v", tt.name, err)
		}
		p = &Plan{Tasks: []Task{{ID: 1, Kind: Work, Minutes: 60, Start: on(14, 9, 0), Title: "x"}}}
		if _, err := p.Move(1, tt.start, 60, now); (err != nil) != tt.wrong {
			t.Errorf("Move, %s: %v", tt.name, err)
		}
	}
	// The user can correct the length of a task that is over.
	p := &Plan{Tasks: []Task{{ID: 1, Kind: Work, Minutes: 60, Start: on(12, 9, 0), Title: "x"}}}
	if _, err := p.Move(1, on(12, 9, 0), 90, now); err != nil {
		t.Errorf("Move with the same start: %v", err)
	}
}

func TestImportKeepsTheProject(t *testing.T) {
	now := on(11, 10, 0)
	call := Task{Kind: Meeting, Minutes: 60, Start: on(12, 9, 0), Title: "Call", UID: "a"}
	p := &Plan{Tasks: []Task{call}}
	p.Tasks[0].ID, p.Tasks[0].Project = 1, 7
	p.Import([]Task{call}, []string{"a"}, now)
	if len(p.Tasks) != 1 || p.Tasks[0].Project != 7 {
		t.Errorf("tasks = %+v", p.Tasks)
	}
}

func TestPutGoalKeepsTheOtherGoals(t *testing.T) {
	now := time.Date(2027, 1, 11, 10, 0, 0, 0, time.Local)
	var p Plan
	if err := p.SetGoals([]Goal{{Blocks: 2, Name: "Export", Project: 3}, {Name: "Desk"}}, now); err != nil {
		t.Fatal(err)
	}
	// The user removed one part of the time, so it must not come back.
	p.Remove(2)
	goals, tasks := slices.Clone(p.Goals), slices.Clone(p.Tasks)
	g, err := p.PutGoal(Goal{Blocks: 1, Name: "Release"}, now)
	if err != nil || g.ID != 3 || !g.Week.Equal(Day(now)) {
		t.Fatalf("PutGoal = %+v, %v", g, err)
	}
	if !slices.Equal(p.Goals[:2], goals) || !slices.Equal(p.Tasks[:1], tasks) || len(p.Goals) != 3 || len(p.Tasks) != 2 || p.Tasks[1].Goal != 3 {
		t.Errorf("after a new goal: %+v, %+v", p.Goals, p.Tasks)
	}
	g.Blocks, g.Name = 0, "Release 0.2"
	if _, err := p.PutGoal(g, now); err != nil || !slices.Equal(p.Goals[:2], goals) || !slices.Equal(p.Tasks, tasks) || p.Goals[2].Name != "Release 0.2" {
		t.Errorf("after a change: %+v, %+v, %v", p.Goals, p.Tasks, err)
	}
	for _, bad := range []Goal{{}, {Blocks: 3, Name: "x"}, {Blocks: -1, Name: "x"}} {
		if _, err := p.PutGoal(bad, now); err == nil {
			t.Errorf("PutGoal(%+v) gives no error", bad)
		}
	}
}
