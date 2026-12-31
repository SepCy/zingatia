// Package ics reads the meetings of a calendar file, which other calendar programs export (RFC 5545).
package ics

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	stampLayout = "20060102T150405"
	dateLayout  = "20060102"
	// Longer meetings and titles are not from a person.
	maxMinutes = 10 * 366 * 24 * 60
	maxTitle   = 200
	maxUID     = 1000
	// Some thousand real series need much less than this. It takes about one second.
	maxWork = 10_000_000
)

var (
	errFile = errors.New("This is not a calendar file. Export a file with the end .ics from your calendar.")
	errWork = errors.New("This calendar file has too many repetitions. Export a smaller calendar.")
)

type Meeting struct {
	Minutes int
	Start   time.Time
	Title   string
	UID     string
}

// Calendar is what the file has between two times. UIDs has all events of the file, also the ones that ended or were
// cancelled, so that a second import can remove their old meetings.
type Calendar struct {
	// AllDay counts the events without a clock time, such as a birthday. They take no time from the day.
	AllDay   int
	Meetings []Meeting
	UIDs     []string
	// Unknown counts the events with a time or a repetition that this package cannot read.
	Unknown int
}

type property struct {
	name   string
	params map[string]string
	value  string
}

type event struct {
	allDay    bool
	cancelled bool
	excluded  moments
	minutes   int
	// original is the time that a changed meeting of a series had before the change.
	original time.Time
	rule     string
	title    string
	uid      string
	wall     time.Time
	zone     zone
}

// Moments are exact times, in seconds. Two times of different zones can be the same moment.
type moments map[int64]bool

// Work is what Read can still do. One file can ask for much work with few bytes, so all events use the same amount.
type work int

// Read gives the meetings between two times, also one that started before and still runs. Local is the zone for a time without a zone.
func Read(text string, from, until time.Time, local *time.Location) (Calendar, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(text)), "BEGIN:VCALENDAR") {
		return Calendar{}, errFile
	}
	var c Calendar
	var events []event
	parts := components(text)
	zones := newZones(parts["VTIMEZONE"], local)
	left := work(maxWork)
	known := map[string]bool{}
	for _, props := range parts["VEVENT"] {
		e, err := readEvent(props, zones)
		if e.uid != "" && !known[e.uid] {
			known[e.uid] = true
			c.UIDs = append(c.UIDs, e.uid)
		}
		switch {
		case err != nil || e.uid == "":
			c.Unknown++
		case e.allDay:
			c.AllDay++
		default:
			events = append(events, e)
		}
	}
	changed := map[string]moments{}
	for _, e := range events {
		if !e.original.IsZero() {
			if changed[e.uid] == nil {
				changed[e.uid] = moments{}
			}
			changed[e.uid][e.original.Unix()] = true
		}
	}
	for _, e := range events {
		if e.cancelled {
			continue
		}
		starts, err := e.starts(from, until, &left)
		if errors.Is(err, errWork) {
			return Calendar{}, err
		}
		if err != nil {
			c.Unknown++
			continue
		}
		for _, start := range starts {
			ended := start.Before(from) && !start.Add(time.Duration(e.minutes)*time.Minute).After(from)
			moved := e.original.IsZero() && changed[e.uid][start.Unix()]
			if ended || !start.Before(until) || moved || e.excluded[start.Unix()] {
				continue
			}
			c.Meetings = append(c.Meetings, Meeting{Minutes: e.minutes, Start: start.In(local), Title: e.title, UID: e.uid})
		}
	}
	slices.SortStableFunc(c.Meetings, func(a, b Meeting) int { return a.Start.Compare(b.Start) })
	return c, nil
}

// starts gives the times of the repetitions before until. It leaves out the ones that ended more than a day before from.
func (e event) starts(from, until time.Time, left *work) ([]time.Time, error) {
	if e.rule == "" || !e.original.IsZero() {
		return []time.Time{e.zone(e.wall)}, nil
	}
	r, err := readRule(e.rule, e.wall)
	if err != nil {
		return nil, err
	}
	// The end of a rule is an exact time or a clock time. A day of room covers each zone, and the loop checks it again.
	first := wallOf(from).Add(-time.Duration(e.minutes)*time.Minute).AddDate(0, 0, -1)
	walls, err := r.walls(e.wall, first, wallOf(until).AddDate(0, 0, 1), left)
	if err != nil {
		return nil, err
	}
	var out []time.Time
	for _, w := range walls {
		if err := left.use(zoneWork); err != nil {
			return nil, err
		}
		at := e.zone(w)
		if !r.until.IsZero() && (r.exact && at.After(r.until) || !r.exact && w.After(r.until)) {
			break
		}
		out = append(out, at)
	}
	return out, nil
}

// use takes from the work that is left. The receiver is a pointer, because all events change the same number.
func (w *work) use(n int) error {
	if *w -= work(n); *w < 0 {
		return errWork
	}
	return nil
}

