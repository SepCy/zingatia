package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/share"
)

// An agent can hide the notifications of other items only for this time.
const maxFocus = 4 * time.Hour

// AgentChoices changes the projects and the focus for an agent. It is not a part of App, for the same reason as AgentPlan.
type AgentChoices struct {
	app    *App
	policy share.Policy
}

func NewAgentChoices(st *store.Store, policy share.Policy) *AgentChoices {
	return &AgentChoices{app: New(st, Options{}), policy: policy}
}

func (a *AgentChoices) AddProject(ctx context.Context, name string) (Project, error) {
	var p choices.Project
	err := a.app.st.EditChoicesForAgent(ctx, func(c *choices.Choices) (err error) {
		p, err = newProject(c, name)
		return err
	})
	return shownProject(p), err
}

// FindProject gives a project of Projects. An empty ref is no project.
func (a *AgentChoices) FindProject(ctx context.Context, ref TaskRef) (Project, error) {
	projects, err := a.Projects(ctx)
	if err != nil {
		return Project{}, err
	}
	return projectIn(projects, ref)
}

// MoveItem puts an item in a project, or with whole all items of its repository, chat or sender. A rule can name a project
// and applies to its places, so with a rule on the old or the new project only the item moves. The answer for a private item
// must be the same for each old project and each rule: an agent could otherwise find out who wrote it.
func (a *AgentChoices) MoveItem(ctx context.Context, key string, ref TaskRef, whole bool) (string, error) {
	it, err := a.app.find(ctx, key)
	if err != nil {
		return "", err
	}
	seen, ok := a.policy.Item(it)
	if !ok {
		return "", fmt.Errorf("zing has no item with the key %q.", key)
	}
	known, err := a.itemsWithProject(ctx)
	if err != nil {
		return "", err
	}
	m := itemMove{it: it, private: !a.policy.Readable(it), seen: seen, whole: whole}
	var text string
	err = a.app.st.EditChoicesForAgent(ctx, func(c *choices.Choices) error {
		to, err := projectIn(a.visible(*c, known), ref)
		if err != nil {
			return err
		}
		text, err = m.run(c, to)
		return err
	})
	return text, err
}

// Projects gives the projects without those that have hidden items and no item that the agent can read: such a name
// can be the name of what the user hides.
func (a *AgentChoices) Projects(ctx context.Context) ([]Project, error) {
	c, err := a.app.st.Choices(ctx)
	if err != nil {
		return nil, err
	}
	known, err := a.itemsWithProject(ctx)
	return a.visible(c, known), err
}

// StartFocus takes an hour such as 16:00, a length such as 90m, or nothing for the length of the app.
func (a *AgentChoices) StartFocus(ctx context.Context, until string) (string, error) {
	now := a.app.now()
	end, err := focusEnd(strings.TrimSpace(until), now)
	if err != nil {
		return "", err
	}
	if end.Sub(now) > maxFocus {
		return "", fmt.Errorf("An agent can start a focus of at most %d hours.", int(maxFocus.Hours()))
	}
	old, err := a.app.st.Focus(ctx)
	if err != nil {
		return "", err
	}
	text := fmt.Sprintf("started a focus until %s. Only urgent items and reminders with an hour give a notification before that.", end.Format("Monday 2 January 2006, 15:04"))
	if now.Before(old) {
		text += fmt.Sprintf(" It replaces the focus until %s.", old.In(now.Location()).Format("15:04"))
	}
	return text, a.app.st.SetFocus(ctx, end)
}

func (a *AgentChoices) StopFocus(ctx context.Context) (string, error) {
	old, err := a.app.st.Focus(ctx)
	if err != nil {
		return "", err
	}
	now := a.app.now()
	if !now.Before(old) {
		return "", errors.New("There is no focus to stop.")
	}
	return fmt.Sprintf("stopped the focus until %s.", old.In(now.Location()).Format("15:04")), a.app.st.SetFocus(ctx, time.Time{})
}

var (
	errFocusTime    = errors.New("Give the end of the focus, such as 16:00, or a length, such as 90m or 2h.")
	errSameProject  = errors.New("The item is in this project now.")
	errWrongProject = errors.New("No project has this number and this name. Use list_projects again.")
)

type itemMove struct {
	it      core.Item
	private bool
	// seen is the item as the agent can see it.
	seen  core.Item
	whole bool
}

func (m itemMove) run(c *choices.Choices, to Project) (string, error) {
	place := choices.PlaceOf(m.it)
	old, placeOld := c.ProjectOf(m.it), c.ProjectAt(place)
	_, own := c.Items[m.it.Key]
	all := m.whole && !m.private && place.Name != ""
	ruled := all && (hasRule(*c, placeOld) || hasRule(*c, to.ID))
	switch {
	case m.private:
		c.Move(m.it, to.ID, true)
		text := m.did(to, false)
		if m.whole {
			text += " The item is private, so only this item moved. The user can move the rest in the app."
		}
		return text, nil
	case ruled && old == to.ID:
		return "", errors.New("A rule of the user names one of these projects. The user can move the rest in the app.")
	case ruled:
		was := wasIn(*c, "It", "was", old)
		c.Move(m.it, to.ID, true)
		return m.did(to, false) + was + " A rule names one of these projects, so only this item moved. The user can move the rest in the app.", nil
	case all && placeOld == to.ID && !own, !all && old == to.ID:
		return "", errSameProject
	case all:
		was := wasIn(*c, "They", "were", placeOld)
		if own {
			was += ownProject(*c, old)
		}
		c.Move(m.it, to.ID, false)
		return m.did(to, true) + was, nil
	default:
		was := wasIn(*c, "It", "was", old)
		c.Move(m.it, to.ID, true)
		return m.did(to, false) + was, nil
	}
}

