package telegram

import (
	"context"

	"github.com/gotd/td/telegram/query/dialogs"
	"github.com/gotd/td/tg"
)

// Telegram sends login codes and security notices from this account.
const serviceUser = 777000

// The walk reads at most this many pages of the dialog list. Each page is one request.
const watchPages = 3

// Watch selects the chats that a poll reads besides TELEGRAM_CHATS.
type Watch struct {
	Mentions bool
	Private  bool
}

// A chat to read: its dialog gives the unread count and the last read message.
type target struct {
	chat   chat
	dialog *tg.Dialog
	peer   peerRef
}

// The dialog list comes newest first, so a page with nothing to watch means the rest is
// older than the recent conversations, and the walk stops there. The listed chats that
// the walk does not reach go to messages.getPeerDialogs.
func scan(ctx context.Context, api *tg.Client, w Watch, listed map[int64]peerRef) ([]target, error) {
	if w == (Watch{}) {
		return nil, nil
	}
	iter := dialogs.NewQueryBuilder(api).GetDialogs().BatchSize(dialogBatch).Iter()
	var out []target
	for range watchPages {
		page := nextPage(ctx, iter)
		picked, busy := choose(page, w, listed)
		out = append(out, picked...)
		if !busy || len(page) < dialogBatch {
			break
		}
	}
	return out, iter.Err()
}

// The iterator asks for the next page only when the last one is used up.
func nextPage(ctx context.Context, iter *dialogs.Iterator) []dialogs.Elem {
	var page []dialogs.Elem
	for len(page) < dialogBatch && iter.Next(ctx) {
		page = append(page, iter.Value())
	}
	return page
}

// choose keeps the listed dialogs, read or not, so that they need no other request.
// busy tells whether the page holds a watched dialog.
func choose(page []dialogs.Elem, w Watch, listed map[int64]peerRef) ([]target, bool) {
	var out []target
	busy := false
	for _, el := range page {
		d, ok := el.Dialog.(*tg.Dialog)
		if !ok {
			continue
		}
		p, ok := peerFromInput(el.Peer)
		if !ok {
			continue
		}
		e := entitiesOf(el)
		watched := e.watched(d, w)
		_, isListed := listed[p.Marked()]
		busy = busy || watched
		if watched || isListed {
			out = append(out, target{chat: e.chat(d), dialog: d, peer: p})
		}
	}
	return out, busy
}

func entitiesOf(el dialogs.Elem) entities {
	return entities{channels: el.Entities.Channels(), chats: el.Entities.Chats(), users: el.Entities.Users()}
}

// Channels never qualify: they broadcast to everyone, so they are only read when listed.
func (e entities) watched(d *tg.Dialog, w Watch) bool {
	if d.UnreadCount == 0 {
		return false
	}
	kind, id := peerOf(d.Peer)
	switch kind {
	case peerChannel:
		ch, ok := e.channels[id]
		return w.Mentions && ok && !ch.Broadcast && d.UnreadMentionsCount > 0
	case peerChat:
		return w.Mentions && d.UnreadMentionsCount > 0
	case peerUser:
		u, ok := e.users[id]
		return w.Private && ok && !u.Bot && !u.Deleted && !u.Self && u.ID != serviceUser
	}
	return false
}