func readEvent(props []property, zones zones) (event, error) {
	e := event{}
	var end time.Time
	var failed error
	length := -1
	for _, p := range props {
		var err error
		switch p.name {
		case "DTSTART":
			e.allDay = len(p.value) == len(dateLayout)
			e.wall, e.zone, err = zones.read(p)
		case "DTEND":
			var z zone
			if end, z, err = zones.read(p); err == nil {
				end = z(end)
			}
		case "DURATION":
			length, err = readDuration(p.value)
		case "EXDATE":
			for _, one := range strings.Split(p.value, ",") {
				w, z, bad := zones.read(property{params: p.params, value: one})
				if bad != nil {
					err = bad
					break
				}
				if e.excluded == nil {
					e.excluded = moments{}
				}
				e.excluded[z(w).Unix()] = true
			}
		case "RECURRENCE-ID":
			var w time.Time
			var z zone
			if w, z, err = zones.read(p); err == nil {
				e.original = z(w)
			}
		case "RRULE":
			if e.rule != "" {
				err = errRule
			}
			e.rule = p.value
		case "RDATE":
			err = errRule
		case "STATUS":
			e.cancelled = strings.EqualFold(p.value, "CANCELLED")
		case "SUMMARY":
			e.title = shorten(unescape(shorten(p.value, 2*maxTitle)), maxTitle)
		case "UID":
			if e.uid = p.value; len(e.uid) > maxUID {
				e.uid, err = "", errFile
			}
		}
		if err != nil && failed == nil {
			failed = err
		}
	}
	if failed != nil {
		return e, failed
	}
	if e.zone == nil {
		return e, errFile
	}
	if length < 0 && !end.IsZero() {
		length = int(end.Sub(e.zone(e.wall)).Minutes())
	}
	e.minutes = min(max(length, 0), maxMinutes)
	return e, nil
}

// components gives the properties of each VEVENT and VTIMEZONE. A part inside a zone starts with a BEGIN property,
// and a part inside an event, such as an alarm, is left out.
func components(text string) map[string][][]property {
	out := map[string][][]property{}
	var open []string
	var now []property
	for _, line := range unfold(text) {
		p, ok := readLine(line)
		if !ok {
			continue
		}
		kind := strings.ToUpper(p.value)
		switch p.name {
		case "BEGIN":
			open = append(open, kind)
			if len(open) == 2 {
				now = nil
			} else if len(open) == 3 && open[1] == "VTIMEZONE" {
				now = append(now, p)
			}
			continue
		case "END":
			if len(open) == 2 {
				out[open[1]] = append(out[open[1]], now)
			}
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
			continue
		}
		if len(open) == 2 || len(open) == 3 && open[1] == "VTIMEZONE" {
			now = append(now, p)
		}
	}
	return out
}

// unfold joins the lines: a line that starts with a space continues the line before it.
func unfold(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.NewReplacer("\n ", "", "\n\t", "").Replace(text)
	return strings.Split(text, "\n")
}

// readLine reads NAME;PARAM=VALUE:value. A value in quotes can have a colon or a semicolon.
func readLine(line string) (property, bool) {
	quoted := false
	var cuts []int
	for i, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
		case r == ';' && !quoted:
			cuts = append(cuts, i)
		case r == ':' && !quoted:
			p := property{params: map[string]string{}, value: strings.TrimSpace(line[i+1:])}
			cuts = append(cuts, i)
			p.name = strings.ToUpper(line[:cuts[0]])
			for n := range len(cuts) - 1 {
				key, value, _ := strings.Cut(line[cuts[n]+1:cuts[n+1]], "=")
				p.params[strings.ToUpper(key)] = strings.Trim(value, `"`)
			}
			return p, true
		}
	}
	return property{}, false
}

// shorten keeps the first characters. A range over a text gives the byte where each character starts, so no character is cut.
func shorten(text string, most int) string {
	n := 0
	for i := range text {
		if n == most {
			return text[:i]
		}
		n++
	}
	return text
}

func unescape(text string) string {
	return strings.NewReplacer(`\\`, `\`, `\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";").Replace(text)
}

// readDuration reads texts such as PT1H30M, P1D and P2W.
func readDuration(text string) (int, error) {
	units := map[byte]int{'D': 24 * 60, 'H': 60, 'M': 1, 'W': 7 * 24 * 60}
	rest, ok := strings.CutPrefix(strings.TrimPrefix(text, "+"), "P")
	if !ok || rest == "" {
		return 0, errFile
	}
	total, number := 0, ""
	for i := range len(rest) {
		switch c := rest[i]; {
		case c >= '0' && c <= '9':
			number += string(c)
		case c == 'T' && number == "":
		case c == 'S' && number != "":
			number = ""
		default:
			n, err := strconv.Atoi(number)
			if err != nil || units[c] == 0 || n > 10_000 {
				return 0, errFile
			}
			total, number = total+n*units[c], ""
		}
	}
	return total, nil
}
