package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/plan"
)

const maxTitle = 200

// AgentPlan changes the plan for an agent. It is not a part of App, because the window gives all methods of App to the page.
type AgentPlan struct {
	agent string
	app   *App
	title Title
}

// Title gives the title of a task as the agent can see it. It gives false when the agent must not know about the task.
type Title func(plan.Task) (string, bool)

// PlanChange is what an agent changed. It has no text, because the titles in it can be private.
type PlanChange struct {
	did  action
	Goal plan.Goal
	// Kept is the time in the calendar for a goal that the agent added or changed.
	Kept  []plan.Task
	Moved []plan.Task
	// noGoal is true when the task left its goal, because the goal is in a different project.
	noGoal bool
	// project is the name of the new project of the task.
	project string
	Task    plan.Task
}

// PlanUndo has the rows of a change before and after it. The undo brings the rows of Before back.
type PlanUndo struct {
	After, Before plan.Plan
}

// TaskRef names a task, a goal or a project. A number alone is not enough, because a new task can get the number of a removed
// one, and a new project can get the number of one that the user reversed.
type TaskRef struct {
	ID    int64
	Title string
}

// TaskChange has only what changes. A Goal of 0 takes the task out of its goal, and a Start of "free" is the first free time.
type TaskChange struct {
	Goal    *int64
	Minutes int
	Start   string
}

// GoalChange has only what changes.
type GoalChange struct {
	Hours *float64
	Title string
}

type action string

const (
	added       action = "added"
	changed     action = "changed"
	finished    action = "finished"
	goalAdded   action = "added the goal"
	goalChanged action = "changed the goal"
	moved       action = "moved"
	projectSet  action = "put in a project"
	skipped     action = "skipped"
	takenOut    action = "took out"
)

func NewAgentPlan(st *store.Store, agent string, title Title) *AgentPlan {
	return &AgentPlan{agent: agent, app: New(st, Options{}), title: title}
}

// AddGoal does not use SetGoals, which replaces all goals of the week.
func (a *AgentPlan) AddGoal(ctx context.Context, title string, hours float64) (PlanChange, error) {
	name, err := agentTitle(title)
	if err != nil {
		return PlanChange{}, err
	}
	blocks, err := blocksOf(hours)
	if err != nil {
		return PlanChange{}, err
	}
	return a.edit(ctx, func(p *plan.Plan) (PlanChange, error) {
		return a.putGoal(p, plan.Goal{Blocks: blocks, Name: name}, goalAdded)
	})
}

func (a *AgentPlan) AddTask(ctx context.Context, n NewTask) (PlanChange, error) {
	var err error
	if n.Title, err = agentTitle(n.Title); err != nil {
		return PlanChange{}, err
	}
	t, err := a.app.newTask(ctx, n)
	if err != nil {
		return PlanChange{}, err
	}
	return a.add(ctx, t)
}

func (a *AgentPlan) ChangeGoal(ctx context.Context, ref TaskRef, to GoalChange) (PlanChange, error) {
	if to == (GoalChange{}) {
		return PlanChange{}, errors.New("Give a new title or new hours.")
	}
	name, err := agentTitle(to.Title)
	if err != nil {
		return PlanChange{}, err
	}
	return a.edit(ctx, func(p *plan.Plan) (PlanChange, error) {
		g := a.findGoal(p, ref)
		if g.ID == 0 {
			return PlanChange{}, errors.New("No goal of this week has this number and this title. Use get_plan again.")
		}
		g.Name = cmp.Or(name, g.Name)
		if to.Hours != nil {
			if g.Blocks, err = blocksOf(*to.Hours); err != nil {
				return PlanChange{}, err
			}
		}
		return a.putGoal(p, g, goalChanged)
	})
}

func (a *AgentPlan) ChangeTask(ctx context.Context, ref TaskRef, to TaskChange) (PlanChange, error) {
	if to == (TaskChange{}) {
		return PlanChange{}, errors.New("Give a new time, a new length or a goal.")
	}
	return a.edit(ctx, func(p *plan.Plan) (PlanChange, error) {
		t, err := a.find(p, ref)
		if err != nil {
			return PlanChange{}, err
		}
		if to.Goal != nil {
			if err := a.link(p, t, *to.Goal); err != nil {
				return PlanChange{}, err
			}
		}
		was, minutes := t.Start, cmp.Or(to.Minutes, t.Minutes)
		start, err := a.newStart(p, t, to.Start, minutes)
		if err != nil {
			return PlanChange{}, err
		}
		c := PlanChange{did: changed}
		if !start.Equal(was) {
			c.did = moved
		}
		if c.Moved, err = p.Move(ref.ID, start, minutes, a.app.now()); err != nil {
			return PlanChange{}, err
		}
		c.Task = *p.Find(ref.ID)
		c.Goal = goalOf(p, c.Task.Goal)
		return c, nil
	})
}

