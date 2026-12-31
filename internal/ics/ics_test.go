package ics

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func file(parts ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + strings.ReplaceAll(strings.Join(parts, "\n"), "\n", "\r\n") + "\r\nEND:VCALENDAR\r\n"
}

func event1(lines string) string {
	return "BEGIN:VEVENT\nUID:a\nSUMMARY:Team call\n" + lines + "\nEND:VEVENT"
}

// The rules of this zone are the ones of Berlin, with the name that Outlook gives them.
const outlookZone = `BEGIN:VTIMEZONE
TZID:W. Europe Standard Time
BEGIN:STANDARD
DTSTART:16010101T030000
TZOFFSETFROM:+0200
TZOFFSETTO:+0100
RRULE:FREQ=YEARLY;INTERVAL=1;BYDAY=-1SU;BYMONTH=10
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:16010101T020000
TZOFFSETFROM:+0100
TZOFFSETTO:+0200
RRULE:FREQ=YEARLY;INTERVAL=1;BYDAY=-1SU;BYMONTH=3
END:DAYLIGHT
END:VTIMEZONE`

// All times are in Dar es Salaam, which is 3 hours before UTC and has no summer time.
func TestRead(t *testing.T) {
	local := time.FixedZone("EAT", 3*60*60)
	from := time.Date(2027, 1, 11, 0, 0, 0, 0, local)
	until := from.AddDate(0, 0, 28)
	tests := []struct {
		name string
		text string
		want string
	}{
		{"a time without a zone", file(event1("DTSTART:20270113T100000\nDTEND:20270113T103000")), "01-13 10:00 30"},
		{"UTC and a duration", file(event1("DTSTART:20270113T100000Z\nDURATION:PT1H30M")), "01-13 13:00 90"},
		{"a named zone", file(event1("DTSTART;TZID=Europe/Berlin:20270113T100000\nDTEND;TZID=Europe/Berlin:20270113T110000")), "01-13 12:00 60"},
		{"a zone of Outlook", file(outlookZone, event1("DTSTART;TZID=\"W. Europe Standard Time\":20270113T100000\nDTEND;TZID=\"W. Europe Standard Time\":20270113T110000")), "01-13 12:00 60"},
		{"before the first day", file(event1("DTSTART:20270110T100000\nDTEND:20270110T110000")), ""},
		{"started before the first day", file(event1("DTSTART:20270110T100000\nDTEND:20270112T110000")), "01-10 10:00 2940"},
		{"cancelled", file(event1("STATUS:CANCELLED\nDTSTART:20270113T100000\nDTEND:20270113T110000")), ""},
		{"each day, 3 times", file(event1("DTSTART:20270110T090000\nDURATION:PT15M\nRRULE:FREQ=DAILY;COUNT=3")), "01-11 09:00 15, 01-12 09:00 15"},
		{"two days in each second week", file(event1("DTSTART:20261229T090000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,TH")), "01-12 09:00 60, 01-14 09:00 60, 01-26 09:00 60, 01-28 09:00 60"},
		{"until a day", file(event1("DTSTART:20270104T090000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;UNTIL=20270118")), "01-11 09:00 60, 01-18 09:00 60"},
		{"until an exact time", file(event1("DTSTART:20270104T090000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;UNTIL=20270118T055959Z")), "01-11 09:00 60"},
		{"the second Tuesday", file(event1("DTSTART:20261208T090000\nDURATION:PT1H\nRRULE:FREQ=MONTHLY;BYDAY=2TU")), "01-12 09:00 60"},
		{"the last Friday, as Outlook writes it", file(event1("DTSTART:20261225T090000\nDURATION:PT1H\nRRULE:FREQ=MONTHLY;BYDAY=FR;BYSETPOS=-1")), "01-29 09:00 60"},
		{"day 31", file(event1("DTSTART:20261031T090000\nDURATION:PT1H\nRRULE:FREQ=MONTHLY")), "01-31 09:00 60"},
		{"each year", file(event1("DTSTART:20200120T090000\nDURATION:PT1H\nRRULE:FREQ=YEARLY")), "01-20 09:00 60"},
		{"without one day", file(event1("DTSTART:20270111T090000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;COUNT=3\nEXDATE:20270118T090000")), "01-11 09:00 60, 01-25 09:00 60"},
		{"one meeting moved", file(event1("DTSTART:20270111T090000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;COUNT=2"), event1("RECURRENCE-ID:20270118T090000\nDTSTART:20270119T140000\nDURATION:PT30M")), "01-11 09:00 60, 01-19 14:00 30"},
		{"one meeting cancelled", file(event1("DTSTART:20270111T090000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;COUNT=2"), event1("RECURRENCE-ID:20270118T090000\nDTSTART:20270118T090000\nSTATUS:CANCELLED")), "01-11 09:00 60"},
		{"an alarm does not change the event", file(event1("DTSTART:20270113T100000\nDURATION:PT1H\nBEGIN:VALARM\nDURATION:PT5M\nTRIGGER:-PT5M\nEND:VALARM")), "01-13 10:00 60"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Read(tt.text, from, until, local)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, m := range c.Meetings {
				got = append(got, m.Start.Format("01-02 15:04 ")+strconv.Itoa(m.Minutes))
				if m.Title != "Team call" || m.UID != "a" {
					t.Errorf("meeting = %+v", m)
				}
			}
			if got := strings.Join(got, ", "); got != tt.want || c.Unknown != 0 {
				t.Errorf("got %q, want %q, unknown %d", got, tt.want, c.Unknown)
			}
		})
	}
}

