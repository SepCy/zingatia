package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/plan"
)

const (
	dayLayout = "2006-01-02"
	// The plan has clock times without a time zone.
	wallLayout = "2006-01-02T15:04"
)

// mondayCursor keeps the week for which the user closed the question about goals.
const mondayCursor = "monday"

const planUndoCursor = "plan_undo"

// planChange is one row before or after a change. A nil field means that the row was not there.
type planChange struct {
	Goal    *plan.Goal `json:"goal,omitempty"`
	Item    string     `json:"item,omitempty"`
	ID      int64      `json:"id,omitempty"`
	Skipped string     `json:"skipped,omitempty"`
	Table   string     `json:"table"`
	Task    *plan.Task `json:"task,omitempty"`
}

// planUndo is the last change of the plan. Agent is empty for a change of the user.
type planUndo struct {
	// After has the rows as the change left them, because Done in a terminal changes a task without EditPlan.
	After  []planChange `json:"after,omitempty"`
	Agent  string       `json:"agent,omitempty"`
	Before []planChange `json:"before"`
	// Done is the ID of the action that finished Item.
	Done int64 `json:"done,omitempty"`
	// Item is the key of the item that the agent finished together with its task.
	Item string `json:"item,omitempty"`
	Text string `json:"text,omitempty"`
}

var errSame = errors.New("This changes nothing in the plan.")

// AgentChange gives the last change of the plan when an agent made it. It gives nothing when the user changed the same rows
// after it, because UndoPlan would then also reverse the change of the user.
func (s *Store) AgentChange(ctx context.Context) (agent, text string, err error) {
	err = s.planTx(ctx, func(tx *sql.Tx) error {
		last, err := readUndo(ctx, tx)
		if err != nil || last.Agent == "" {
			return err
		}
		same, err := last.stands(ctx, tx)
		if same {
			agent, text = last.Agent, last.Text
		}
		return err
	})
	return agent, text, err
}

// EditPlan saves only the rows that a change touches, and keeps their old values for UndoPlan. A change without a
// difference has nothing to undo, so UndoPlan must not reverse the change before it.
func (s *Store) EditPlan(ctx context.Context, edit func(*plan.Plan) error) error {
	return s.EditPlanAs(ctx, "", func(p *plan.Plan) (string, error) { return "", edit(p) })
}

// EditPlanAs is EditPlan for an agent. The text of edit tells the user what the agent did. A task that the agent finishes
// also finishes its item. A change without a difference is an error, so it does not take the undo away from the user.
func (s *Store) EditPlanAs(ctx context.Context, agent string, edit func(*plan.Plan) (string, error)) error {
	return s.planTx(ctx, func(tx *sql.Tx) error {
		before, err := readPlan(ctx, tx)
		if err != nil {
			return err
		}
		after := plan.Plan{Goals: slices.Clone(before.Goals), Hours: before.Hours, Skipped: maps.Clone(before.Skipped), Tasks: slices.Clone(before.Tasks)}
		text, err := edit(&after)
		if err != nil {
			return err
		}
		undo, changes := planUndo{Agent: agent, Before: planDiff(after, before), Text: text}, planDiff(before, after)
		if err := writePlan(ctx, tx, changes); err != nil {
			return err
		}
		if agent != "" {
			if len(changes) == 0 {
				return errSame
			}
			if undo.Item, err = finishItem(ctx, tx, changes); err != nil {
				return err
			}
			if undo.Done, err = lastDone(ctx, tx, undo.Item); err != nil {
				return err
			}
		}
		// The database keeps no seconds, so the rows of after are not always the saved ones.
		saved, err := readPlan(ctx, tx)
		if err != nil {
			return err
		}
		undo.After = planDiff(before, saved)
		return saveUndo(ctx, tx, undo)
	})
}

// GoalsAsked tells if the user closed the question about goals in this week.
func (s *Store) GoalsAsked(ctx context.Context, week time.Time) (bool, error) {
	saved, err := s.Cursor(ctx, mondayCursor)
	return saved == week.Format(dayLayout), err
}

func (s *Store) Plan(ctx context.Context) (plan.Plan, error) {
	var p plan.Plan
	err := s.planTx(ctx, func(tx *sql.Tx) (err error) {
		p, err = readPlan(ctx, tx)
		return err
	})
	return p, err
}

