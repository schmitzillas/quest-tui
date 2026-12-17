package storage

import (
	"database/sql"
	"fmt"
	"reflect"
	"strings"
)

// rowSet holds raw rows of one table so they can be written back unchanged.
type rowSet struct {
	table   string
	columns []string
	rows    [][]any
}

// taskRows lists every row a task deletion removes or changes, in restore order.
var taskRows = []struct{ table, where string }{
	{"tasks", "id=?1"},
	{"imported_tasks", "task_id=?1"},
	{"recurrence_rules", "task_id=?1"},
	{"recurrence_occurrences", "template_id=?1 OR task_id=?1"},
	{"time_blocks", "task_id=?1"},
	{"focus_sessions", "task_id=?1"},
	{"focus_segments", "session_id IN (SELECT id FROM focus_sessions WHERE task_id=?1)"},
}

// DeleteTaskRestorable deletes a task and returns a function that restores it
// with its original ID, blocks, recurrence data and stopped focus sessions.
func (d *DB) DeleteTaskRestorable(id int64) (func() error, error) {
	tx, err := d.Conn.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var saved []rowSet
	for _, source := range taskRows {
		set, err := readRows(tx, source.table, source.where, id)
		if err != nil {
			return nil, err
		}
		saved = append(saved, set)
	}
	if err := affected(tx.Exec(`DELETE FROM tasks WHERE id=?`, id)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return func() error { return d.writeRows(saved) }, nil
}

func readRows(tx *sql.Tx, table, where string, id int64) (rowSet, error) {
	rows, err := tx.Query(`SELECT * FROM `+table+` WHERE `+where, id)
	if err != nil {
		return rowSet{}, fmt.Errorf("read %s: %w", table, err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return rowSet{}, err
	}
	set := rowSet{table: table, columns: columns}
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return rowSet{}, err
		}
		set.rows = append(set.rows, values)
	}
	return set, rows.Err()
}

func (d *DB) restoreEntry(id int64, before, after rowSet) error {
	tx, e := d.Conn.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	current, e := readRows(tx, "time_entries", "id=?1", id)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(current, after) {
		return fmt.Errorf("work entry changed since edit")
	}
	if len(after.rows) > 0 {
		if _, e = tx.Exec("DELETE FROM time_entries WHERE id=?", id); e != nil {
			return e
		}
	}
	return insertRows(tx, []rowSet{before})
}
func (d *DB) writeRows(sets []rowSet) error {
	tx, err := d.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return insertRows(tx, sets)
}
func insertRows(tx *sql.Tx, sets []rowSet) error {
	for _, set := range sets {
		if len(set.rows) == 0 {
			continue
		}
		marks := strings.TrimSuffix(strings.Repeat("?,", len(set.columns)), ",")
		query := `INSERT INTO ` + set.table + `(` + strings.Join(set.columns, ",") + `) VALUES(` + marks + `)`
		for _, row := range set.rows {
			// Deleting an occurrence leaves its slot with a NULL task.
			if set.table == "recurrence_occurrences" {
				if _, err := tx.Exec("DELETE FROM recurrence_occurrences WHERE template_id=? AND day=? AND task_id IS NULL", row[0], row[1]); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(query, row...); err != nil {
				return fmt.Errorf("restore %s: %w", set.table, err)
			}
		}
	}
	return tx.Commit()
}