// FinishTask also finishes the item of the task. The store does this in the same step, so that Undo can reverse both.
func (a *AgentPlan) FinishTask(ctx context.Context, ref TaskRef) (PlanChange, error) {
	return a.edit(ctx, func(p *plan.Plan) (PlanChange, error) {
		t, err := a.find(p, ref)
		if err != nil {
			return PlanChange{}, err
		}
		if t.Kind == plan.Meeting {
			return PlanChange{}, errors.New("Zingatia cannot finish a meeting.")
		}
		t.Done = a.app.now()
		return PlanChange{Task: *t, did: finished}, nil
	})
}

func (a *AgentPlan) PlanItem(ctx context.Context, key, start string, minutes int) (PlanChange, error) {
	t, err := a.app.itemTask(ctx, key, start, minutes)
	if err != nil {
		return PlanChange{}, err
	}
	return a.add(ctx, t)
}

// SetProject changes the plan in the same way as App.TaskProject. An item has the project of its place, so AgentChoices moves it.
func (a *AgentPlan) SetProject(ctx context.Context, ref TaskRef, project int64) (PlanChange, error) {
	c, err := a.app.st.Choices(ctx)
	if err != nil {
		return PlanChange{}, err
	}
	name := ""
	if project != 0 {
		p := c.Project(project)
		if p == nil {
			return PlanChange{}, errWrongProject
		}
		name = p.Name
	}
	return a.edit(ctx, func(p *plan.Plan) (PlanChange, error) {
		t, err := a.find(p, ref)
		switch {
		case err != nil:
			return PlanChange{}, err
		case t.Item != "":
			return PlanChange{}, errors.New("This task is an item. Give the key of the item, and not the number of the task.")
		case t.Kind == plan.GoalTime:
			return PlanChange{}, errors.New("This is the time for a goal. The user can change the project of a goal in the app.")
		}
		goal := t.Goal
		setProject(p, t, project)
		return PlanChange{Task: *t, did: projectSet, noGoal: goal != t.Goal, project: name}, nil
	})
}

func (a *AgentPlan) SkipItem(ctx context.Context, key string) (PlanChange, error) {
	it, err := a.app.find(ctx, key)
	if err != nil {
		return PlanChange{}, err
	}
	title, err := a.app.itemTitle(ctx, it)
	if err != nil {
		return PlanChange{}, err
	}
	return a.edit(ctx, func(p *plan.Plan) (PlanChange, error) {
		if slices.ContainsFunc(p.Tasks, func(t plan.Task) bool { return t.Item == key && t.Done.IsZero() }) {
			return PlanChange{}, errors.New("This item is in the plan. Use unplan_task.")
		}
		p.Skipped[key] = plan.Day(a.app.now())
		return PlanChange{Task: plan.Task{Item: key, Title: title}, did: skipped}, nil
	})
}

// Undo reverses the last change of the plan only when an agent made it.
func (a *AgentPlan) Undo(ctx context.Context) (PlanUndo, error) {
	before, after, found, err := a.app.st.UndoAgentPlan(ctx)
	if err == nil && !found {
		err = errors.New("There is no change of an agent to undo. Only the user can undo their own changes.")
	}
	return PlanUndo{After: after, Before: before}, err
}

// UnplanTask changes the plan in the same way as App.Unplan.
func (a *AgentPlan) UnplanTask(ctx context.Context, ref TaskRef) (PlanChange, error) {
	return a.edit(ctx, func(p *plan.Plan) (PlanChange, error) {
		t, err := a.find(p, ref)
		if err != nil {
			return PlanChange{}, err
		}
		was := *t
		a.app.takeOut(p, t)
		return PlanChange{Task: was, did: takenOut}, nil
	})
}

