package telegram

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/rules"
)

var (
	t1  = time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	t2  = t1.Add(time.Hour)
	now = t1.Add(9 * time.Hour)
)

func TestToItem(t *testing.T) {
	two := []message{
		{Date: t2, Sender: "Ana", Text: "Are you there?"},
		{Date: t1, Sender: "Ana", Text: "Hi"},
	}
	tests := []struct {
		name     string
		chat     chat
		msgs     []message
		want     bool
		signals  core.Signals
		priority core.Priority
	}{
		{
			name:     "private chat",
			chat:     chat{ID: 42, Kind: kindPrivate, Name: "Ana", Unread: 2, Username: "ana"},
			msgs:     two,
			want:     true,
			signals:  core.Signals{ToMe: true},
			priority: core.ForYou,
		},
		{
			name: "group mention",
			chat: chat{ID: -100777, Kind: kindGroup, Name: "Team", Unread: 2},
			msgs: []message{
				{Date: t2, Sender: "Ben", Text: "ok"},
				{Date: t1, Mentioned: true, Sender: "Ana", Text: "@me look"},
			},
			want:     true,
			signals:  core.Signals{MentionsMe: true},
			priority: core.ForYou,
		},
		{
			name:     "reply to me older than the fetched messages",
			chat:     chat{ID: -12, Kind: kindGroup, Mentions: 1, Name: "Old group", Unread: 2},
			msgs:     two,
			want:     true,
			signals:  core.Signals{MentionsMe: true},
			priority: core.ForYou,
		},
		{
			name:     "group without mention",
			chat:     chat{ID: -12, Kind: kindGroup, Name: "Old group", Unread: 2},
			msgs:     two,
			want:     true,
			priority: core.FYI,
		},
		{
			name: "channel",
			chat: chat{ID: -100555, Kind: kindBroadcast, Mentions: 1, Name: "News", Unread: 2, Username: "news"},
			msgs: []message{
				{Date: t2, Mentioned: true, Sender: "News", Text: "Release"},
				{Date: t1, Sender: "News", Text: "Soon"},
			},
			want:     true,
			priority: core.FYI,
		},
		{
			name: "no unread",
			chat: chat{ID: 42, Kind: kindPrivate, Name: "Ana"},
			msgs: two,
		},
		{
			name: "unread but no incoming message",
			chat: chat{ID: 42, Kind: kindPrivate, Name: "Ana", Unread: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			it, ok := toItem(tt.chat, tt.msgs, now)
			if ok != tt.want {
				t.Fatalf("ok = %v, want %v", ok, tt.want)
			}
			if !ok {
				return
			}
			if it.Signals != tt.signals {
				t.Errorf("signals = %+v, want %+v", it.Signals, tt.signals)
			}
			// The default rules lower an old item, and the messages of this test have a fixed date.
			it.Updated = time.Now()
			if got := rules.Default().Prioritize(it); got != tt.priority {
				t.Errorf("priority = %s, want %s", got, tt.priority)
			}
		})
	}
}

func TestToItemFields(t *testing.T) {
	c := chat{ID: 42, Kind: kindPrivate, Name: "Ana", Unread: 3, Username: "ana"}
	it, _ := toItem(c, []message{
		{Date: t2, Sender: "Ana", Text: "Are you there?"},
		{Date: t1, Sender: "Ana", Text: "Hi"},
	}, now)
	want := core.Item{
		Author:    "Ana",
		Body:      core.Untrusted("1 older message not shown.\n\nAna, " + hm(t1) + ": Hi\n\nAna, " + hm(t2) + ": Are you there?"),
		Container: "Ana",
		Created:   t1,
		Key:       "telegram:42",
		Kind:      core.KindMessage,
		Signals:   core.Signals{ToMe: true},
		Source:    "telegram",
		Title:     "Ana: 3 unread",
		Updated:   t2,
		URL:       "https://t.me/ana",
	}
	if !reflect.DeepEqual(it, want) {
		t.Errorf("item =\n%+v\nwant\n%+v", it, want)
	}
}

func hm(t time.Time) string {
	return t.Format("15:04")
}

