// Package app is the desktop app without its window: the functions that the page calls.
package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/sepcy/zingatia/internal/breaks"
	"github.com/sepcy/zingatia/internal/browser"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/connect"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/polls"
	"github.com/sepcy/zingatia/internal/rules"
)

const focusTime = time.Hour

// App has only methods that the page may call, because the window gives all exported methods to the page.
type App struct {
	mu  sync.Mutex
	now func() time.Time
	// old has the processes of zingd that stopped. mu guards it, because the page can call two methods at the same time.
	old     map[string]bool
	open    func(context.Context, string) error
	options Options
	st      *store.Store
}

// Options has what the app needs from the settings, so a test needs no settings file.
type Options struct {
	// AgentsWrite says if an agent can add a note, finish an item, hide it or change the plan.
	AgentsWrite func() (bool, error)
	// AtLogin says if the app starts when the user logs in.
	AtLogin    func() (bool, error)
	Background Background
	Breaks     func() (breaks.Settings, error)
	Dir        string
	LookPath   func(string) (string, error)
	// Rules reads the rules each time, because the app runs for weeks and the user can change the file.
	Rules func() (rules.Set, error)
	// Run gives the output of a program, also when it fails.
	Run             func(ctx context.Context, name string, args ...string) (string, error)
	SaveAgentsWrite func(bool) error
	SaveAtLogin     func(bool) error
	SaveBreaks      func(old, changed breaks.Settings) error
	Session         *connect.Session
	Sources         func() []string
	// Zing is the path of zing, because an agent can have another PATH.
	Zing string
}

func New(st *store.Store, options Options) *App {
	return &App{now: time.Now, open: browser.Open, options: options, st: st}
}

func (a *App) Done(ctx context.Context, key string) (string, error) {
	it, err := a.find(ctx, key)
	if err != nil {
		return "", err
	}
	if err := a.st.Done(ctx, key); err != nil {
		return "", err
	}
	return fmt.Sprintf("Done: %s.", heading(it)), nil
}

// DigestOpened records that the user saw the digest with this id. The line on the dashboard then goes away.
func (a *App) DigestOpened(ctx context.Context, id string) error {
	at, err := time.Parse(time.RFC3339Nano, id)
	if err != nil {
		return fmt.Errorf("the digest %q is not known", clean.Line(id))
	}
	return a.st.OpenDigest(ctx, at)
}

// DropNote removes the note of an agent. With false, the note comes back.
func (a *App) DropNote(ctx context.Context, id int64, drop bool) error {
	return a.st.RemoveNote(ctx, id, drop)
}

func (a *App) Focus(ctx context.Context, on bool) error {
	if !on {
		return a.st.SetFocus(ctx, time.Time{})
	}
	return a.st.SetFocus(ctx, a.now().Add(focusTime))
}

// Later hides an item until one of the choices in State, or until a time such as 2027-01-12T14:30.
func (a *App) Later(ctx context.Context, key, choice string) (string, error) {
	it, err := a.find(ctx, key)
	if err != nil {
		return "", err
	}
	chosen, err := a.st.Choices(ctx)
	if err != nil {
		return "", err
	}
	until, err := laterAt(choice, a.now(), chosen.Hours.OrDefault())
	if err != nil {
		return "", err
	}
	if err := a.st.Snooze(ctx, key, until); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s comes back %s.", heading(it), backAt(until, a.now())), nil
}

// Open takes the link from the store, so the page cannot open a link of its own.
func (a *App) Open(ctx context.Context, key string) error {
	it, err := a.find(ctx, key)
	if err != nil {
		return err
	}
	if !webLink(it.URL) {
		return fmt.Errorf("%s has no link to open.", heading(it))
	}
	if err := a.open(ctx, it.URL); err != nil {
		return err
	}
	return a.st.MarkSeen(ctx, []core.Item{it})
}

func (a *App) Seen(ctx context.Context, key string) error {
	it, err := a.find(ctx, key)
	if err != nil {
		return err
	}
	return a.st.MarkSeen(ctx, []core.Item{it})
}

// State gives all that the pages show.
func (a *App) State(ctx context.Context) (State, error) {
	items, err := a.st.List(ctx)
	if err != nil {
		return State{}, err
	}
	focus, err := a.st.Focus(ctx)
	if err != nil {
		return State{}, err
	}
	polled, failing := polls.Last(a.options.Dir)
	answers := polls.Answers(a.options.Dir)
	chosen, err := a.st.Choices(ctx)
	if err != nil {
		return State{}, err
	}
	notes, err := a.st.Notes(ctx)
	if err != nil {
		return State{}, err
	}
	last, err := a.st.LastDigest(ctx)
	if err != nil {
		return State{}, err
	}
	s := view(items, chosen, notes, focus, polled, failing, answers, a.now())
	s.Digest = showDigest(last, items, a.now())
	return s, nil
}

// Undo reverses the last action of any Zingatia program, so its answer names the item.
func (a *App) Undo(ctx context.Context) (string, error) {
	action, found, err := a.st.Undo(ctx)
	if err != nil {
		return "", err
	}
	if !found {
		return "There is no action to undo.", nil
	}
	name := clean.Line(action.Key)
	if it, err := a.find(ctx, action.Key); err == nil {
		name = heading(it)
	}
	if action.Name == "add" {
		return fmt.Sprintf("Zingatia removed the reminder: %s.", name), nil
	}
	return fmt.Sprintf("%s is back in your list.", name), nil
}

// find accepts only a full key: a part of a key could be another item.
func (a *App) find(ctx context.Context, key string) (core.Item, error) {
	it, err := a.st.Find(ctx, key)
	if err != nil {
		return core.Item{}, err
	}
	if it.Key != key {
		return core.Item{}, errors.New("This item is not in the list now.")
	}
	return it, nil
}

func webLink(link string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http")
}