func (s *Store) SetGoalsAsked(ctx context.Context, week time.Time) error {
	return s.SetCursor(ctx, mondayCursor, week.Format(dayLayout))
}

// UndoAgentPlan is UndoPlan for an agent. It returns false when the last change is not from an agent, or when the user
// changed the same rows or finished the same item after it. before and after have only the rows that the change touched.
func (s *Store) UndoAgentPlan(ctx context.Context) (before, after plan.Plan, found bool, err error) {
	err = s.planTx(ctx, func(tx *sql.Tx) error {
		last, err := readUndo(ctx, tx)
		if err != nil || last.Agent == "" {
			return err
		}
		if same, err := last.stands(ctx, tx); err != nil || !same {
			return err
		}
		before, after, found = rowsOf(last.Before), rowsOf(last.After), true
		return reverse(ctx, tx, last)
	})
	return before, after, found, err
}

// UndoPlan reverses the last change of the plan. It returns false when there is none.
func (s *Store) UndoPlan(ctx context.Context) (bool, error) {
	found := false
	err := s.planTx(ctx, func(tx *sql.Tx) error {
		last, err := readUndo(ctx, tx)
		if err != nil || len(last.Before) == 0 {
			return err
		}
		found = true
		return reverse(ctx, tx, last)
	})
	return found, err
}

