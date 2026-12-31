package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/rules"
	_ "modernc.org/sqlite"
)

// Fixed width, so the text order is the time order inside SQL.
const timeLayout = "2006-01-02T15:04:05.000Z"

type Action struct {
	Key  string
	Name string
}

// An Arrival is one time that an item came in or had news.
type Arrival struct {
	Changed  time.Time
	Key      string
	Priority core.Priority
}

type Store struct {
	db          *sql.DB
	versionConn *sql.Conn
	versionMu   sync.Mutex
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	if err := copyOld(db, path); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: copy the database before the update: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Arrivals gives the items that came in or had news since this time, also when they are done now. The oldest come first.
func (s *Store) Arrivals(ctx context.Context, since time.Time) ([]Arrival, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT changed, key, priority FROM arrivals WHERE changed >= ? ORDER BY changed, key`, formatTime(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var arrivals []Arrival
	for rows.Next() {
		var a Arrival
		var changed string
		if err := rows.Scan(&changed, &a.Key, &a.Priority); err != nil {
			return nil, err
		}
		a.Changed = parseTime(changed)
		arrivals = append(arrivals, a)
	}
	return arrivals, rows.Err()
}

// Choices gives what the user decided in the desktop app.
func (s *Store) Choices(ctx context.Context) (choices.Choices, error) {
	return readChoices(s.db.QueryRowContext(ctx, `SELECT value FROM choices`))
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Count(ctx context.Context) (map[core.Priority]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT priority, count(*) FROM items WHERE `+shownSQL+` GROUP BY priority`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[core.Priority]int{}
	for rows.Next() {
		var p core.Priority
		var n int
		if err := rows.Scan(&p, &n); err != nil {
			return nil, err
		}
		counts[p] = n
	}
	return counts, rows.Err()
}

func (s *Store) Cursor(ctx context.Context, source string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM cursors WHERE source = ?`, source).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

func (s *Store) Done(ctx context.Context, key string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := markDone(ctx, tx, key); err != nil {
		return err
	}
	return tx.Commit()
}

// EditChoices saves a change and applies the rules to the saved items in the same step. A new rule is not news: an item
// does not get a new time. Done items change too, because the next poll opens a done item when its priority is different.
func (s *Store) EditChoices(ctx context.Context, base rules.Set, edit func(*choices.Choices) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c, err := readChoices(tx.QueryRowContext(ctx, `SELECT value FROM choices`))
	if err != nil {
		return err
	}
	if err := edit(&c); err != nil {
		return err
	}
	value, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, choicesSQL, string(value)); err != nil {
		return fmt.Errorf("store: choices: %w", err)
	}
	if err := applyRules(ctx, tx, c.Rules(base)); err != nil {
		return err
	}
	return tx.Commit()
}

// EditChoicesForAgent saves a change of an agent, which must keep all rules as they are. So it does not look at the priorities
// again. The choices before the last change of the user get the same change, so the Undo of the user reverses only their own.
func (s *Store) EditChoicesForAgent(ctx context.Context, edit func(*choices.Choices) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c, err := readChoices(tx.QueryRowContext(ctx, `SELECT value FROM choices`))
	if err != nil {
		return err
	}
	before, err := readChoices(tx.QueryRowContext(ctx, `SELECT before FROM choices`))
	if err != nil {
		return err
	}
	// A new project gets the same number in both.
	before.LastID = c.LastID
	old, err := json.Marshal(before)
	if err != nil {
		return err
	}
	// The change can be impossible there, for example when the user made the project after that.
	if data, err := editKeepingRules(before, edit); err == nil {
		old = data
	}
	value, err := editKeepingRules(c, edit)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO choices (before, id, value) VALUES (?, 1, ?)`, string(old), string(value)); err != nil {
		return fmt.Errorf("store: choices: %w", err)
	}
	return tx.Commit()
}

