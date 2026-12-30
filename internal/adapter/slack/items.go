package slack

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/adapter/transcript"
	"github.com/sepcy/zingatia/internal/core"
)

const previewLimit = 5

type chatKind int

const (
	kindBot chatKind = iota
	kindChannel
	kindDirect
)

// Messages holds the posts to show, newest first. Unread can be larger.
type chat struct {
	ID       string
	Kind     chatKind
	LastRead string
	Listed   bool
	Messages []post
	Name     string
	Unread   int
	URL      string
}

type post struct {
	At        time.Time
	Mentioned bool
	Sender    string
	Text      string
	TS        string
}

type person struct {
	Bot  bool
	Name string
}

// Slack puts a user, a channel, a group or a link between < and >, with an optional label after |.
var markup = regexp.MustCompile(`<([^<>]+)>`)

var unescape = strings.NewReplacer("&amp;", "&", "&gt;", ">", "&lt;", "<")

// add puts a mention in the chat, when the unread messages do not have it already. The link opens the
// newest mention.
func (c *chat) add(p post, link string) {
	if !slices.ContainsFunc(c.Messages, func(m post) bool { return m.TS == p.TS }) {
		c.Messages = append(c.Messages, p)
		c.Unread++
		slices.SortFunc(c.Messages, func(a, b post) int { return cmp.Compare(b.TS, a.TS) })
	}
	if i := slices.IndexFunc(c.Messages, isMention); i >= 0 && c.Messages[i].TS == p.TS {
		c.URL = link
	}
}

func isMention(p post) bool {
	return p.Mentioned
}

func (c chat) active() string {
	if len(c.Messages) > 0 {
		return c.Messages[0].TS
	}
	return c.LastRead
}

func toItem(c chat, now time.Time) (core.Item, bool) {
	if len(c.Messages) == 0 {
		return core.Item{}, false
	}
	newest, oldest := c.Messages[0], c.Messages[len(c.Messages)-1]
	return core.Item{
		Author:    newest.Sender,
		Body:      preview(c, now),
		Container: c.Name,
		Created:   oldest.At,
		Key:       "slack:" + c.ID,
		Kind:      core.KindMessage,
		Signals: core.Signals{
			MentionsMe: c.Kind == kindChannel && slices.ContainsFunc(c.Messages, isMention),
			ToMe:       c.Kind == kindDirect,
		},
		Source:  "slack",
		Title:   title(c),
		Updated: newest.At,
		URL:     c.URL,
	}, true
}

func title(c chat) string {
	switch {
	case !c.Listed && c.Unread == 1:
		return c.Name + ": 1 mention"
	case !c.Listed:
		return fmt.Sprintf("%s: %d mentions", c.Name, c.Unread)
	case c.LastRead == "":
		return fmt.Sprintf("%s: %d new", c.Name, c.Unread)
	default:
		return fmt.Sprintf("%s: %d unread", c.Name, c.Unread)
	}
}

// preview shows the newest messages, oldest first. An older mention comes before them, because it is
// the reason to read the channel.
func preview(c chat, now time.Time) core.Untrusted {
	shown := c.Messages[:min(len(c.Messages), previewLimit)]
	hidden := c.Unread - len(shown)
	mention := slices.IndexFunc(c.Messages, isMention)
	older := c.Kind == kindChannel && mention >= previewLimit
	var paragraphs []string
	if older {
		paragraphs = append(paragraphs, "Mentions you:\n"+line(c.Messages[mention], now))
		hidden--
	}
	if hidden > 0 {
		paragraphs = append(paragraphs, transcript.NotShown(hidden, older))
	}
	for _, p := range slices.Backward(shown) {
		paragraphs = append(paragraphs, line(p, now))
	}
	return core.Untrusted(strings.Join(paragraphs, "\n\n"))
}

func line(p post, now time.Time) string {
	return transcript.Line(p.Sender, p.At, now, p.Text)
}

// plain changes the markup of Slack into text. name gives the name of a user ID.
func plain(text string, name func(id string) string) string {
	text = markup.ReplaceAllStringFunc(text, func(tag string) string {
		target, label, _ := strings.Cut(strings.Trim(tag, "<>"), "|")
		if target == "" {
			return label
		}
		switch target[0] {
		case '!':
			return special(target[1:], label)
		case '#':
			return "#" + cmp.Or(label, target[1:])
		case '@':
			return "@" + cmp.Or(name(target[1:]), label, target[1:])
		}
		// The label can hide a false address, so show both.
		if label == "" || label == target {
			return target
		}
		return label + " (" + target + ")"
	})
	return unescape.Replace(text)
}

func special(target, label string) string {
	switch {
	case label != "":
		return label
	case strings.HasPrefix(target, "subteam"):
		return "@group"
	default:
		return "@" + target
	}
}

// Slack names a group of people mpdm-ana--leo--me-1.
func groupName(name, me string) string {
	name = strings.TrimPrefix(name, "mpdm-")
	if i := strings.LastIndex(name, "-"); i > 0 {
		name = name[:i]
	}
	people := slices.DeleteFunc(strings.Split(name, "--"), func(p string) bool { return p == me })
	return strings.Join(people, ", ")
}

// A Slack time is seconds with six decimals, always with the same length. So the text order is the time order.
func stampOf(t time.Time) string {
	return fmt.Sprintf("%d.%06d", t.Unix(), t.Nanosecond()/1000)
}

func timeOf(ts string) time.Time {
	seconds, micros, _ := strings.Cut(ts, ".")
	s, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil {
		return time.Time{}
	}
	m, err := strconv.ParseInt(micros, 10, 64)
	if err != nil {
		m = 0
	}
	return time.Unix(s, m*1000)
}
