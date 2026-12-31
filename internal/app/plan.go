package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/plan"
)

const (
	dayLayout   = "2006-01-02"
	startLayout = "2006-01-02T15:04"

	messageMinutes = 30
	workMinutes    = 60
)

// Calendar is the plan with the suggestions of today. A day is a text such as 2027-01-11, and a time is the minute of the day.
type Calendar struct {
	// AgentChange is the last change of the plan when an agent made it, as a sentence.
	AgentChange string `json:"agentChange"`

	AskGoals bool        `json:"askGoals"`
	Blocks   []Block     `json:"blocks"`
	Goals    []Goal      `json:"goals"`
	Hours    plan.Hours  `json:"hours"`
	Minute   int         `json:"minute"`
	NoTime   []Unplanned `json:"noTime"`
	// Room is the number of free hours for goals in this week.
	Room  float64 `json:"room"`
	Today string  `json:"today"`
	Week  string  `json:"week"`
}

// A Block is a task with a time, or a suggestion. A suggestion has no ID.
type Block struct {
	// Imported and Key are for zing: a meeting of a calendar file is private for an agent, and Item is empty when the page has no such item.
	Imported  bool   `json:"-"`
	Key       string `json:"-"`
	Day       string `json:"day"`
	Done      bool   `json:"done"`
	From      int    `json:"from"`
	Goal      int64  `json:"goal"`
	GoalName  string `json:"goalName"`
	ID        int64  `json:"id"`
	Item      string `json:"item"`
	Kind      string `json:"kind"`
	Note      string `json:"note"`
	Place     string `json:"place"`
	Project   int64  `json:"project"`
	Source    string `json:"source"`
	Suggested bool   `json:"suggested"`
	Title     string `json:"title"`
	To        int    `json:"to"`
	Urgent    bool   `json:"urgent"`
}

type Goal struct {
	All     int    `json:"all"`
	Blocks  int    `json:"blocks"`
	Done    int    `json:"done"`
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Project int64  `json:"project"`
}

// Unplanned is work without a time. It has an ID when it is a task, and only an Item when it is not in the plan.
type Unplanned struct {
	Goal    int64  `json:"goal"`
	ID      int64  `json:"id"`
	Item    string `json:"item"`
	Late    bool   `json:"late"`
	Minutes int    `json:"minutes"`
	Place   string `json:"place"`
	Project int64  `json:"project"`
	Source  string `json:"source"`
	Title   string `json:"title"`
	Urgent  bool   `json:"urgent"`
}

type NewTask struct {
	Goal    int64 `json:"goal"`
	Meeting bool  `json:"meeting"`
	Minutes int   `json:"minutes"`
	Project int64 `json:"project"`
	// Start is empty for a task without a time, and "free" for the first free time.
	Start string `json:"start"`
	Title string `json:"title"`
}

func (a *App) AddTask(ctx context.Context, n NewTask) (string, error) {
	t, err := a.newTask(ctx, n)
	if err != nil {
		return "", err
	}
	return a.addTask(ctx, t)
}