// EndSnoozes makes the items new whose snooze is over. An item that came back early, because it became more important,
// gave its news then, so its snooze only goes away.
func (s *Store) EndSnoozes(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := formatTime(time.Now())
	for _, query := range []string{endedSQL, reminderArrivalSQL, `DELETE FROM snoozes WHERE until <= ?`} {
		if _, err := tx.ExecContext(ctx, query, now); err != nil {
			return fmt.Errorf("store: end the snoozes: %w", err)
		}
	}
	return tx.Commit()
}

// Find returns the item with this key, or the only item whose key contains the query.
func (s *Store) Find(ctx context.Context, query string) (core.Item, error) {
	items, err := s.matches(ctx, query, false)
	if err != nil {
		return core.Item{}, err
	}
	if len(items) > 1 {
		// A done or gone item must not make a short query ambiguous.
		open, err := s.matches(ctx, query, true)
		if err != nil {
			return core.Item{}, err
		}
		if len(open) == 1 {
			return open[0], nil
		}
	}
	var keys strings.Builder
	for _, it := range items {
		if it.Key == query {
			return it, nil
		}
		fmt.Fprintf(&keys, "- %s\n", it.Key)
	}
	switch len(items) {
	case 0:
		return core.Item{}, fmt.Errorf("zing has no item with the key %q.", query)
	case 1:
		return items[0], nil
	default:
		return core.Item{}, fmt.Errorf("%q matches more than one item:\n%sUse a longer part of the key.", query, keys.String())
	}
}

// Focus gives the time until which only urgent items may interrupt the user. It is zero without a focus.
func (s *Store) Focus(ctx context.Context) (time.Time, error) {
	saved, err := s.Cursor(ctx, focusCursor)
	if err != nil {
		return time.Time{}, err
	}
	until, err := time.Parse(time.RFC3339, saved)
	if err != nil {
		return time.Time{}, nil
	}
	return until, nil
}

// Known gives the items with these keys in any state, also the ones that are done or gone.
func (s *Store) Known(ctx context.Context, keys []string) ([]core.Item, error) {
	list, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	return s.query(ctx, knownSQL, string(list))
}

func (s *Store) List(ctx context.Context) ([]core.Item, error) {
	return s.query(ctx, listSQL)
}

// MarkDigested records that the digest told the user about these items, and keeps their keys as the last digest.
func (s *Store) MarkDigested(ctx context.Context, items []core.Item, at time.Time) error {
	last := lastDigest{At: at}
	for _, it := range items {
		last.Keys = append(last.Keys, it.Key)
	}
	value, err := json.Marshal(last)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := markItems(ctx, tx, digestedSQL, items); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, setCursorSQL, lastDigestCursor, string(value)); err != nil {
		return err
	}
	return tx.Commit()
}

// MarkSeen keeps the Changed time that the user saw, not the current time: a change that the next poll brings is still new.
func (s *Store) MarkSeen(ctx context.Context, items []core.Item) error {
	return s.mark(ctx, seenSQL, items)
}

// Reprioritize applies the rules again to every open item, also to the items that the last poll did not return.
func (s *Store) Reprioritize(ctx context.Context, prioritize func(core.Item) core.Priority) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	items, err := readItems(ctx, tx, openSQL)
	if err != nil {
		return err
	}
	for _, it := range items {
		if p := prioritize(it); p != it.Priority {
			higher := rank(p) < rank(it.Priority)
			if _, err := tx.ExecContext(ctx, reprioritizeSQL, higher, p, it.Key); err != nil {
				return fmt.Errorf("store: reprioritize %s: %w", it.Key, err)
			}
			if !higher {
				continue
			}
			if _, err := tx.ExecContext(ctx, higherSQL, formatTime(it.Changed), it.Key); err != nil {
				return fmt.Errorf("store: arrival %s: %w", it.Key, err)
			}
		}
	}
	return tx.Commit()
}

// Reopen reverses Done for one item, also when the user did other things after it. Another state stays as it is.
func (s *Store) Reopen(ctx context.Context, key string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := reopen(ctx, tx, key); err != nil {
		return err
	}
	return tx.Commit()
}

