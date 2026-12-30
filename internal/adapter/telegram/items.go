package telegram

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gotd/td/constant"

	"github.com/sepcy/zingatia/internal/adapter/transcript"
	"github.com/sepcy/zingatia/internal/core"
)

type chatKind int

const (
	kindBroadcast chatKind = iota
	kindGroup
	kindPrivate
)

type chat struct {
	Forum    bool
	ID       int64
	Kind     chatKind
	Mentions int
	Name     string
	Topics   []topic
	Unread   int
	Username string
}

type message struct {
	Date      time.Time
	Mentioned bool
	Sender    string
	Text      string
	Topic     string
}

// msgs holds the unread messages, newest first, or for a forum newest first in each topic.
// now sets the time zone and the day of the times in the preview.
func toItem(c chat, msgs []message, now time.Time) (core.Item, bool) {
	if c.Unread == 0 || len(msgs) == 0 {
		return core.Item{}, false
	}
	newest := slices.MaxFunc(msgs, byDate)
	oldest := slices.MinFunc(msgs, byDate)
	body := preview(c, msgs, now)
	if c.Forum {
		body = forumPreview(c, msgs, now)
	}
	return core.Item{
		Author:    newest.Sender,
		Body:      body,
		Container: c.Name,
		Created:   oldest.Date,
		Key:       fmt.Sprintf("telegram:%d", c.ID),
		Kind:      core.KindMessage,
		Signals:   signals(c, msgs),
		Source:    "telegram",
		Title:     title(c),
		Updated:   newest.Date,
		URL:       link(c),
	}, true
}

func byDate(a, b message) int {
	return a.Date.Compare(b.Date)
}

func title(c chat) string {
	switch len(c.Topics) {
	case 0:
		return fmt.Sprintf("%s: %d unread", c.Name, c.Unread)
	case 1:
		return fmt.Sprintf("%s: %d unread in %s", c.Name, c.Unread, c.Topics[0].Name)
	default:
		return fmt.Sprintf("%s: %d unread in %d topics", c.Name, c.Unread, len(c.Topics))
	}
}

// msgs holds the unread messages, newest first. The preview shows the newest ones, oldest
// first, so it reads like the chat. A mention that is older than these comes first, because
// the mention is the reason to read the group.
func preview(c chat, msgs []message, now time.Time) core.Untrusted {
	shown := msgs[:min(len(msgs), previewLimit)]
	mention, found := olderMention(c, msgs)
	var paragraphs []string
	hidden := max(c.Unread, len(msgs)) - len(shown)
	if found {
		paragraphs = append(paragraphs, "Mentions you:\n"+line(mention, now))
		hidden--
	}
	if hidden > 0 {
		paragraphs = append(paragraphs, transcript.NotShown(hidden, found))
	}
	for _, m := range slices.Backward(shown) {
		paragraphs = append(paragraphs, line(m, now))
	}
	return core.Untrusted(strings.Join(paragraphs, "\n\n"))
}

func line(m message, now time.Time) string {
	return transcript.Line(m.Sender, m.Date, now, m.Text)
}

// olderMention gives the newest message of a group that mentions me, when the preview does not
// show it already.
func olderMention(c chat, msgs []message) (message, bool) {
	if c.Kind != kindGroup {
		return message{}, false
	}
	i := slices.IndexFunc(msgs, func(m message) bool { return m.Mentioned })
	if i < previewLimit {
		return message{}, false
	}
	return msgs[i], true
}

// Telegram sets Mentioned for a reply to one of my messages too, and counts both
// in the dialog's unread mentions.
func signals(c chat, msgs []message) core.Signals {
	switch c.Kind {
	case kindGroup:
		return core.Signals{MentionsMe: c.Mentions > 0 || anyMentioned(msgs)}
	case kindPrivate:
		return core.Signals{ToMe: true}
	default:
		return core.Signals{}
	}
}

func anyMentioned(msgs []message) bool {
	for _, m := range msgs {
		if m.Mentioned {
			return true
		}
	}
	return false
}

// The topic id is the id of the message that opened the topic, so the message link opens the
// topic. With several topics, the chat shows the list of topics.
func link(c chat) string {
	if len(c.Topics) == 1 {
		return fmt.Sprintf("%s/%d", chatLink(c), c.Topics[0].ID)
	}
	return chatLink(c)
}

// Telegram has no t.me link for a basic group or for a user without a username, and Telegram
// Desktop opens t.me/c only for a channel id. Telegram Web opens every chat from its marked id.
func chatLink(c chat) string {
	id := constant.TDLibPeerID(c.ID)
	switch {
	case c.Username != "":
		return "https://t.me/" + c.Username
	case id.IsChannel():
		return fmt.Sprintf("https://t.me/c/%d", id.ToPlain())
	default:
		return fmt.Sprintf("https://web.telegram.org/a/#%d", c.ID)
	}
}
