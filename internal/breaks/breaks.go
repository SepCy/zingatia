// Package breaks holds the moments at which Zingatia tells the user about new items.
package breaks

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"
)

// Kind is one moment. The shell add-ons write the names commit, push and test.
type Kind string

const (
	Away   Kind = "away"
	Commit Kind = "commit"
	Push   Kind = "push"
	Test   Kind = "test"
)

const (
	awayKey   = "ZINGATIA_AWAY"
	digestKey = "ZINGATIA_DIGEST"
	kindsKey  = "ZINGATIA_BREAKS"
	off       = "off"
)

// The order is the order on the screen.
var Kinds = []Kind{Away, Commit, Push, Test}

var reasons = map[Kind]string{
	Away:   "You are back",
	Commit: "After your commit",
	Push:   "After your push",
	Test:   "After your test run",
}

// Settings says which breaks count. Only the hour and the minute of each digest time count.
type Settings struct {
	Away   time.Duration
	Digest []time.Time
	On     map[Kind]bool
}

// FormatTimes gives the list that ParseTimes reads.
func FormatTimes(times []time.Time) string {
	if len(times) == 0 {
		return off
	}
	var out []string
	for _, t := range times {
		out = append(out, t.Format("15:04"))
	}
	return strings.Join(out, ",")
}

// Parse reads the settings with get. A setting without a value gets its default.
func Parse(get func(key string) string) (Settings, error) {
	value := func(key, fallback string) string {
		if v := strings.TrimSpace(get(key)); v != "" {
			return v
		}
		return fallback
	}
	s := Settings{On: map[Kind]bool{}}
	var err error
	if s.Away, err = parseAway(value(awayKey, "5m")); err != nil {
		return Settings{}, err
	}
	if s.Digest, err = ParseTimes(value(digestKey, "12:00,17:00")); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", digestKey, err)
	}
	kinds := value(kindsKey, "away,commit,push,test")
	if kinds == off {
		return s, nil
	}
	for _, v := range strings.Split(kinds, ",") {
		k := Kind(strings.TrimSpace(v))
		if reasons[k] == "" {
			return Settings{}, fmt.Errorf("%s: %q is not a break. Use a list of away, commit, push and test, or off.", kindsKey, v)
		}
		s.On[k] = true
	}
	return s, nil
}

// ParseTimes reads a list such as "12:00,17:00". "off" gives no times.
func ParseTimes(list string) ([]time.Time, error) {
	if strings.TrimSpace(list) == off {
		return nil, nil
	}
	var times []time.Time
	for _, v := range strings.Split(list, ",") {
		t, err := time.Parse("15:04", strings.TrimSpace(v))
		if err != nil {
			return nil, fmt.Errorf("%q is not a time. Use times such as 12:00,17:00, or off.", v)
		}
		times = append(times, t)
	}
	return times, nil
}

// Reason tells the user why a notification comes now.
func (k Kind) Reason() string {
	return reasons[k]
}

// Values gives the settings as the settings file holds them.
func (s Settings) Values() map[string]string {
	var on []string
	for _, k := range Kinds {
		if s.On[k] {
			on = append(on, string(k))
		}
	}
	if len(on) == 0 {
		on = []string{off}
	}
	return map[string]string{
		awayKey:   strconv.Itoa(int(s.Away.Minutes())) + "m",
		digestKey: FormatTimes(s.Digest),
		kindsKey:  strings.Join(on, ","),
	}
}

// With gives a copy with one break on or off. The map of s stays as it is.
func (s Settings) With(k Kind, on bool) Settings {
	s.On = maps.Clone(s.On)
	s.On[k] = on
	return s
}

func parseAway(text string) (time.Duration, error) {
	d, err := time.ParseDuration(text)
	if err != nil || d < time.Minute || d%time.Minute != 0 {
		return 0, fmt.Errorf("%s is %q. Use full minutes, such as 5m.", awayKey, text)
	}
	return d, nil
}
