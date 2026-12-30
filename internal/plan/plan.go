// Package plan puts work into the free time of a week. It only suggests: the user accepts, moves and removes.
package plan

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"
)

type Kind string

const (
	// GoalTime is time that the planner keeps for a goal.
	GoalTime Kind = "goal"
	Meeting  Kind = "meeting"
	Work     Kind = "task"
)

const (
	BlockMinutes = 90
	MaxBlocks    = 2

	maxSuggestions = 5
	quarter        = 15
	searchDays     = 28
)

// Plan is all that the user planned. The clock times have no time zone: 9:00 stays 9:00 on a journey.
type Plan struct {
	Goals []Goal
	Hours Hours
	// Skipped has the items that the user does not want to see as a suggestion, with the day of that choice.
	Skipped map[string]time.Time
	Tasks   []Task
}

type Goal struct {
	// Blocks is the number of blocks of 90 minutes to keep in the calendar.
	Blocks  int
	ID      int64
	Name    string
	Project int64
	// Week is the Monday of the week.
	Week time.Time
}

type Task struct {
	Done    time.Time
	Goal    int64
	ID      int64
	Item    string
	Kind    Kind
	Minutes int
	// Project is what the user chose for this task. A task of an item uses the project of its chat or repository first.
	Project int64
	// Start is zero for a task without a time.
	Start time.Time
	Title string
	// UID is the ID of a meeting in the calendar file that it comes from.
	UID string
}

// A Need is an item that waits for the user, the most important one first.
type Need struct {
	Item    string
	Minutes int
	Urgent  bool
}

type Suggestion struct {
	Need
	Start time.Time
}

// Day gives the start of a day.
func Day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func (t Task) End() time.Time {
	return t.Start.Add(time.Duration(t.Minutes) * time.Minute)
}

// Add gives the task a number. A task with a time moves the goal time that is in its way.
func (p *Plan) Add(t Task, now time.Time) (int64, []Task, error) {
	if err := t.check(); err != nil {
		return 0, nil, err
	}
	if t.over(now) {
		return 0, nil, errOver
	}
	if t.Item != "" && slices.ContainsFunc(p.Tasks, func(o Task) bool { return o.Item == t.Item && o.Done.IsZero() }) {
		return 0, nil, errors.New("This item is in your plan already.")
	}
	for _, o := range p.Tasks {
		t.ID = max(t.ID, o.ID)
	}
	t.ID++
	p.Tasks = append(p.Tasks, t)
	return t.ID, p.makeRoom(t, now), nil
}

// Free gives the first free time from now. Urgent work can use the empty minutes of a day and the time of a goal.
func (p *Plan) Free(minutes int, now time.Time, urgent bool) (time.Time, bool) {
	return p.free(minutes, now, now.AddDate(0, 0, searchDays), urgent)
}

func (p *Plan) Find(id int64) *Task {
	for i := range p.Tasks {
		if p.Tasks[i].ID == id {
			return &p.Tasks[i]
		}
	}
	return nil
}

