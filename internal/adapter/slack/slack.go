package slack

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
)

const (
	// Slack allows 50 requests a minute for conversations.info, and each chat needs its own request.
	checksPerPoll = 40
	// Many channels and mentions must not stop the checks of the direct messages.
	minDirectChecks = 10
	historyLimit    = 50
	// The default rules move an older mention out of "For you" too.
	mentionAge = 3 * 24 * time.Hour
	// For a channel where Slack does not say what the user read.
	recentAge = 24 * time.Hour
)

//go:embed manifest.yaml
var manifest string

var channelID = regexp.MustCompile(`^[CG][A-Z0-9]{7,}$`)

type Source struct {
	baseURL    string
	channelIDs map[string]string
	channels   []string
	client     *http.Client
	directs    map[string]direct
	me         identity
	now        func() time.Time
	people     map[string]person
	token      string
	waitUntil  map[string]time.Time
}

// direct is what the last check of a direct message found.
type direct struct {
	chat    chat
	checked time.Time
}

// position is the cursor: the time of the last activity in each direct message. After a restart, the
// first poll then checks the most active ones.
type position struct {
	Active map[string]string `json:"active"`
}

// NewAppURL opens the page of Slack that makes an app, with the manifest of Zingatia in it.
func NewAppURL() string {
	// The + of QueryEscape means a space only in some parsers, and %20 means it in all of them.
	return "https://api.slack.com/apps?new_app=1&manifest_yaml=" + strings.ReplaceAll(url.QueryEscape(manifest), "+", "%20")
}

func New(baseURL, token string, channels []string) *Source {
	return &Source{
		baseURL:    baseURL,
		channelIDs: map[string]string{},
		channels:   channels,
		client:     &http.Client{Timeout: 30 * time.Second},
		directs:    map[string]direct{},
		now:        time.Now,
		people:     map[string]person{},
		token:      token,
		waitUntil:  map[string]time.Time{},
	}
}

func (s *Source) ID() string {
	return "slack"
}

// Poll reads the listed channels, the mentions and the direct messages. With many direct messages, it
// checks a part of them in each poll and keeps what it knows about the others.
func (s *Source) Poll(ctx context.Context, cursor string) (adapter.Result, error) {
	failed := adapter.Result{Next: cursor}
	if err := s.identify(ctx); err != nil {
		return failed, err
	}
	chats, err := s.listed(ctx)
	if err != nil {
		return failed, err
	}
	if err := s.addMentions(ctx, chats); err != nil {
		return failed, err
	}
	pos := decode(cursor)
	complete, err := s.checkDirects(ctx, &pos, max(checksPerPoll-len(chats), minDirectChecks))
	if err != nil {
		return failed, err
	}
	for id, d := range s.directs {
		chats[id] = d.chat
	}
	next, err := json.Marshal(pos)
	if err != nil {
		return failed, err
	}
	var items []core.Item
	for _, id := range slices.Sorted(maps.Keys(chats)) {
		if it, ok := toItem(chats[id], s.now()); ok {
			items = append(items, it)
		}
	}
	return adapter.Result{Complete: complete, Items: items, Next: string(next)}, nil
}

// WriteScopes gives the scopes of the token that can do more than read.
func (s *Source) WriteScopes(ctx context.Context) ([]string, error) {
	header, err := s.call(ctx, "auth.test", nil, &identity{})
	if err != nil {
		return nil, err
	}
	scopes := strings.FieldsFunc(header.Get("X-OAuth-Scopes"), func(r rune) bool { return r == ',' || r == ' ' })
	return slices.DeleteFunc(scopes, readOnly), nil
}

func (s *Source) identify(ctx context.Context) error {
	if s.me.UserID != "" {
		return nil
	}
	var me identity
	if _, err := s.call(ctx, "auth.test", nil, &me); err != nil {
		return err
	}
	if me.BotID != "" {
		return errors.New("slack: this is a bot token. Use the User OAuth Token, which starts with xoxp-.")
	}
	s.me = me
	s.people[me.UserID] = person{Name: me.User}
	return nil
}

