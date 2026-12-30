package plan

import (
	"errors"
	"slices"
	"time"
)

const (
	shortestDay = 60
	wholeDay    = 24 * 60
)

// Hours is when the user works. The planner uses only this time, but the user can put a task at each time. Hours without
// days are the usual ones: Monday to Friday, 9:00 to 17:00.
type Hours struct {
	Days []time.Weekday `json:"days"`
	// End and Start are minutes of the day.
	End   int `json:"end"`
	Start int `json:"start"`
}

// Check makes sure that the planner can use the hours of the page.
func (h Hours) Check() error {
	for i, day := range h.Days {
		if day < time.Sunday || day > time.Saturday || slices.Contains(h.Days[:i], day) {
			return errors.New("Zingatia does not know these days.")
		}
	}
	switch {
	case len(h.Days) == 0:
		return errors.New("Keep 1 work day or more.")
	case h.Start < 0 || h.End > wholeDay || h.Start%quarter != 0 || h.End%quarter != 0:
		return errors.New("Zingatia does not know this time.")
	case h.End-h.Start < shortestDay:
		return errors.New("Your work day must have 1 hour or more.")
	}
	return nil
}

func (h Hours) OrDefault() Hours {
	if len(h.Days) == 0 {
		return Hours{Days: []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}, End: 17 * 60, Start: 9 * 60}
	}
	return h
}

// Week gives the Monday of the week. On a weekend after the last work day, that is the next one, because the user plans ahead then.
func (h Hours) Week(t time.Time) time.Time {
	last := sinceMonday(time.Friday)
	for _, day := range h.Days {
		last = max(last, sinceMonday(day))
	}
	since := sinceMonday(t.Weekday())
	if since > last {
		since -= 7
	}
	return Day(t).AddDate(0, 0, -since)
}

func (h Hours) Works(day time.Time) bool {
	return slices.Contains(h.OrDefault().Days, day.Weekday())
}

// room is the time of a day that the planner can fill. The other time stays empty, because each day brings work that nobody
// planned: 90 minutes, or a quarter of a short day.
func (h Hours) room() int {
	length := h.End - h.Start
	return length - min(90, length/4)
}

func sinceMonday(day time.Weekday) int {
	return (int(day) + 6) % 7
}
