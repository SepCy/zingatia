package telegram

import (
	"slices"
	"strings"
	"testing"
)

func TestPrintChats(t *testing.T) {
	var out strings.Builder
	err := printChats(&out, []chat{
		{ID: 42, Kind: kindPrivate, Name: "Ana Lima", Unread: 2, Username: "ana"},
		{ID: -1001234567890, Kind: kindGroup, Name: "Team\nchat", Unread: 0},
		{ID: -1009876543210, Kind: kindBroadcast, Name: "Alerts", Unread: 17},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `TELEGRAM_CHATS  KIND     UNREAD  NAME
@ana            private  2       Ana Lima
-1001234567890  group    0       Team chat
-1009876543210  channel  17      Alerts
`
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestPick(t *testing.T) {
	list := []chat{
		{Kind: kindPrivate, Name: "Ana Lima", Username: "ana"},
		{Kind: kindGroup, Name: "Dev team"},
		{Kind: kindBroadcast, Name: "Sentry alerts"},
		{Kind: kindPrivate, Name: "Lino", Username: "lino_m"},
	}
	tests := []struct {
		search string
		want   []string
	}{
		{"", []string{"Dev team", "Sentry alerts"}},
		{"li", []string{"Ana Lima", "Lino"}},
		{"lino", []string{"Lino"}},
		{"ALERT", []string{"Sentry alerts"}},
		{"nobody", nil},
	}
	for _, tt := range tests {
		var got []string
		for _, c := range pick(list, tt.search) {
			got = append(got, c.Name)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("pick(%q) = %v, want %v", tt.search, got, tt.want)
		}
	}
}
