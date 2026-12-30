// Package choices holds what the user decides in the desktop app: rules, people, projects and tools.
package choices

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/plan"
	"github.com/sepcy/zingatia/internal/rules"
)

const (
	AgeNever = "never"
	AgeWeek  = "7d"
)

// What a rule of the user can wait for. Each one is a name for API fields, never for the text of a message.
const (
	Anything   = ""
	Error      = "error"
	Mention    = "mention"
	Newsletter = "newsletter"
	Person     = "person"
	Review     = "review"
	Work       = "work"
)

const defaultAge = 3 * 24 * time.Hour

var fields = map[string]map[string]string{
	Anything:   {},
	Error:      {"kind": "error"},
	Mention:    {"mentions_me": "true"},
	Newsletter: {"bulk": "true"},
	Person:     {},
	Review:     {"review_requested": "true"},
	Work:       {"assigned_to_me": "true"},
}

// Colors is the number of colours for projects. The page has a colour for each number.
const Colors = 8

// Choices is saved as JSON. An empty one changes nothing, so a computer without the app works as before.
type Choices struct {
	// Age is the time after which an item is for information only: empty for 3 days, AgeWeek or AgeNever.
	Age string `json:"age,omitempty"`
	// Hours is when the user works. The calendar uses it, and the rules do not.
	Hours plan.Hours `json:"hours,omitzero"`
	// Items has the project of a single item, by its key, when it is not the project of its place. The number 0 means no project.
	Items map[string]int64 `json:"items,omitempty"`
	// LastID gives each person, project and rule its own number.
	LastID int64 `json:"last_id,omitempty"`
	// Off has the sources that the user turned off. The store reads this field in SQL.
	Off []string `json:"off,omitempty"`
	// Own has the rules of the user, the newest first.
	Own    []Rule  `json:"own,omitempty"`
	People []Human `json:"people,omitempty"`
	// Priorities replaces the priority of a default rule, by its name.
	Priorities map[string]core.Priority `json:"priorities,omitempty"`
	Projects   []Project                `json:"projects,omitempty"`
}

type Human struct {
	Client bool          `json:"client,omitempty"`
	ID     int64         `json:"id"`
	Level  core.Priority `json:"level,omitempty"`
	Name   string        `json:"name"`
	Places []Place       `json:"places"`
}

// A Place is where items come from: a repository, a chat, an error project, or the sender of a mail.
type Place struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

// Color is the number of a colour of the page, from 0 to Colors-1. It stays when the user removes another project.
type Project struct {
	Color  int     `json:"color,omitempty"`
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Places []Place `json:"places,omitempty"`
}

// Rule is one rule of the user. An empty field means any.
type Rule struct {
	ID       int64         `json:"id"`
	Person   int64         `json:"person,omitempty"`
	Priority core.Priority `json:"priority"`
	Project  int64         `json:"project,omitempty"`
	Source   string        `json:"source,omitempty"`
	What     string        `json:"what,omitempty"`
}

// PlaceOf gives the place of an item. All mail has the container "inbox", so there the sender is the place.
func PlaceOf(it core.Item) Place {
	if IsMail(it.Source) {
		return Place{Name: it.Author, Source: it.Source}
	}
	return Place{Name: it.Container, Source: it.Source}
}

// Check makes sure that a rule from the page has a meaning.
func (c *Choices) Check(r Rule) error {
	if _, ok := fields[r.What]; !ok || !slices.Contains(core.Priorities, r.Priority) {
		return fmt.Errorf("Zingatia does not know this rule.")
	}
	if r.What == Person && c.person(r.Person) == nil {
		return fmt.Errorf("Select a person for this rule.")
	}
	if r.Project != 0 && c.Project(r.Project) == nil {
		return fmt.Errorf("Select a project for this rule.")
	}
	return nil
}

// HumanAt gives the person with this place, or nil.
func (c *Choices) HumanAt(p Place) *Human {
	for i := range c.People {
		if slices.Contains(c.People[i].Places, p) {
			return &c.People[i]
		}
	}
	return nil
}

// Join makes two places the same person. The first one gives the name and the level.
func (c *Choices) Join(p, other Place) {
	h := c.Know(p, "")
	if slices.Contains(h.Places, other) {
		return
	}
	places, client := []Place{other}, h.Client
	if o := c.HumanAt(other); o != nil {
		places, client = o.Places, client || o.Client
		from, to := o.ID, h.ID
		c.People = slices.DeleteFunc(c.People, func(x Human) bool { return x.ID == from })
		for i := range c.Own {
			if c.Own[i].Person == from {
				c.Own[i].Person = to
			}
		}
	}
	h = c.HumanAt(p)
	h.Client, h.Places = client, append(h.Places, places...)
}

