package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/query/dialogs"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
)

const (
	dialogBatch  = 100
	historyLimit = 50
	previewLimit = 5
)

type Config struct {
	AppHash string
	AppID   int
	Chats   []string
	Session string
	Watch   Watch
}

type Source struct {
	cfg       Config
	waitUntil time.Time
}

func New(cfg Config) *Source {
	return &Source{cfg: cfg}
}

func (s *Source) ID() string {
	return "telegram"
}

// The cursor keeps the resolved peers: resolving a username has a low daily limit.
func (s *Source) Poll(ctx context.Context, cursor string) (adapter.Result, error) {
	if wait := time.Until(s.waitUntil); wait > 0 {
		return adapter.Result{Next: cursor}, fmt.Errorf("telegram: %w. The next try is in %s.", adapter.ErrWait, wait.Round(time.Second))
	}
	known := decodeCursor(cursor)
	var items []core.Item
	var peers map[string]peerRef
	err := s.run(ctx, func(ctx context.Context, api *tg.Client) error {
		var err error
		if peers, err = resolve(ctx, api, s.cfg.Chats, known); err != nil {
			return err
		}
		items, err = fetch(ctx, api, s.cfg, peers)
		return err
	})
	if d, ok := tgerr.AsFloodWait(err); ok {
		s.waitUntil = time.Now().Add(d)
		return adapter.Result{Next: cursor}, fmt.Errorf("telegram: %w. The next try is in %s.", adapter.ErrWait, d)
	}
	if err != nil {
		return adapter.Result{Next: cursor}, fmt.Errorf("telegram: %w", err)
	}
	next, err := json.Marshal(peers)
	if err != nil {
		return adapter.Result{Next: cursor}, err
	}
	return adapter.Result{Complete: true, Items: items, Next: string(next)}, nil
}

func (s *Source) run(ctx context.Context, f func(context.Context, *tg.Client) error) error {
	client := newClient(s.cfg)
	return client.Run(ctx, func(ctx context.Context) error {
		status, err := client.Auth().Status(ctx)
		if err != nil {
			return err
		}
		if !status.Authorized {
			return errors.New("the session is not valid. Log in again with zing auth telegram.")
		}
		return f(ctx, client.API())
	})
}

func newClient(cfg Config) *telegram.Client {
	return telegram.NewClient(cfg.AppID, cfg.AppHash, telegram.Options{
		NoUpdates:      true,
		SessionStorage: &session.FileStorage{Path: cfg.Session},
	})
}

func resolve(ctx context.Context, api *tg.Client, chats []string, known map[string]peerRef) (map[string]peerRef, error) {
	peers := map[string]peerRef{}
	ids := map[int64]string{}
	for _, c := range chats {
		if p, ok := known[c]; ok {
			peers[c] = p
			continue
		}
		if id, err := strconv.ParseInt(c, 10, 64); err == nil {
			ids[id] = c
			continue
		}
		p, err := resolveUsername(ctx, api, c)
		if err != nil {
			return nil, err
		}
		peers[c] = p
	}
	if len(ids) > 0 {
		if err := resolveIDs(ctx, api, ids, peers); err != nil {
			return nil, err
		}
	}
	return peers, nil
}

func resolveUsername(ctx context.Context, api *tg.Client, username string) (peerRef, error) {
	res, err := api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: username})
	if err != nil {
		return peerRef{}, fmt.Errorf("find @%s: %w", username, err)
	}
	p, ok := peerFromResolved(res)
	if !ok {
		return peerRef{}, fmt.Errorf("@%s is not a chat that Zingatia can read", username)
	}
	return p, nil
}

// A numeric id has no access hash. The dialog list gives it. Only the peer of each
// dialog is read here, never its messages.
func resolveIDs(ctx context.Context, api *tg.Client, ids map[int64]string, peers map[string]peerRef) error {
	iter := dialogs.NewQueryBuilder(api).GetDialogs().BatchSize(dialogBatch).Iter()
	for len(ids) > 0 && iter.Next(ctx) {
		p, ok := peerFromInput(iter.Value().Peer)
		if !ok {
			continue
		}
		if c, want := ids[p.Marked()]; want {
			peers[c] = p
			delete(ids, p.Marked())
		}
	}
	if err := iter.Err(); err != nil {
		return err
	}
	if len(ids) > 0 {
		missing := slices.Sorted(maps.Values(ids))
		return fmt.Errorf("the account has no chat with the id %s. Check TELEGRAM_CHATS.", strings.Join(missing, ", "))
	}
	return nil
}

