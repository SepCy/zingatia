package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/sepcy/zingatia/assets"
	"github.com/sepcy/zingatia/internal/breaks"
	"github.com/sepcy/zingatia/internal/browser"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/digest"
	"github.com/sepcy/zingatia/internal/notify"
)

const (
	digestCursor = "digest"
	lockTries    = 10
	lockWait     = 100 * time.Millisecond
	// More urgent items than this at one time get one summary, not a wall of notifications.
	maxUrgent = 3
	// The Claude Code hook can hold the lock for 5 s at most, so an older lock is left by a killed process.
	staleLock   = 2 * time.Minute
	summaryRows = 5
	titleRunes  = 80
	watchEvery  = 10 * time.Second
)

var errBusy = errors.New("another process holds announced.lock")

// The Claude Code hook compares these pairs with the key and time columns of new.tsv, which zingd
// writes with the same replacements.
var tsvField = strings.NewReplacer("\t", " ", "\r\n", " ", "\n", " ", "\r", " ")

type watcher struct {
	// app is the path of the desktop app. It is empty on a computer without the app.
	app    string
	breaks breaks.Settings
	// digests has the notifications that open the app with the digest.
	digests []uint32
	dir     string
	// due is the break that has no notification yet. It is empty when no break waits.
	due      breaks.Kind
	idle     func(context.Context) (time.Duration, error)
	lastIdle time.Duration
	now      func() time.Time
	open     func(context.Context, string) error
	send     func(context.Context, notify.Note) (uint32, error)
	sent     map[uint32]core.Item
	settings func() (breaks.Settings, error)
	st       *store.Store
	start    func(path string, args ...string) error
	started  bool
	// wrong is the last problem in the settings, so the log gets it one time.
	wrong string
}

type notice struct {
	items []core.Item
	note  notify.Note
}

