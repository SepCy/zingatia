package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/breaks"
	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/plan"
	"github.com/sepcy/zingatia/internal/rules"
)

const (
	digestName = "digest"
	// More people than this make the page hard to read. The others are still in the Inbox.
	maxNewPeople = 12
	maxFits      = 3
	maxName      = 60
)

// The names of the default rules are in rules/default.yaml. The order there decides, so the page shows the same order.
var workRules = []struct{ rule, name, text string }{
	{"regressed on production", "An error comes back", "You resolved it, and it is in production again"},
	{"new on production", "A new error", "In production, for the first time"},
	{"assigned to me", "Work for me", "An issue or a task has your name"},
	{"mentions me", "Somebody mentions me", "In an issue, a review or a channel"},
	{"review requested", "Somebody asks me for a review", "In GitLab or GitHub"},
	{"mail to me", "Other messages to me", "Direct messages and mail, not newsletters or automatic mail"},
	{"everything else", "Everything else", "Newsletters, automatic mail, group chats, old issues"},
}

var breakNames = map[breaks.Kind]string{
	breaks.Away:   "When I come back",
	breaks.Commit: "After a commit",
	breaks.Push:   "After a push",
	breaks.Test:   "After a test run",
}

var toolTexts = map[string]string{
	"github":   "Your unread notifications",
	"gitlab":   "Your to-do list",
	"gmail":    "Unread mail in your inbox",
	"jmap":     "Unread mail in your inbox",
	"outlook":  "Unread mail in your inbox",
	"sentry":   "Open issues in production",
	"slack":    "Direct messages and mentions",
	"telegram": "Private chats and mentions",
}

var levelNames = map[core.Priority]string{core.FYI: "in the digest", core.ForYou: "at my break", core.Urgent: "at once"}

var whatNames = map[string]string{
	choices.Anything:   "When anything comes",
	choices.Error:      "When there is an error",
	choices.Mention:    "When somebody mentions me",
	choices.Newsletter: "When a newsletter comes",
	choices.Review:     "When somebody asks me for a review",
	choices.Work:       "When I get work",
}

// Settings is what the Rules page and the project window show.
type Settings struct {
	Age string `json:"age"`
	// AgentsWrite is true when an agent can change something through zing mcp.
	AgentsWrite bool       `json:"agentsWrite"`
	AtLogin     bool       `json:"atLogin"`
	Breaks      []Switch   `json:"breaks"`
	Digest      []string   `json:"digest"`
	Hours       plan.Hours `json:"hours"`
	Own         []OwnRule  `json:"own"`
	People      []Person   `json:"people"`
	Places      []Spot     `json:"places"`
	Projects    []Project  `json:"projects"`
	// RulesFile is the path of the user's own rules file. The page cannot change the rules in it.
	RulesFile string   `json:"rulesFile"`
	Suggested string   `json:"suggested"`
	Tools     []Switch `json:"tools"`
	Work      []Level  `json:"work"`
}

type Switch struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	On   bool   `json:"on"`
	Text string `json:"text"`
}

type Level struct {
	ID    string `json:"id"`
	Level string `json:"level"`
	Name  string `json:"name"`
	Text  string `json:"text"`
}

type OwnRule struct {
	Fits string       `json:"fits"`
	Rule choices.Rule `json:"rule"`
	Text string       `json:"text"`
}

// A Person without an ID is a sender that the user did not change yet.
type Person struct {
	Client bool   `json:"client"`
	ID     int64  `json:"id"`
	Level  string `json:"level"`
	Name   string `json:"name"`
	Spots  []Spot `json:"spots"`
	Waits  int    `json:"waits"`
}

type Project struct {
	Color int    `json:"color"`
	ID    int64  `json:"id"`
	Name  string `json:"name"`
}

// A Spot is a place with the texts for the page. Place has the exact name, which the page sends back.
type Spot struct {
	Kind    string        `json:"kind"`
	Name    string        `json:"name"`
	Place   choices.Place `json:"place"`
	Project int64         `json:"project"`
}

func (a *App) AddProject(ctx context.Context, name string) error {
	return a.edit(ctx, func(c *choices.Choices) error {
		_, err := newProject(c, name)
		return err
	})
}

