package telegram

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/gotd/td/telegram/query/dialogs"
	"github.com/gotd/td/tg"

	"github.com/sepcy/zingatia/internal/clean"
)

// Without a search the list shows the newest groups and channels only, so private chats stay out of view.
const listLimit = 30

// Chats lists chats of the account, newest first, with the value to put in TELEGRAM_CHATS.
// It reads the chat list only, never the messages. An empty search lists groups and channels;
// a search lists every chat whose name or username contains it.
func Chats(ctx context.Context, cfg Config, search string, out io.Writer) error {
	var list []chat
	err := (&Source{cfg: cfg}).run(ctx, func(ctx context.Context, api *tg.Client) error {
		iter := dialogs.NewQueryBuilder(api).GetDialogs().BatchSize(dialogBatch).Iter()
		for iter.Next(ctx) {
			el := iter.Value()
			d, ok := el.Dialog.(*tg.Dialog)
			if !ok {
				continue
			}
			list = append(list, entitiesOf(el).chat(d))
		}
		return iter.Err()
	})
	if err != nil {
		return fmt.Errorf("telegram: %w", err)
	}
	list = pick(list, search)
	if len(list) == 0 {
		fmt.Fprintf(out, "No chat has %q in its name.\n", search)
		return nil
	}
	return printChats(out, list)
}

func pick(list []chat, search string) []chat {
	var out []chat
	search = strings.ToLower(search)
	for _, c := range list {
		switch {
		case search == "" && c.Kind == kindPrivate:
		case search == "" || strings.Contains(strings.ToLower(c.Name+" "+c.Username), search):
			out = append(out, c)
		}
		if search == "" && len(out) == listLimit {
			break
		}
	}
	return out
}

func printChats(out io.Writer, list []chat) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "TELEGRAM_CHATS\tKIND\tUNREAD\tNAME")
	for _, c := range list {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", c.setting(), c.Kind, c.Unread, clean.Line(c.Name))
	}
	return w.Flush()
}

// A username stays the same when the chat moves; the numeric id is for chats without one.
func (c chat) setting() string {
	if c.Username != "" {
		return "@" + c.Username
	}
	return strconv.FormatInt(c.ID, 10)
}

func (k chatKind) String() string {
	switch k {
	case kindBroadcast:
		return "channel"
	case kindPrivate:
		return "private"
	default:
		return "group"
	}
}