// watch tells the user about urgent items at once and about new items for them at the next
// break, with desktop notifications.
func watch(ctx context.Context, st *store.Store, args []string) error {
	if len(args) != 0 {
		return errors.New("zing watch does not take an item. Use zing watch.")
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	dir := filepath.Dir(config.DBPath())
	icon, err := writeIcon(dir)
	if err != nil {
		slog.Warn("zing watch shows no icon in its notifications", "err", err)
	}
	// Without good settings at the start, the defaults must still give the user the notifications.
	standard, err := breaks.Parse(func(string) string { return "" })
	if err != nil {
		return err
	}
	desktop := notify.New(runtime.GOOS)
	w := &watcher{
		app:    desktopApp(),
		breaks: standard,
		dir:    dir,
		idle:   pickIdle(ctx, desktop.IdleSources(time.Now)),
		now:    time.Now,
		open:   browser.Open,
		send: func(ctx context.Context, n notify.Note) (uint32, error) {
			n.Icon = icon
			return desktop.Send(ctx, n)
		},
		sent:     map[uint32]core.Item{},
		settings: config.Breaks,
		st:       st,
		start:    browser.Start,
	}
	clicks, err := desktop.Clicks(ctx)
	if err != nil {
		slog.Warn("zing watch cannot read the clicks on its notifications", "err", err)
	}
	ticker := time.NewTicker(watchEvery)
	defer ticker.Stop()
	slog.Info("zing watch started", "dir", w.dir)
	for {
		if err := w.check(ctx); err != nil {
			slog.Warn("zing watch did not check the items", "err", err)
		}
		select {
		case <-ctx.Done():
			slog.Info("zing watch stopped")
			return nil
		case id, ok := <-clicks:
			// A nil channel blocks for ever, so the select waits only for the ticker and ctx.
			if !ok {
				clicks = nil
				if ctx.Err() == nil {
					slog.Warn("zing watch stopped reading the clicks on its notifications")
				}
				continue
			}
			if err := w.click(ctx, id); err != nil {
				slog.Warn("zing watch did not open the item", "err", err)
			}
		case <-ticker.C:
		}
	}
}

// desktopApp gives the path of zing-app next to zing, or nothing on a computer without it.
func desktopApp() string {
	zing, err := os.Executable()
	if err != nil {
		return ""
	}
	path, err := exec.LookPath(filepath.Join(filepath.Dir(zing), "zing-app"))
	if err != nil {
		return ""
	}
	return path
}

// writeIcon puts the logo next to the database, because the desktop reads the icon from a file.
func writeIcon(dir string) (string, error) {
	path, err := filepath.Abs(filepath.Join(dir, "icon.svg"))
	if err != nil {
		return "", fmt.Errorf("watch: %w", err)
	}
	if err := os.WriteFile(path, assets.Icon, 0o644); err != nil {
		return "", fmt.Errorf("watch: %w", err)
	}
	return (&url.URL{Path: path, Scheme: "file"}).String(), nil
}

func pickIdle(ctx context.Context, sources []notify.Idle) func(context.Context) (time.Duration, error) {
	for _, s := range sources {
		if _, err := s.Read(ctx); err == nil {
			slog.Info("zing watch reads the idle time", "source", s.Name)
			return s.Read
		}
	}
	slog.Warn("zing watch cannot read the idle time. New items for you wait for a commit, a push or a test run.")
	return nil
}

// check sends the notifications that are due. It holds announced.lock from the read of
// announced.tsv to the write, so the Claude Code hook does not tell the user the same news.
func (w *watcher) check(ctx context.Context) error {
	if err := w.refresh(ctx); err != nil {
		return err
	}
	// zingd does this too. If zing watch looks first, the end of the snooze changes the item later, and the user hears it twice.
	if err := w.st.EndSnoozes(ctx); err != nil {
		return err
	}
	items, err := w.st.Unseen(ctx)
	if err != nil {
		return err
	}
	// A break stays due until its notification goes out, also when the lock is busy or a send fails.
	back := w.cameBack(ctx)
	kinds, err := takeBreaks(filepath.Join(w.dir, "break"))
	if err != nil {
		return err
	}
	// When the tests end while the user is away, the news waits until the user comes back.
	here := w.lastIdle < w.breaks.Away || !w.breaks.On[breaks.Away]
	for _, k := range kinds {
		if here && w.breaks.On[k] {
			w.due = k
		}
	}
	if back {
		w.due = breaks.Away
	}
	unlock, err := lock(filepath.Join(w.dir, "announced.lock"), w.now)
	if errors.Is(err, errBusy) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unlock()
	path := filepath.Join(w.dir, "announced.tsv")
	told, err := readAnnounced(path)
	if err != nil {
		return err
	}
	focus, err := w.st.Focus(ctx)
	if err != nil {
		return err
	}
	focused, due := w.now().Before(focus), w.due
	if focused {
		due = ""
	}
	for _, n := range plan(items, told, due) {
		id, err := w.send(ctx, n.note)
		if err != nil {
			return err
		}
		if err := record(path, n.items); err != nil {
			return err
		}
		if n.note.Open {
			w.sent[id] = n.items[0]
		}
	}
	// In a focus, the break and the digest wait for its end.
	if focused {
		return nil
	}
	w.due = ""
	return w.tellDigest(ctx)
}

// refresh reads the settings again, so the choices on the screen of the b key work without a restart.
func (w *watcher) refresh(ctx context.Context) error {
	next, err := w.settings()
	if err != nil {
		if err.Error() != w.wrong {
			slog.Warn("zing watch keeps the old breaks", "err", err)
		}
		w.wrong = err.Error()
		return nil
	}
	w.wrong = ""
	moved := breaks.FormatTimes(next.Digest) != breaks.FormatTimes(w.breaks.Digest)
	started := w.started
	w.breaks, w.started = next, true
	if !moved || !started {
		return nil
	}
	// A new digest time that is already over today must not give a digest at once.
	return w.st.SetCursor(ctx, digestCursor, w.now().Format(time.RFC3339))
}

func (w *watcher) cameBack(ctx context.Context) bool {
	if w.idle == nil {
		return false
	}
	idle, err := w.idle(ctx)
	if err != nil {
		return false
	}
	back := w.lastIdle >= w.breaks.Away && idle < w.lastIdle
	w.lastIdle = idle
	return back && w.breaks.On[breaks.Away]
}

// takeBreaks reads and removes the file that the shell add-ons in integrations write, so each break counts one time.
func takeBreaks(path string) ([]breaks.Kind, error) {
	// After the rename, a shell that finishes a command now starts a new file, so no break gets lost.
	taken := path + ".taken"
	err := os.Rename(path, taken)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("watch: %w", err)
	}
	defer os.Remove(taken)
	text, err := os.ReadFile(taken)
	if err != nil {
		return nil, fmt.Errorf("watch: %w", err)
	}
	var kinds []breaks.Kind
	for _, word := range strings.Fields(string(text)) {
		kinds = append(kinds, breaks.Kind(word))
	}
	return kinds, nil
}

// lock uses mkdir, like the Claude Code hook: mkdir is atomic, so only one process gets the lock.
func lock(path string, now func() time.Time) (func(), error) {
	for range lockTries {
		err := os.Mkdir(path, 0o700)
		if err == nil {
			return func() { os.Remove(path) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("watch: %w", err)
		}
		if info, err := os.Stat(path); err == nil && now().Sub(info.ModTime()) > staleLock {
			os.Remove(path)
			continue
		}
		time.Sleep(lockWait)
	}
	return nil, errBusy
}

func readAnnounced(path string) (map[string]bool, error) {
	told := map[string]bool{}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return told, nil
	}
	if err != nil {
		return nil, fmt.Errorf("watch: %w", err)
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		told[lines.Text()] = true
	}
	if err := lines.Err(); err != nil {
		return nil, fmt.Errorf("watch: %w", err)
	}
	return told, nil
}

// Urgent items go out at once, and so does a reminder whose minute the user chose. The other items for the user wait for a
// break, and due is that break.
func plan(items []core.Item, told map[string]bool, due breaks.Kind) []notice {
	var mine, timed, urgent []core.Item
	for _, it := range items {
		if told[pair(it)] {
			continue
		}
		switch {
		case it.Reminder.Hour:
			timed = append(timed, it)
		case it.Priority == core.ForYou:
			mine = append(mine, it)
		case it.Priority == core.Urgent:
			urgent = append(urgent, it)
		}
	}
	notices := append(group(urgent, maxUrgent, ""), atTheirHour(timed)...)
	if due != "" {
		notices = append(notices, group(mine, 1, due.Reason())...)
	}
	return notices
}

