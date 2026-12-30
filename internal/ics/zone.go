package ics

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

var errZone = errors.New("the file uses a time zone that it does not describe")

// A zone turns a clock time into an exact time. A clock time is a time.Time in UTC that has only the numbers of the clock.
type zone func(wall time.Time) time.Time

type zones struct {
	described map[string]zone
	local     *time.Location
}

// A shift is one rule of a described zone: from this clock time in each year, the zone has this offset.
type shift struct {
	offset time.Duration
	rule   string
	start  time.Time
}

func newZones(parts [][]property, local *time.Location) zones {
	z := zones{described: map[string]zone{}, local: local}
	for _, props := range parts {
		id, shifts := "", []shift{}
		for _, p := range props {
			if p.name == "TZID" {
				id = p.value
			}
			if p.name == "BEGIN" {
				shifts = append(shifts, shift{})
			}
			if len(shifts) == 0 {
				continue
			}
			s := &shifts[len(shifts)-1]
			switch p.name {
			case "DTSTART":
				s.start, _ = time.Parse(stampLayout, p.value)
			case "RRULE":
				s.rule = p.value
			case "TZOFFSETTO":
				s.offset = readOffset(p.value)
			}
		}
		if id != "" && len(shifts) > 0 {
			z.described[id] = describe(shifts)
		}
	}
	return z
}

func (z zones) read(p property) (time.Time, zone, error) {
	value := strings.TrimSpace(p.value)
	if len(value) == len(dateLayout) {
		wall, err := time.Parse(dateLayout, value)
		return wall, inLocation(z.local), err
	}
	digits, utc := strings.CutSuffix(value, "Z")
	wall, err := time.Parse(stampLayout, digits)
	if err != nil {
		return wall, nil, err
	}
	id := p.params["TZID"]
	switch {
	case utc:
		return wall, inLocation(time.UTC), nil
	case id == "":
		return wall, inLocation(z.local), nil
	}
	// LoadLocation gives the zone of this computer for "Local", and a file must not select that.
	if location, err := time.LoadLocation(id); err == nil && id != "Local" {
		return wall, inLocation(location), nil
	}
	// Outlook uses the names of Windows, such as "W. Europe Standard Time", and describes them in the file.
	if described, ok := z.described[id]; ok {
		return wall, described, nil
	}
	return wall, nil, errZone
}

func inLocation(l *time.Location) zone {
	return func(w time.Time) time.Time {
		return time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), 0, l)
	}
}

// describe uses the shift that started last before the clock time.
func describe(shifts []shift) zone {
	return func(wall time.Time) time.Time {
		offset, last := shifts[0].offset, time.Time{}
		for _, s := range shifts {
			for _, year := range []int{wall.Year() - 1, wall.Year()} {
				at := s.in(year)
				if !at.After(wall) && at.After(last) {
					offset, last = s.offset, at
				}
			}
		}
		return wall.Add(-offset)
	}
}

// in gives the clock time of the shift in a year. A shift without a rule happens one time.
func (s shift) in(year int) time.Time {
	if s.rule == "" || year < s.start.Year() {
		return s.start
	}
	r, err := readRule(s.rule, s.start)
	if err != nil {
		return s.start
	}
	first := time.Date(year, s.start.Month(), 1, s.start.Hour(), s.start.Minute(), 0, 0, time.UTC)
	if r.month != 0 {
		first = first.AddDate(0, int(r.month-s.start.Month()), 0)
	}
	found := r.inMonth(first, s.start.Day())
	if len(found) == 0 || !r.until.IsZero() && found[0].After(r.until) {
		return s.start
	}
	return found[0]
}

func wallOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

// readOffset reads texts such as +0100 and -0330.
func readOffset(text string) time.Duration {
	if len(text) < 5 {
		return 0
	}
	hours, _ := strconv.Atoi(text[1:3])
	minutes, _ := strconv.Atoi(text[3:5])
	offset := time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
	if text[0] == '-' {
		return -offset
	}
	return offset
}