// Know gives the person with this place, and adds the person when it is new. The pointer is good until the next change of People.
func (c *Choices) Know(p Place, name string) *Human {
	if h := c.HumanAt(p); h != nil {
		return h
	}
	if name == "" {
		name = p.Name
	}
	c.People = append(c.People, Human{ID: c.NextID(), Name: name, Places: []Place{p}})
	return &c.People[len(c.People)-1]
}

func (c *Choices) NextID() int64 {
	c.LastID++
	return c.LastID
}

func (c *Choices) Project(id int64) *Project {
	for i := range c.Projects {
		if c.Projects[i].ID == id {
			return &c.Projects[i]
		}
	}
	return nil
}

// AddProject gives the project a number, and the colour that the fewest projects have.
func (c *Choices) AddProject(name string, places []Place) Project {
	var used [Colors]int
	for _, p := range c.Projects {
		used[p.Color%Colors]++
	}
	p := Project{Color: slices.Index(used[:], slices.Min(used[:])), ID: c.NextID(), Name: name, Places: places}
	c.Projects = append(c.Projects, p)
	return p
}

// ProjectAt gives the number of the project with this place, or 0.
func (c *Choices) ProjectAt(p Place) int64 {
	for _, x := range c.Projects {
		if slices.Contains(x.Places, p) {
			return x.ID
		}
	}
	return 0
}

// ProjectOf gives the number of the project of an item, or 0. Its own project comes before the project of its place.
func (c *Choices) ProjectOf(it core.Item) int64 {
	if id, ok := c.Items[it.Key]; ok {
		return id
	}
	return c.ProjectAt(PlaceOf(it))
}

// DropProject also removes what needs the project. An item with this project gets the project of its place again.
func (c *Choices) DropProject(id int64) {
	c.Projects = slices.DeleteFunc(c.Projects, func(p Project) bool { return p.ID == id })
	c.Own = slices.DeleteFunc(c.Own, func(r Rule) bool { return r.Project == id })
	maps.DeleteFunc(c.Items, func(_ string, project int64) bool { return project == id })
}

// Move puts an item in a project: alone, or with all of its place. An item without a place, such as a reminder, is always alone.
func (c *Choices) Move(it core.Item, project int64, alone bool) {
	place := PlaceOf(it)
	delete(c.Items, it.Key)
	if !alone && place.Name != "" {
		c.Put(place, project)
		return
	}
	if project == c.ProjectAt(place) {
		return
	}
	if c.Items == nil {
		c.Items = map[string]int64{}
	}
	c.Items[it.Key] = project
}

// Put moves a place to a project. The number 0 takes it out of its project.
func (c *Choices) Put(p Place, project int64) {
	for i := range c.Projects {
		x := &c.Projects[i]
		x.Places = slices.DeleteFunc(x.Places, func(o Place) bool { return o == p })
		if x.ID == project {
			x.Places = append(x.Places, p)
		}
	}
}

// Rules puts the choices before the rules of the file: first the rules of the user, then the levels of the people.
func (c *Choices) Rules(base rules.Set) rules.Set {
	set := rules.Set{File: base.File}
	for i, r := range c.Own {
		set.Rules = append(set.Rules, c.compile(fmt.Sprintf("my rule %d", i+1), r)...)
	}
	for _, h := range c.People {
		if h.Level != "" {
			set.Rules = append(set.Rules, c.compile("person "+h.Name, Rule{Person: h.ID, Priority: h.Level, What: Person})...)
		}
	}
	for _, r := range base.Rules {
		if base.IsDefault() {
			if p, ok := c.Priorities[r.Name]; ok {
				r.Priority = p
			}
			if r.Within > 0 {
				r.Within = c.within()
			}
		}
		set.Rules = append(set.Rules, r)
	}
	return set
}

// Split makes a place its own person again.
func (c *Choices) Split(p Place) {
	h := c.HumanAt(p)
	if h == nil || len(h.Places) == 1 {
		return
	}
	level, client := h.Level, h.Client
	h.Places = slices.DeleteFunc(h.Places, func(o Place) bool { return o == p })
	alone := c.Know(p, "")
	alone.Client, alone.Level = client, level
}

// Compile gives the rule for a preview.
func (c *Choices) Compile(r Rule) rules.Set {
	return rules.Set{Rules: c.compile("preview", r)}
}