func (a *App) Age(ctx context.Context, age string) error {
	if age != "" && age != choices.AgeWeek && age != choices.AgeNever {
		return errors.New("Zingatia does not know this time.")
	}
	return a.edit(ctx, func(c *choices.Choices) error { c.Age = age; return nil })
}

// AgentsWrite turns the tools of zing mcp on or off that change something. Text of other people can try to steer an agent.
func (a *App) AgentsWrite(_ context.Context, on bool) error {
	return a.options.SaveAgentsWrite(on)
}

func (a *App) AtLogin(_ context.Context, on bool) error {
	return a.options.SaveAtLogin(on)
}

// Break changes the settings file, which zing ui and zing watch read too.
func (a *App) Break(_ context.Context, id string, on bool) error {
	old, err := a.options.Breaks()
	if err != nil {
		return err
	}
	changed := old
	if id == digestName {
		changed.Digest = nil
		if on {
			if changed.Digest, err = breaks.ParseTimes("12:00,17:00"); err != nil {
				return err
			}
		}
	} else if _, ok := breakNames[breaks.Kind(id)]; ok {
		changed = old.With(breaks.Kind(id), on)
	} else {
		return errors.New("Zingatia does not know this break.")
	}
	return a.options.SaveBreaks(old, changed)
}

func (a *App) Client(ctx context.Context, place choices.Place, on bool) error {
	return a.editPerson(ctx, place, func(h *choices.Human) { h.Client = on })
}

func (a *App) DigestAt(_ context.Context, at string, on bool) error {
	old, err := a.options.Breaks()
	if err != nil {
		return err
	}
	times, err := breaks.ParseTimes(at)
	if err != nil || len(times) != 1 {
		return errors.New("Zingatia does not know this time.")
	}
	changed := old
	changed.Digest = slices.DeleteFunc(slices.Clone(old.Digest), func(t time.Time) bool { return t.Format("15:04") == times[0].Format("15:04") })
	if on {
		changed.Digest = append(changed.Digest, times[0])
		slices.SortFunc(changed.Digest, func(x, y time.Time) int { return strings.Compare(x.Format("15:04"), y.Format("15:04")) })
	}
	return a.options.SaveBreaks(old, changed)
}

func (a *App) DropProject(ctx context.Context, id int64) error {
	return a.edit(ctx, func(c *choices.Choices) error { c.DropProject(id); return nil })
}

func (a *App) DropRule(ctx context.Context, id int64) error {
	return a.edit(ctx, func(c *choices.Choices) error {
		c.Own = slices.DeleteFunc(c.Own, func(r choices.Rule) bool { return r.ID == id })
		return nil
	})
}

// Hours changes when the planner puts work in the calendar. Work that has a time already stays where it is.
func (a *App) Hours(ctx context.Context, h plan.Hours) error {
	if err := h.Check(); err != nil {
		return err
	}
	return a.edit(ctx, func(c *choices.Choices) error { c.Hours = h; return nil })
}

// Join connects two names of one person.
func (a *App) Join(ctx context.Context, place, other choices.Place) error {
	return a.edit(ctx, func(c *choices.Choices) error { c.Join(place, other); return nil })
}

// MoveItem changes the project of one item, or of all items from the same repository, chat or sender.
func (a *App) MoveItem(ctx context.Context, key string, project int64, alone bool) error {
	if err := a.checkProject(ctx, project); err != nil {
		return err
	}
	known, err := a.st.Known(ctx, []string{key})
	if err != nil {
		return err
	}
	if len(known) == 0 {
		return errors.New("This item is not in your list now.")
	}
	return a.edit(ctx, func(c *choices.Choices) error { c.Move(known[0], project, alone); return nil })
}

func (a *App) Person(ctx context.Context, place choices.Place, level core.Priority) error {
	if !slices.Contains(core.Priorities, level) {
		return errors.New("Zingatia does not know this choice.")
	}
	return a.editPerson(ctx, place, func(h *choices.Human) { h.Level = level })
}