func fetch(ctx context.Context, api *tg.Client, cfg Config, peers map[string]peerRef) ([]core.Item, error) {
	listed := map[int64]peerRef{}
	for _, c := range cfg.Chats {
		p := peers[c]
		listed[p.Marked()] = p
	}
	targets, err := scan(ctx, api, cfg.Watch, listed)
	if err != nil {
		return nil, err
	}
	more, err := peerDialogs(ctx, api, unseen(listed, targets))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var items []core.Item
	for _, t := range append(targets, more...) {
		_, isListed := listed[t.chat.ID]
		it, ok, err := read(ctx, api, t, isListed, now)
		if err != nil {
			return nil, err
		}
		if ok {
			items = append(items, it)
		}
	}
	return items, nil
}

// read gives the item of one chat when the chat has unread messages to show.
func read(ctx context.Context, api *tg.Client, t target, listed bool, now time.Time) (core.Item, bool, error) {
	if t.chat.Unread == 0 {
		return core.Item{}, false, nil
	}
	if t.chat.Forum {
		return readForum(ctx, api, t, listed, now)
	}
	msgs, err := unread(ctx, api, t)
	if err != nil {
		return core.Item{}, false, err
	}
	if needsMention(t.chat, listed, msgs) {
		m, err := lastMention(ctx, api, t)
		if err != nil {
			return core.Item{}, false, err
		}
		msgs = append(msgs, m...)
	}
	it, ok := toItem(t.chat, msgs, now)
	return it, ok, nil
}

func unseen(listed map[int64]peerRef, seen []target) []peerRef {
	rest := maps.Clone(listed)
	for _, t := range seen {
		delete(rest, t.chat.ID)
	}
	return slices.Collect(maps.Values(rest))
}

func peerDialogs(ctx context.Context, api *tg.Client, peers []peerRef) ([]target, error) {
	if len(peers) == 0 {
		return nil, nil
	}
	byID := map[int64]peerRef{}
	input := make([]tg.InputDialogPeerClass, 0, len(peers))
	for _, p := range peers {
		byID[p.Marked()] = p
		input = append(input, &tg.InputDialogPeer{Peer: p.Input()})
	}
	res, err := api.MessagesGetPeerDialogs(ctx, input)
	if err != nil {
		return nil, err
	}
	ent := newEntities(res.Chats, res.Users)
	var out []target
	for _, d := range res.Dialogs {
		dlg, ok := d.(*tg.Dialog)
		if !ok {
			continue
		}
		c := ent.chat(dlg)
		if p, ok := byID[c.ID]; ok {
			out = append(out, target{chat: c, dialog: dlg, peer: p})
		}
	}
	return out, nil
}

// messages.getHistory reads without marking as read; messages.readHistory would mark.
func unread(ctx context.Context, api *tg.Client, t target) ([]message, error) {
	res, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
		Limit: min(t.dialog.UnreadCount, historyLimit),
		MinID: t.dialog.ReadInboxMaxID,
		Peer:  t.peer.Input(),
	})
	if err != nil {
		return nil, fmt.Errorf("read the history of %s: %w", t.chat.Name, err)
	}
	m, ok := res.AsModified()
	if !ok {
		return nil, nil
	}
	return newEntities(m.GetChats(), m.GetUsers()).messages(m.GetMessages(), t.chat), nil
}

// A group that is not listed is read only for its mention, so the preview must show the mention.
// The history holds every unread message up to historyLimit, so only a longer one can miss it.
func needsMention(c chat, listed bool, msgs []message) bool {
	return c.Kind == kindGroup && !listed && c.Mentions > 0 && c.Unread > historyLimit && !anyMentioned(msgs)
}

// Telegram sends the newest unread mention first. MinID keeps out a mention that is read.
func lastMention(ctx context.Context, api *tg.Client, t target) ([]message, error) {
	res, err := api.MessagesGetUnreadMentions(ctx, &tg.MessagesGetUnreadMentionsRequest{
		Limit: 1,
		MinID: t.dialog.ReadInboxMaxID,
		Peer:  t.peer.Input(),
	})
	if err != nil {
		return nil, fmt.Errorf("read the mentions of %s: %w", t.chat.Name, err)
	}
	m, ok := res.AsModified()
	if !ok {
		return nil, nil
	}
	// Telegram counts a reply to me as a mention too, and a reply has no Mentioned flag.
	msgs := newEntities(m.GetChats(), m.GetUsers()).messages(m.GetMessages(), t.chat)
	for i := range msgs {
		msgs[i].Mentioned = true
	}
	return msgs, nil
}
