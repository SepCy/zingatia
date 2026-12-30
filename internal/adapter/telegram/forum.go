package telegram

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gotd/td/tg"

	"github.com/sepcy/zingatia/internal/adapter/transcript"
	"github.com/sepcy/zingatia/internal/core"
)

// Telegram gives at most 100 topics for each request. The list comes with the most recent
// topics first, and a topic with unread messages had a recent message, so one page holds
// the unread topics of all but the largest forums.
const topicLimit = 100

// In a forum, Telegram keeps the read state for each topic. Reading in a topic does not
// change the unread count and the last read message of the dialog.
type topic struct {
	ID        int
	Mentions  int
	Name      string
	ReadMaxID int
	Unread    int
}

// A forum outside TELEGRAM_CHATS is read for a mention only, and the mention can be read
// in its topic.
func readForum(ctx context.Context, api *tg.Client, t target, listed bool, now time.Time) (core.Item, bool, error) {
	topics, err := forumTopics(ctx, api, t)
	if err != nil {
		return core.Item{}, false, err
	}
	t.chat = withTopics(t.chat, topics)
	if !forumWanted(t.chat, listed) {
		return core.Item{}, false, nil
	}
	msgs, err := topicMessages(ctx, api, t)
	if err != nil {
		return core.Item{}, false, err
	}
	it, ok := toItem(t.chat, msgs, now)
	return it, ok, nil
}

func forumTopics(ctx context.Context, api *tg.Client, t target) ([]topic, error) {
	res, err := api.MessagesGetForumTopics(ctx, &tg.MessagesGetForumTopicsRequest{
		Limit: topicLimit,
		Peer:  t.peer.Input(),
	})
	if err != nil {
		return nil, fmt.Errorf("read the topics of %s: %w", t.chat.Name, err)
	}
	return unreadTopics(res.Topics), nil
}

// unreadTopics keeps the topics with unread messages, the topic with the newest message first.
func unreadTopics(list []tg.ForumTopicClass) []topic {
	var found []*tg.ForumTopic
	for _, tc := range list {
		if ft, ok := tc.(*tg.ForumTopic); ok && ft.UnreadCount > 0 {
			found = append(found, ft)
		}
	}
	slices.SortFunc(found, func(a, b *tg.ForumTopic) int {
		return cmp.Compare(b.TopMessage, a.TopMessage)
	})
	out := make([]topic, 0, len(found))
	for _, ft := range found {
		out = append(out, topic{
			ID:        ft.ID,
			Mentions:  ft.UnreadMentionsCount,
			Name:      ft.Title,
			ReadMaxID: ft.ReadInboxMaxID,
			Unread:    ft.UnreadCount,
		})
	}
	return out
}

// The counts of the topics replace the counts of the dialog.
func withTopics(c chat, topics []topic) chat {
	c.Mentions, c.Topics, c.Unread = 0, topics, 0
	for _, tp := range topics {
		c.Mentions += tp.Mentions
		c.Unread += tp.Unread
	}
	return c
}

func forumWanted(c chat, listed bool) bool {
	return c.Unread > 0 && (listed || c.Mentions > 0)
}

// The preview shows at most previewLimit messages, so the reads stop when they have that many.
// messages.getReplies with the topic id reads the topic without marking it as read.
func topicMessages(ctx context.Context, api *tg.Client, t target) ([]message, error) {
	var out []message
	for _, tp := range t.chat.Topics {
		room := previewLimit - len(out)
		if room <= 0 {
			break
		}
		res, err := api.MessagesGetReplies(ctx, &tg.MessagesGetRepliesRequest{
			Limit: min(tp.Unread, room),
			MinID: tp.ReadMaxID,
			MsgID: tp.ID,
			Peer:  t.peer.Input(),
		})
		if err != nil {
			return nil, fmt.Errorf("read the topic %s of %s: %w", tp.Name, t.chat.Name, err)
		}
		m, ok := res.AsModified()
		if !ok {
			continue
		}
		msgs := newEntities(m.GetChats(), m.GetUsers()).messages(m.GetMessages(), t.chat)
		for i := range msgs {
			msgs[i].Topic = tp.Name
		}
		out = append(out, msgs...)
	}
	return out, nil
}

// msgs holds the messages of each topic, newest first, the newest topic first. Each topic shows
// its messages oldest first under its name, so it reads like the topic.
func forumPreview(c chat, msgs []message, now time.Time) core.Untrusted {
	var paragraphs []string
	if name, ok := unshownMention(c, msgs); ok {
		paragraphs = append(paragraphs, fmt.Sprintf("A message in %s mentions you.", name))
	}
	if hidden := c.Unread - len(msgs); hidden > 0 {
		paragraphs = append(paragraphs, transcript.NotShown(hidden, len(c.Topics) > 1))
	}
	for _, block := range byTopic(msgs) {
		for i, m := range slices.Backward(block) {
			p := line(m, now)
			if i == len(block)-1 {
				p = "In " + m.Topic + ":\n" + p
			}
			paragraphs = append(paragraphs, p)
		}
	}
	return core.Untrusted(strings.Join(paragraphs, "\n\n"))
}

// A reply to me counts as a mention but has no Mentioned flag, so the counts of the topics
// decide, and the preview names the newest topic with a mention.
func unshownMention(c chat, msgs []message) (string, bool) {
	if anyMentioned(msgs) {
		return "", false
	}
	for _, tp := range c.Topics {
		if tp.Mentions > 0 {
			return tp.Name, true
		}
	}
	return "", false
}

func byTopic(msgs []message) [][]message {
	var out [][]message
	for i, m := range msgs {
		if i == 0 || m.Topic != msgs[i-1].Topic {
			out = append(out, nil)
		}
		out[len(out)-1] = append(out[len(out)-1], m)
	}
	return out
}