// Replace saves the complete current set of a source and closes its other open items as gone.
func (s *Store) Replace(ctx context.Context, source string, items []core.Item) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := upsert(ctx, tx, items); err != nil {
		return err
	}
	if err := closeMissing(ctx, tx, source, items); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetCursor(ctx context.Context, source, value string) error {
	_, err := s.db.ExecContext(ctx, setCursorSQL, source, value)
	return err
}

// SetFocus starts a focus. A zero time stops it.
func (s *Store) SetFocus(ctx context.Context, until time.Time) error {
	if until.IsZero() {
		return s.SetCursor(ctx, focusCursor, "")
	}
	return s.SetCursor(ctx, focusCursor, until.Format(time.RFC3339))
}

// Snooze hides an item until a time, or until its priority goes up.
func (s *Store) Snooze(ctx context.Context, key string, until time.Time) error {
	return s.act(ctx, Action{Key: key, Name: "snooze"}, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, snoozeSQL, formatTime(until), key); err != nil {
			return err
		}
		return setHour(ctx, tx, key, until)
	})
}

// Undigested returns the items for information that are new since the last digest and that the user did not see. The newest come first.
func (s *Store) Undigested(ctx context.Context) ([]core.Item, error) {
	return s.query(ctx, undigestedSQL)
}

// Undo reverses the last action. It returns false when the action log is empty.
func (s *Store) Undo(ctx context.Context) (Action, bool, error) {
	var a Action
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return a, false, err
	}
	defer tx.Rollback()
	var hour bool
	var id int64
	var priority, state, until string
	err = tx.QueryRowContext(ctx, lastActionSQL).Scan(&a.Name, &id, &a.Key, &hour, &priority, &until, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return a, false, nil
	}
	if err != nil {
		return a, false, err
	}
	if err := restore(ctx, tx, a.Key, state, priority, until, hour); err != nil {
		return a, false, fmt.Errorf("store: undo %s: %w", a.Key, err)
	}
	if a.Name == "done" {
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET by_item = 0, done = '' WHERE item = ? AND by_item`, a.Key); err != nil {
			return a, false, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM actions WHERE id = ?`, id); err != nil {
		return a, false, err
	}
	return a, true, tx.Commit()
}

