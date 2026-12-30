package app

import (
	"cmp"
	"context"
	"slices"

	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/plan"
)

const reportDays = 7

// Reports looks back at the last days. The page counts, because the user can select one project.
type Reports struct {
	Arrivals []Arrival `json:"arrivals"`
	// Days has the last 7 days, and today is the last one.
	Days  []string `json:"days"`
	Waits []Wait   `json:"waits"`
}

// An Arrival is an item that needed the user on a day. An item that comes back on the same day is one arrival.
type Arrival struct {
	Day     string `json:"day"`
	Key     string `json:"key"`
	Place   string `json:"place"`
	Project int64  `json:"project"`
	Source  string `json:"source"`
	Title   string `json:"title"`
	Urgent  bool   `json:"urgent"`
	// Who is the person who wrote, or the tool.
	Who string `json:"who"`
}

type Wait struct {
	Hours int    `json:"hours"`
	Key   string `json:"key"`
}

func (a *App) Reports(ctx context.Context) (Reports, error) {
	today := plan.Day(a.now())
	first := today.AddDate(0, 0, 1-reportDays)
	r := Reports{Arrivals: []Arrival{}, Days: []string{}, Waits: []Wait{}}
	for i := range reportDays {
		r.Days = append(r.Days, first.AddDate(0, 0, i).Format(dayLayout))
	}
	came, err := a.st.Arrivals(ctx, first)
	if err != nil {
		return r, err
	}
	keys := []string{}
	for _, c := range came {
		keys = append(keys, c.Key)
	}
	slices.Sort(keys)
	known, err := a.st.Known(ctx, slices.Compact(keys))
	if err != nil {
		return r, err
	}
	chosen, err := a.st.Choices(ctx)
	if err != nil {
		return r, err
	}
	shown := map[string]Item{}
	for _, it := range known {
		if !slices.Contains(chosen.Off, it.Source) {
			shown[it.Key] = showChosen(it, chosen, a.now())
		}
	}
	type once struct{ day, key string }
	at := map[once]int{}
	for _, c := range came {
		it, ok := shown[c.Key]
		if !ok || c.Priority == core.FYI {
			continue
		}
		day := c.Changed.In(today.Location()).Format(dayLayout)
		i, again := at[once{day, c.Key}]
		if !again {
			i = len(r.Arrivals)
			at[once{day, c.Key}] = i
			r.Arrivals = append(r.Arrivals, Arrival{Day: day, Key: c.Key, Project: it.Project, Source: it.Source, Title: it.Task, Who: cmp.Or(it.Person, it.Tool)})
		}
		r.Arrivals[i].Urgent = r.Arrivals[i].Urgent || c.Priority == core.Urgent
	}
	for _, it := range known {
		for i := range r.Arrivals {
			if r.Arrivals[i].Key == it.Key {
				r.Arrivals[i].Place = reportPlace(it)
			}
		}
	}
	open, err := a.st.List(ctx)
	if err != nil {
		return r, err
	}
	for _, it := range open {
		if it.Priority != core.FYI {
			r.Waits = append(r.Waits, Wait{Hours: max(0, int(a.now().Sub(it.Changed).Hours())), Key: it.Key})
		}
	}
	slices.SortStableFunc(r.Waits, func(a, b Wait) int { return cmp.Compare(b.Hours, a.Hours) })
	return r, nil
}

// reportPlace gives the row of the report. A row for each chat or mailbox would be too many rows.
func reportPlace(it core.Item) string {
	switch it.Source {
	case "slack", "telegram":
		return "Messages"
	case "gmail", "jmap", "outlook":
		return "Mail"
	case "sentry":
		return "Sentry"
	}
	return cmp.Or(clean.Line(it.Container), core.SourceName(clean.Line(it.Source)))
}
