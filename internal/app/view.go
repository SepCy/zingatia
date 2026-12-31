package app

import (
	"cmp"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/digest"
	"github.com/sepcy/zingatia/internal/plan"
	"github.com/sepcy/zingatia/internal/polls"
)

// The package transcript writes each message of a chat as "Sender, time: text".
var (
	chatLine = regexp.MustCompile(`^(.+?), ((?:\d{1,2} [A-Z][a-z]{2} (?:\d{4} )?|[A-Z][a-z]{2} )?\d{2}:\d{2}): `)
	// A chat with topics has the name of the topic above its first message.
	chatTopic = regexp.MustCompile(`^In (.+):\n`)
)

type State struct {
	Checked string   `json:"checked"`
	Date    string   `json:"date"`
	Digest  Digest   `json:"digest"`
	Failing []string `json:"failing"`
	Focus   string   `json:"focus"`
	Items   []Item   `json:"items"`
	Later   []Later  `json:"later"`
	// Queue holds the keys of the items that need the user, the first one to do first.
	Queue []string `json:"queue"`
	Stale bool     `json:"stale"`
	Today string   `json:"today"`
	// Waiting has the tools that want fewer requests. The next poll tries them again, so the user does nothing.
	Waiting []string `json:"waiting"`
}

// Digest is the last digest. New is false when the user opened it, or when none of its items is left.
type Digest struct {
	At     string        `json:"at"`
	Groups []DigestGroup `json:"groups"`
	ID     string        `json:"id"`
	New    bool          `json:"new"`
}

type DigestGroup struct {
	Keys []string `json:"keys"`
	Name string   `json:"name"`
}

