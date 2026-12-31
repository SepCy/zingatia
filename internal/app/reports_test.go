package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
)

func TestReports(t *testing.T) {
	ctx := context.Background()
	at := func(day, hour int) time.Time { return time.Date(2027, 1, day, hour, 0, 0, 0, time.Local) }
	chat := func(hour int) core.Item {
		return core.Item{Author: "Ana", Container: "Ana", Key: "slack:1", Kind: core.KindMessage, Priority: core.ForYou, Signals: core.Signals{ToMe: true}, Source: "slack", Title: "Ana: Hi", Updated: at(12, hour)}
	}
	a, _ := newApp(t)
	must(t, a.Tool(ctx, "jmap", false))
	must(t, a.st.Upsert(ctx, []core.Item{
		core.Item{Key: "gitlab:old", Priority: core.ForYou, Source: "gitlab", Title: "Old", Updated: at(6, 23)},
		core.Item{Container: "acme/shop", Key: "gitlab:1", Priority: core.Urgent, Source: "gitlab", Title: "Fix", Updated: at(7, 0)},
		core.Item{Key: "github:1", Priority: core.FYI, Source: "github", Title: "News", Updated: at(12, 9)},
		core.Item{Key: "sentry:1", Kind: core.KindError, Priority: core.ForYou, Source: "sentry", Title: "Timeout", Updated: at(13, 9)},
		core.Item{Key: "mail:1", Kind: core.KindMessage, Author: "Mira", Priority: core.ForYou, Source: "jmap", Title: "Invoice", Updated: at(13, 9)},
		chat(9),
	}))
	a.now = func() time.Time { return at(13, 11) }
	must(t, a.st.Upsert(ctx, []core.Item{chat(15)}))
	must(t, a.st.Done(ctx, "gitlab:1"))
	r, err := a.Reports(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, one := range r.Arrivals {
		got = append(got, strings.Join([]string{one.Day, one.Place, one.Title, one.Who}, "|"))
	}
	want := []string{"2027-01-07|acme/shop|Fix|GitLab", "2027-01-12|Messages|Answer Ana|Ana", "2027-01-13|Sentry|Timeout|Sentry"}
	if !slices.Equal(got, want) || !r.Arrivals[0].Urgent || r.Arrivals[1].Urgent {
		t.Errorf("arrivals = %q, want %q", got, want)
	}
	if len(r.Days) != 7 || r.Days[0] != "2027-01-07" || r.Days[6] != "2027-01-13" {
		t.Errorf("days = %v", r.Days)
	}
	waits := []Wait{{Hours: 156, Key: "gitlab:old"}, {Hours: 20, Key: "slack:1"}, {Hours: 2, Key: "sentry:1"}}
	if !slices.Equal(r.Waits, waits) {
		t.Errorf("waits = %+v, want %+v", r.Waits, waits)
	}
}

func TestReportPlaceIsTheNameOfAPlace(t *testing.T) {
	for source, want := range map[string]string{"gmail": "Mail", "gitlab": "GitLab", "telegram": "Messages"} {
		if got := reportPlace(core.Item{Source: source}); got != want {
			t.Errorf("%s = %q, want %q", source, got, want)
		}
	}
}

func TestImportCalendar(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	file := func(hour string) string {
		return "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:a\nSUMMARY:Team \x1b[2Jcall\nDTSTART:20270112T" + hour + "0000\nDURATION:PT5M\nRRULE:FREQ=WEEKLY;COUNT=2\nEND:VEVENT\n" +
			"BEGIN:VEVENT\nUID:b\nDTSTART:20270112T233000\nDURATION:PT3H\nEND:VEVENT\nBEGIN:VEVENT\nUID:c\nDTSTART;VALUE=DATE:20270112\nEND:VEVENT\nEND:VCALENDAR"
	}
	must(t, a.SetGoals(ctx, []Goal{{Blocks: 1, Name: "Export"}}, nil))
	told, err := a.ImportCalendar(ctx, file("10"))
	if want := "Your calendar has 3 meetings from this file, for the next 3 months. Zingatia left out 1 event without a time."; err != nil || told != want {
		t.Fatalf("ImportCalendar = %q, %v", told, err)
	}
	c := calendar(t, a)
	call, late := find(c, "Team [2Jcall"), find(c, "Meeting")
	if call.Kind != "meeting" || call.From != 600 || call.To != 615 || late.From != 1410 || late.To != 1440 {
		t.Errorf("meetings = %+v, %+v", call, late)
	}
	all := len(c.Blocks)
	if _, err := a.ImportCalendar(ctx, file("10")); err != nil || find(calendar(t, a), "Team [2Jcall").ID != call.ID {
		t.Errorf("the same file changes the plan: %v", err)
	}
	if _, err := a.ImportCalendar(ctx, file("14")); err != nil {
		t.Fatal(err)
	}
	if c = calendar(t, a); len(c.Blocks) != all || find(c, "Team [2Jcall").From != 840 {
		t.Errorf("after a second file: %+v", c.Blocks)
	}
	must(t, a.UndoPlan(ctx))
	if find(calendar(t, a), "Team [2Jcall").From != 600 {
		t.Error("undo keeps the second file")
	}
	if _, err := a.ImportCalendar(ctx, "hello"); err == nil {
		t.Error("a text file gives no error")
	}
}

func TestNotesOfAgents(t *testing.T) {
	ctx, a := context.Background(), planned(t)
	must(t, a.st.AddNote(ctx, store.Note{Agent: "Codex", Created: a.now().Add(-time.Hour), Key: "sentry:1", Text: "The bank\x1b[2J is slow."}))
	notes := func() []Note {
		s, err := a.State(ctx)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(s.Items, func(it Item) bool { return it.Key == "sentry:1" })
		return s.Items[i].Notes
	}
	got := notes()
	if len(got) != 1 || got[0].Agent != "Codex" || got[0].Text != "The bank[2J is slow." || got[0].Age != "1 h" {
		t.Fatalf("notes = %+v", got)
	}
	must(t, a.DropNote(ctx, got[0].ID, true))
	if len(notes()) != 0 {
		t.Error("the note is still there")
	}
	must(t, a.DropNote(ctx, got[0].ID, false))
	if len(notes()) != 1 {
		t.Error("the note did not come back")
	}
	must(t, a.AgentsWrite(ctx, true))
	if s, err := a.Settings(ctx); err != nil || !s.AgentsWrite {
		t.Errorf("AgentsWrite = %v, %v", s.AgentsWrite, err)
	}
}

func TestImportOfLongMeetings(t *testing.T) {
	event := func(start, end string) string {
		return "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:a\nSUMMARY:Offsite\nDTSTART:" + start + "\nDTEND:" + end + "\nEND:VEVENT\nEND:VCALENDAR"
	}
	// Today is Monday 11 January 2027.
	tests := []struct{ name, text, want, told string }{
		{"three days", event("20270112T090000", "20270114T150000"), "2027-01-12 540-1020, 2027-01-13 540-1020, 2027-01-14 540-900", "has 1 meeting "},
		{"over a weekend", event("20270115T140000", "20270118T110000"), "2027-01-15 840-1020, 2027-01-18 540-660", "has 1 meeting "},
		{"started last week", event("20270107T090000", "20270112T100000"), "2027-01-11 540-1020, 2027-01-12 540-600", "has 1 meeting "},
		{"on Saturday", event("20270116T100000", "20270116T110000"), "2027-01-16 600-660", "has 1 meeting "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := planned(t)
			told, err := a.ImportCalendar(context.Background(), tt.text)
			if err != nil || !strings.Contains(told, tt.told) {
				t.Errorf("ImportCalendar = %q, %v, want %q", told, err, tt.told)
			}
			var got []string
			for _, b := range calendar(t, a).Blocks {
				if b.Title == "Offsite" {
					got = append(got, fmt.Sprintf("%s %d-%d", b.Day, b.From, b.To))
				}
			}
			if got := strings.Join(got, ", "); got != tt.want {
				t.Errorf("blocks = %q, want %q", got, tt.want)
			}
		})
	}
}
