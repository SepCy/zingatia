package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
)

const (
	// MaxContext and MaxReminder are numbers of characters.
	MaxContext  = 2000
	MaxReminder = 200
	// An agent chooses its own name, so a limit for each name does not protect.
	maxAgentReminders = 50
)

// A Reminder is what the user or an agent saves for another day. Agent is empty when the user adds it.
type Reminder struct {
	Agent   string
	At      time.Time
	Context string
	Folder  string
	Hour    bool
	Link    string
	Text    string
}

// AddReminder saves a reminder that stays hidden until its time. It gives false and the old reminder when an open one has
// the same text on the same day.
func (s *Store) AddReminder(ctx context.Context, r Reminder, now time.Time) (core.Item, bool, error) {
	r.Context, r.Text = strings.TrimSpace(clean.Text(r.Context)), clean.Line(r.Text)
	if err := r.check(); err != nil {
		return core.Item{}, false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return core.Item{}, false, err
	}
	defer tx.Rollback()
	open, err := readItems(ctx, tx, openRemindersSQL)
	if err != nil {
		return core.Item{}, false, err
	}
	agents := 0
	for _, it := range open {
		if it.Title == r.Text && sameDay(it.Reminder.Due.In(r.At.Location()), r.At) {
			return it, false, nil
		}
		if it.Author != "" {
			agents++
		}
	}
	if r.Agent != "" && agents >= maxAgentReminders {
		return core.Item{}, false, fmt.Errorf("Your agents have %d open reminders already. Mark one as done first.", maxAgentReminders)
	}
	key, err := insertReminder(ctx, tx, r, now)
	if err != nil {
		return core.Item{}, false, fmt.Errorf("store: add a reminder: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return core.Item{}, false, err
	}
	saved, err := s.Known(ctx, []string{key})
	if err != nil {
		return core.Item{}, false, err
	}
	return saved[0], true, nil
}

// Reminders gives the open reminders that did not come yet, the next one first.
func (s *Store) Reminders(ctx context.Context) ([]core.Item, error) {
	open, err := s.query(ctx, openRemindersSQL)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	next := slices.DeleteFunc(open, func(it core.Item) bool { return !it.Reminder.Due.After(now) })
	slices.SortStableFunc(next, func(a, b core.Item) int { return a.Reminder.Due.Compare(b.Reminder.Due) })
	return next, nil
}

// ShareReminder lets agents read one reminder that is in the list. Each action on it, and each undo, makes it private again.
func (s *Store) ShareReminder(ctx context.Context, key string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE reminders SET shared = 1 WHERE item = ? AND item IN (SELECT key FROM items WHERE `+shownSQL+`)`, key)
	if err != nil {
		return fmt.Errorf("store: share %s: %w", key, err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return fmt.Errorf("The reminder %q is not in the list now.", key)
	}
	return nil
}

func (r Reminder) check() error {
	switch {
	case r.Text == "":
		return errors.New("The reminder has no text. Write what you want to do.")
	case utf8.RuneCountInString(r.Text) > MaxReminder:
		return fmt.Errorf("The text of the reminder is too long. Use at most %d characters.", MaxReminder)
	case utf8.RuneCountInString(r.Context) > MaxContext:
		return fmt.Errorf("The context of the reminder is too long. Use at most %d characters.", MaxContext)
	case r.Folder != "" && !isFolder(r.Folder):
		return fmt.Errorf("Zingatia cannot find the folder %q. Give the full path of a folder.", r.Folder)
	case r.Link != "" && !isWebLink(r.Link):
		return errors.New("Zingatia cannot use this link. A link must start with https:// or http://.")
	}
	return nil
}

// The user reads the path before an agent starts there, so a path with a hidden character is not correct.
func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir() && filepath.IsAbs(path) && clean.Line(path) == path
}

func isWebLink(link string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http") && clean.Line(link) == link
}

func sameDay(a, b time.Time) bool {
	return a.Format(dayLayout) == b.Format(dayLayout)
}

// insertReminder never puts the time of the reminder in the item: a time in the future would hide the news before it.
func insertReminder(ctx context.Context, tx *sql.Tx, r Reminder, now time.Time) (string, error) {
	var number int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) + 1 FROM reminders`).Scan(&number); err != nil {
		return "", err
	}
	it := core.Item{
		Author:   r.Agent,
		Body:     core.Untrusted(r.Context),
		Created:  now,
		Facts:    r.facts(),
		Key:      fmt.Sprintf("%s:%d", core.SourceReminder, number),
		Kind:     core.KindReminder,
		Priority: core.ForYou,
		Source:   core.SourceReminder,
		Title:    r.Text,
		Updated:  now,
		URL:      r.Link,
	}
	if err := save(ctx, tx, it); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO reminders (folder, hour, item) VALUES (?, ?, ?)`, r.Folder, r.Hour, it.Key); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, addedSQL, r.Hour, it.Key); err != nil {
		return "", err
	}
	if r.At.After(now) {
		_, err := tx.ExecContext(ctx, snoozeSQL, formatTime(r.At), it.Key)
		return it.Key, err
	}
	_, err := tx.ExecContext(ctx, arrivalSQL, formatTime(now), it.Key, string(it.Priority))
	return it.Key, err
}

// An agent can choose the name "You", so its name never stands alone.
func (r Reminder) facts() []core.Fact {
	by := "You"
	if r.Agent != "" {
		by = "The agent " + r.Agent
	}
	facts := []core.Fact{{Label: "Added by", Value: core.Untrusted(by)}}
	if r.Folder != "" {
		facts = append(facts, core.Fact{Label: "Folder", Value: core.Untrusted(r.Folder)})
	}
	if r.Link != "" {
		facts = append(facts, core.Fact{Label: "Link", Value: core.Untrusted(r.Link)})
	}
	return facts
}

// setHour keeps if Later gives a day or an hour: the start of the working hours means only the day.
func setHour(ctx context.Context, tx *sql.Tx, key string, until time.Time) error {
	c, err := readChoices(tx.QueryRowContext(ctx, `SELECT value FROM choices`))
	if err != nil {
		return err
	}
	start := time.Date(until.Year(), until.Month(), until.Day(), 0, c.Hours.OrDefault().Start, 0, 0, until.Location())
	_, err = tx.ExecContext(ctx, `UPDATE reminders SET hour = ? WHERE item = ?`, !until.Equal(start), key)
	return err
}

// The state "gone" hides the reminder again after an undo.
const addedSQL = `
INSERT INTO actions (action, key, reminder_hour, snooze_priority, snooze_until, state)
SELECT 'add', key, ?, '', '', 'gone' FROM items WHERE key = ?`

const openRemindersSQL = itemsSQL + `
WHERE state = 'open' AND source = 'reminder'`

const remindersSchema = `
CREATE TABLE IF NOT EXISTS reminders (
	folder TEXT NOT NULL,
	hour INTEGER NOT NULL,
	item TEXT PRIMARY KEY,
	shared INTEGER NOT NULL DEFAULT 0
);`