func (m itemMove) did(to Project, all bool) string {
	name := fmt.Sprintf("“%s”", clean.Line(m.seen.Title))
	if all {
		name = fmt.Sprintf("all items of “%s”", clean.Line(choices.PlaceOf(m.seen).Name))
	}
	switch {
	case to.ID != 0:
		return fmt.Sprintf("put %s in the project “%s”.", name, to.Name)
	case all:
		return fmt.Sprintf("took %s out of their project.", name)
	default:
		return fmt.Sprintf("took %s out of its project.", name)
	}
}

func hasRule(c choices.Choices, project int64) bool {
	return project != 0 && slices.ContainsFunc(c.Own, func(r choices.Rule) bool { return r.Project == project })
}

// wasIn names the old project, so that the agent can put the item back.
func wasIn(c choices.Choices, who, verb string, project int64) string {
	if p := c.Project(project); p != nil {
		return fmt.Sprintf(" %s %s in the project “%s”.", who, verb, shownProject(*p).Name)
	}
	return fmt.Sprintf(" %s had no project before.", who)
}

func ownProject(c choices.Choices, project int64) string {
	if p := c.Project(project); p != nil {
		return fmt.Sprintf(" This item was alone in the project “%s”.", shownProject(*p).Name)
	}
	return " This item alone was in no project."
}

// itemsWithProject gives the items that have a project of their own, by key.
func (a *AgentChoices) itemsWithProject(ctx context.Context) (map[string]core.Item, error) {
	c, err := a.app.st.Choices(ctx)
	if err != nil {
		return nil, err
	}
	items, err := a.app.st.Known(ctx, slices.Collect(maps.Keys(c.Items)))
	known := map[string]core.Item{}
	for _, it := range items {
		known[it.Key] = it
	}
	return known, err
}

// visible does not count a private item. The list would otherwise change when the agent moves the item, and tell its old project.
func (a *AgentChoices) visible(c choices.Choices, known map[string]core.Item) []Project {
	hidden, shown := map[int64]bool{}, map[int64]bool{}
	mark := func(project int64, it core.Item) {
		if a.policy.Readable(it) {
			shown[project] = true
		} else if _, ok := a.policy.Item(it); !ok {
			hidden[project] = true
		}
	}
	for _, p := range c.Projects {
		for _, place := range p.Places {
			mark(p.ID, itemAt(place))
		}
	}
	for key, project := range c.Items {
		if it, ok := known[key]; ok {
			mark(project, it)
		}
	}
	out := []Project{}
	for _, p := range c.Projects {
		if shown[p.ID] || !hidden[p.ID] {
			out = append(out, shownProject(p))
		}
	}
	return out
}

// itemAt is the reverse of choices.PlaceOf. The policy opens an issue by its kind, and still keeps a chat or a mail private.
func itemAt(p choices.Place) core.Item {
	if choices.IsMail(p.Source) {
		return core.Item{Author: p.Name, Container: "inbox", Kind: core.KindMessage, Source: p.Source}
	}
	return core.Item{Container: p.Name, Kind: core.KindIssue, Source: p.Source}
}

func projectIn(projects []Project, ref TaskRef) (Project, error) {
	name := strings.TrimSpace(ref.Title)
	if ref.ID == 0 && name == "" {
		return Project{}, nil
	}
	for _, p := range projects {
		if p.ID == ref.ID && p.Name == name {
			return p, nil
		}
	}
	return Project{}, errWrongProject
}

// shownProject removes secrets and addresses from the name, as in the title of a task.
func shownProject(p choices.Project) Project {
	return Project{Color: p.Color, ID: p.ID, Name: clean.Line(share.Redact(p.Name))}
}

// focusEnd gives the next time that the clock shows this hour, which can be after midnight.
func focusEnd(text string, now time.Time) (time.Time, error) {
	if text == "" {
		return now.Add(focusTime), nil
	}
	if d, err := time.ParseDuration(text); err == nil && d > 0 {
		return now.Add(d), nil
	}
	clock, err := time.Parse("15:04", text)
	if err != nil {
		return time.Time{}, errFocusTime
	}
	end := time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, now.Location())
	if !end.After(now) {
		end = time.Date(now.Year(), now.Month(), now.Day()+1, clock.Hour(), clock.Minute(), 0, 0, now.Location())
	}
	// When the clock moves ahead, one hour of that night does not exist.
	if end.Hour() != clock.Hour() {
		return time.Time{}, errFocusTime
	}
	return end, nil
}