func (a *App) Put(ctx context.Context, place choices.Place, project int64) error {
	return a.edit(ctx, func(c *choices.Choices) error { c.Put(place, project); return nil })
}

func (a *App) SaveRule(ctx context.Context, r choices.Rule) error {
	return a.edit(ctx, func(c *choices.Choices) error {
		if err := c.Check(r); err != nil {
			return err
		}
		if at := slices.IndexFunc(c.Own, func(o choices.Rule) bool { return o.ID == r.ID }); at >= 0 {
			c.Own[at] = r
			return nil
		}
		r.ID = c.NextID()
		c.Own = slices.Insert(c.Own, 0, r)
		return nil
	})
}

func (a *App) Settings(ctx context.Context) (Settings, error) {
	c, err := a.st.Choices(ctx)
	if err != nil {
		return Settings{}, err
	}
	items, err := a.st.List(ctx)
	if err != nil {
		return Settings{}, err
	}
	moments, err := a.options.Breaks()
	if err != nil {
		return Settings{}, err
	}
	base, err := a.options.Rules()
	if err != nil {
		return Settings{}, err
	}
	agentsWrite, err := a.options.AgentsWrite()
	if err != nil {
		return Settings{}, err
	}
	atLogin, err := a.options.AtLogin()
	if err != nil {
		return Settings{}, err
	}
	s := Settings{
		Age: c.Age, AgentsWrite: agentsWrite, AtLogin: atLogin, Breaks: showBreaks(moments), Digest: []string{}, Hours: c.Hours.OrDefault(), Own: []OwnRule{}, People: people(c, base, items),
		Places: spots(c, items), Projects: []Project{}, Tools: a.tools(c), Work: workLevels(c, base),
	}
	if !base.IsDefault() {
		s.RulesFile = base.File
	}
	for _, t := range moments.Digest {
		s.Digest = append(s.Digest, t.Format("15:04"))
	}
	for _, r := range c.Own {
		s.Own = append(s.Own, OwnRule{Fits: fits(c, r, items), Rule: r, Text: say(c, r)})
	}
	for _, p := range c.Projects {
		s.Projects = append(s.Projects, Project{Color: p.Color, ID: p.ID, Name: p.Name})
	}
	var names []string
	for _, p := range suggested(c, items) {
		names = append(names, clean.Line(p.Name))
	}
	s.Suggested = strings.Join(names, ", ")
	return s, nil
}

func (a *App) Split(ctx context.Context, place choices.Place) error {
	return a.edit(ctx, func(c *choices.Choices) error { c.Split(place); return nil })
}

func (a *App) SuggestProjects(ctx context.Context) error {
	items, err := a.st.List(ctx)
	if err != nil {
		return err
	}
	return a.edit(ctx, func(c *choices.Choices) error {
		for _, p := range suggested(*c, items) {
			name := clean.Line(p.Name)
			i := slices.IndexFunc(c.Projects, func(o choices.Project) bool { return strings.EqualFold(o.Name, name) })
			if i < 0 {
				c.AddProject(name, p.Places)
				continue
			}
			for _, place := range p.Places {
				c.Put(place, c.Projects[i].ID)
			}
		}
		return nil
	})
}

func (a *App) Tool(ctx context.Context, source string, on bool) error {
	return a.edit(ctx, func(c *choices.Choices) error {
		c.Off = slices.DeleteFunc(c.Off, func(s string) bool { return s == source })
		if !on {
			c.Off = append(c.Off, source)
		}
		return nil
	})
}

// TryRule shows what a rule does before the user saves it.
func (a *App) TryRule(ctx context.Context, r choices.Rule) (OwnRule, error) {
	c, err := a.st.Choices(ctx)
	if err != nil {
		return OwnRule{}, err
	}
	if err := c.Check(r); err != nil {
		return OwnRule{}, err
	}
	items, err := a.st.List(ctx)
	if err != nil {
		return OwnRule{}, err
	}
	return OwnRule{Fits: fits(c, r, items), Rule: r, Text: say(c, r)}, nil
}

func (a *App) UndoChoice(ctx context.Context) error {
	base, err := a.options.Rules()
	if err != nil {
		return err
	}
	return a.st.UndoChoices(ctx, base)
}