func TestPreview(t *testing.T) {
	var seven []message
	for i := 7; i >= 1; i-- {
		seven = append(seven, message{Date: t1, Sender: "Ana", Text: fmt.Sprint(i)})
	}
	at := ", " + hm(t1) + ": "
	tests := []struct {
		name   string
		unread int
		msgs   []message
		want   string
	}{
		{
			name:   "one message",
			unread: 1,
			msgs:   []message{{Date: t1, Sender: "Ana", Text: "Hi"}},
			want:   "Ana" + at + "Hi",
		},
		{
			name:   "several, oldest first",
			unread: 2,
			msgs: []message{
				{Date: t2, Sender: "Ben", Text: "ok"},
				{Date: t1, Sender: "Ana", Text: "Hi"},
			},
			want: "Ana" + at + "Hi\n\nBen, " + hm(t2) + ": ok",
		},
		{
			name:   "more than five",
			unread: 7,
			msgs:   seven,
			want:   "2 older messages not shown.\n\nAna" + at + "3\n\nAna" + at + "4\n\nAna" + at + "5\n\nAna" + at + "6\n\nAna" + at + "7",
		},
		{
			name:   "more unread than fetched",
			unread: 60,
			msgs:   []message{{Date: t1, Sender: "Ana", Text: "Hi"}},
			want:   "59 older messages not shown.\n\nAna" + at + "Hi",
		},
		{
			name:   "blank lines in a message",
			unread: 1,
			msgs:   []message{{Date: t1, Sender: "Ana", Text: "Hi\n\n\nthere\n  \nbye"}},
			want:   "Ana" + at + "Hi\nthere\nbye",
		},
		{
			name:   "photo",
			unread: 1,
			msgs:   []message{{Date: t1, Sender: "Ana", Text: "(photo)"}},
			want:   "Ana" + at + "(photo)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := preview(chat{Unread: tt.unread}, tt.msgs, now)
			if string(got) != tt.want {
				t.Errorf("preview =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestPreviewMention(t *testing.T) {
	var msgs []message
	for i := 8; i >= 1; i-- {
		msgs = append(msgs, message{Date: t2, Mentioned: i == 2, Sender: "Ana", Text: fmt.Sprint(i)})
	}
	latest := "Ana, 10:00: 4\n\nAna, 10:00: 5\n\nAna, 10:00: 6\n\nAna, 10:00: 7\n\nAna, 10:00: 8"
	recent := slices.Clone(msgs)
	recent[1].Mentioned = true
	tests := []struct {
		name string
		chat chat
		msgs []message
		want string
	}{
		{
			name: "mention older than the last five",
			chat: chat{Kind: kindGroup, Mentions: 1, Unread: 8},
			msgs: msgs,
			want: "Mentions you:\nAna, 10:00: 2\n\n2 other messages not shown.\n\n" + latest,
		},
		{
			name: "mention from a separate request",
			chat: chat{Kind: kindGroup, Mentions: 1, Unread: 80},
			msgs: append(slices.Clone(msgs[:5]), message{Date: t1.AddDate(0, 0, -1), Mentioned: true, Sender: "Ben", Text: "@me look"}),
			want: "Mentions you:\nBen, Wed 09:00: @me look\n\n74 other messages not shown.\n\n" + latest,
		},
		{
			name: "mention in the last five",
			chat: chat{Kind: kindGroup, Mentions: 1, Unread: 8},
			msgs: recent,
			want: "3 older messages not shown.\n\n" + latest,
		},
		{
			name: "private chat",
			chat: chat{Kind: kindPrivate, Unread: 8},
			msgs: msgs,
			want: "3 older messages not shown.\n\n" + latest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := preview(tt.chat, tt.msgs, now); string(got) != tt.want {
				t.Errorf("preview =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestNeedsMention(t *testing.T) {
	mentioned := []message{{Mentioned: true}}
	tests := []struct {
		name   string
		chat   chat
		listed bool
		msgs   []message
		want   bool
	}{
		{"long group without the mention", chat{Kind: kindGroup, Mentions: 1, Unread: 80}, false, nil, true},
		{"mention in the history", chat{Kind: kindGroup, Mentions: 1, Unread: 80}, false, mentioned, false},
		{"history holds every unread message", chat{Kind: kindGroup, Mentions: 1, Unread: historyLimit}, false, nil, false},
		{"listed group", chat{Kind: kindGroup, Mentions: 1, Unread: 80}, true, nil, false},
		{"no mention", chat{Kind: kindGroup, Unread: 80}, false, nil, false},
		{"private chat", chat{Kind: kindPrivate, Mentions: 1, Unread: 80}, false, nil, false},
	}
	for _, tt := range tests {
		if got := needsMention(tt.chat, tt.listed, tt.msgs); got != tt.want {
			t.Errorf("%s: needsMention = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestLink(t *testing.T) {
	tests := []struct {
		name string
		chat chat
		want string
	}{
		{"user with a username", chat{ID: 42, Kind: kindPrivate, Username: "ana"}, "https://t.me/ana"},
		{"public channel", chat{ID: -1000000000555, Kind: kindBroadcast, Username: "news"}, "https://t.me/news"},
		{"private channel", chat{ID: -1001234567890, Kind: kindBroadcast}, "https://t.me/c/1234567890"},
		{"private supergroup", chat{ID: -1000000000777, Kind: kindGroup}, "https://t.me/c/777"},
		{"basic group", chat{ID: -12, Kind: kindGroup}, "https://web.telegram.org/a/#-12"},
		{"user without a username", chat{ID: 43, Kind: kindPrivate}, "https://web.telegram.org/a/#43"},
	}
	for _, tt := range tests {
		if got := link(tt.chat); got != tt.want {
			t.Errorf("%s: link = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestPollWaitsAfterFloodWait(t *testing.T) {
	src := New(Config{AppHash: "h", AppID: 1, Chats: []string{"ana"}, Session: t.TempDir() + "/none"})
	src.waitUntil = time.Now().Add(time.Minute)
	res, err := src.Poll(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "wait") {
		t.Fatalf("err = %v, want a wait error", err)
	}
	if res.Complete || res.Next != "c1" {
		t.Errorf("result = %+v, want the cursor unchanged and not complete", res)
	}
}
