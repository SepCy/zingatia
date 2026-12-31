package digest

import (
	"fmt"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
)

const MaxItems = 10

// Group has the items of one chat or project.
type Group struct {
	Items []core.Item
	Name  string
}

// ByPlace keeps the order of the items. Most items for information come in groups, so the user reads them by place.
func ByPlace(items []core.Item) []Group {
	var groups []Group
	at := map[string]int{}
	for _, it := range items {
		name := Place(it)
		i, ok := at[name]
		if !ok {
			i = len(groups)
			at[name] = i
			groups = append(groups, Group{Name: name})
		}
		groups[i].Items = append(groups[i].Items, it)
	}
	return groups
}

func Place(it core.Item) string {
	name := core.SourceName(it.Source)
	if it.Container == "" {
		return name
	}
	return name + " " + it.Container
}

func Status(counts map[core.Priority]int) string {
	return fmt.Sprintf("⚑%d ●%d ○%d", counts[core.Urgent], counts[core.ForYou], counts[core.FYI])
}

// The items must be in display order, as the store lists them.
func Text(items []core.Item, now time.Time) string {
	needed := needsUser(items)
	var b strings.Builder
	fmt.Fprintln(&b, header(len(needed)))
	for _, it := range needed[:min(len(needed), MaxItems)] {
		fmt.Fprintf(&b, "- %s (%s, %s)\n", clean.Line(it.Title), clean.Line(it.Key), Age(it.Updated, now))
	}
	return b.String()
}

func Age(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// Due tells whether a digest time passed after the last digest. Yesterday counts too, so a computer
// that was off at 17:00 shows the digest the next morning.
func Due(times []time.Time, last, now time.Time) bool {
	for _, t := range times {
		for days := range 2 {
			at := time.Date(now.Year(), now.Month(), now.Day()-days, t.Hour(), t.Minute(), 0, 0, now.Location())
			if at.After(last) && !at.After(now) {
				return true
			}
		}
	}
	return false
}

func needsUser(items []core.Item) []core.Item {
	var needed []core.Item
	for _, it := range items {
		if it.Priority == core.Urgent || it.Priority == core.ForYou {
			needed = append(needed, it)
		}
	}
	return needed
}

func header(n int) string {
	switch n {
	case 0:
		return "Nothing needs you."
	case 1:
		return "1 item needs you."
	default:
		return fmt.Sprintf("%d items need you.", n)
	}
}