// Import puts the meetings of a calendar file in the plan, and removes the ones that the file changed or cancelled. Uids has
// all events of the file. A meeting of an earlier day and a meeting from another file stay. It gives the goal time that moved.
func (p *Plan) Import(meetings []Task, uids []string, now time.Time) []Task {
	known, wanted := map[string]bool{}, map[Task]bool{}
	for _, uid := range uids {
		known[uid] = true
	}
	for _, m := range meetings {
		wanted[m] = true
	}
	today := Day(now)
	var last int64
	p.Tasks = slices.DeleteFunc(p.Tasks, func(t Task) bool {
		last = max(last, t.ID)
		if t.UID == "" || !known[t.UID] || t.Start.Before(today) {
			return false
		}
		// The file knows no numbers and no projects of Zingatia.
		t.ID, t.Project = 0, 0
		stays := wanted[t]
		delete(wanted, t)
		return !stays
	})
	moved := map[int64]bool{}
	for _, m := range meetings {
		if !wanted[m] {
			continue
		}
		delete(wanted, m)
		last++
		m.ID = last
		p.Tasks = append(p.Tasks, m)
		for _, g := range p.makeRoom(m, now) {
			moved[g.ID] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(p.Tasks), func(t Task) bool { return !moved[t.ID] })
}

func (p *Plan) GoalsOf(week time.Time) []Goal {
	return slices.DeleteFunc(slices.Clone(p.Goals), func(g Goal) bool { return !g.Week.Equal(week) })
}

// Move gives a task a time, and moves the goal time that is in its way.
func (p *Plan) Move(id int64, start time.Time, minutes int, now time.Time) ([]Task, error) {
	t := p.Find(id)
	if t == nil {
		return nil, errNoTask
	}
	changed := *t
	changed.Start, changed.Minutes = start, minutes
	if err := changed.check(); err != nil {
		return nil, err
	}
	// With the same start, the user only corrects the length.
	if !start.Equal(t.Start) && changed.over(now) {
		return nil, errOver
	}
	*t = changed
	return p.makeRoom(changed, now), nil
}

// PutGoal adds a goal to this week, or changes the one with the same number. The other goals and their time stay as they are.
func (p *Plan) PutGoal(g Goal, now time.Time) (Goal, error) {
	if err := g.check(); err != nil {
		return g, err
	}
	g.Week = p.Hours.Week(now)
	at := slices.IndexFunc(p.Goals, func(o Goal) bool { return o.ID == g.ID && o.Week.Equal(g.Week) })
	if at < 0 {
		g.ID = p.lastGoal() + 1
		p.Goals = append(p.Goals, g)
	} else {
		p.Goals[at] = g
	}
	p.keepTime(g, now)
	return g, nil
}

func (p *Plan) Remove(id int64) {
	p.Tasks = slices.DeleteFunc(p.Tasks, func(t Task) bool { return t.ID == id })
}

// Room gives the free minutes for goals from now to the end of the work week. The time that goals have already counts as free.
func (p *Plan) Room(now time.Time) int {
	without := Plan{Hours: p.Hours, Tasks: slices.DeleteFunc(slices.Clone(p.Tasks), func(t Task) bool { return t.Kind == GoalTime && t.Done.IsZero() })}
	room, end := 0, p.Hours.Week(now).AddDate(0, 0, 7)
	for {
		start, ok := without.free(BlockMinutes, now, end, false)
		if !ok {
			return room
		}
		room += BlockMinutes
		without.Tasks = append(without.Tasks, Task{Minutes: BlockMinutes, Start: start})
	}
}

// SetGoals replaces the goals of this week and keeps time for them. The time that a goal has already stays where it is.
func (p *Plan) SetGoals(goals []Goal, now time.Time) error {
	week := p.Hours.Week(now)
	last := p.lastGoal()
	for i := range goals {
		g := &goals[i]
		if err := g.check(); err != nil {
			return err
		}
		g.Week = week
		if !slices.ContainsFunc(p.Goals, func(o Goal) bool { return o.ID == g.ID && o.Week.Equal(week) }) {
			last++
			g.ID = last
		}
	}
	p.Goals = slices.DeleteFunc(p.Goals, func(g Goal) bool { return g.Week.Equal(week) })
	p.Goals = append(p.Goals, goals...)
	known := func(id int64) bool { return slices.ContainsFunc(p.Goals, func(g Goal) bool { return g.ID == id }) }
	p.Tasks = slices.DeleteFunc(p.Tasks, func(t Task) bool { return t.Kind == GoalTime && t.Done.IsZero() && !known(t.Goal) })
	for i, t := range p.Tasks {
		if !known(t.Goal) {
			p.Tasks[i].Goal = 0
		}
	}
	for _, g := range goals {
		p.keepTime(g, now)
	}
	return nil
}

// Suggest gives a time to the first items that have none. It changes nothing in the plan.
func (p *Plan) Suggest(needs []Need, now time.Time) []Suggestion {
	draft := Plan{Hours: p.Hours, Tasks: slices.Clone(p.Tasks)}
	var out []Suggestion
	for _, n := range needs {
		if len(out) == maxSuggestions {
			break
		}
		if day, ok := p.Skipped[n.Item]; ok && Day(day).Equal(Day(now)) {
			continue
		}
		if slices.ContainsFunc(p.Tasks, func(t Task) bool { return t.Item == n.Item && t.Done.IsZero() }) {
			continue
		}
		start, ok := draft.Free(n.Minutes, now, n.Urgent)
		if !ok {
			continue
		}
		out = append(out, Suggestion{Need: n, Start: start})
		draft.Tasks = append(draft.Tasks, Task{Minutes: n.Minutes, Start: start})
	}
	return out
}

// Unfinished gives the goals of the last week with goals that still have work. A goal without tasks has work.
func (p *Plan) Unfinished(week time.Time) []Goal {
	var last time.Time
	for _, g := range p.Goals {
		if g.Week.Before(week) && g.Week.After(last) {
			last = g.Week
		}
	}
	return slices.DeleteFunc(p.GoalsOf(last), func(g Goal) bool {
		done, all := p.Progress(g.ID)
		return all > 0 && done == all
	})
}

// Progress counts the tasks of a goal. The time that the planner keeps is not a task.
func (p *Plan) Progress(goal int64) (done, all int) {
	for _, t := range p.Tasks {
		if t.Goal == goal && t.Kind == Work {
			all++
			if !t.Done.IsZero() {
				done++
			}
		}
	}
	return done, all
}

var (
	errNoTask = errors.New("This task is not in your plan now.")
	errOver   = errors.New("This time is over. Choose a later time.")
)

func (g Goal) check() error {
	if g.Name == "" || g.Blocks < 0 || g.Blocks > MaxBlocks {
		return errors.New("Give each goal a name and a time.")
	}
	return nil
}

func (p *Plan) lastGoal() int64 {
	last := int64(0)
	for _, g := range p.Goals {
		last = max(last, g.ID)
	}
	return last
}

func (t Task) check() error {
	switch {
	case t.Title == "":
		return errors.New("Give the task a name.")
	case t.Kind != Work && t.Kind != Meeting && t.Kind != GoalTime:
		return fmt.Errorf("Zingatia does not know the kind %q.", t.Kind)
	case t.Minutes < quarter || t.Minutes > 24*60:
		return errors.New("Give the task a time from 15 minutes to 24 hours.")
	case !t.Start.IsZero() && t.End().After(Day(t.Start).AddDate(0, 0, 1)):
		return errors.New("A task must end on the same day.")
	}
	return nil
}

// over is false for a task that runs now, so the user can plan the work that they do at this moment.
func (t Task) over(now time.Time) bool {
	return !t.Start.IsZero() && !t.End().After(now)
}

// makeRoom moves the goal time that a task needs to the next free time. Without a free time, it has no time after that.
func (p *Plan) makeRoom(t Task, now time.Time) []Task {
	if t.Start.IsZero() || t.Kind == GoalTime {
		return nil
	}
	var moved []Task
	for i := range p.Tasks {
		o := &p.Tasks[i]
		if o.Kind != GoalTime || !o.Done.IsZero() || o.Start.IsZero() || !overlap(*o, t.Start, t.End()) {
			continue
		}
		o.Start = time.Time{}
		if start, ok := p.Free(o.Minutes, now, false); ok {
			o.Start = start
		}
		moved = append(moved, *o)
	}
	return moved
}

func (p *Plan) keepTime(g Goal, now time.Time) {
	have := 0
	for i := len(p.Tasks) - 1; i >= 0; i-- {
		t := &p.Tasks[i]
		if t.Kind != GoalTime || t.Goal != g.ID {
			continue
		}
		if have++; have > g.Blocks && t.Done.IsZero() {
			p.Tasks = slices.Delete(p.Tasks, i, i+1)
			continue
		}
		t.Title = g.Name
	}
	for ; have < g.Blocks; have++ {
		start, ok := p.Free(BlockMinutes, now, false)
		if !ok {
			return
		}
		// The time is free, so Add moves nothing.
		_, _, _ = p.Add(Task{Goal: g.ID, Kind: GoalTime, Minutes: BlockMinutes, Start: start, Title: g.Name}, now)
	}
}

func (p *Plan) free(minutes int, now, end time.Time, urgent bool) (time.Time, bool) {
	hours := p.Hours.OrDefault()
	for day := Day(now); day.Before(end); day = day.AddDate(0, 0, 1) {
		if !hours.Works(day) {
			continue
		}
		var busy []Task
		used := 0
		for _, t := range p.Tasks {
			if t.Start.IsZero() || !Day(t.Start).Equal(day) || urgent && t.Kind == GoalTime && t.Done.IsZero() {
				continue
			}
			busy = append(busy, t)
			from := minuteOf(t.Start)
			used += max(0, min(from+t.Minutes, hours.End)-max(from, hours.Start))
		}
		if !urgent && used+minutes > hours.room() {
			continue
		}
		from := hours.Start
		if day.Equal(Day(now)) {
			from = max(from, (minuteOf(now)+quarter-1)/quarter*quarter)
		}
		slices.SortFunc(busy, func(a, b Task) int { return cmp.Compare(a.Start.Unix(), b.Start.Unix()) })
		for _, t := range busy {
			if start := at(day, from); overlap(t, start, at(day, from+minutes)) {
				from = (minuteOf(t.Start) + t.Minutes + quarter - 1) / quarter * quarter
			}
		}
		if from+minutes <= hours.End {
			return at(day, from), true
		}
	}
	return time.Time{}, false
}

func overlap(t Task, start, end time.Time) bool {
	return t.Start.Before(end) && t.End().After(start)
}

func minuteOf(t time.Time) int {
	return t.Hour()*60 + t.Minute()
}

// at uses the clock and not a duration, so a day with a clock change also starts at the correct time.
func at(day time.Time, minute int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, minute, 0, 0, day.Location())
}
