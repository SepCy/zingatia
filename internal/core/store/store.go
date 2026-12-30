package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	_ "modernc.org/sqlite"
)

// Fixed width, so the text order is the time order inside SQL.
const timeLayout = "2006-01-02T15:04:05.000Z"

type Action struct {
	Key  string
	Name string
}

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: schema: %w", err)
	}
	return &Store{db: db}, nil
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
	return s.act(ctx, Action{Key: key, Name: "done"}, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE items SET state = 'done' WHERE key = ?`, key); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM snoozes WHERE key = ?`, key)
		return err
	})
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

func (s *Store) List(ctx context.Context) ([]core.Item, error) {
	return s.query(ctx, listSQL)
}

// MarkDigested records that the digest told the user about these items.
func (s *Store) MarkDigested(ctx context.Context, items []core.Item) error {
	return s.mark(ctx, digestedSQL, items)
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
	items, err := openItems(ctx, tx)
	if err != nil {
		return err
	}
	for _, it := range items {
		if p := prioritize(it); p != it.Priority {
			if _, err := tx.ExecContext(ctx, reprioritizeSQL, rank(p) < rank(it.Priority), p, it.Key); err != nil {
				return fmt.Errorf("store: reprioritize %s: %w", it.Key, err)
			}
		}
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
	_, err := s.db.ExecContext(ctx, `INSERT INTO cursors (source, value) VALUES (?, ?)
		ON CONFLICT (source) DO UPDATE SET value = excluded.value`, source, value)
	return err
}

// Snooze hides an item until a time, or until its priority goes up.
func (s *Store) Snooze(ctx context.Context, key string, until time.Time) error {
	return s.act(ctx, Action{Key: key, Name: "snooze"}, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, snoozeSQL, formatTime(until), key)
		return err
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
	var id int64
	var priority, state, until string
	err = tx.QueryRowContext(ctx, lastActionSQL).Scan(&a.Name, &id, &a.Key, &priority, &until, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return a, false, nil
	}
	if err != nil {
		return a, false, err
	}
	if err := restore(ctx, tx, a.Key, state, priority, until); err != nil {
		return a, false, fmt.Errorf("store: undo %s: %w", a.Key, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM actions WHERE id = ?`, id); err != nil {
		return a, false, err
	}
	return a, true, tx.Commit()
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

func (s *Store) query(ctx context.Context, query string) ([]core.Item, error) {
	rows, err := s.db.QueryContext(ctx, query)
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
	for _, it := range items {
		if _, err := tx.ExecContext(ctx, query, it.Key, formatTime(changed(it))); err != nil {
			return fmt.Errorf("store: mark %s: %w", it.Key, err)
		}
	}
	return tx.Commit()
}

// The first run with the seen or the digested table fills it with every item, so the user does not get all the old items as new.
func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	hasDigested, err := hasTable(tx, "digested")
	if err != nil {
		return err
	}
	hasSeen, err := hasTable(tx, "seen")
	if err != nil {
		return err
	}
	if _, err := tx.Exec(schema); err != nil {
		return err
	}
	if err := addChanged(tx); err != nil {
		return err
	}
	if err := addFacts(tx); err != nil {
		return err
	}
	if !hasDigested {
		if _, err := tx.Exec(`INSERT INTO digested (key, changed) SELECT key, changed FROM items`); err != nil {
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

func addFacts(tx *sql.Tx) error {
	done, err := hasColumn(tx, "items", "facts")
	if err != nil || done {
		return err
	}
	_, err = tx.Exec(`ALTER TABLE items ADD COLUMN facts TEXT NOT NULL DEFAULT '[]'`)
	return err
}

func hasColumn(tx *sql.Tx, table, column string) (bool, error) {
	var has bool
	err := tx.QueryRow(`SELECT count(*) > 0 FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&has)
	return has, err
}

// act saves the state of the item in the action log and then makes the change.
func (s *Store) act(ctx context.Context, a Action, change func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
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
	return tx.Commit()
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

func restore(ctx context.Context, tx *sql.Tx, key, state, priority, until string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE items SET state = ? WHERE key = ?`, state, key); err != nil {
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
		if err != nil {
			return fmt.Errorf("store: upsert %s: %w", it.Key, err)
		}
	}
	return nil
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

func openItems(ctx context.Context, tx *sql.Tx) ([]core.Item, error) {
	rows, err := tx.QueryContext(ctx, openSQL)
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
	var changed, created, facts, signals, updated string
	err := rows.Scan(&it.Author, &it.Body, &changed, &it.Container, &created, &facts, &it.Key, &it.Kind,
		&it.Priority, &signals, &it.Source, &it.Title, &updated, &it.URL)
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
	return it, nil
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(timeLayout, s)
	return t
}

func formatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

// Snoozed items too: a snooze keeps the priority of the item up to date.
const openSQL = `
SELECT author, body, changed, container, created, facts, key, kind, priority, signals, source, title, updated, url
FROM items
WHERE state = 'open'`

const listSQL = `
SELECT author, body, changed, container, created, facts, key, kind, priority, signals, source, title, updated, url
FROM items
WHERE ` + shownSQL + `
ORDER BY CASE priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END, updated DESC`

// A snooze ends at its time. It does not hide an item whose priority is now higher (a lower rank).
const shownSQL = `state = 'open' AND NOT EXISTS (
	SELECT 1 FROM snoozes
	WHERE snoozes.key = items.key
	AND snoozes.until > strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
	AND CASE items.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
		>= CASE snoozes.priority WHEN 'urgent' THEN 0 WHEN 'for_you' THEN 1 ELSE 2 END
)`

const unseenSQL = `
SELECT author, body, changed, container, created, facts, key, kind, priority, signals, source, title, updated, url
FROM items
WHERE priority IN ('for_you', 'urgent') AND ` + shownSQL + ` AND NOT EXISTS (
	SELECT 1 FROM seen WHERE seen.key = items.key AND seen.changed >= items.changed
)
ORDER BY changed DESC, key`

const undigestedSQL = `
SELECT author, body, changed, container, created, facts, key, kind, priority, signals, source, title, updated, url
FROM items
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

const findSQL = `
SELECT author, body, changed, container, created, facts, key, kind, priority, signals, source, title, updated, url
FROM items
WHERE instr(key, ?) > 0 AND (NOT ? OR state = 'open')
ORDER BY key`

const snoozeSQL = `
INSERT OR REPLACE INTO snoozes (key, priority, until)
SELECT key, priority, ? FROM items WHERE key = ?`

const logSQL = `
INSERT INTO actions (action, key, snooze_priority, snooze_until, state)
SELECT ?, items.key, coalesce(snoozes.priority, ''), coalesce(snoozes.until, ''), items.state
FROM items LEFT JOIN snoozes ON snoozes.key = items.key
WHERE items.key = ?`

const lastActionSQL = `
SELECT action, id, key, snooze_priority, snooze_until, state
FROM actions
ORDER BY id DESC
LIMIT 1`

const closeSQL = `
UPDATE items SET state = 'gone'
WHERE source = ? AND state = 'open' AND key NOT IN (SELECT value FROM json_each(?))`

// A gone item opens again. A done item opens again only when its priority changes.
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
	state = CASE WHEN items.state = 'gone' OR excluded.priority != items.priority THEN 'open' ELSE items.state END,
	title = excluded.title,
	updated = excluded.updated,
	url = excluded.url`

const schema = `
CREATE TABLE IF NOT EXISTS actions (
	action TEXT NOT NULL,
	id INTEGER PRIMARY KEY,
	key TEXT NOT NULL,
	snooze_priority TEXT NOT NULL,
	snooze_until TEXT NOT NULL,
	state TEXT NOT NULL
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
