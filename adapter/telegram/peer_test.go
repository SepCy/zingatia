package telegram

import (
	"reflect"
	"testing"
	"time"

	"github.com/gotd/td/tg"
)

func TestMarked(t *testing.T) {
	tests := []struct {
		peer peerRef
		want int64
	}{
		{peerRef{ID: 42, Kind: peerUser}, 42},
		{peerRef{ID: 12, Kind: peerChat}, -12},
		{peerRef{ID: 777, Kind: peerChannel}, -1000000000777},
	}
	for _, tt := range tests {
		if got := tt.peer.Marked(); got != tt.want {
			t.Errorf("%+v.Marked() = %d, want %d", tt.peer, got, tt.want)
		}
		back, ok := peerFromInput(tt.peer.Input())
		if !ok || back != tt.peer {
			t.Errorf("peerFromInput(%+v.Input()) = %+v, %v", tt.peer, back, ok)
		}
	}
}

func TestDecodeCursor(t *testing.T) {
	want := map[string]peerRef{"ana": {Hash: 9, ID: 42, Kind: peerUser}}
	if got := decodeCursor(`{"ana":{"hash":9,"id":42,"kind":"user"}}`); !reflect.DeepEqual(got, want) {
		t.Errorf("decodeCursor = %+v, want %+v", got, want)
	}
	for _, cursor := range []string{"", "not json"} {
		if got := decodeCursor(cursor); len(got) != 0 {
			t.Errorf("decodeCursor(%q) = %+v, want empty", cursor, got)
		}
	}
}

func TestPeerFromResolved(t *testing.T) {
	r := &tg.ContactsResolvedPeer{
		Chats: []tg.ChatClass{&tg.Channel{AccessHash: 5, ID: 777, Title: "News"}},
		Peer:  &tg.PeerChannel{ChannelID: 777},
	}
	got, ok := peerFromResolved(r)
	if want := (peerRef{Hash: 5, ID: 777, Kind: peerChannel}); !ok || got != want {
		t.Errorf("peerFromResolved = %+v, %v, want %+v", got, ok, want)
	}
	r.Peer = &tg.PeerUser{UserID: 1}
	if _, ok := peerFromResolved(r); ok {
		t.Error("peerFromResolved found a user that the response does not hold")
	}
}

func testEntities() entities {
	return newEntities(
		[]tg.ChatClass{
			&tg.Channel{Broadcast: true, ID: 555, Title: "News", Username: "news"},
			&tg.Channel{ID: 777, Megagroup: true, Title: "Team"},
			&tg.Chat{ID: 12, Title: "Old group"},
		},
		[]tg.UserClass{
			&tg.User{FirstName: "Ana", ID: 42, LastName: "Moshi", Username: "ana"},
			&tg.User{ID: 43, Username: "ben"},
		},
	)
}

func TestChat(t *testing.T) {
	e := testEntities()
	tests := []struct {
		peer tg.PeerClass
		want chat
	}{
		{&tg.PeerUser{UserID: 42}, chat{ID: 42, Kind: kindPrivate, Name: "Ana Moshi", Unread: 3, Username: "ana"}},
		{&tg.PeerChannel{ChannelID: 555}, chat{ID: -1000000000555, Kind: kindBroadcast, Name: "News", Unread: 3, Username: "news"}},
		{&tg.PeerChannel{ChannelID: 777}, chat{ID: -1000000000777, Kind: kindGroup, Name: "Team", Unread: 3}},
		{&tg.PeerChat{ChatID: 12}, chat{ID: -12, Kind: kindGroup, Name: "Old group", Unread: 3}},
	}
	for _, tt := range tests {
		got := e.chat(&tg.Dialog{Peer: tt.peer, UnreadCount: 3})
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("chat(%v) = %+v, want %+v", tt.peer, got, tt.want)
		}
	}
}

func TestMessages(t *testing.T) {
	e := testEntities()
	team := chat{Kind: kindGroup, Name: "Team"}
	list := []tg.MessageClass{
		&tg.Message{Date: 200, Mentioned: true, Message: "@me look"},
		&tg.Message{Date: 150, Message: "my own reply", Out: true},
		&tg.MessageService{Date: 120},
		&tg.Message{Date: 100, Message: "signed post"},
		&tg.Message{Date: 90, Message: "no sender"},
		&tg.Message{Date: 80, Media: &tg.MessageMediaPhoto{}},
	}
	// Built by hand, a message has no flags, so the getters see no sender.
	list[0].(*tg.Message).SetFromID(&tg.PeerUser{UserID: 43})
	list[3].(*tg.Message).SetPostAuthor("Editor")
	want := []message{
		{Date: time.Unix(200, 0).UTC(), Mentioned: true, Sender: "ben", Text: "@me look"},
		{Date: time.Unix(100, 0).UTC(), Sender: "Editor", Text: "signed post"},
		{Date: time.Unix(90, 0).UTC(), Sender: "Team", Text: "no sender"},
		{Date: time.Unix(80, 0).UTC(), Sender: "Team", Text: "(photo)"},
	}
	if got := e.messages(list, team); !reflect.DeepEqual(got, want) {
		t.Errorf("messages =\n%+v\nwant\n%+v", got, want)
	}
}

func TestContent(t *testing.T) {
	doc := func(attrs ...tg.DocumentAttributeClass) tg.MessageMediaClass {
		return &tg.MessageMediaDocument{Document: &tg.Document{Attributes: attrs}}
	}
	tests := []struct {
		msg  tg.Message
		want string
	}{
		{tg.Message{Media: &tg.MessageMediaPhoto{}, Message: "look at this"}, "look at this"},
		{tg.Message{Message: " \n"}, "(no text)"},
		{tg.Message{Media: &tg.MessageMediaContact{}}, "(contact)"},
		{tg.Message{Media: &tg.MessageMediaDice{}}, "(dice)"},
		{tg.Message{Media: &tg.MessageMediaDocument{}}, "(file)"},
		{tg.Message{Media: doc(&tg.DocumentAttributeFilename{FileName: "a.pdf"})}, "(file)"},
		{tg.Message{Media: doc(&tg.DocumentAttributeVideo{}, &tg.DocumentAttributeAnimated{})}, "(GIF)"},
		{tg.Message{Media: doc(&tg.DocumentAttributeAudio{})}, "(audio)"},
		{tg.Message{Media: doc(&tg.DocumentAttributeAudio{Voice: true})}, "(voice message)"},
		{tg.Message{Media: doc(&tg.DocumentAttributeVideo{}, &tg.DocumentAttributeSticker{})}, "(sticker)"},
		{tg.Message{Media: doc(&tg.DocumentAttributeVideo{})}, "(video)"},
		{tg.Message{Media: doc(&tg.DocumentAttributeVideo{RoundMessage: true})}, "(video message)"},
		{tg.Message{Media: &tg.MessageMediaEmpty{}}, "(no text)"},
		{tg.Message{Media: &tg.MessageMediaGeoLive{}}, "(location)"},
		{tg.Message{Media: &tg.MessageMediaPhoto{}}, "(photo)"},
		{tg.Message{Media: &tg.MessageMediaPoll{}}, "(poll)"},
		{tg.Message{Media: &tg.MessageMediaStory{}}, "(story)"},
		{tg.Message{Media: &tg.MessageMediaInvoice{}}, "(media)"},
	}
	for _, tt := range tests {
		if got := content(&tt.msg); got != tt.want {
			t.Errorf("content(%T %q) = %q, want %q", tt.msg.Media, tt.msg.Message, got, tt.want)
		}
	}
}
