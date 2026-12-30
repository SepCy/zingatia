package telegram

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gotd/td/constant"
	"github.com/gotd/td/tg"
)

const (
	peerChannel = "channel"
	peerChat    = "chat"
	peerUser    = "user"
)

// What the API needs to address a chat. The access hash belongs to this account.
type peerRef struct {
	Hash int64  `json:"hash,omitempty"`
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
}

type entities struct {
	channels map[int64]*tg.Channel
	chats    map[int64]*tg.Chat
	users    map[int64]*tg.User
}

// A cursor that does not decode costs only a new lookup of the peers.
func decodeCursor(cursor string) map[string]peerRef {
	peers := map[string]peerRef{}
	if cursor != "" {
		json.Unmarshal([]byte(cursor), &peers)
	}
	return peers
}

func peerFromResolved(r *tg.ContactsResolvedPeer) (peerRef, bool) {
	switch p := r.Peer.(type) {
	case *tg.PeerChannel:
		if c, ok := r.MapChats().ChannelToMap()[p.ChannelID]; ok {
			return peerRef{Hash: c.AccessHash, ID: c.ID, Kind: peerChannel}, true
		}
	case *tg.PeerUser:
		if u, ok := r.MapUsers().UserToMap()[p.UserID]; ok {
			return peerRef{Hash: u.AccessHash, ID: u.ID, Kind: peerUser}, true
		}
	}
	return peerRef{}, false
}

func peerFromInput(p tg.InputPeerClass) (peerRef, bool) {
	switch p := p.(type) {
	case *tg.InputPeerChannel:
		return peerRef{Hash: p.AccessHash, ID: p.ChannelID, Kind: peerChannel}, true
	case *tg.InputPeerChat:
		return peerRef{ID: p.ChatID, Kind: peerChat}, true
	case *tg.InputPeerUser:
		return peerRef{Hash: p.AccessHash, ID: p.UserID, Kind: peerUser}, true
	}
	return peerRef{}, false
}

func (p peerRef) Input() tg.InputPeerClass {
	switch p.Kind {
	case peerChannel:
		return &tg.InputPeerChannel{AccessHash: p.Hash, ChannelID: p.ID}
	case peerChat:
		return &tg.InputPeerChat{ChatID: p.ID}
	default:
		return &tg.InputPeerUser{AccessHash: p.Hash, UserID: p.ID}
	}
}

// The id that Telegram apps show: users positive, groups negative, channels -100...
func (p peerRef) Marked() int64 {
	return marked(p.Kind, p.ID)
}

func marked(kind string, id int64) int64 {
	var m constant.TDLibPeerID
	switch kind {
	case peerChannel:
		m.Channel(id)
	case peerChat:
		m.Chat(id)
	default:
		m.User(id)
	}
	return int64(m)
}

func newEntities(chats []tg.ChatClass, users []tg.UserClass) entities {
	return entities{
		channels: tg.ChatClassArray(chats).ChannelToMap(),
		chats:    tg.ChatClassArray(chats).ChatToMap(),
		users:    tg.UserClassArray(users).UserToMap(),
	}
}

func (e entities) chat(d *tg.Dialog) chat {
	kind, id := peerOf(d.Peer)
	c := chat{
		ID:       marked(kind, id),
		Kind:     kindGroup,
		Mentions: d.UnreadMentionsCount,
		Name:     e.name(kind, id),
		Unread:   d.UnreadCount,
	}
	switch kind {
	case peerChannel:
		if ch, ok := e.channels[id]; ok {
			c.Forum = ch.Forum
			c.Username = ch.Username
			if ch.Broadcast {
				c.Kind = kindBroadcast
			}
		}
	case peerUser:
		c.Kind = kindPrivate
		if u, ok := e.users[id]; ok {
			c.Username = u.Username
		}
	}
	return c
}

func peerOf(p tg.PeerClass) (string, int64) {
	switch p := p.(type) {
	case *tg.PeerChannel:
		return peerChannel, p.ChannelID
	case *tg.PeerChat:
		return peerChat, p.ChatID
	case *tg.PeerUser:
		return peerUser, p.UserID
	}
	return "", 0
}

func (e entities) name(kind string, id int64) string {
	switch kind {
	case peerChannel:
		if c, ok := e.channels[id]; ok {
			return c.Title
		}
	case peerChat:
		if c, ok := e.chats[id]; ok {
			return c.Title
		}
	case peerUser:
		if u, ok := e.users[id]; ok {
			if n := strings.TrimSpace(u.FirstName + " " + u.LastName); n != "" {
				return n
			}
			return u.Username
		}
	}
	return ""
}

// Newest first, as Telegram sends them. Only incoming messages count as unread.
func (e entities) messages(list []tg.MessageClass, c chat) []message {
	var out []message
	for _, mc := range list {
		m, ok := mc.(*tg.Message)
		if !ok || m.Out {
			continue
		}
		out = append(out, message{
			Date:      time.Unix(int64(m.Date), 0).UTC(),
			Mentioned: m.Mentioned,
			Sender:    e.sender(m, c),
			Text:      content(m),
		})
	}
	return out
}

func (e entities) sender(m *tg.Message, c chat) string {
	if from, ok := m.GetFromID(); ok {
		if n := e.name(peerOf(from)); n != "" {
			return n
		}
	}
	if author, ok := m.GetPostAuthor(); ok {
		return author
	}
	return c.Name
}

// A photo or a sticker has no text, so the preview names the kind of media.
func content(m *tg.Message) string {
	if strings.TrimSpace(m.Message) != "" {
		return m.Message
	}
	return "(" + mediaName(m.Media) + ")"
}

func mediaName(media tg.MessageMediaClass) string {
	switch m := media.(type) {
	case *tg.MessageMediaContact:
		return "contact"
	case *tg.MessageMediaDice:
		return "dice"
	case *tg.MessageMediaDocument:
		return documentName(m)
	case *tg.MessageMediaEmpty, nil:
		return "no text"
	case *tg.MessageMediaGeo, *tg.MessageMediaGeoLive, *tg.MessageMediaVenue:
		return "location"
	case *tg.MessageMediaPhoto:
		return "photo"
	case *tg.MessageMediaPoll:
		return "poll"
	case *tg.MessageMediaStory:
		return "story"
	default:
		return "media"
	}
}

// A GIF and a video sticker also have the video attribute, so these two win over it.
func documentName(m *tg.MessageMediaDocument) string {
	doc, ok := m.Document.(*tg.Document)
	if !ok {
		return "file"
	}
	name := "file"
	for _, a := range doc.Attributes {
		switch a := a.(type) {
		case *tg.DocumentAttributeAnimated:
			return "GIF"
		case *tg.DocumentAttributeAudio:
			name = "audio"
			if a.Voice {
				name = "voice message"
			}
		case *tg.DocumentAttributeSticker:
			return "sticker"
		case *tg.DocumentAttributeVideo:
			name = "video"
			if a.RoundMessage {
				name = "video message"
			}
		}
	}
	return name
}