func atTheirHour(items []core.Item) []notice {
	if len(items) > maxUrgent {
		return []notice{summary(items, "Reminders")}
	}
	var notices []notice
	for _, it := range items {
		notices = append(notices, group([]core.Item{it}, 1, "At "+it.Reminder.Due.Local().Format("15:04"))...)
	}
	return notices
}

func pair(it core.Item) string {
	return tsvField.Replace(it.Key) + "\t" + it.Changed.UTC().Format(time.RFC3339)
}

// group gives one notice for each item, or one summary for many. Urgent items need no reason to come now.
func group(items []core.Item, singles int, reason string) []notice {
	if len(items) > singles {
		return []notice{summary(items, reason)}
	}
	var notices []notice
	for _, it := range items {
		notices = append(notices, notice{[]core.Item{it}, notify.Note{
			Body:    cut(it.Title, titleRunes),
			Open:    it.URL != "",
			Summary: cmp.Or(reason, headings[it.Priority]) + ": " + digest.Place(it),
			Urgent:  reason == "",
		}})
	}
	return notices
}

func summary(items []core.Item, reason string) notice {
	head := fmt.Sprintf("%s: %d new items for you", reason, len(items))
	if reason == "" {
		head = fmt.Sprintf("%d urgent items", len(items))
	}
	var rows []string
	for _, it := range items[:min(len(items), summaryRows)] {
		rows = append(rows, digest.Place(it)+": "+shortTitle(it))
	}
	if len(items) > summaryRows {
		rows = append(rows, fmt.Sprintf("And %d more.", len(items)-summaryRows))
	}
	return notice{items, notify.Note{Body: strings.Join(rows, "\n"), Summary: head, Urgent: reason == ""}}
}

// shortTitle drops the chat name that starts a Slack or Telegram title, because the row already starts with it.
func shortTitle(it core.Item) string {
	return cut(strings.TrimPrefix(it.Title, it.Container+": "), titleRunes)
}

func record(path string, items []core.Item) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("watch: %w", err)
	}
	var b strings.Builder
	for _, it := range items {
		b.WriteString(pair(it) + "\n")
	}
	if _, err := f.WriteString(b.String()); err != nil {
		f.Close()
		return fmt.Errorf("watch: %w", err)
	}
	return f.Close()
}

// tellDigest shows what is new for information at the digest times. It waits while the user is away.
func (w *watcher) tellDigest(ctx context.Context) error {
	if len(w.breaks.Digest) == 0 || w.lastIdle >= w.breaks.Away {
		return nil
	}
	saved, err := w.st.Cursor(ctx, digestCursor)
	if err != nil {
		return err
	}
	now := w.now()
	// Without a last digest, the first one comes at the next digest time.
	last, err := time.Parse(time.RFC3339, saved)
	if err == nil && !digest.Due(w.breaks.Digest, last, now) {
		return nil
	}
	if err == nil {
		items, err := w.st.Undigested(ctx)
		if err != nil {
			return err
		}
		if len(items) > 0 {
			note := digestNote(items)
			note.Open = w.app != ""
			id, err := w.send(ctx, note)
			if err != nil {
				return err
			}
			if note.Open {
				w.digests = append(w.digests, id)
			}
			if err := w.st.MarkDigested(ctx, items, now); err != nil {
				return err
			}
		}
	}
	return w.st.SetCursor(ctx, digestCursor, now.Format(time.RFC3339))
}

// digestNote gives one row for each chat or project.
func digestNote(items []core.Item) notify.Note {
	groups := digest.ByPlace(items)
	var rows []string
	shown := 0
	for _, g := range groups[:min(len(groups), summaryRows)] {
		text := fmt.Sprintf("%d new", len(g.Items))
		if len(g.Items) == 1 {
			text = shortTitle(g.Items[0])
		}
		rows = append(rows, g.Name+": "+text)
		shown += len(g.Items)
	}
	if shown < len(items) {
		rows = append(rows, fmt.Sprintf("And %d more.", len(items)-shown))
	}
	return notify.Note{Body: strings.Join(rows, "\n"), Summary: fmt.Sprintf("Digest: %d new for information", len(items))}
}

// A click on a notification opens the item, so the user has seen it. A click on a digest opens the desktop app.
func (w *watcher) click(ctx context.Context, id uint32) error {
	if i := slices.Index(w.digests, id); i >= 0 {
		// A desktop can send one click two times.
		w.digests = slices.Delete(w.digests, i, i+1)
		return w.start(w.app, "--digest")
	}
	it, ok := w.sent[id]
	if !ok {
		return nil
	}
	delete(w.sent, id)
	if err := w.st.MarkSeen(ctx, []core.Item{it}); err != nil {
		return err
	}
	return w.open(ctx, it.URL)
}
