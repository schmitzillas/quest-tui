package storage

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

// maxWorkEntry bounds a single booked interval, like manual logging.
const maxWorkEntry = 7 * 24 * time.Hour

// WorkEntries lists booked work overlapping [from, to), oldest first.
func (d *DB) WorkEntries(from, to time.Time) ([]domain.WorkEntry, error) {
	rows, err := d.Conn.Query(`SELECT e.id,e.task_id,t.title,e.started_at,e.ended_at,e.seconds
		FROM time_entries e JOIN tasks t ON t.id=e.task_id
		WHERE e.ended_at IS NOT NULL AND e.seconds>0
		AND julianday(e.started_at)<julianday(?) AND julianday(e.ended_at)>julianday(?)
		ORDER BY julianday(e.started_at),e.id`, to.UTC().Format(time.RFC3339Nano), from.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.WorkEntry
	for rows.Next() {
		entry, err := scanWorkEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

// WorkEntry returns one booked interval.
func (d *DB) WorkEntry(id int64) (domain.WorkEntry, error) {
	rows, err := d.Conn.Query(`SELECT e.id,e.task_id,t.title,e.started_at,e.ended_at,e.seconds
		FROM time_entries e JOIN tasks t ON t.id=e.task_id WHERE e.id=? AND e.ended_at IS NOT NULL`, id)
	if err != nil {
		return domain.WorkEntry{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return domain.WorkEntry{}, err
		}
		return domain.WorkEntry{}, fmt.Errorf("work entry %d not found", id)
	}
	return scanWorkEntry(rows)
}

func scanWorkEntry(rows *sql.Rows) (domain.WorkEntry, error) {
	var entry domain.WorkEntry
	var from, to string
	if err := rows.Scan(&entry.ID, &entry.TaskID, &entry.Title, &from, &to, &entry.Seconds); err != nil {
		return entry, err
	}
	var err error
	if entry.Start, err = time.Parse(time.RFC3339Nano, from); err != nil {
		return entry, err
	}
	entry.End, err = time.Parse(time.RFC3339Nano, to)
	return entry, err
}

// UpdateWorkEntry corrects the interval of a booked entry and returns a function
// that restores the previous state. The quest attribution stays as booked.
func (d *DB) UpdateWorkEntry(id int64, start, end time.Time) (func() error, error) {
	duration := end.Sub(start)
	if duration < time.Second || duration > maxWorkEntry {
		return nil, fmt.Errorf("work must last between one second and seven days")
	}
	if end.After(time.Now().Add(time.Minute)) {
		return nil, fmt.Errorf("work cannot end in the future")
	}
	return d.changeEntry(id, func(tx *sql.Tx) error {
		return affected(tx.Exec(`UPDATE time_entries SET started_at=?,ended_at=?,seconds=? WHERE id=? AND ended_at IS NOT NULL`,
			focusStamp(start), focusStamp(end), int64(duration/time.Second), id))
	})
}

// DeleteWorkEntry removes a booked entry and returns a function that restores it.
func (d *DB) DeleteWorkEntry(id int64) (func() error, error) {
	return d.changeEntry(id, func(tx *sql.Tx) error {
		return affected(tx.Exec(`DELETE FROM time_entries WHERE id=? AND ended_at IS NOT NULL`, id))
	})
}

func (d *DB) changeEntry(id int64, change func(*sql.Tx) error) (func() error, error) {
	tx, err := d.Conn.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	before, err := readRows(tx, "time_entries", "id=?1", id)
	if err != nil {
		return nil, err
	}
	if len(before.rows) == 0 {
		return nil, fmt.Errorf("work entry %d not found", id)
	}
	if err := change(tx); err != nil {
		return nil, err
	}
	after, err := readRows(tx, "time_entries", "id=?1", id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return func() error { return d.restoreEntry(id, before, after) }, nil
}

// StopFocusAt ends the active session as if it had been stopped at `at`, for a
// timer that was left running. Work after `at` is not booked. With complete the
// task is also marked done. It returns the booked seconds.
func (d *DB) StopFocusAt(expectedID int64, at time.Time, complete bool) (int64, error) {
	tx, err := d.Conn.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	session, segments, err := readFocus(tx)
	if err != nil {
		return 0, err
	}
	if expectedID != 0 && session.ID != expectedID {
		return 0, fmt.Errorf("the active focus session changed")
	}
	now := time.Now()
	if at.Before(session.StartedAt) {
		return 0, fmt.Errorf("the end must be after the start (%s)", session.StartedAt.Local().Format("2006-01-02 15:04"))
	}
	if at.After(now) {
		at = now
	}
	for i := range segments {
		segment := &segments[i]
		end := segment.end
		switch {
		case !segment.start.Before(at):
			end = segment.start // began after the real end: nothing to book
		case end.IsZero() || end.After(at):
			end = at
		}
		if !end.Equal(segment.end) {
			if _, err := tx.Exec(`UPDATE focus_segments SET ended_at=? WHERE id=?`, focusStamp(end), segment.id); err != nil {
				return 0, err
			}
			segment.end = end
		}
	}
	session.RunningSince = time.Time{} // every segment is closed now
	seconds, err := bookFocus(tx, session, segments, at)
	if err != nil {
		return 0, err
	}
	if complete {
		if err := affected(tx.Exec(`UPDATE tasks SET done=1 WHERE id=?`, session.TaskID)); err != nil {
			return 0, err
		}
	}
	return seconds, tx.Commit()
}

// DiscardFocus ends the active session without booking any time.
func (d *DB) DiscardFocus(expectedID int64) error {
	tx, err := d.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	session, _, err := readFocus(tx)
	if err != nil {
		return err
	}
	if expectedID != 0 && session.ID != expectedID {
		return fmt.Errorf("the active focus session changed")
	}
	if err := affected(tx.Exec(`DELETE FROM focus_sessions WHERE id=?`, session.ID)); err != nil {
		return err
	}
	return tx.Commit()
}