// UndoChoices goes back to the choices before the last change. A second call brings the change back.
func (s *Store) UndoChoices(ctx context.Context, base rules.Set) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE choices SET before = value, value = before`); err != nil {
		return err
	}
	c, err := readChoices(tx.QueryRowContext(ctx, `SELECT value FROM choices`))
	if err != nil {
		return err
	}
	if err := applyRules(ctx, tx, c.Rules(base)); err != nil {
		return err
	}
	return tx.Commit()
}

// Unseen returns the new items: urgent or for you, shown, and changed after the user last saw them. The newest come first.
func (s *Store) Unseen(ctx context.Context) ([]core.Item, error) {
	return s.query(ctx, unseenSQL)
}

func (s *Store) Upsert(ctx context.Context, items []core.Item) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := upsert(ctx, tx, items); err != nil {
		return err
	}
	return tx.Commit()
}

// Version changes when a program writes to the database, this one too. SQLite counts the writes of all other
// connections, so one connection only reads the number.
func (s *Store) Version(ctx context.Context) (int64, error) {
	s.versionMu.Lock()
	defer s.versionMu.Unlock()
	if s.versionConn == nil {
		conn, err := s.db.Conn(ctx)
		if err != nil {
			return 0, err
		}
		s.versionConn = conn
	}
	var version int64
	err := s.versionConn.QueryRowContext(ctx, `PRAGMA data_version`).Scan(&version)
	return version, err
}

func (s *Store) query(ctx context.Context, query string, args ...any) ([]core.Item, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []core.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (s *Store) mark(ctx context.Context, query string, items []core.Item) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := markItems(ctx, tx, query, items); err != nil {
		return err
	}
	return tx.Commit()
}

func markItems(ctx context.Context, tx *sql.Tx, query string, items []core.Item) error {
	for _, it := range items {
		if _, err := tx.ExecContext(ctx, query, it.Key, formatTime(changed(it))); err != nil {
			return fmt.Errorf("store: mark %s: %w", it.Key, err)
		}
	}
	return nil
}

// The first run with the seen or the digested table fills it with every item, so the user does not get all the old items as new.
func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := setVersion(tx); err != nil {
		return err
	}
	hasDigested, err := hasTable(tx, "digested")
	if err != nil {
		return err
	}
	hasReminders, err := hasTable(tx, "reminders")
	if err != nil {
		return err
	}
	hasSeen, err := hasTable(tx, "seen")
	if err != nil {
		return err
	}
	if _, err := tx.Exec(schema + planSchema + notesSchema + remindersSchema); err != nil {
		return err
	}
	if err := addChanged(tx); err != nil {
		return err
	}
	if err := addColumn(tx, "items", "facts", "TEXT NOT NULL DEFAULT '[]'"); err != nil {
		return err
	}
	// Before the import of calendar files, a task had no uid. Before the labels, it had no project.
	if err := addColumn(tx, "tasks", "uid", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := addColumn(tx, "tasks", "project", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := addReminderHour(tx); err != nil {
		return err
	}
	if !hasDigested {
		if _, err := tx.Exec(`INSERT INTO digested (key, changed) SELECT key, changed FROM items`); err != nil {
			return err
		}
	}
	// Before the reminders, no program removed a snooze that was over. The end of an old one is not news now.
	if !hasReminders {
		if _, err := tx.Exec(`DELETE FROM snoozes WHERE until <= ?`, formatTime(time.Now())); err != nil {
			return err
		}
	}
	if !hasSeen {
		if _, err := tx.Exec(`INSERT INTO seen (key, changed) SELECT key, changed FROM items`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func hasTable(tx *sql.Tx, name string) (bool, error) {
	var has bool
	err := tx.QueryRow(`SELECT count(*) > 0 FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&has)
	return has, err
}

// Before the changed column, every update was news. So changed starts as updated, and the seen
// times keep their value: an update that the user saw is not news after the migration.
func addChanged(tx *sql.Tx) error {
	itemsDone, err := hasColumn(tx, "items", "changed")
	if err != nil {
		return err
	}
	if !itemsDone {
		if _, err := tx.Exec(`ALTER TABLE items ADD COLUMN changed TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE items SET changed = updated`); err != nil {
			return err
		}
	}
	seenDone, err := hasColumn(tx, "seen", "changed")
	if err != nil || seenDone {
		return err
	}
	_, err = tx.Exec(`ALTER TABLE seen RENAME COLUMN updated TO changed`)
	return err
}

// addColumn takes only names from this file: SQL has no placeholder for the name of a table or a column.
func addColumn(tx *sql.Tx, table, column, kind string) error {
	done, err := hasColumn(tx, table, column)
	if err != nil || done {
		return err
	}
	_, err = tx.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + kind)
	return err
}

// Before the reminders, an action had no hour to restore.
func addReminderHour(tx *sql.Tx) error {
	done, err := hasColumn(tx, "actions", "reminder_hour")
	if err != nil || done {
		return err
	}
	_, err = tx.Exec(`ALTER TABLE actions ADD COLUMN reminder_hour INTEGER NOT NULL DEFAULT 0`)
	return err
}