func (s *Source) listed(ctx context.Context) (map[string]chat, error) {
	if err := s.findChannels(ctx); err != nil {
		return nil, err
	}
	chats := map[string]chat{}
	for _, name := range s.channels {
		c, err := s.info(ctx, s.channelIDs[name])
		if isNotFound(err) {
			return nil, unknownChannel(name)
		}
		if err != nil {
			return nil, err
		}
		if chats[c.ID], err = s.read(ctx, c); err != nil {
			return nil, err
		}
	}
	return chats, nil
}

// findChannels needs the list of channels only for names, and only one time.
func (s *Source) findChannels(ctx context.Context) error {
	missing := slices.DeleteFunc(slices.Clone(s.channels), func(name string) bool { return s.channelIDs[name] != "" })
	if len(missing) == 0 {
		return nil
	}
	ids := map[string]string{}
	if slices.ContainsFunc(missing, func(name string) bool { return !channelID.MatchString(name) }) {
		channels, err := s.conversations(ctx, "public_channel,private_channel")
		if err != nil {
			return err
		}
		for _, c := range channels {
			ids[c.Name] = c.ID
		}
	}
	for _, name := range missing {
		id := ids[strings.ToLower(strings.TrimPrefix(name, "#"))]
		if channelID.MatchString(name) {
			id = name
		}
		if id == "" {
			return unknownChannel(name)
		}
		s.channelIDs[name] = id
	}
	return nil
}

func unknownChannel(name string) error {
	return fmt.Errorf("slack: you are not in a channel %q. Check the names of your channels.", name)
}

// addMentions also finds the mentions in threads, which the history of a channel does not have.
func (s *Source) addMentions(ctx context.Context, chats map[string]chat) error {
	matches, err := s.search(ctx, "<@"+s.me.UserID+">")
	if err != nil {
		return err
	}
	oldest := stampOf(s.now().Add(-mentionAge))
	for _, m := range matches {
		if m.direct() || m.User == s.me.UserID || m.TS <= oldest || !s.mentionsMe(m.Text) {
			continue
		}
		c, known := chats[m.Channel.ID]
		if !known {
			conv, err := s.info(ctx, m.Channel.ID)
			if err != nil && !isNotFound(err) {
				return err
			}
			c = chat{ID: m.Channel.ID, Kind: kindChannel, LastRead: conv.LastRead, Name: "#" + m.Channel.Name, URL: s.archive(m.Channel.ID)}
		}
		// The read state of a channel says nothing about its threads.
		if m.inThread() || m.TS > c.LastRead {
			c.add(s.toMessage(ctx, m.message), m.Permalink)
		}
		chats[m.Channel.ID] = c
	}
	return nil
}

// checkDirects returns true when Zingatia knows the state of every direct message.
func (s *Source) checkDirects(ctx context.Context, pos *position, budget int) (bool, error) {
	all, err := s.conversations(ctx, "im,mpim")
	if err != nil {
		return false, err
	}
	open := map[string]bool{}
	for _, c := range all {
		open[c.ID] = true
	}
	maps.DeleteFunc(s.directs, func(id string, _ direct) bool { return !open[id] })
	maps.DeleteFunc(pos.Active, func(id, _ string) bool { return !open[id] })
	for _, c := range s.pick(all, pos.Active, budget) {
		d, err := s.check(ctx, c)
		if errors.Is(err, adapter.ErrWait) {
			break
		}
		if err != nil {
			return false, err
		}
		s.directs[c.ID] = d
		pos.Active[c.ID] = d.chat.active()
	}
	return len(s.directs) == len(open), nil
}

// pick takes the most active chats for one half, and for the other half the ones that wait the longest.
func (s *Source) pick(all []conversation, active map[string]string, budget int) []conversation {
	if len(all) <= budget {
		return all
	}
	slices.SortStableFunc(all, func(a, b conversation) int { return cmp.Compare(active[b.ID], active[a.ID]) })
	rest := slices.Clone(all[budget/2:])
	slices.SortStableFunc(rest, func(a, b conversation) int {
		return s.directs[a.ID].checked.Compare(s.directs[b.ID].checked)
	})
	return append(all[:budget/2:budget/2], rest[:budget-budget/2]...)
}