func (a *App) Work(ctx context.Context, rule string, level core.Priority) error {
	base, err := a.options.Rules()
	if err != nil {
		return err
	}
	if !base.IsDefault() {
		return fmt.Errorf("Your rules are in the file %s. Change them there.", base.File)
	}
	if !slices.Contains(core.Priorities, level) {
		return errors.New("Zingatia does not know this choice.")
	}
	return a.edit(ctx, func(c *choices.Choices) error {
		if c.Priorities == nil {
			c.Priorities = map[string]core.Priority{}
		}
		c.Priorities[rule] = level
		return nil
	})
}

func (a *App) edit(ctx context.Context, change func(*choices.Choices) error) error {
	base, err := a.options.Rules()
	if err != nil {
		return err
	}
	return a.st.EditChoices(ctx, base, change)
}

func newProject(c *choices.Choices, name string) (choices.Project, error) {
	name = strings.TrimSpace(clean.Line(name))
	if name == "" || len([]rune(name)) > maxName {
		return choices.Project{}, fmt.Errorf("Give the project a name with 1 to %d letters.", maxName)
	}
	if slices.ContainsFunc(c.Projects, func(p choices.Project) bool { return strings.EqualFold(p.Name, name) }) {
		return choices.Project{}, fmt.Errorf("You have a project with the name %s.", name)
	}
	return c.AddProject(name, nil), nil
}

// editPerson adds the person when it is new. Without a level, the other rules still decide.
func (a *App) editPerson(ctx context.Context, place choices.Place, change func(*choices.Human)) error {
	return a.edit(ctx, func(c *choices.Choices) error {
		if place.Name == "" || place.Source == "" {
			return errors.New("This item has no sender.")
		}
		change(c.Know(place, ""))
		return nil
	})
}

func (a *App) tools(c choices.Choices) []Switch {
	out := []Switch{}
	for _, source := range a.options.Sources() {
		out = append(out, Switch{ID: source, Name: core.SourceName(source), On: !slices.Contains(c.Off, source), Text: toolTexts[source]})
	}
	return out
}

func workLevels(c choices.Choices, base rules.Set) []Level {
	out := []Level{}
	set := c.Rules(base)
	set.Rules = set.Rules[len(set.Rules)-len(base.Rules):]
	for _, r := range set.Rules {
		l := Level{ID: r.Name, Level: string(r.Priority), Name: clean.Line(r.Name)}
		if base.IsDefault() {
			for _, w := range workRules {
				if w.rule == r.Name {
					l.Name, l.Text = w.name, w.text
				}
			}
		}
		out = append(out, l)
	}
	return out
}

func showBreaks(s breaks.Settings) []Switch {
	out := []Switch{}
	for _, k := range breaks.Kinds {
		text := "In your terminal"
		if k == breaks.Away {
			text = fmt.Sprintf("After %d minutes away", int(s.Away.Minutes()))
		}
		out = append(out, Switch{ID: string(k), Name: breakNames[k], On: s.On[k], Text: text})
	}
	return append(out, Switch{ID: digestName, Name: "Digest", On: len(s.Digest) > 0, Text: "For information only"})
}

// people gives the people that the user knows, and then the senders of open messages to the user.
func people(c choices.Choices, base rules.Set, items []core.Item) []Person {
	out, set := []Person{}, c.Rules(base)
	for _, h := range c.People {
		p := Person{Client: h.Client, ID: h.ID, Level: string(h.Level), Name: sender(h.Name)}
		for _, place := range h.Places {
			p.Spots = append(p.Spots, spot(c, place, true))
		}
		out = append(out, p)
	}
	newest := slices.Clone(items)
	slices.SortStableFunc(newest, func(x, y core.Item) int { return y.Changed.Compare(x.Changed) })
	known := len(out)
	for _, it := range newest {
		if !personal(it) {
			continue
		}
		place := choices.PlaceOf(it)
		at := slices.IndexFunc(out, func(p Person) bool {
			return slices.ContainsFunc(p.Spots, func(s Spot) bool { return s.Place == place })
		})
		if at < 0 {
			if len(out)-known == maxNewPeople {
				continue
			}
			out = append(out, Person{Name: person(it), Spots: []Spot{spot(c, place, true)}})
			at = len(out) - 1
		}
		if it.Priority != core.FYI {
			out[at].Waits++
		}
	}
	// Without a choice, the page shows what the rules do with a new message of this person.
	for i, p := range out {
		if place := p.Spots[0].Place; p.Level == "" {
			out[i].Level = string(set.Prioritize(core.Item{
				Author: place.Name, Container: place.Name, Kind: core.KindMessage,
				Signals: core.Signals{ToMe: true}, Source: place.Source, Updated: time.Now(),
			}))
		}
	}
	return out
}