func hasColumn(tx *sql.Tx, table, column string) (bool, error) {
	var has bool
	err := tx.QueryRow(`SELECT count(*) > 0 FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&has)
	return has, err
}

func applyRules(ctx context.Context, tx *sql.Tx, set rules.Set) error {
	items, err := readItems(ctx, tx, savedSQL)
	if err != nil {
		return err
	}
	for _, it := range items {
		if p := set.Prioritize(it); p != it.Priority {
			if _, err := tx.ExecContext(ctx, `UPDATE items SET priority = ? WHERE key = ?`, p, it.Key); err != nil {
				return fmt.Errorf("store: apply the rules to %s: %w", it.Key, err)
			}
		}
	}
	return nil
}

// editKeepingRules gives the choices as JSON after a change. A change of the rules is an error.
func editKeepingRules(c choices.Choices, edit func(*choices.Choices) error) ([]byte, error) {
	was := c.Rules(rules.Set{})
	if err := edit(&c); err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(was, c.Rules(rules.Set{})) {
		return nil, errors.New("Only the user can change a rule.")
	}
	return json.Marshal(c)
}

func readChoices(row *sql.Row) (choices.Choices, error) {
	var c choices.Choices
	var value string
	err := row.Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal([]byte(value), &c); err != nil {
		return c, fmt.Errorf("store: choices: %w", err)
	}
	return c, nil
}

// act saves the state of the item in the action log and then makes the change.
func (s *Store) act(ctx context.Context, a Action, change func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := logged(ctx, tx, a, change); err != nil {
		return err
	}
	return tx.Commit()
}

func markDone(ctx context.Context, tx *sql.Tx, key string) error {
	return logged(ctx, tx, Action{Key: key, Name: "done"}, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE items SET state = 'done' WHERE key = ?`, key); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM snoozes WHERE key = ?`, key); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE tasks SET by_item = (done = ''), done = CASE done WHEN '' THEN ? ELSE done END WHERE item = ?`, formatWall(time.Now()), key)
		return err
	})
}