func (s *Source) check(ctx context.Context, c conversation) (direct, error) {
	full, err := s.info(ctx, c.ID)
	if isNotFound(err) {
		return direct{chat: chat{ID: c.ID}, checked: s.now()}, nil
	}
	if err != nil {
		return direct{}, err
	}
	ch, err := s.read(ctx, full)
	return direct{chat: ch, checked: s.now()}, err
}

// read gives the messages that the user did not read. conversations.history does not mark them as read.
func (s *Source) read(ctx context.Context, conv conversation) (chat, error) {
	c := s.toChat(ctx, conv)
	if conv.Unread != nil && *conv.Unread == 0 {
		return c, nil
	}
	messages, err := s.history(ctx, conv.ID)
	if err != nil {
		return chat{}, err
	}
	since := cmp.Or(conv.LastRead, stampOf(s.now().Add(-recentAge)))
	for _, m := range messages {
		// The user read the messages before their own answer.
		if m.TS <= since || m.User == s.me.UserID {
			break
		}
		if m.isNews() {
			c.Messages = append(c.Messages, s.toMessage(ctx, m))
		}
	}
	c.Unread = len(c.Messages)
	if conv.Unread != nil && len(messages) == historyLimit && c.Unread > 0 {
		c.Unread = max(c.Unread, *conv.Unread)
	}
	return c, nil
}

func (s *Source) toChat(ctx context.Context, conv conversation) chat {
	c := chat{ID: conv.ID, Kind: kindChannel, LastRead: conv.LastRead, Listed: true, Name: "#" + conv.Name, URL: s.archive(conv.ID)}
	switch {
	case conv.IsIM:
		p := s.person(ctx, conv.User)
		c.Kind, c.Name = kindDirect, p.Name
		if p.Bot {
			c.Kind = kindBot
		}
	case conv.IsMPIM:
		c.Kind, c.Name = kindDirect, groupName(conv.Name, s.me.User)
	}
	return c
}

func (s *Source) archive(id string) string {
	return s.me.URL + "archives/" + id
}

func (s *Source) toMessage(ctx context.Context, m message) post {
	sender := cmp.Or(m.Username, m.BotProfile.Name, "App")
	if m.User != "" {
		sender = s.person(ctx, m.User).Name
	}
	return post{
		At:        timeOf(m.TS),
		Mentioned: s.mentionsMe(m.Text),
		Sender:    sender,
		Text:      plain(m.content(), func(id string) string { return s.person(ctx, id).Name }),
		TS:        m.TS,
	}
}

// Slack writes a mention as <@ID>, and escapes < in the text of a user. So nobody can type a false one.
func (s *Source) mentionsMe(text string) bool {
	return strings.Contains(text, "<@"+s.me.UserID+">") || strings.Contains(text, "<@"+s.me.UserID+"|")
}

// person gives the ID as the name when Slack does not answer: a name is not worth a failed poll.
func (s *Source) person(ctx context.Context, id string) person {
	if p, ok := s.people[id]; ok {
		return p
	}
	u, err := s.user(ctx, id)
	if err != nil {
		return person{Name: id}
	}
	p := person{
		// Slackbot is not a bot in the API.
		Bot:  u.IsBot || id == "USLACKBOT",
		Name: cmp.Or(u.Profile.DisplayName, u.Profile.RealName, u.Name, id),
	}
	s.people[id] = p
	return p
}

// A cursor that Zingatia cannot read only loses the order of the checks.
func decode(cursor string) position {
	var pos position
	if err := json.Unmarshal([]byte(cursor), &pos); err != nil || pos.Active == nil {
		return position{Active: map[string]string{}}
	}
	return pos
}

func readOnly(scope string) bool {
	return scope == "identify" || scope == "users:read.email" || strings.HasSuffix(scope, ":history") || strings.HasSuffix(scope, ":read")
}