// personal is true for a message that one person sent to the user.
func personal(it core.Item) bool {
	return it.Kind == core.KindMessage && it.Signals.ToMe && !it.Signals.Bulk && !it.IsAutomatic() && choices.PlaceOf(it).Name != ""
}

func spots(c choices.Choices, items []core.Item) []Spot {
	out := []Spot{}
	add := func(p choices.Place, direct bool) {
		if p.Name != "" && !slices.ContainsFunc(out, func(s Spot) bool { return s.Place == p }) {
			out = append(out, spot(c, p, direct))
		}
	}
	for _, it := range items {
		// The sender of a newsletter is not a place of work.
		if it.Container != "inbox" || personal(it) {
			add(choices.PlaceOf(it), personal(it))
		}
	}
	for _, p := range c.Projects {
		for _, place := range p.Places {
			add(place, c.HumanAt(place) != nil)
		}
	}
	slices.SortFunc(out, func(x, y Spot) int {
		return cmp.Or(strings.Compare(x.Place.Source, y.Place.Source), strings.Compare(x.Name, y.Name))
	})
	return out
}

func spot(c choices.Choices, p choices.Place, direct bool) Spot {
	tool := core.SourceName(clean.Line(p.Source))
	kind := tool + ", repository"
	switch p.Source {
	case "gmail", "jmap", "outlook":
		kind = tool + ", mail from this person"
	case "sentry":
		kind = tool + ", errors"
	case "slack", "telegram":
		kind = tool + ", group chat"
		if direct {
			kind = tool + ", direct message"
		}
	}
	return Spot{Kind: kind, Name: clean.Line(p.Name), Place: p, Project: c.ProjectAt(p)}
}

func suggested(c choices.Choices, items []core.Item) []choices.Project {
	var places []choices.Place
	for _, s := range spots(c, items) {
		if s.Project == 0 {
			places = append(places, s.Place)
		}
	}
	owners := map[choices.Place]string{}
	for _, it := range items {
		owners[choices.PlaceOf(it)] = choices.Owner(it)
	}
	return choices.Suggest(places, owners)
}

// say writes a rule as a sentence.
func say(c choices.Choices, r choices.Rule) string {
	text := whatNames[r.What]
	if r.What == choices.Person {
		for _, h := range c.People {
			if h.ID == r.Person {
				text = fmt.Sprintf("When %s writes", sender(h.Name))
			}
		}
	}
	if r.Source != "" {
		text += " in " + core.SourceName(clean.Line(r.Source))
	}
	if p := c.Project(r.Project); p != nil {
		text += " for " + clean.Line(p.Name)
	}
	return fmt.Sprintf("%s, tell me %s.", text, levelNames[r.Priority])
}

// fits tells the user which open items a rule changes.
func fits(c choices.Choices, r choices.Rule, items []core.Item) string {
	set := c.Compile(r)
	var names []string
	for _, it := range items {
		if _, ok := set.Match(it); ok {
			names = append(names, cmp.Or(person(it), heading(it)))
		}
	}
	switch n := len(names); {
	case n == 0:
		return "It fits no item now. It waits for the next one."
	case n == 1:
		return fmt.Sprintf("It fits 1 item now: %s.", names[0])
	case n <= maxFits:
		return fmt.Sprintf("It fits %d items now: %s.", n, strings.Join(names, ", "))
	default:
		return fmt.Sprintf("It fits %d items now: %s and %d more.", n, strings.Join(names[:maxFits], ", "), n-maxFits)
	}
}