func (a *App) Calendar(ctx context.Context) (Calendar, error) {
	p, err := a.st.Plan(ctx)
	if err != nil {
		return Calendar{}, err
	}
	state, err := a.State(ctx)
	if err != nil {
		return Calendar{}, err
	}
	now := a.now()
	week := p.Hours.Week(now)
	asked, err := a.st.GoalsAsked(ctx, week)
	if err != nil {
		return Calendar{}, err
	}
	goals := p.GoalsOf(week)
	c := Calendar{
		AskGoals: len(goals) == 0 && !asked && !week.After(now), Blocks: []Block{}, Goals: showGoals(p, goals), Hours: p.Hours, Minute: minuteOf(now),
		NoTime: []Unplanned{}, Room: float64(p.Room(now)) / 60, Today: now.Format(dayLayout), Week: week.Format(dayLayout),
	}
	items := map[string]Item{}
	for _, it := range state.Items {
		items[it.Key] = it
	}
	projects, err := a.projectsOf(ctx, p, items)
	if err != nil {
		return Calendar{}, err
	}
	for _, t := range p.Tasks {
		late := t.Done.IsZero() && t.Kind == plan.Work && !t.Start.IsZero() && t.Start.Before(plan.Day(now))
		if !t.Start.IsZero() {
			c.Blocks = append(c.Blocks, showTask(p, t, items, projects))
		}
		if late || t.Start.IsZero() && t.Done.IsZero() {
			u := Unplanned{Goal: t.Goal, ID: t.ID, Item: t.Item, Late: late, Minutes: t.Minutes, Project: projectOf(p, t, projects), Title: clean.Line(t.Title)}
			if it, ok := items[t.Item]; ok {
				u.Place, u.Source, u.Urgent = it.From, it.Source, it.Lane == string(core.Urgent)
			}
			c.NoTime = append(c.NoTime, u)
		}
	}
	wanted := needs(p, state, items)
	for _, s := range p.Suggest(wanted, now) {
		b := Block{Item: s.Item, Key: s.Item, Kind: string(plan.Work), Suggested: true, Urgent: s.Urgent}
		b.setTime(s.Start, s.Minutes)
		b.describe(items[s.Item])
		c.Blocks = append(c.Blocks, b)
	}
	for _, n := range wanted {
		if !slices.ContainsFunc(c.Blocks, func(b Block) bool { return b.Suggested && b.Item == n.Item }) {
			it := items[n.Item]
			c.NoTime = append(c.NoTime, Unplanned{Item: n.Item, Minutes: n.Minutes, Place: it.From, Project: it.Project, Source: it.Source, Title: it.Task, Urgent: n.Urgent})
		}
	}
	c.AgentChange, err = a.agentChange(ctx)
	return c, err
}

// CloseGoals stops the question about goals until the next week.
func (a *App) CloseGoals(ctx context.Context) error {
	p, err := a.st.Plan(ctx)
	if err != nil {
		return err
	}
	return a.st.SetGoalsAsked(ctx, p.Hours.Week(a.now()))
}

// DoneTask also finishes the item of the task, because both are the same work.
func (a *App) DoneTask(ctx context.Context, id int64) (string, error) {
	p, err := a.st.Plan(ctx)
	if err != nil {
		return "", err
	}
	t := p.Find(id)
	if t == nil {
		return "", errGone
	}
	if _, err := a.find(ctx, t.Item); err == nil && t.Item != "" {
		if err := a.st.Done(ctx, t.Item); err != nil {
			return "", err
		}
	}
	err = a.st.EditPlan(ctx, func(p *plan.Plan) error {
		t := p.Find(id)
		if t == nil {
			return errGone
		}
		if t.Done.IsZero() {
			t.Done = a.now()
		}
		return nil
	})
	return fmt.Sprintf("Done: %s.", clean.Line(t.Title)), err
}

func (a *App) DropTask(ctx context.Context, id int64) error {
	return a.st.EditPlan(ctx, func(p *plan.Plan) error { p.Remove(id); return nil })
}

// FreeTime tells the user where a new task goes.
func (a *App) FreeTime(ctx context.Context, minutes int) (string, error) {
	p, err := a.st.Plan(ctx)
	if err != nil {
		return "", err
	}
	start, ok := p.Free(minutes, a.now(), false)
	if !ok {
		return "There is no free time in the next 4 weeks.", nil
	}
	return fmt.Sprintf("First free time: %s.", a.when(start)), nil
}

func (a *App) LinkTask(ctx context.Context, id, goal int64) error {
	return a.st.EditPlan(ctx, func(p *plan.Plan) error {
		t := p.Find(id)
		if t == nil || goal != 0 && !slices.ContainsFunc(p.Goals, func(g plan.Goal) bool { return g.ID == goal }) {
			return errGone
		}
		link(p, t, goal)
		return nil
	})
}

func (a *App) MoveTask(ctx context.Context, id int64, start string, minutes int) (string, error) {
	at, err := parseStart(start)
	if err != nil {
		return "", err
	}
	return a.move(ctx, id, func(*plan.Plan, *plan.Task) (time.Time, int, error) { return at, minutes, nil })
}

// NotDone reverses DoneTask, so the item of the task comes back too.
func (a *App) NotDone(ctx context.Context, id int64) error {
	p, err := a.st.Plan(ctx)
	if err != nil {
		return err
	}
	if t := p.Find(id); t != nil && t.Item != "" {
		if err := a.st.Reopen(ctx, t.Item); err != nil {
			return err
		}
	}
	return a.st.EditPlan(ctx, func(p *plan.Plan) error {
		t := p.Find(id)
		if t == nil {
			return errGone
		}
		t.Done = time.Time{}
		return nil
	})
}

