package telegram

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/gotd/td/tg"

	"github.com/sepcy/zingatia/internal/core"
)

func TestUnreadTopics(t *testing.T) {
	got := unreadTopics([]tg.ForumTopicClass{
		&tg.ForumTopic{ID: 1, ReadInboxMaxID: 90, Title: "General", TopMessage: 100},
		&tg.ForumTopicDeleted{ID: 7},
		&tg.ForumTopic{ID: 5, ReadInboxMaxID: 80, Title: "Orders", TopMessage: 95, UnreadCount: 3},
		&tg.ForumTopic{ID: 9, ReadInboxMaxID: 70, Title: "Design", TopMessage: 120, UnreadCount: 2, UnreadMentionsCount: 1},
	})
	want := []topic{
		{ID: 9, Mentions: 1, Name: "Design", ReadMaxID: 70, Unread: 2},
		{ID: 5, Name: "Orders", ReadMaxID: 80, Unread: 3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("topics =\n%+v\nwant\n%+v", got, want)
	}
}

func TestForumItem(t *testing.T) {
	ent := newEntities([]tg.ChatClass{
		&tg.Channel{Forum: true, ID: 777, Megagroup: true, Title: "Acme Shop"},
		&tg.Channel{ID: 778, Megagroup: true, Title: "Lunch"},
	}, nil)
	forum := ent.chat(&tg.Dialog{Peer: &tg.PeerChannel{ChannelID: 777}, UnreadCount: 34})
	plain := ent.chat(&tg.Dialog{Peer: &tg.PeerChannel{ChannelID: 778}, UnreadCount: 3})
	general := topic{ID: 1, Name: "General", ReadMaxID: 40, Unread: 2}
	orders := topic{ID: 5, Name: "Orders", ReadMaxID: 41, Unread: 3}
	asked := topic{ID: 9, Mentions: 1, Name: "Design", ReadMaxID: 42, Unread: 1}
	at := func(m message) string { return m.Sender + ", " + hm(m.Date) + ": " + m.Text }
	g1 := message{Date: t1, Sender: "Ana", Text: "Hi", Topic: "General"}
	g2 := message{Date: t2, Sender: "Ben", Text: "ok", Topic: "General"}
	o1 := message{Date: t1.Add(-30 * time.Minute), Sender: "Cy", Text: "Order 12", Topic: "Orders"}
	d1 := message{Date: t2, Sender: "Ana", Text: "What do you think?", Topic: "Design"}
	tests := []struct {
		name    string
		chat    chat
		topics  []topic
		listed  bool
		msgs    []message
		want    bool
		title   string
		body    string
		url     string
		signals core.Signals
	}{
		{
			name:   "one topic",
			chat:   forum,
			topics: []topic{general},
			listed: true,
			msgs:   []message{g2, g1},
			want:   true,
			title:  "Acme Shop: 2 unread in General",
			body:   "In General:\n" + at(g1) + "\n\n" + at(g2),
			url:    "https://t.me/c/777/1",
		},
		{
			name:   "several topics",
			chat:   forum,
			topics: []topic{general, orders},
			listed: true,
			msgs:   []message{g2, g1, o1},
			want:   true,
			title:  "Acme Shop: 5 unread in 2 topics",
			body:   "2 other messages not shown.\n\nIn General:\n" + at(g1) + "\n\n" + at(g2) + "\n\nIn Orders:\n" + at(o1),
			url:    "https://t.me/c/777",
		},
		{
			name:   "dialog unread but every topic read",
			chat:   forum,
			listed: true,
		},
		{
			name:    "mention in a topic",
			chat:    forum,
			topics:  []topic{asked, general},
			msgs:    []message{d1, g2, g1},
			want:    true,
			title:   "Acme Shop: 3 unread in 2 topics",
			body:    "A message in Design mentions you.\n\nIn Design:\n" + at(d1) + "\n\nIn General:\n" + at(g1) + "\n\n" + at(g2),
			url:     "https://t.me/c/777",
			signals: core.Signals{MentionsMe: true},
		},
		{
			name:   "watched for a mention that is read in the topic",
			chat:   forum,
			topics: []topic{general},
		},
		{
			name:   "not a forum",
			chat:   plain,
			listed: true,
			msgs:   []message{{Date: t2, Sender: "Ana", Text: "ok"}, {Date: t1, Sender: "Ben", Text: "Hi"}},
			want:   true,
			title:  "Lunch: 3 unread",
			body:   "1 older message not shown.\n\nBen, " + hm(t1) + ": Hi\n\nAna, " + hm(t2) + ": ok",
			url:    "https://t.me/c/778",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tt.chat
			if c.Forum {
				c = withTopics(c, tt.topics)
				if !forumWanted(c, tt.listed) {
					if tt.want {
						t.Fatal("forumWanted = false, want true")
					}
					return
				}
			}
			it, ok := toItem(c, tt.msgs, now)
			if ok != tt.want {
				t.Fatalf("ok = %v, want %v", ok, tt.want)
			}
			if !ok {
				return
			}
			if want := fmt.Sprintf("telegram:%d", tt.chat.ID); it.Key != want {
				t.Errorf("key = %q, want %q", it.Key, want)
			}
			if it.Title != tt.title {
				t.Errorf("title = %q, want %q", it.Title, tt.title)
			}
			if string(it.Body) != tt.body {
				t.Errorf("body =\n%s\nwant\n%s", it.Body, tt.body)
			}
			if it.URL != tt.url {
				t.Errorf("url = %q, want %q", it.URL, tt.url)
			}
			if it.Signals != tt.signals {
				t.Errorf("signals = %+v, want %+v", it.Signals, tt.signals)
			}
		})
	}
}