func (s *Store) planTx(ctx context.Context, run func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := run(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// finishItem finishes the item of a task that the changes finish, and gives its key. by_item lets zing undo open both again.
func finishItem(ctx context.Context, tx *sql.Tx, changes []planChange) (string, error) {
	for _, c := range changes {
		if c.Task == nil || c.Task.Item == "" || c.Task.Done.IsZero() {
			continue
		}
		var state string
		err := tx.QueryRowContext(ctx, `SELECT state FROM items WHERE key = ?`, c.Task.Item).Scan(&state)
		if errors.Is(err, sql.ErrNoRows) || err == nil && state == "done" {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if err := markDone(ctx, tx, c.Task.Item); err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET by_item = 1 WHERE id = ?`, c.ID)
		return c.Task.Item, err
	}
	return "", nil
}

func lastDone(ctx context.Context, tx *sql.Tx, key string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT coalesce(max(id), 0) FROM actions WHERE action = 'done' AND key = ?`, key).Scan(&id)
	return id, err
}

func readUndo(ctx context.Context, tx *sql.Tx) (planUndo, error) {
	var last planUndo
	var saved string
	err := tx.QueryRowContext(ctx, `SELECT value FROM cursors WHERE source = ?`, planUndoCursor).Scan(&saved)
	if errors.Is(err, sql.ErrNoRows) || err == nil && saved == "" {
		return last, nil
	}
	if err != nil {
		return last, err
	}
	// An earlier version saved only the rows.
	if strings.HasPrefix(saved, "[") {
		return last, json.Unmarshal([]byte(saved), &last.Before)
	}
	return last, json.Unmarshal([]byte(saved), &last)
}

func reverse(ctx context.Context, tx *sql.Tx, last planUndo) error {
	if last.Item != "" {
		if err := reopen(ctx, tx, last.Item); err != nil {
			return err
		}
	}
	now, err := readPlan(ctx, tx)
	if err != nil {
		return err
	}
	rows := last.restored(now)
	if err := writePlan(ctx, tx, rows); err != nil {
		return err
	}
	for _, c := range rows {
		if c.Task == nil || c.Task.Item == "" {
			continue
		}
		// The user can finish the item after the change that took its task out of the plan.
		_, err := tx.ExecContext(ctx, `UPDATE tasks SET by_item = 1, done = ? WHERE id = ? AND done = '' AND item IN (SELECT key FROM items WHERE state = 'done')`,
			formatWall(time.Now()), c.ID)
		if err != nil {
			return err
		}
	}
	return saveUndo(ctx, tx, planUndo{})
}

// restored gives the rows before the change. Done stays as it is now when the change did not touch it: the user can
// finish an item, or open it again, in a terminal after the change.
func (u planUndo) restored(now plan.Plan) []planChange {
	after := map[int64]plan.Task{}
	for _, c := range u.After {
		if c.Task != nil {
			after[c.ID] = *c.Task
		}
	}
	rows := slices.Clone(u.Before)
	for i, c := range rows {
		if c.Task == nil {
			continue
		}
		left, ok := after[c.ID]
		current := now.Find(c.ID)
		if !ok || current == nil || formatWall(left.Done) != formatWall(c.Task.Done) {
			continue
		}
		t := *c.Task
		t.Done = current.Done
		rows[i].Task = &t
	}
	return rows
}

// stands tells if the user changed nothing of this change since then. An item can come back, and then the user finishes it again.
func (u planUndo) stands(ctx context.Context, tx *sql.Tx) (bool, error) {
	id, err := lastDone(ctx, tx, u.Item)
	if err != nil || id != u.Done {
		return false, err
	}
	p, err := readPlan(ctx, tx)
	return err == nil && hasRows(p, u.After), err
}

// hasRows tells if the plan has exactly these rows. The text of both sides is the same only when all fields are.
func hasRows(p plan.Plan, rows []planChange) bool {
	now := map[string]string{}
	for _, c := range planDiff(plan.Plan{}, p) {
		now[c.row()] = c.text()
	}
	for _, c := range rows {
		want := c.text()
		if c.Goal == nil && c.Skipped == "" && c.Task == nil {
			want = ""
		}
		if now[c.row()] != want {
			return false
		}
	}
	return true
}

func (c planChange) row() string {
	return fmt.Sprintf("%s %d %s", c.Table, c.ID, c.Item)
}

func (c planChange) text() string {
	data, _ := json.Marshal(c)
	return string(data)
}

func rowsOf(changes []planChange) plan.Plan {
	p := plan.Plan{Skipped: map[string]time.Time{}}
	for _, c := range changes {
		switch {
		case c.Goal != nil:
			p.Goals = append(p.Goals, *c.Goal)
		case c.Skipped != "":
			p.Skipped[c.Item] = parseWall(dayLayout, c.Skipped)
		case c.Task != nil:
			p.Tasks = append(p.Tasks, *c.Task)
		}
	}
	return p
}

func saveUndo(ctx context.Context, tx *sql.Tx, last planUndo) error {
	value := ""
	if len(last.Before) > 0 {
		data, err := json.Marshal(last)
		if err != nil {
			return err
		}
		value = string(data)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO cursors (source, value) VALUES (?, ?)
		ON CONFLICT (source) DO UPDATE SET value = excluded.value`, planUndoCursor, value)
	return err
}

// planDiff gives the rows that turn one plan into the other.
func planDiff(from, to plan.Plan) []planChange {
	var out []planChange
	goals, tasks := map[int64]plan.Goal{}, map[int64]plan.Task{}
	for _, g := range from.Goals {
		goals[g.ID] = g
	}
	for _, t := range from.Tasks {
		tasks[t.ID] = t
	}
	for _, g := range to.Goals {
		if old, ok := goals[g.ID]; !ok || old != g {
			out = append(out, planChange{Goal: &g, ID: g.ID, Table: "goals"})
		}
		delete(goals, g.ID)
	}
	for _, t := range to.Tasks {
		if old, ok := tasks[t.ID]; !ok || old != t {
			out = append(out, planChange{ID: t.ID, Table: "tasks", Task: &t})
		}
		delete(tasks, t.ID)
	}
	for id := range goals {
		out = append(out, planChange{ID: id, Table: "goals"})
	}
	for id := range tasks {
		out = append(out, planChange{ID: id, Table: "tasks"})
	}
	for item, day := range to.Skipped {
		if old, ok := from.Skipped[item]; !ok || !old.Equal(day) {
			out = append(out, planChange{Item: item, Skipped: day.Format(dayLayout), Table: "skipped"})
		}
	}
	for item := range from.Skipped {
		if _, ok := to.Skipped[item]; !ok {
			out = append(out, planChange{Item: item, Table: "skipped"})
		}
	}
	return out
}

func writePlan(ctx context.Context, tx *sql.Tx, changes []planChange) error {
	for _, c := range changes {
		var err error
		switch {
		case c.Goal != nil:
			_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO goals (blocks, id, name, project, week) VALUES (?, ?, ?, ?, ?)`,
				c.Goal.Blocks, c.ID, c.Goal.Name, c.Goal.Project, c.Goal.Week.Format(dayLayout))
		case c.Task != nil:
			t := c.Task
			_, err = tx.ExecContext(ctx, saveTaskSQL,
				formatWall(t.Done), t.Goal, c.ID, t.Item, string(t.Kind), t.Minutes, t.Project, formatWall(t.Start), t.Title, t.UID)
		case c.Skipped != "":
			_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO skipped (day, item) VALUES (?, ?)`, c.Skipped, c.Item)
		case c.Table == "goals":
			_, err = tx.ExecContext(ctx, `DELETE FROM goals WHERE id = ?`, c.ID)
		case c.Table == "tasks":
			_, err = tx.ExecContext(ctx, `DELETE FROM tasks WHERE id = ?`, c.ID)
		case c.Table == "skipped":
			_, err = tx.ExecContext(ctx, `DELETE FROM skipped WHERE item = ?`, c.Item)
		}
		if err != nil {
			return fmt.Errorf("store: plan: %w", err)
		}
	}
	return nil
}

func readPlan(ctx context.Context, tx *sql.Tx) (plan.Plan, error) {
	p := plan.Plan{Skipped: map[string]time.Time{}}
	c, err := readChoices(tx.QueryRowContext(ctx, `SELECT value FROM choices`))
	if err != nil {
		return p, err
	}
	p.Hours = c.Hours.OrDefault()
	err = eachRow(ctx, tx, `SELECT blocks, id, name, project, week FROM goals ORDER BY id`, func(rows *sql.Rows) error {
		var g plan.Goal
		var week string
		err := rows.Scan(&g.Blocks, &g.ID, &g.Name, &g.Project, &week)
		g.Week = parseWall(dayLayout, week)
		p.Goals = append(p.Goals, g)
		return err
	})
	if err != nil {
		return p, err
	}
	err = eachRow(ctx, tx, `SELECT done, goal, id, item, kind, minutes, project, start, title, uid FROM tasks ORDER BY id`, func(rows *sql.Rows) error {
		var t plan.Task
		var done, start string
		err := rows.Scan(&done, &t.Goal, &t.ID, &t.Item, &t.Kind, &t.Minutes, &t.Project, &start, &t.Title, &t.UID)
		t.Done, t.Start = parseWall(wallLayout, done), parseWall(wallLayout, start)
		p.Tasks = append(p.Tasks, t)
		return err
	})
	if err != nil {
		return p, err
	}
	err = eachRow(ctx, tx, `SELECT day, item FROM skipped`, func(rows *sql.Rows) error {
		var day, item string
		err := rows.Scan(&day, &item)
		p.Skipped[item] = parseWall(dayLayout, day)
		return err
	})
	return p, err
}

func eachRow(ctx context.Context, tx *sql.Tx, query string, read func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func formatWall(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(wallLayout)
}

func parseWall(layout, text string) time.Time {
	t, _ := time.ParseInLocation(layout, text, time.Local)
	return t
}

// A new time of done has a different reason, so by_item no longer counts.
const saveTaskSQL = `
INSERT INTO tasks (done, goal, id, item, kind, minutes, project, start, title, uid) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
	by_item = CASE done WHEN excluded.done THEN by_item ELSE 0 END,
	done = excluded.done, goal = excluded.goal, item = excluded.item, kind = excluded.kind, minutes = excluded.minutes,
	project = excluded.project, start = excluded.start, title = excluded.title, uid = excluded.uid`

// by_item marks the tasks that ended because the user finished the item, so undo opens only those.
const planSchema = `
CREATE TABLE IF NOT EXISTS goals (
	blocks INTEGER NOT NULL,
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	project INTEGER NOT NULL,
	week TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS skipped (
	day TEXT NOT NULL,
	item TEXT PRIMARY KEY
);
CREATE TABLE IF NOT EXISTS tasks (
	by_item INTEGER NOT NULL DEFAULT 0,
	done TEXT NOT NULL,
	goal INTEGER NOT NULL,
	id INTEGER PRIMARY KEY,
	item TEXT NOT NULL,
	kind TEXT NOT NULL,
	minutes INTEGER NOT NULL,
	project INTEGER NOT NULL DEFAULT 0,
	start TEXT NOT NULL,
	title TEXT NOT NULL,
	uid TEXT NOT NULL DEFAULT ''
);`