// OldGoals gives the goals of the last week that still have work, for the window with the goals of a new week.
func (a *App) OldGoals(ctx context.Context) ([]Goal, error) {
	p, err := a.st.Plan(ctx)
	if err != nil {
		return nil, err
	}
	return showGoals(p, p.Unfinished(p.Hours.Week(a.now()))), nil
}

// PlanItem accepts a suggestion. Without a start, the item goes to the first free time.
func (a *App) PlanItem(ctx context.Context, key, start string, minutes int) (string, error) {
	t, err := a.itemTask(ctx, key, start, minutes)
	if err != nil {
		return "", err
	}
	return a.addTask(ctx, t)
}

// PlanTask gives a task the first free time.
func (a *App) PlanTask(ctx context.Context, id int64) (string, error) {
	return a.move(ctx, id, func(p *plan.Plan, t *plan.Task) (time.Time, int, error) {
		at, ok := p.Free(t.Minutes, a.now(), false)
		if !ok {
			return at, 0, errFull
		}
		return at, t.Minutes, nil
	})
}

// SetGoals saves the goals of the window. Seen has the numbers of the goals that the window had when it opened: an agent
// can add a goal after that, and the user did not remove a goal that the window never showed.
func (a *App) SetGoals(ctx context.Context, goals []Goal, seen []int64) error {
	return a.st.EditPlan(ctx, func(p *plan.Plan) error {
		out := slices.DeleteFunc(p.GoalsOf(p.Hours.Week(a.now())), func(g plan.Goal) bool { return slices.Contains(seen, g.ID) })
		for _, g := range goals {
			out = append(out, plan.Goal{Blocks: g.Blocks, ID: g.ID, Name: strings.TrimSpace(clean.Line(g.Name)), Project: g.Project})
		}
		return p.SetGoals(out, a.now())
	})
}

func (a *App) SkipItem(ctx context.Context, key string) error {
	return a.st.EditPlan(ctx, func(p *plan.Plan) error {
		p.Skipped[key] = plan.Day(a.now())
		return nil
	})
}

// TaskProject puts a task in a project. The goal of a different project then no longer fits, so the task leaves it.
func (a *App) TaskProject(ctx context.Context, id, project int64) error {
	if err := a.checkProject(ctx, project); err != nil {
		return err
	}
	return a.st.EditPlan(ctx, func(p *plan.Plan) error {
		t := p.Find(id)
		if t == nil {
			return errGone
		}
		setProject(p, t, project)
		return nil
	})
}

func (a *App) UndoPlan(ctx context.Context) error {
	found, err := a.st.UndoPlan(ctx)
	if err == nil && !found {
		return errors.New("There is no action to undo.")
	}
	return err
}

// Unplan takes a task out of the calendar. An item goes back to the Inbox, and is no suggestion for the rest of the day.
func (a *App) Unplan(ctx context.Context, id int64) error {
	return a.st.EditPlan(ctx, func(p *plan.Plan) error {
		t := p.Find(id)
		if t == nil {
			return errGone
		}
		a.takeOut(p, t)
		return nil
	})
}

var (
	errFull = errors.New("There is no free time in the next 4 weeks.")
	errGone = errors.New("This task is not in your plan now.")
)

func (a *App) agentChange(ctx context.Context) (string, error) {
	agent, text, err := a.st.AgentChange(ctx)
	if err != nil || agent == "" {
		return "", err
	}
	return clean.Line(agent) + " " + text, nil
}

func (a *App) newTask(ctx context.Context, n NewTask) (plan.Task, error) {
	if err := a.checkProject(ctx, n.Project); err != nil {
		return plan.Task{}, err
	}
	p, err := a.st.Plan(ctx)
	if err != nil {
		return plan.Task{}, err
	}
	if n.Start == "free" {
		at, ok := p.Free(n.Minutes, a.now(), false)
		if !ok {
			return plan.Task{}, errFull
		}
		n.Start = at.Format(startLayout)
	}
	start, err := parseStart(n.Start)
	if err != nil {
		return plan.Task{}, err
	}
	kind := plan.Work
	if n.Meeting {
		kind = plan.Meeting
	}
	title := strings.TrimSpace(clean.Line(n.Title))
	t := plan.Task{Goal: n.Goal, Kind: kind, Minutes: n.Minutes, Project: n.Project, Start: start, Title: title}
	t.Project = cmp.Or(goalProject(p, t.Goal), t.Project)
	return t, nil
}