// compile turns one choice into rules, because the format of the rules has no "or".
func (c *Choices) compile(name string, r Rule) []rules.Rule {
	when := maps.Clone(fields[r.What])
	if r.Source != "" {
		when["source"] = r.Source
	}
	places, anywhere := c.places(r)
	out := rules.Rule{Name: name, Priority: r.Priority, When: when}
	// An item for information cannot get less important with time.
	if r.Priority != core.FYI {
		out.Within = c.within()
	}
	if anywhere {
		return []rules.Rule{out}
	}
	var all []rules.Rule
	for _, p := range places {
		if r.Source != "" && r.Source != p.Source {
			continue
		}
		one := out
		one.When = maps.Clone(when)
		one.When["source"] = p.Source
		if IsMail(p.Source) {
			one.When["author"] = p.Name
		} else {
			one.When["container"] = p.Name
		}
		if r.What == Person {
			one.When["kind"] = string(core.KindMessage)
			if !IsMail(p.Source) {
				one.When["to_me"] = "true"
			}
		}
		all = append(all, one)
	}
	return all
}

// places gives the places that a rule needs. anywhere is true when it needs none.
func (c *Choices) places(r Rule) (places []Place, anywhere bool) {
	h, x := c.person(r.Person), c.Project(r.Project)
	switch {
	case r.What == Person && h == nil, r.Project != 0 && x == nil:
		return nil, false
	case r.What == Person && x != nil:
		return slices.DeleteFunc(slices.Clone(h.Places), func(p Place) bool { return !slices.Contains(x.Places, p) }), false
	case r.What == Person:
		return h.Places, false
	case x != nil:
		return x.Places, false
	default:
		return nil, true
	}
}

func (c *Choices) person(id int64) *Human {
	for i := range c.People {
		if c.People[i].ID == id {
			return &c.People[i]
		}
	}
	return nil
}

func (c *Choices) within() time.Duration {
	switch c.Age {
	case AgeNever:
		return 0
	case AgeWeek:
		return 7 * 24 * time.Hour
	default:
		return defaultAge
	}
}

// Owner gives the group or the user of a repository, or the organization of an error project, which is only in the link.
func Owner(it core.Item) string {
	if it.Source != "sentry" {
		owner, _, _ := strings.Cut(it.Container, "/")
		return owner
	}
	u, err := url.Parse(it.URL)
	if err != nil {
		return ""
	}
	if owner, ok := strings.CutSuffix(u.Hostname(), ".sentry.io"); ok {
		return owner
	}
	if rest, ok := strings.CutPrefix(u.Path, "/organizations/"); ok {
		owner, _, _ := strings.Cut(rest, "/")
		return owner
	}
	return ""
}

// Suggest groups the places of the work tools. An owner with a repository of its own name, such as acme/acme, is one project.
// Other owners can have more products, so there the first word counts, such as in acme/shop and acme/shop-mobile.
func Suggest(places []Place, owners map[Place]string) []Project {
	places = slices.DeleteFunc(slices.Clone(places), func(p Place) bool {
		return p.Name == "" || p.Source != "github" && p.Source != "gitlab" && p.Source != "sentry"
	})
	ownerOf := func(p Place) string {
		if owner, ok := owners[p]; ok || p.Source == "sentry" {
			return strings.ToLower(owner)
		}
		return strings.ToLower(Owner(core.Item{Container: p.Name, Source: p.Source}))
	}
	alone := map[string]bool{}
	for _, p := range places {
		if owner := ownerOf(p); p.Source != "sentry" && strings.EqualFold(p.Name, owner+"/"+owner) {
			alone[owner] = true
		}
	}
	groups := map[string][]Place{}
	for _, p := range places {
		word := ownerOf(p)
		if !alone[word] {
			name := strings.ToLower(p.Name[strings.LastIndex(p.Name, "/")+1:])
			word, _, _ = strings.Cut(strings.ReplaceAll(name, "_", "-"), "-")
		}
		if word != "" && !slices.Contains(groups[word], p) {
			groups[word] = append(groups[word], p)
		}
	}
	var out []Project
	for _, word := range slices.Sorted(maps.Keys(groups)) {
		if len(groups[word]) > 1 {
			out = append(out, Project{Name: strings.ToUpper(word[:1]) + word[1:], Places: groups[word]})
		}
	}
	return out
}

// IsMail tells if the source is a mailbox, where the sender is the place.
func IsMail(source string) bool {
	return source == "gmail" || source == "jmap" || source == "outlook"
}