func logged(ctx context.Context, tx *sql.Tx, a Action, change func(*sql.Tx) error) error {
	var state string
	if err := tx.QueryRowContext(ctx, `SELECT state FROM items WHERE key = ?`, a.Key).Scan(&state); err != nil {
		return fmt.Errorf("store: %s %s: %w", a.Name, a.Key, err)
	}
	// A second done changes nothing, so undo must not stop at it.
	if a.Name == "done" && state == "done" {
		return nil
	}
	if _, err := tx.ExecContext(ctx, logSQL, a.Name, a.Key); err != nil {
		return fmt.Errorf("store: %s %s: %w", a.Name, a.Key, err)
	}
	if err := change(tx); err != nil {
		return fmt.Errorf("store: %s %s: %w", a.Name, a.Key, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE reminders SET shared = 0 WHERE item = ?`, a.Key); err != nil {
		return fmt.Errorf("store: %s %s: %w", a.Name, a.Key, err)
	}
	return nil
}

func (s *Store) matches(ctx context.Context, query string, openOnly bool) ([]core.Item, error) {
	// Every key contains the empty text.
	if query == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, findSQL, query, openOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []core.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func reopen(ctx context.Context, tx *sql.Tx, key string) error {
	var now string
	err := tx.QueryRowContext(ctx, `SELECT state FROM items WHERE key = ?`, key).Scan(&now)
	if errors.Is(err, sql.ErrNoRows) || err == nil && now != "done" {
		return nil
	}
	if err != nil {
		return err
	}
	var hour bool
	var id int64
	state, priority, until := "open", "", ""
	err = tx.QueryRowContext(ctx, `SELECT id, reminder_hour, snooze_priority, snooze_until, state FROM actions WHERE action = 'done' AND key = ? ORDER BY id DESC LIMIT 1`, key).
		Scan(&id, &hour, &priority, &until, &state)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := restore(ctx, tx, key, state, priority, until, hour); err != nil {
		return fmt.Errorf("store: reopen %s: %w", key, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET by_item = 0, done = '' WHERE item = ? AND by_item`, key); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM actions WHERE id = ?`, id)
	return err
}

func restore(ctx context.Context, tx *sql.Tx, key, state, priority, until string, hour bool) error {
	if _, err := tx.ExecContext(ctx, `UPDATE items SET state = ? WHERE key = ?`, state, key); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE reminders SET hour = ?, shared = 0 WHERE item = ?`, hour, key); err != nil {
		return err
	}
	if until == "" {
		_, err := tx.ExecContext(ctx, `DELETE FROM snoozes WHERE key = ?`, key)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO snoozes (key, priority, until) VALUES (?, ?, ?)`, key, priority, until)
	return err
}

func upsert(ctx context.Context, tx *sql.Tx, items []core.Item) error {
	for _, it := range items {
		var before core.Priority
		err := tx.QueryRowContext(ctx, `SELECT priority FROM items WHERE key = ?`, it.Key).Scan(&before)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: upsert %s: %w", it.Key, err)
		}
		if err := save(ctx, tx, it); err != nil {
			return fmt.Errorf("store: upsert %s: %w", it.Key, err)
		}
		if _, err := tx.ExecContext(ctx, arrivalSQL, formatTime(changed(it)), it.Key, string(it.Priority)); err != nil {
			return fmt.Errorf("store: arrival %s: %w", it.Key, err)
		}
		// Only a change of the priority is an arrival: the end of a snooze also moves the time of the item.
		if before == "" || rank(it.Priority) >= rank(before) {
			continue
		}
		if _, err := tx.ExecContext(ctx, higherSQL, formatTime(changed(it)), it.Key); err != nil {
			return fmt.Errorf("store: arrival %s: %w", it.Key, err)
		}
	}
	return nil
}

func save(ctx context.Context, tx *sql.Tx, it core.Item) error {
	facts, err := json.Marshal(it.Facts)
	if err != nil {
		return err
	}
	signals, err := json.Marshal(it.Signals)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, upsertSQL,
		it.Author, string(it.Body), formatTime(changed(it)), it.Container, formatTime(it.Created), string(facts), it.Key, string(it.Kind),
		string(it.Priority), string(signals), it.Source, it.Title, formatTime(it.Updated), it.URL)
	return err
}

func changed(it core.Item) time.Time {
	if it.Changed.IsZero() {
		return it.Updated
	}
	return it.Changed
}

func closeMissing(ctx context.Context, tx *sql.Tx, source string, items []core.Item) error {
	// Not a nil slice: that becomes JSON null, and then NOT IN matches no row.
	keys := make([]string, 0, len(items))
	for _, it := range items {
		keys = append(keys, it.Key)
	}
	list, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, closeSQL, source, string(list)); err != nil {
		return fmt.Errorf("store: close %s: %w", source, err)
	}
	return nil
}

func readItems(ctx context.Context, tx *sql.Tx, query string) ([]core.Item, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []core.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// rank gives the display position of a priority: 0 is the most important. It matches the CASE in the SQL.
func rank(p core.Priority) int {
	switch p {
	case core.ForYou:
		return 1
	case core.Urgent:
		return 0
	default:
		return 2
	}
}

func scanItem(rows *sql.Rows) (core.Item, error) {
	var it core.Item
	var changed, created, due, facts, signals, updated string
	var r core.Reminder
	err := rows.Scan(&it.Author, &it.Body, &changed, &it.Container, &created, &facts, &it.Key, &it.Kind,
		&it.Priority, &signals, &it.Source, &it.Title, &updated, &it.URL, &due, &r.Folder, &r.Hour, &r.Shared)
	if err != nil {
		return it, err
	}
	if err := json.Unmarshal([]byte(facts), &it.Facts); err != nil {
		return it, err
	}
	// An item without facts reads back as nil, also from a row that the migration filled with [].
	if len(it.Facts) == 0 {
		it.Facts = nil
	}
	if err := json.Unmarshal([]byte(signals), &it.Signals); err != nil {
		return it, err
	}
	it.Changed = parseTime(changed)
	it.Created = parseTime(created)
	it.Updated = parseTime(updated)
	if it.Source == core.SourceReminder {
		r.Due = parseTime(due)
		it.Reminder = r
	}
	return it, nil
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(timeLayout, s)
	return t
}

func formatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

const itemsSQL = `
SELECT author, body, changed, container, created, facts, key, kind, priority, signals, source, title, updated, url,
	coalesce((SELECT until FROM snoozes WHERE snoozes.key = items.key), updated),
	coalesce(folder, ''), coalesce(hour, 0), coalesce(shared, 0)
FROM items LEFT JOIN reminders ON reminders.item = items.key`

// Snoozed items too: a snooze keeps the priority of the item up to date.
const openSQL = itemsSQL + `
WHERE state = 'open'`

const savedSQL = itemsSQL + `
WHERE state IN ('done', 'open')`

const knownSQL = itemsSQL + `
WHERE key IN (SELECT value FROM json_each(?))`

const listSQL = itemsSQL + `
WHERE ` + shownSQL + `
ORDER BY CASE priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END, updated DESC`

// The items of a tool that is off stay in the store, but no program shows them.
// A snooze ends at its time. It does not hide an item whose priority is now higher (a lower rank).
const shownSQL = `state = 'open'
AND source NOT IN (SELECT value FROM json_each((SELECT value FROM choices), '$.off'))
AND NOT EXISTS (
	SELECT 1 FROM snoozes
	WHERE snoozes.key = items.key
	AND snoozes.until > strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
	AND CASE items.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
		>= CASE snoozes.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
)`

const unseenSQL = itemsSQL + `
WHERE priority IN ('for_you', 'urgent') AND ` + shownSQL + ` AND NOT EXISTS (
	SELECT 1 FROM seen WHERE seen.key = items.key AND seen.changed >= items.changed
)
ORDER BY changed DESC, key`

const undigestedSQL = itemsSQL + `
WHERE priority = 'fyi' AND ` + shownSQL + ` AND NOT EXISTS (
	SELECT 1 FROM seen WHERE seen.key = items.key AND seen.changed >= items.changed
) AND NOT EXISTS (
	SELECT 1 FROM digested WHERE digested.key = items.key AND digested.changed >= items.changed
)
ORDER BY changed DESC, key`

const digestedSQL = `
INSERT INTO digested (key, changed) VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET changed = max(digested.changed, excluded.changed)`

const seenSQL = `
INSERT INTO seen (key, changed) VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET changed = max(seen.changed, excluded.changed)`

// A priority that goes up is news, also when no new event came: the time of the change is now.
const reprioritizeSQL = `
UPDATE items SET
	changed = CASE WHEN ? THEN max(changed, ` + nowSQL + `) ELSE changed END,
	priority = ?
WHERE key = ?`

const nowSQL = `strftime('%Y-%m-%dT%H:%M:%fZ', 'now')`

const findSQL = itemsSQL + `
WHERE instr(key, ?) > 0 AND (NOT ? OR state = 'open')
ORDER BY key`

const snoozeSQL = `
INSERT OR REPLACE INTO snoozes (key, priority, until)
SELECT key, priority, ? FROM items WHERE key = ?`

// Only a reminder starts to wait at the end of its snooze. The time of each other item is the time of its last event.
const endedSQL = `
UPDATE items SET
	changed = max(items.changed, ended.until),
	updated = CASE items.source WHEN 'reminder' THEN max(items.updated, ended.until) ELSE items.updated END
FROM (SELECT key AS item, priority AS was, until FROM snoozes WHERE until <= ?) AS ended
WHERE items.key = ended.item
AND CASE items.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
	>= CASE ended.was WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END`

// A message arrived before the user hid it, but a reminder arrives on its day.
const reminderArrivalSQL = `
INSERT INTO arrivals (changed, key, priority)
SELECT items.changed, items.key, items.priority
FROM items JOIN snoozes ON snoozes.key = items.key
WHERE snoozes.until <= ? AND items.source = 'reminder' AND items.state = 'open'
ON CONFLICT DO NOTHING`

const logSQL = `
INSERT INTO actions (action, key, reminder_hour, snooze_priority, snooze_until, state)
SELECT ?, items.key, coalesce(reminders.hour, 0), coalesce(snoozes.priority, ''), coalesce(snoozes.until, ''), items.state
FROM items LEFT JOIN reminders ON reminders.item = items.key LEFT JOIN snoozes ON snoozes.key = items.key
WHERE items.key = ?`

const lastActionSQL = `
SELECT action, id, key, reminder_hour, snooze_priority, snooze_until, state
FROM actions
ORDER BY id DESC
LIMIT 1`

const closeSQL = `
UPDATE items SET state = 'gone'
WHERE source = ? AND state = 'open' AND key NOT IN (SELECT value FROM json_each(?))`

// A gone item opens again. A done item opens again only when it becomes more important: an item that gets old, or a rule
// that makes it less important, must not bring back finished work.
// Changed never goes back, so a priority that went up stays news until the user sees it.
const upsertSQL = `
INSERT INTO items (author, body, changed, container, created, facts, key, kind, priority, signals, source, state, title, updated, url)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'open', ?, ?, ?)
ON CONFLICT (key) DO UPDATE SET
	author = excluded.author,
	body = excluded.body,
	changed = CASE
		WHEN CASE excluded.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
			< CASE items.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
		THEN max(items.changed, excluded.changed, ` + nowSQL + `)
		ELSE max(items.changed, excluded.changed)
	END,
	container = excluded.container,
	facts = excluded.facts,
	kind = excluded.kind,
	priority = excluded.priority,
	signals = excluded.signals,
	state = CASE
		WHEN items.state = 'gone' THEN 'open'
		WHEN CASE excluded.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
			< CASE items.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
		THEN 'open'
		ELSE items.state
	END,
	title = excluded.title,
	updated = excluded.updated,
	url = excluded.url`

// A poll without news finds the same time again, so it adds nothing.
const arrivalSQL = `INSERT INTO arrivals (changed, key, priority) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`

// An item that became more important than its arrival at the given time arrives again, at the time of that change.
const higherSQL = `
INSERT INTO arrivals (changed, key, priority)
SELECT items.changed, items.key, items.priority
FROM items LEFT JOIN arrivals AS old ON old.key = items.key AND old.changed = ?
WHERE items.key = ? AND CASE items.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
	< CASE old.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
ON CONFLICT DO NOTHING`

const choicesSQL = `
INSERT INTO choices (before, id, value) VALUES ('{}', 1, ?)
ON CONFLICT (id) DO UPDATE SET before = choices.value, value = excluded.value`

const setCursorSQL = `
INSERT INTO cursors (source, value) VALUES (?, ?)
ON CONFLICT (source) DO UPDATE SET value = excluded.value`

// focusCursor keeps the end of the focus in the cursors table, next to the time of the last digest.
const focusCursor = "focus"

// The last digest and the time of the digest that the user opened are cursors too, so an older version can still read the database.
const (
	lastDigestCursor   = "last-digest"
	openedDigestCursor = "opened-digest"
)

const schema = `
CREATE TABLE IF NOT EXISTS actions (
	action TEXT NOT NULL,
	id INTEGER PRIMARY KEY,
	key TEXT NOT NULL,
	reminder_hour INTEGER NOT NULL DEFAULT 0,
	snooze_priority TEXT NOT NULL,
	snooze_until TEXT NOT NULL,
	state TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS arrivals (
	changed TEXT NOT NULL,
	key TEXT NOT NULL,
	priority TEXT NOT NULL,
	PRIMARY KEY (key, changed)
);
CREATE TABLE IF NOT EXISTS choices (
	before TEXT NOT NULL,
	id INTEGER PRIMARY KEY CHECK (id = 1),
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cursors (
	source TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS digested (
	key TEXT PRIMARY KEY,
	changed TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS items (
	author TEXT NOT NULL,
	body TEXT NOT NULL,
	changed TEXT NOT NULL,
	container TEXT NOT NULL,
	created TEXT NOT NULL,
	facts TEXT NOT NULL DEFAULT '[]',
	key TEXT PRIMARY KEY,
	kind TEXT NOT NULL,
	priority TEXT NOT NULL,
	signals TEXT NOT NULL,
	source TEXT NOT NULL,
	state TEXT NOT NULL,
	title TEXT NOT NULL,
	updated TEXT NOT NULL,
	url TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS seen (
	changed TEXT NOT NULL,
	key TEXT PRIMARY KEY
);
CREATE TABLE IF NOT EXISTS snoozes (
	key TEXT PRIMARY KEY,
	priority TEXT NOT NULL,
	until TEXT NOT NULL
);`
