package telegram

import (
	"slices"
	"testing"

	"github.com/gotd/td/telegram/message/peer"
	"github.com/gotd/td/telegram/query/dialogs"
	"github.com/gotd/td/tg"
)

func TestChoose(t *testing.T) {
	ent := peer.NewEntities(
		map[int64]*tg.User{
			42:          {FirstName: "Ana", ID: 42},
			43:          {Bot: true, FirstName: "Builds", ID: 43},
			44:          {Deleted: true, ID: 44},
			45:          {FirstName: "Me", ID: 45, Self: true},
			46:          {FirstName: "Ben", ID: 46},
			serviceUser: {FirstName: "Telegram", ID: serviceUser},
		},
		map[int64]*tg.Chat{12: {ID: 12, Title: "Old group"}},
		map[int64]*tg.Channel{
			555: {Broadcast: true, ID: 555, Title: "News"},
			556: {Broadcast: true, ID: 556, Title: "Offers"},
			777: {ID: 777, Megagroup: true, Title: "Team"},
			778: {ID: 778, Megagroup: true, Title: "Lunch"},
		},
	)
	user := func(id int64, unread int) dialogs.Elem {
		return dialogs.Elem{
			Dialog:   &tg.Dialog{Peer: &tg.PeerUser{UserID: id}, UnreadCount: unread},
			Entities: ent,
			Peer:     &tg.InputPeerUser{UserID: id},
		}
	}
	channel := func(id int64, unread, mentions int) dialogs.Elem {
		return dialogs.Elem{
			Dialog:   &tg.Dialog{Peer: &tg.PeerChannel{ChannelID: id}, UnreadCount: unread, UnreadMentionsCount: mentions},
			Entities: ent,
			Peer:     &tg.InputPeerChannel{ChannelID: id},
		}
	}
	basic := dialogs.Elem{
		Dialog:   &tg.Dialog{Peer: &tg.PeerChat{ChatID: 12}, UnreadCount: 4, UnreadMentionsCount: 1},
		Entities: ent,
		Peer:     &tg.InputPeerChat{ChatID: 12},
	}
	all := Watch{Mentions: true, Private: true}
	listed := map[int64]peerRef{
		46:             {ID: 46, Kind: peerUser},
		-1000000000555: {ID: 555, Kind: peerChannel},
	}
	tests := []struct {
		name     string
		page     []dialogs.Elem
		watch    Watch
		want     []int64
		wantBusy bool
	}{
		{"private user", []dialogs.Elem{user(42, 2)}, all, []int64{42}, true},
		{"bot", []dialogs.Elem{user(43, 2)}, all, nil, false},
		{"deleted user", []dialogs.Elem{user(44, 2)}, all, nil, false},
		{"saved messages", []dialogs.Elem{user(45, 2)}, all, nil, false},
		{"telegram service", []dialogs.Elem{user(serviceUser, 1)}, all, nil, false},
		{"read private chat", []dialogs.Elem{user(42, 0)}, all, nil, false},
		{"private chats off", []dialogs.Elem{user(42, 2)}, Watch{Mentions: true}, nil, false},
		{"supergroup with mention", []dialogs.Elem{channel(777, 9, 1)}, all, []int64{-1000000000777}, true},
		{"basic group with mention", []dialogs.Elem{basic}, all, []int64{-12}, true},
		{"group without mention", []dialogs.Elem{channel(778, 9, 0)}, all, nil, false},
		{"mentions off", []dialogs.Elem{channel(777, 9, 1)}, Watch{Private: true}, nil, false},
		{"channel", []dialogs.Elem{channel(556, 30, 1)}, all, nil, false},
		{"listed channel", []dialogs.Elem{channel(555, 30, 0)}, all, []int64{-1000000000555}, false},
		{"listed read chat", []dialogs.Elem{user(46, 0)}, all, []int64{46}, false},
		{"listed and watched", []dialogs.Elem{user(46, 1)}, all, []int64{46}, true},
		{"listed only", []dialogs.Elem{user(42, 2), user(46, 1)}, Watch{}, []int64{46}, false},
		{"page", []dialogs.Elem{user(43, 1), user(42, 2), channel(778, 3, 0), basic}, all, []int64{42, -12}, true},
	}
	for _, tt := range tests {
		got, busy := choose(tt.page, tt.watch, listed)
		var ids []int64
		for _, c := range got {
			ids = append(ids, c.chat.ID)
		}
		if !slices.Equal(ids, tt.want) || busy != tt.wantBusy {
			t.Errorf("%s: choose = %v, %v, want %v, %v", tt.name, ids, busy, tt.want, tt.wantBusy)
		}
	}
}

func TestUnseen(t *testing.T) {
	listed := map[int64]peerRef{
		42: {ID: 42, Kind: peerUser},
		43: {ID: 43, Kind: peerUser},
	}
	got := unseen(listed, []target{{chat: chat{ID: 42}}})
	if want := []peerRef{{ID: 43, Kind: peerUser}}; !slices.Equal(got, want) {
		t.Errorf("unseen = %v, want %v", got, want)
	}
}