func (a *App) checkProject(ctx context.Context, id int64) error {
	c, err := a.st.Choices(ctx)
	if err == nil && id != 0 && c.Project(id) == nil {
		return errors.New("This project does not exist now.")
	}
	return err
}

func setProject(p *plan.Plan, t *plan.Task, project int64) {
	t.Project = project
	if of := goalProject(*p, t.Goal); of != 0 && of != project {
		t.Goal = 0
	}
}

func link(p *plan.Plan, t *plan.Task, goal int64) {
	t.Goal = goal
	t.Project = cmp.Or(goalProject(*p, goal), t.Project)
}

func (a *App) itemTask(ctx context.Context, key, start string, minutes int) (plan.Task, error) {
	it, err := a.find(ctx, key)
	if err != nil {
		return plan.Task{}, err
	}
	at, err := parseStart(start)
	if err != nil {
		return plan.Task{}, err
	}
	if minutes == 0 {
		minutes = length(it)
	}
	title, err := a.itemTitle(ctx, it)
	if err != nil {
		return plan.Task{}, err
	}
	if at.IsZero() {
		p, err := a.st.Plan(ctx)
		if err != nil {
			return plan.Task{}, err
		}
		if at, _ = p.Free(minutes, a.now(), it.Priority == core.Urgent); at.IsZero() {
			return plan.Task{}, errFull
		}
	}
	return plan.Task{Item: key, Kind: plan.Work, Minutes: minutes, Start: at, Title: title}, nil
}

func (a *App) itemTitle(ctx context.Context, it core.Item) (string, error) {
	c, err := a.st.Choices(ctx)
	if err != nil {
		return "", err
	}
	if h := c.HumanAt(choices.PlaceOf(it)); h != nil && personal(it) {
		return "Answer " + sender(h.Name), nil
	}
	return task(it), nil
}

func (a *App) takeOut(p *plan.Plan, t *plan.Task) {
	switch {
	case t.Item != "":
		p.Skipped[t.Item] = plan.Day(a.now())
		p.Remove(t.ID)
	case t.Kind == plan.Work:
		t.Start = time.Time{}
	default:
		p.Remove(t.ID)
	}
}

// projectsOf gives the project of each item in the page or in the plan. A finished item is not in the page, but the store knows it.
func (a *App) projectsOf(ctx context.Context, p plan.Plan, items map[string]Item) (map[string]int64, error) {
	out := map[string]int64{}
	for key, it := range items {
		out[key] = it.Project
	}
	var gone []string
	for _, t := range p.Tasks {
		if _, ok := out[t.Item]; !ok && t.Item != "" {
			gone = append(gone, t.Item)
		}
	}
	if len(gone) == 0 {
		return out, nil
	}
	c, err := a.st.Choices(ctx)
	if err != nil {
		return nil, err
	}
	known, err := a.st.Known(ctx, gone)
	for _, it := range known {
		out[it.Key] = c.ProjectOf(it)
	}
	return out, err
}

func (a *App) addTask(ctx context.Context, t plan.Task) (string, error) {
	var moved []plan.Task
	err := a.st.EditPlan(ctx, func(p *plan.Plan) (err error) {
		_, moved, err = p.Add(t, a.now())
		return err
	})
	if err != nil {
		return "", err
	}
	return a.told(t, moved), nil
}

