package ics

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// Each day of the week, for each week of the month from both ends.
	maxDays = 7 * 11
	// Each day of the month, from both ends.
	maxMonthDays = 2 * 31
	// A file of another person can ask for a rule that never ends. No real series has more periods than this.
	maxPeriods = 40_000
)

var errRule = errors.New("the file uses a repetition that Zingatia cannot read")

var weekdays = map[string]time.Weekday{
	"FR": time.Friday, "MO": time.Monday, "SA": time.Saturday, "SU": time.Sunday, "TH": time.Thursday, "TU": time.Tuesday, "WE": time.Wednesday,
}

type rule struct {
	count int
	days  []ruleDay
	// exact is true when until is an exact time, and not a clock time.
	exact     bool
	every     int
	month     time.Month
	monthDays []int
	period    string
	position  int
	until     time.Time
	weekStart time.Weekday
}

// A ruleDay is a day of the week. Which is 2 for the second one of the month, -1 for the last one, and 0 for each one.
type ruleDay struct {
	day   time.Weekday
	which int
}

func readRule(text string, start time.Time) (rule, error) {
	r := rule{every: 1, weekStart: time.Monday}
	for _, part := range strings.Split(strings.ToUpper(strings.TrimSpace(text)), ";") {
		key, value, _ := strings.Cut(part, "=")
		var err error
		switch key {
		case "":
		case "BYDAY":
			r.days, err = readDays(value)
		case "BYMONTH":
			var n int
			n, err = number(value, 1, 12)
			r.month = time.Month(n)
		case "BYMONTHDAY":
			for _, one := range strings.Split(value, ",") {
				n, bad := number(one, -31, 31)
				if bad != nil || n == 0 {
					return r, errRule
				}
				r.monthDays = append(r.monthDays, n)
			}
		case "BYSETPOS":
			r.position, err = number(value, -31, 31)
		case "COUNT":
			r.count, err = number(value, 1, maxPeriods)
		case "FREQ":
			r.period = value
		case "INTERVAL":
			r.every, err = number(value, 1, 1000)
		case "UNTIL":
			r.until, r.exact, err = readUntil(value)
		case "WKST":
			day, ok := weekdays[value]
			if !ok {
				return r, errRule
			}
			r.weekStart = day
		default:
			return r, errRule
		}
		if err != nil {
			return r, errRule
		}
	}
	if len(r.days) > maxDays || len(r.monthDays) > maxMonthDays {
		return r, errRule
	}
	switch r.period {
	case "DAILY":
		if len(r.monthDays) > 0 || r.month != 0 || r.position != 0 {
			return r, errRule
		}
	case "WEEKLY":
		if len(r.monthDays) > 0 || r.month != 0 || r.position != 0 {
			return r, errRule
		}
		if len(r.days) == 0 {
			r.days = []ruleDay{{day: start.Weekday()}}
		}
	case "MONTHLY":
		if r.month != 0 {
			return r, errRule
		}
	case "YEARLY":
		if len(r.days) > 0 && r.month == 0 {
			return r, errRule
		}
	default:
		return r, errRule
	}
	return r, nil
}

// walls gives the clock times of the series between two times. The first one of the series is the start of the event.
func (r rule) walls(start, from, limit time.Time, left *work) ([]time.Time, error) {
	var out []time.Time
	count := 0
	skipped := r.before(start, from)
	for n := range maxPeriods {
		if err := left.use(r.length()); err != nil {
			return nil, err
		}
		found, begin := r.in(start, skipped+n)
		if begin.After(limit) {
			return out, nil
		}
		for _, at := range found {
			if at.Before(start) {
				continue
			}
			if r.count > 0 && count == r.count || at.After(limit) {
				return out, nil
			}
			count++
			if !at.Before(from) {
				out = append(out, at)
			}
		}
	}
	return nil, errRule
}