// Text says what the agent did, without the name of the agent. It shows only the titles that title gives.
func (c PlanChange) Text(title Title) string {
	name := quoted(title, c.Task)
	var text string
	switch {
	case c.did == goalAdded, c.did == goalChanged:
		return fmt.Sprintf("%s %s. %s", c.did, goalName(title, c.Goal), keptText(c))
	case c.did == finished && c.Task.Start.IsZero():
		return fmt.Sprintf("finished %s.", name)
	case c.did == finished:
		return fmt.Sprintf("finished %s: %s.", name, span(c.Task))
	case c.did == projectSet:
		return c.projectText(name, title)
	case c.did == skipped:
		return fmt.Sprintf("skipped %s. Zingatia does not suggest it again today.", name)
	case c.did == takenOut && c.Task.Item != "":
		return fmt.Sprintf("took %s out of %s. Zingatia does not suggest it again today.", name, cmp.Or(span(c.Task), "the plan"))
	case c.did == takenOut && c.Task.Kind == plan.Work:
		return fmt.Sprintf("took %s out of %s. It has no time now.", name, span(c.Task))
	case c.did == takenOut:
		return fmt.Sprintf("removed %s from %s.", name, span(c.Task))
	case c.did == added && c.Task.Start.IsZero():
		text = fmt.Sprintf("added %s without a time.", name)
	case c.did == added:
		text = fmt.Sprintf("planned %s for %s.", name, span(c.Task))
	case c.did == moved:
		text = fmt.Sprintf("moved %s to %s.", name, span(c.Task))
	case c.Task.Start.IsZero():
		text = fmt.Sprintf("changed %s: %d minutes, without a time.", name, c.Task.Minutes)
	default:
		text = fmt.Sprintf("changed %s: %s.", name, span(c.Task))
	}
	switch {
	case c.Goal.ID != 0:
		text += fmt.Sprintf(" It belongs to the goal %s.", goalName(title, c.Goal))
	case c.did == changed && c.Task.Kind == plan.Work:
		text += " It belongs to no goal."
	}
	for _, m := range c.Moved {
		if m.Start.IsZero() {
			text += fmt.Sprintf(" There is no free time for the goal %s now.", quoted(title, m))
			continue
		}
		text += fmt.Sprintf(" The time for the goal %s moved to %s.", quoted(title, m), span(m))
	}
	return text
}

// Text says what the undo changed, as PlanChange.Text does.
func (u PlanUndo) Text(title Title) string {
	text := "reversed the last change of an agent."
	for _, g := range u.Before.Goals {
		text += fmt.Sprintf(" The goal %s is as it was.", goalName(title, g))
	}
	for _, g := range u.After.Goals {
		if goalOf(&u.Before, g.ID).ID == 0 {
			text += fmt.Sprintf(" The goal %s is not in the plan now.", goalName(title, g))
		}
	}
	for _, t := range u.Before.Tasks {
		name := quoted(title, t)
		switch {
		case movedProject(u.After.Find(t.ID), t):
			text += fmt.Sprintf(" %s has its old project again.", name)
		case t.Start.IsZero():
			text += fmt.Sprintf(" %s is in the plan again, without a time.", name)
		case t.Kind == plan.GoalTime:
			text += fmt.Sprintf(" The time for the goal %s is %s again.", name, span(t))
		default:
			text += fmt.Sprintf(" %s is on %s again.", name, span(t))
		}
	}
	for _, t := range u.After.Tasks {
		if u.Before.Find(t.ID) == nil && t.Kind != plan.GoalTime {
			text += fmt.Sprintf(" %s is not in the plan now.", quoted(title, t))
		}
	}
	if len(u.After.Skipped) > 0 && len(u.Before.Tasks) == 0 {
		text += " Zingatia can suggest the item again."
	}
	return text
}

func (c PlanChange) projectText(name string, title Title) string {
	text := fmt.Sprintf("took %s out of its project.", name)
	if c.project != "" {
		text = fmt.Sprintf("put %s in the project %s.", name, quoted(title, plan.Task{Title: c.project}))
	}
	if c.noGoal {
		text += " It belongs to no goal now."
	}
	return text
}

// movedProject tells if a change gave the task a different project and nothing else that the calendar shows.
func movedProject(after *plan.Task, before plan.Task) bool {
	return after != nil && after.Project != before.Project && after.Start.Equal(before.Start) && after.Minutes == before.Minutes && after.Done.Equal(before.Done)
}

var errWrongTask = errors.New("No task has this number and this title. Use get_plan again.")

func (a *AgentPlan) add(ctx context.Context, t plan.Task) (PlanChange, error) {
	return a.edit(ctx, func(p *plan.Plan) (PlanChange, error) {
		if err := a.checkGoal(p, t.Goal); err != nil {
			return PlanChange{}, err
		}
		id, goals, err := p.Add(t, a.app.now())
		if err != nil {
			return PlanChange{}, err
		}
		return PlanChange{Goal: goalOf(p, t.Goal), Moved: goals, Task: *p.Find(id), did: added}, nil
	})
}

func (a *AgentPlan) edit(ctx context.Context, run func(*plan.Plan) (PlanChange, error)) (PlanChange, error) {
	var c PlanChange
	err := a.app.st.EditPlanAs(ctx, a.agent, func(p *plan.Plan) (_ string, err error) {
		c, err = run(p)
		return c.Text(fullTitle), err
	})
	return c, err
}