func (a *App) move(ctx context.Context, id int64, to func(*plan.Plan, *plan.Task) (time.Time, int, error)) (string, error) {
	var moved []plan.Task
	var t plan.Task
	err := a.st.EditPlan(ctx, func(p *plan.Plan) error {
		found := p.Find(id)
		if found == nil {
			return errGone
		}
		start, minutes, err := to(p, found)
		if err != nil {
			return err
		}
		if moved, err = p.Move(id, start, minutes, a.now()); err == nil {
			t = *p.Find(id)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return a.told(t, moved), nil
}

func (a *App) told(t plan.Task, moved []plan.Task) string {
	text := fmt.Sprintf("%s has no time yet.", clean.Line(t.Title))
	if !t.Start.IsZero() {
		text = fmt.Sprintf("%s: %s.", clean.Line(t.Title), a.when(t.Start))
	}
	for _, m := range moved {
		if m.Start.IsZero() {
			text += fmt.Sprintf(" There is no free time for the goal %s.", clean.Line(m.Title))
			continue
		}
		text += fmt.Sprintf(" The goal %s moved to %s.", clean.Line(m.Title), a.when(m.Start))
	}
	return text
}

func (a *App) when(t time.Time) string {
	today := plan.Day(a.now())
	switch day := plan.Day(t); {
	case day.Equal(today):
		return "today, " + t.Format("15:04")
	case day.Before(today.AddDate(0, 0, 7)) && day.After(today):
		return t.Format("Monday, 15:04")
	default:
		return t.Format("Monday 2 January, 15:04")
	}
}

func (b *Block) describe(it Item) {
	b.Place, b.Project, b.Source, b.Title = it.From, it.Project, it.Source, it.Task
	if len(it.Lines) > 0 {
		b.Note = it.Lines[len(it.Lines)-1].Text
	}
}

func (b *Block) setTime(start time.Time, minutes int) {
	b.Day, b.From = start.Format(dayLayout), minuteOf(start)
	b.To = b.From + minutes
}

func showTask(p plan.Plan, t plan.Task, items map[string]Item, projects map[string]int64) Block {
	b := Block{Done: !t.Done.IsZero(), Goal: t.Goal, ID: t.ID, Imported: t.UID != "", Item: t.Item, Key: t.Item, Kind: string(t.Kind)}
	if it, ok := items[t.Item]; ok {
		b.describe(it)
		b.Urgent = it.Lane == string(core.Urgent)
	} else if t.Item != "" {
		// The key of an item starts with its source, so a finished item keeps its logo.
		b.Source, _, _ = strings.Cut(t.Item, ":")
		b.Item = ""
	}
	b.setTime(t.Start, t.Minutes)
	b.Title, b.Project = clean.Line(t.Title), projectOf(p, t, projects)
	for _, g := range p.Goals {
		if g.ID == t.Goal {
			b.GoalName = clean.Line(g.Name)
		}
	}
	return b
}

func showGoals(p plan.Plan, goals []plan.Goal) []Goal {
	out := []Goal{}
	for _, g := range goals {
		done, all := p.Progress(g.ID)
		out = append(out, Goal{All: all, Blocks: g.Blocks, Done: done, ID: g.ID, Name: clean.Line(g.Name), Project: g.Project})
	}
	return out
}

func projectOf(p plan.Plan, t plan.Task, projects map[string]int64) int64 {
	return cmp.Or(projects[t.Item], t.Project, goalProject(p, t.Goal))
}

func goalProject(p plan.Plan, id int64) int64 {
	for _, g := range p.Goals {
		if g.ID == id {
			return g.Project
		}
	}
	return 0
}

// needs gives the items that wait for the user and are not in the plan.
func needs(p plan.Plan, s State, items map[string]Item) []plan.Need {
	var out []plan.Need
	for _, key := range s.Queue {
		if slices.ContainsFunc(p.Tasks, func(t plan.Task) bool { return t.Item == key && t.Done.IsZero() }) {
			continue
		}
		it := items[key]
		minutes := workMinutes
		if it.Group == "people" || strings.HasPrefix(it.Task, "Review: ") {
			minutes = messageMinutes
		}
		out = append(out, plan.Need{Item: key, Minutes: minutes, Urgent: it.Lane == string(core.Urgent)})
	}
	return out
}

func length(it core.Item) int {
	if it.Kind == core.KindMessage || it.Signals.ReviewRequested {
		return messageMinutes
	}
	return workMinutes
}

func parseStart(text string) (time.Time, error) {
	if text == "" {
		return time.Time{}, nil
	}
	t, err := time.ParseInLocation(startLayout, text, time.Local)
	if err != nil {
		return t, errors.New("Zingatia does not know this time.")
	}
	return t, nil
}

func minuteOf(t time.Time) int {
	return t.Hour()*60 + t.Minute()
}
