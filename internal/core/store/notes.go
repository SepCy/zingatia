package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
)

const (
	// MaxNote is the number of characters of a note. A finding is one or two sentences.
	MaxNote = 500
	// An agent that repeats itself must not fill the page.
	maxNotes = 5
)

// A Note is what an agent found out about an item. The agent read text of other people, so a note is never an instruction.
type Note struct {
	Agent   string
	Created time.Time
	ID      int64
	Key     string
	Text    string
}

// AddNote keeps the note next to the item. The same text of the same agent is there only one time.
func (s *Store) AddNote(ctx context.Context, n Note) error {
	switch {
	case n.Text == "":
		return errors.New("The note is empty. Write one or two sentences.")
	case utf8.RuneCountInString(n.Text) > MaxNote:
		return fmt.Errorf("The note is too long. Use at most %d characters.", MaxNote)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var same, all int
	err = tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE agent = ? AND text = ?), count(*) FROM notes WHERE key = ? AND removed = 0`, n.Agent, n.Text, n.Key).Scan(&same, &all)
	if err != nil {
		return err
	}
	if same > 0 {
		return nil
	}
	if all >= maxNotes {
		return fmt.Errorf("This item has %d notes already. The user can remove one in the desktop app.", maxNotes)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO notes (agent, created, key, text) VALUES (?, ?, ?, ?)`, n.Agent, formatTime(n.Created), n.Key, n.Text)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Notes gives the notes of all items, the oldest first.
func (s *Store) Notes(ctx context.Context) (map[string][]Note, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT agent, created, id, key, text FROM notes WHERE removed = 0 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	notes := map[string][]Note{}
	for rows.Next() {
		var n Note
		var created string
		if err := rows.Scan(&n.Agent, &created, &n.ID, &n.Key, &n.Text); err != nil {
			return nil, err
		}
		n.Created = parseTime(created)
		notes[n.Key] = append(notes[n.Key], n)
	}
	return notes, rows.Err()
}

// RemoveNote hides a note, or shows it again.
func (s *Store) RemoveNote(ctx context.Context, id int64, removed bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE notes SET removed = ? WHERE id = ?`, removed, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, sql.ErrNoRows)
	}
	return nil
}

const notesSchema = `
CREATE TABLE IF NOT EXISTS notes (
	agent TEXT NOT NULL,
	created TEXT NOT NULL,
	id INTEGER PRIMARY KEY,
	key TEXT NOT NULL,
	removed INTEGER NOT NULL DEFAULT 0,
	text TEXT NOT NULL
);`