// before gives the number of periods that end before a time. A rule with a count must count from its start.
func (r rule) before(start, from time.Time) int {
	if r.count > 0 || !from.After(start) {
		return 0
	}
	n := 0
	switch r.period {
	case "DAILY":
		n = int(from.Sub(start) / (24 * time.Hour))
	case "MONTHLY":
		n = (from.Year()-start.Year())*12 + int(from.Month()-start.Month())
	case "WEEKLY":
		n = int(from.Sub(start) / (7 * 24 * time.Hour))
	case "YEARLY":
		n = from.Year() - start.Year()
	}
	return max(n/r.every-1, 0)
}

// length is the number of days in one period that in looks at.
func (r rule) length() int {
	switch r.period {
	case "DAILY":
		return 1
	case "WEEKLY":
		return 7
	}
	return 31
}

// in gives the times in one period of the series, and the begin of the period.
func (r rule) in(start time.Time, n int) ([]time.Time, time.Time) {
	switch r.period {
	case "DAILY":
		at := start.AddDate(0, 0, n*r.every)
		if len(r.days) > 0 && !slices.ContainsFunc(r.days, func(d ruleDay) bool { return d.day == at.Weekday() }) {
			return nil, at
		}
		return []time.Time{at}, at
	case "WEEKLY":
		back := (int(start.Weekday()) - int(r.weekStart) + 7) % 7
		first := start.AddDate(0, 0, n*r.every*7-back)
		var out []time.Time
		for i := range 7 {
			at := first.AddDate(0, 0, i)
			if slices.ContainsFunc(r.days, func(d ruleDay) bool { return d.day == at.Weekday() }) {
				out = append(out, at)
			}
		}
		return out, first
	}
	first := time.Date(start.Year(), start.Month(), 1, start.Hour(), start.Minute(), start.Second(), 0, time.UTC)
	if r.period == "MONTHLY" {
		first = first.AddDate(0, n*r.every, 0)
	} else {
		if r.month != 0 {
			first = first.AddDate(0, int(r.month-start.Month()), 0)
		}
		first = first.AddDate(n*r.every, 0, 0)
	}
	return r.inMonth(first, start.Day()), first
}

// inMonth gives the times in the month of first. Without a day in the rule, it is the day of the first event, and a
// month without that day gives nothing.
func (r rule) inMonth(first time.Time, day int) []time.Time {
	length := first.AddDate(0, 1, -1).Day()
	var out []time.Time
	for d := 1; d <= length; d++ {
		at := first.AddDate(0, 0, d-1)
		fits := len(r.days) > 0 || len(r.monthDays) > 0 || d == day
		if len(r.monthDays) > 0 {
			fits = slices.Contains(r.monthDays, d) || slices.Contains(r.monthDays, d-length-1)
		}
		if len(r.days) > 0 {
			fits = fits && slices.ContainsFunc(r.days, func(o ruleDay) bool {
				return o.day == at.Weekday() && (o.which == 0 || o.which == (d-1)/7+1 || o.which == -((length-d)/7+1))
			})
		}
		if fits {
			out = append(out, at)
		}
	}
	switch at := r.position; {
	case at == 0:
		return out
	case at > 0 && at <= len(out):
		return out[at-1 : at]
	case at < 0 && -at <= len(out):
		return out[len(out)+at : len(out)+at+1]
	}
	return nil
}

func readDays(text string) ([]ruleDay, error) {
	var out []ruleDay
	for _, one := range strings.Split(text, ",") {
		if len(one) < 2 {
			return nil, errRule
		}
		day, ok := weekdays[one[len(one)-2:]]
		if !ok {
			return nil, errRule
		}
		d := ruleDay{day: day}
		if which := one[:len(one)-2]; which != "" {
			n, err := number(which, -5, 5)
			if err != nil {
				return nil, err
			}
			d.which = n
		}
		out = append(out, d)
	}
	return out, nil
}

func readUntil(text string) (time.Time, bool, error) {
	if len(text) == len(dateLayout) {
		day, err := time.Parse(dateLayout, text)
		return day.Add(24*time.Hour - time.Second), false, err
	}
	digits, exact := strings.CutSuffix(text, "Z")
	at, err := time.Parse(stampLayout, digits)
	return at, exact, err
}

func number(text string, low, high int) (int, error) {
	n, err := strconv.Atoi(text)
	if err != nil || n < low || n > high {
		return 0, errRule
	}
	return n, nil
}