// The clock time of a series stays the same when the zone changes to summer time.
func TestSeriesInSummerTime(t *testing.T) {
	from := time.Date(2027, 3, 22, 0, 0, 0, 0, time.UTC)
	for _, id := range []string{"Europe/Berlin", "W. Europe Standard Time"} {
		c, err := Read(file(outlookZone, event1("DTSTART;TZID="+id+":20270322T100000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;COUNT=2")), from, from.AddDate(0, 0, 28), time.UTC)
		if err != nil || len(c.Meetings) != 2 {
			t.Fatalf("%s: %+v, %v", id, c, err)
		}
		if a, b := c.Meetings[0].Start.Hour(), c.Meetings[1].Start.Hour(); a != 9 || b != 8 {
			t.Errorf("%s: hours in UTC = %d and %d, want 9 and 8", id, a, b)
		}
	}
}

func TestReadCounts(t *testing.T) {
	from := time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC)
	bad := []string{
		"DTSTART;TZID=Mars/Base:20270113T100000", "DTSTART:tomorrow", "DTSTART:20270113T100000\nRRULE:FREQ=SECONDLY", "DTSTART:20270113T100000\nRRULE:FREQ=DAILY;INTERVAL=0",
		"DTSTART:00010101T100000\nRRULE:FREQ=DAILY", "DTSTART:20270113T100000\nDURATION:P99999999999999D", "SUMMARY:No time", "DTSTART:20270113T100000\nRRULE:FREQ=WEEKLY;BYDAY=,",
	}
	for _, lines := range bad {
		c, err := Read(file(event1(lines)), from, from.AddDate(0, 0, 28), time.UTC)
		if err != nil || c.Unknown != 1 || len(c.Meetings) != 0 || !slices.Equal(c.UIDs, []string{"a"}) {
			t.Errorf("%q: %+v, %v", lines, c, err)
		}
	}
	c, err := Read(file(event1("DTSTART;VALUE=DATE:20270113")), from, from.AddDate(0, 0, 28), time.UTC)
	if err != nil || c.AllDay != 1 || len(c.Meetings) != 0 {
		t.Errorf("a day: %+v, %v", c, err)
	}
	for _, text := range []string{"", "hello", "<html></html>"} {
		if _, err := Read(text, from, from, time.UTC); err == nil {
			t.Errorf("%q gives no error", text)
		}
	}
}

func TestTitle(t *testing.T) {
	from := time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC)
	c, err := Read(file("BEGIN:VEVENT\nUID:b\nSUMMARY;LANGUAGE=\"en;x:y\":Plan\\, build\\n and sh\n ip\nDTSTART:20270113T100000\nEND:VEVENT"), from, from.AddDate(0, 0, 28), time.UTC)
	if err != nil || len(c.Meetings) != 1 || c.Meetings[0].Title != "Plan, build  and ship" {
		t.Errorf("%+v, %v", c, err)
	}
}

func FuzzRead(f *testing.F) {
	f.Add(file(outlookZone, event1("DTSTART:20270111T090000\nDURATION:PT1H\nRRULE:FREQ=MONTHLY;BYDAY=2TU;BYSETPOS=-1")))
	from := time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, text string) {
		c, _ := Read(text, from, from.AddDate(0, 0, 28), time.UTC)
		for _, m := range c.Meetings {
			if m.Minutes < 0 || m.Start.Before(from) && !m.Start.Add(time.Duration(m.Minutes)*time.Minute).After(from) {
				t.Errorf("meeting = %+v", m)
			}
		}
	})
}