// find gives the same error for a hidden task and for a missing one.
func (a *AgentPlan) find(p *plan.Plan, ref TaskRef) (*plan.Task, error) {
	t := p.Find(ref.ID)
	if t == nil {
		return nil, errWrongTask
	}
	if title, ok := a.title(*t); !ok || title != strings.TrimSpace(ref.Title) {
		return nil, errWrongTask
	}
	if !t.Done.IsZero() {
		return nil, errors.New("You cannot change a finished task.")
	}
	return t, nil
}

func (a *AgentPlan) findGoal(p *plan.Plan, ref TaskRef) plan.Goal {
	for _, g := range p.GoalsOf(p.Hours.Week(a.app.now())) {
		if name, _ := a.title(plan.Task{Title: g.Name}); g.ID == ref.ID && name == strings.TrimSpace(ref.Title) {
			return g
		}
	}
	return plan.Goal{}
}

func (a *AgentPlan) putGoal(p *plan.Plan, g plan.Goal, did action) (PlanChange, error) {
	g, err := p.PutGoal(g, a.app.now())
	if err != nil {
		return PlanChange{}, err
	}
	c := PlanChange{Goal: g, did: did}
	for _, t := range p.Tasks {
		if t.Goal == g.ID && t.Kind == plan.GoalTime && t.Done.IsZero() && !t.Start.IsZero() {
			c.Kept = append(c.Kept, t)
		}
	}
	return c, nil
}

func (a *AgentPlan) link(p *plan.Plan, t *plan.Task, goal int64) error {
	if t.Kind != plan.Work {
		return errors.New("Only a task can belong to a goal.")
	}
	if err := a.checkGoal(p, goal); err != nil {
		return err
	}
	link(p, t, goal)
	return nil
}

// checkGoal accepts only the goals of get_plan.
func (a *AgentPlan) checkGoal(p *plan.Plan, id int64) error {
	week := p.GoalsOf(p.Hours.Week(a.app.now()))
	if id != 0 && !slices.ContainsFunc(week, func(g plan.Goal) bool { return g.ID == id }) {
		return errors.New("No goal of this week has this number. Use get_plan again.")
	}
	return nil
}

func (a *AgentPlan) newStart(p *plan.Plan, t *plan.Task, start string, minutes int) (time.Time, error) {
	switch start {
	case "":
		return t.Start, nil
	case "free":
		// The task can also use its own time.
		without := plan.Plan{Hours: p.Hours, Tasks: slices.DeleteFunc(slices.Clone(p.Tasks), func(o plan.Task) bool { return o.ID == t.ID })}
		at, ok := without.Free(minutes, a.app.now(), false)
		if !ok {
			return at, errFull
		}
		return at, nil
	default:
		return parseStart(start)
	}
}

func agentTitle(text string) (string, error) {
	text = strings.TrimSpace(clean.Line(text))
	if len([]rune(text)) > maxTitle {
		return "", fmt.Errorf("A title has at most %d characters.", maxTitle)
	}
	return text, nil
}

func blocksOf(hours float64) (int, error) {
	for n := range plan.MaxBlocks + 1 {
		if hours*60 == float64(n*plan.BlockMinutes) {
			return n, nil
		}
	}
	return 0, errors.New("Zingatia can keep 0, 1.5 or 3 hours for a goal.")
}

func keptText(c PlanChange) string {
	var times []string
	for _, t := range c.Kept {
		times = append(times, span(t))
	}
	if len(times) == 0 {
		return "It has no open time in the calendar."
	}
	return fmt.Sprintf("Its time is %s.", strings.Join(times, ", and "))
}

func goalName(title Title, g plan.Goal) string {
	return quoted(title, plan.Task{Title: g.Name})
}

// fullTitle is for the user, who sees each title.
func fullTitle(t plan.Task) (string, bool) {
	return clean.Line(t.Title), true
}

func quoted(title Title, t plan.Task) string {
	name, ok := title(t)
	if !ok {
		return "a task"
	}
	return "“" + name + "”"
}

// span has the year, because the user must see a wrong day at once.
func span(t plan.Task) string {
	if t.Start.IsZero() {
		return ""
	}
	return t.Start.Format("Monday 2 January 2006, 15:04") + " to " + t.End().Format("15:04")
}

func goalOf(p *plan.Plan, id int64) plan.Goal {
	for _, g := range p.Goals {
		if g.ID == id {
			return g
		}
	}
	return plan.Goal{}
}