// Later is one time when a hidden item can come back. At is empty when it moves with the clock.
type Later struct {
	At    string `json:"at"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Text  string `json:"text"`
	until time.Time
}

type Item struct {
	Age string `json:"age"`
	// Alone tells that the item has its own project, and not the project of its place.
	Alone  bool   `json:"alone"`
	Client bool   `json:"client"`
	Facts  []Fact `json:"facts"`
	From   string `json:"from"`
	Group  string `json:"group"`
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Lane   string `json:"lane"`
	Lines  []Line `json:"lines"`
	Notes  []Note `json:"notes"`
	Open   string `json:"open"`
	Person string `json:"person"`
	// Mail tells that the page can offer to hide or to show the sender.
	Mail bool `json:"mail"`
	// Place is only there for a message of one person to the user and for mail, because the user can change the level of the sender.
	Place   *choices.Place `json:"place"`
	Project int64          `json:"project"`
	Source  string         `json:"source"`
	Task    string         `json:"task"`
	Title   string         `json:"title"`
	Tool    string         `json:"tool"`
	// Whole names what has more items such as this one, and is empty for a chat, which is one item.
	Whole string `json:"whole"`
}

type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// A Line is one message of a chat, or the text of another item without a name and a time.
type Line struct {
	At      string `json:"at"`
	Mention bool   `json:"mention"`
	Name    string `json:"name"`
	Text    string `json:"text"`
	// Topic is the part of the chat, for example a topic of a Telegram group.
	Topic string `json:"topic"`
}

// A Note is what an agent found out about the item.
type Note struct {
	Age   string `json:"age"`
	Agent string `json:"agent"`
	ID    int64  `json:"id"`
	Text  string `json:"text"`
}

func view(items []core.Item, chosen choices.Choices, notes map[string][]store.Note, focus, polled time.Time, failing []string, answers map[string]polls.Answer, now time.Time) State {
	s := State{Date: now.Format("Monday 2 January"), Failing: []string{}, Items: []Item{}, Queue: queue(items), Today: now.Format(dayLayout), Waiting: []string{}}
	for _, it := range items {
		shown := showChosen(it, chosen, now)
		for _, n := range notes[it.Key] {
			shown.Notes = append(shown.Notes, Note{Age: age(n.Created, now), Agent: clean.Line(n.Agent), ID: n.ID, Text: clean.Text(n.Text)})
		}
		s.Items = append(s.Items, shown)
	}
	for _, source := range failing {
		if answers[source].Waits {
			s.Waiting = append(s.Waiting, core.SourceName(source))
			continue
		}
		s.Failing = append(s.Failing, core.SourceName(source))
	}
	if now.Before(focus) {
		s.Focus = focus.In(now.Location()).Format("15:04")
	}
	if !polled.IsZero() {
		s.Checked, s.Stale = age(polled, now), now.Sub(polled) > polls.Stale
	}
	s.Later = laters(now, chosen.Hours.OrDefault())
	return s
}

// showDigest leaves out the items that are done or hidden, and the ones that need the user now.
func showDigest(last store.Digest, items []core.Item, now time.Time) Digest {
	d := Digest{Groups: []DigestGroup{}}
	left := map[string]core.Item{}
	for _, it := range items {
		if it.Priority == core.FYI {
			left[it.Key] = it
		}
	}
	var found []core.Item
	for _, key := range last.Keys {
		if it, ok := left[key]; ok {
			found = append(found, it)
		}
	}
	if len(found) == 0 {
		return d
	}
	for _, g := range digest.ByPlace(found) {
		shown := DigestGroup{Name: clean.Line(g.Name)}
		for _, it := range g.Items {
			shown.Keys = append(shown.Keys, it.Key)
		}
		d.Groups = append(d.Groups, shown)
	}
	at := last.At.In(now.Location())
	d.At, d.ID, d.New = at.Format("15:04"), last.At.Format(time.RFC3339Nano), !last.Opened
	if at.Format(dayLayout) != now.Format(dayLayout) {
		d.At = at.Format("Monday, 15:04")
	}
	return d
}

// queue puts urgent items first. In each lane, the item that waits the longest comes first.
func queue(items []core.Item) []string {
	needed := slices.DeleteFunc(slices.Clone(items), func(it core.Item) bool { return it.Priority == core.FYI })
	slices.SortStableFunc(needed, func(a, b core.Item) int {
		return cmp.Or(cmp.Compare(slices.Index(core.Priorities, a.Priority), slices.Index(core.Priorities, b.Priority)), a.Changed.Compare(b.Changed))
	})
	keys := []string{}
	for _, it := range needed {
		keys = append(keys, it.Key)
	}
	return keys
}

// showChosen also uses the projects and the people of the user.
func showChosen(it core.Item, chosen choices.Choices, now time.Time) Item {
	shown := show(it, now)
	place := choices.PlaceOf(it)
	shown.Project = chosen.ProjectOf(it)
	_, shown.Alone = chosen.Items[it.Key]
	shown.Whole = whole(it, place)
	shown.Mail = choices.IsMail(it.Source) && place.Name != ""
	if shown.Mail || personal(it) {
		shown.Place = &place
	}
	if personal(it) {
		if h := chosen.HumanAt(place); h != nil {
			shown.Client, shown.Person, shown.Task = h.Client, sender(h.Name), "Answer "+sender(h.Name)
		}
	}
	return shown
}

func whole(it core.Item, place choices.Place) string {
	if it.Kind == core.KindMessage && !choices.IsMail(it.Source) {
		return ""
	}
	return clean.Line(place.Name)
}

func show(it core.Item, now time.Time) Item {
	out := Item{
		Age:    age(it.Changed, now),
		Facts:  []Fact{},
		From:   from(it),
		Group:  group(it),
		Key:    it.Key,
		Kind:   kind(it),
		Lane:   string(it.Priority),
		Lines:  lines(it),
		Notes:  []Note{},
		Person: person(it),
		Source: it.Source,
		Task:   task(it),
		Title:  heading(it),
		Tool:   core.SourceName(clean.Line(it.Source)),
	}
	if webLink(it.URL) {
		out.Open = "Open in " + out.Tool
	}
	for _, f := range it.Facts {
		out.Facts = append(out.Facts, Fact{clean.Line(f.Label), clean.Line(string(f.Value))})
	}
	return out
}

func from(it core.Item) string {
	parts := []string{core.SourceName(clean.Line(it.Source))}
	if place := clean.Line(it.Container); place != "" && place != person(it) && place != "inbox" {
		parts = append(parts, place)
	}
	// Anybody can write any name in a mail, so the address stays on the page.
	if a, err := mail.ParseAddress(it.Author); err == nil && it.Kind == core.KindMessage && a.Name != "" {
		parts = append(parts, clean.Line(a.Address))
	}
	return strings.Join(parts, ", ")
}

func group(it core.Item) string {
	switch it.Kind {
	case core.KindError:
		return "errors"
	case core.KindMessage:
		return "people"
	default:
		return "work"
	}
}

func kind(it core.Item) string {
	if it.IsChange() {
		return "change"
	}
	return string(it.Kind)
}

// lines splits a chat into its messages. The marks are the ones of the package transcript.
func lines(it core.Item) []Line {
	out := []Line{}
	text := strings.TrimSpace(clean.Text(string(it.Body)))
	if text == "" {
		return out
	}
	if it.Source != "slack" && it.Source != "telegram" {
		return append(out, Line{Text: text})
	}
	topic := ""
	for _, p := range strings.Split(text, "\n\n") {
		if m := chatTopic.FindStringSubmatch(p); m != nil {
			topic, p = m[1], p[len(m[0]):]
		}
		p, mention := strings.CutPrefix(p, "Mentions you:\n")
		line := Line{Mention: mention, Text: p}
		if m := chatLine.FindStringSubmatch(p); m != nil {
			line = Line{At: m[2], Mention: mention, Name: m[1], Text: p[len(m[0]):], Topic: topic}
		}
		out = append(out, line)
	}
	return out
}

// person is the one who waits for the user: the sender of a mail, or the chat.
func person(it core.Item) string {
	switch {
	case it.Kind != core.KindMessage:
		return ""
	case it.Source == "slack" || it.Source == "telegram":
		return clean.Line(cmp.Or(it.Container, it.Author))
	default:
		return sender(cmp.Or(it.Author, it.Container))
	}
}

// sender gives the name without the address of the mail.
func sender(author string) string {
	if a, err := mail.ParseAddress(author); err == nil {
		return clean.Line(cmp.Or(strings.TrimSpace(a.Name), a.Address))
	}
	return clean.Line(author)
}

// task says what the user does with the item. Nobody answers a program or a newsletter.
func task(it core.Item) string {
	switch {
	case it.Kind == core.KindMessage && person(it) != "" && !it.IsAutomatic() && !it.Signals.Bulk:
		return "Answer " + person(it)
	case it.Signals.ReviewRequested:
		return "Review: " + heading(it)
	default:
		return heading(it)
	}
}

// heading drops the chat name that starts the title of a chat, because the page shows it already.
func heading(it core.Item) string {
	return cmp.Or(clean.Line(strings.TrimPrefix(it.Title, it.Container+": ")), clean.Line(it.Key))
}

func age(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	default:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	}
}

// laters gives the choices of the button Later. Next week is its first work day, and a chosen tomorrow can be a free day.
func laters(now time.Time, hours plan.Hours) []Later {
	at := func(day time.Time) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), 0, hours.Start, 0, 0, day.Location())
	}
	tomorrow := at(now.AddDate(0, 0, 1))
	monday := now.AddDate(0, 0, 7-(int(now.Weekday())+6)%7)
	for !hours.Works(monday) {
		monday = monday.AddDate(0, 0, 1)
	}
	week := at(monday)
	return []Later{
		{ID: "soon", Name: "In 2 hours", until: now.Add(2 * time.Hour)},
		{At: tomorrow.Format(startLayout), ID: "tomorrow", Name: "Tomorrow", Text: tomorrow.Format("Monday, 15:04"), until: tomorrow},
		{At: week.Format(startLayout), ID: "week", Name: "Next week", Text: week.Format("Monday, 15:04"), until: week},
	}
}

// laterAt reads a choice of laters, or a time such as 2027-01-12T14:30.
func laterAt(choice string, now time.Time, hours plan.Hours) (time.Time, error) {
	for _, l := range laters(now, hours) {
		if l.ID == choice {
			return l.until, nil
		}
	}
	until, err := parseStart(choice)
	if err == nil && !until.After(now) {
		err = errors.New("Select a time that is not over.")
	}
	return until, err
}

func backAt(until, now time.Time) string {
	today, day, clock := plan.Day(now), plan.Day(until), until.Format("15:04")
	switch {
	case day.Equal(today):
		return "today at " + clock
	case day.Equal(today.AddDate(0, 0, 1)):
		return "tomorrow at " + clock
	case day.Before(today.AddDate(0, 0, 7)):
		return "on " + until.Format("Monday") + " at " + clock
	}
	return "on " + until.Format("Monday 2 January") + " at " + clock
}