// A file of another person can ask for much work with few bytes.
func TestReadHasALimitOfWork(t *testing.T) {
	from := time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC)
	many := func(n int, one func(int) string) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(one(i))
		}
		return b.String()
	}
	daily := func(rule string) string {
		return many(2000, func(i int) string {
			return "BEGIN:VEVENT\nUID:" + strconv.Itoa(i) + "\nDTSTART:19200101T090000Z\n" + rule + "\nEND:VEVENT\n"
		})
	}
	shifts := "BEGIN:VTIMEZONE\nTZID:Odd\n" + many(2000, func(int) string {
		return "BEGIN:STANDARD\nDTSTART:19200101T030000\nTZOFFSETTO:+0100\nRRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10\nEND:STANDARD\n"
	}) + "END:VTIMEZONE\n"
	for name, tt := range map[string]struct {
		text    string
		wantErr bool
	}{
		"a count that is long over": {daily("RRULE:FREQ=DAILY;COUNT=40000"), true},
		"an old series":             {daily("RRULE:FREQ=DAILY;UNTIL=19300101T000000Z"), false},
		"changes of one meeting": {many(20000, func(i int) string {
			return "BEGIN:VEVENT\nUID:a\nDTSTART:20200101T090000Z\nRECURRENCE-ID:20200101T090000Z\nEND:VEVENT\n"
		}), false},
		"days without a meeting": {event1("DTSTART:19200101T090000Z\nRRULE:FREQ=DAILY\nEXDATE:" + strings.Repeat("20270112T090000Z,", 50000) + "20270112T090000Z"), false},
		"shifts of a zone":       {shifts + event1("DTSTART;TZID=Odd:19200101T090000\nRRULE:FREQ=DAILY"), false},
	} {
		t.Run(name, func(t *testing.T) {
			began := time.Now()
			_, err := Read(file(tt.text), from, from.AddDate(0, 0, 92), time.UTC)
			if (err != nil) != tt.wantErr {
				t.Errorf("Read gives the error %v", err)
			}
			if took := time.Since(began); took > 5*time.Second {
				t.Errorf("Read took %s", took)
			}
		})
	}
}

func TestReadCutsALongTitle(t *testing.T) {
	from := time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC)
	text := file("BEGIN:VEVENT\nUID:a\nSUMMARY:" + strings.Repeat("é", 5000) + "\nDTSTART:20270112T090000Z\nEND:VEVENT")
	c, err := Read(text, from, from.AddDate(0, 0, 7), time.UTC)
	if err != nil || len(c.Meetings) != 1 || c.Meetings[0].Title != strings.Repeat("é", 200) {
		t.Errorf("Read = %d meetings, %v", len(c.Meetings), err)
	}
}

// walls does not look at the periods before a time, and this must not change the times after it.
func TestWallsSkipsOldPeriods(t *testing.T) {
	start := time.Date(2019, 1, 31, 9, 30, 0, 0, time.UTC)
	limit := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)
	for _, text := range []string{
		"FREQ=DAILY", "FREQ=DAILY;INTERVAL=3", "FREQ=DAILY;BYDAY=MO,WE", "FREQ=DAILY;COUNT=2950", "FREQ=WEEKLY", "FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,SU;WKST=SU",
		"FREQ=WEEKLY;INTERVAL=5;BYDAY=MO", "FREQ=MONTHLY", "FREQ=MONTHLY;INTERVAL=5;BYDAY=-1FR", "FREQ=MONTHLY;BYMONTHDAY=1,-1", "FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1",
		"FREQ=YEARLY", "FREQ=YEARLY;INTERVAL=2;BYMONTH=3;BYDAY=2MO",
	} {
		r, err := readRule(text, start)
		if err != nil {
			t.Fatal(text, err)
		}
		left := work(maxWork)
		all, err := r.walls(start, start, limit, &left)
		if err != nil || len(all) == 0 {
			t.Fatalf("%s: %d times, %v", text, len(all), err)
		}
		for from := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC); from.Before(limit); from = from.AddDate(0, 0, 1) {
			got, err := r.walls(start, from, limit, &left)
			want := slices.DeleteFunc(slices.Clone(all), func(at time.Time) bool { return at.Before(from) })
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("%s from %s: %v, %v, want %v", text, from, got, err, want)
			}
		}
	}
}
