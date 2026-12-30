package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/ics"
	"github.com/sepcy/zingatia/internal/plan"
)

const (
	importDays  = 90
	maxMeetings = 1000
	shortest    = 15
)

var errLarge = errors.New("This file has more than 1000 meetings in the next 3 months. Export a smaller calendar.")

// ImportCalendar puts the meetings of a calendar file in the plan. The page reads the file, so Go needs no access to it.
func (a *App) ImportCalendar(ctx context.Context, text string) (string, error) {
	today := plan.Day(a.now())
	c, err := ics.Read(text, today, today.AddDate(0, 0, importDays), today.Location())
	if err != nil {
		return "", err
	}
	if len(c.Meetings) > maxMeetings {
		return "", errLarge
	}
	p, err := a.st.Plan(ctx)
	if err != nil {
		return "", err
	}
	var tasks []plan.Task
	meetings := 0
	for _, m := range c.Meetings {
		parts := split(m, p.Hours, today, today.AddDate(0, 0, importDays))
		tasks = append(tasks, parts...)
		if len(parts) > 0 {
			meetings++
		}
	}
	if len(tasks) > maxMeetings {
		return "", errLarge
	}
	var moved []plan.Task
	err = a.st.EditPlan(ctx, func(p *plan.Plan) error {
		moved = p.Import(tasks, c.UIDs, a.now())
		return nil
	})
	if err != nil {
		return "", err
	}
	return toldImport(meetings, c, len(moved)), nil
}

// split gives one task for the first day of a meeting and one for each work day after it, because the calendar has no block of two days.
func split(m ics.Meeting, hours plan.Hours, from, until time.Time) []plan.Task {
	var out []plan.Task
	title := cmp.Or(strings.TrimSpace(clean.Line(m.Title)), "Meeting")
	first, end := plan.Day(m.Start), m.Start.Add(time.Duration(max(m.Minutes, shortest))*time.Minute)
	day := first
	if day.Before(from) {
		day = from
	}
	for ; day.Before(end) && day.Before(until); day = day.AddDate(0, 0, 1) {
		start, stop, next := m.Start, end, day.AddDate(0, 0, 1)
		if day.After(first) {
			// The end of a late meeting after midnight is not in the way, because the day of work starts later.
			start = clock(day, hours.Start)
		}
		if !stop.Before(next) {
			stop = next
			if evening := clock(day, hours.End); end.After(clock(next, hours.Start)) && start.Before(evening) {
				stop = evening
			}
		}
		minutes := int(stop.Sub(start).Minutes())
		if minutes >= shortest && (day.Equal(first) || hours.Works(day)) {
			out = append(out, plan.Task{Kind: plan.Meeting, Minutes: minutes, Start: start, Title: title, UID: m.UID})
		}
	}
	return out
}

func clock(day time.Time, minute int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, minute, 0, 0, day.Location())
}

func toldImport(meetings int, c ics.Calendar, moved int) string {
	text := "The file has no meetings in the next 3 months."
	if meetings > 0 {
		text = fmt.Sprintf("Your calendar has %s from this file, for the next 3 months.", count(meetings, "meeting"))
	}
	if c.AllDay > 0 {
		text += fmt.Sprintf(" Zingatia left out %s without a time.", count(c.AllDay, "event"))
	}
	if c.Unknown > 0 {
		text += fmt.Sprintf(" Zingatia could not read %s.", count(c.Unknown, "event"))
	}
	if moved > 0 {
		text += fmt.Sprintf(" Zingatia moved %s to make room.", count(moved, "goal time"))
	}
	return text
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}
