package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

func (d *DB) StartFocus(taskID int64) error {
	return d.startFocusAt(taskID, time.Now())
}

func (d *DB) startFocusAt(taskID int64, now time.Time) error {
	tx, err := d.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var activeTask int64
	err = tx.QueryRow(`SELECT task_id FROM focus_sessions WHERE stopped_at IS NULL`).Scan(&activeTask)
	if err == nil {
		return fmt.Errorf("focus session already active for task %d", activeTask)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := insertFocus(tx, taskID, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) SwitchFocus(taskID, expectedID int64) error {
	tx, err := d.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	session, segments, err := readFocus(tx)
	if err != nil {
		return err
	}
	if expectedID != 0 && session.ID != expectedID {
		return fmt.Errorf("the active focus session changed")
	}
	if session.TaskID == taskID {
		return fmt.Errorf("focus session already active for task %d", taskID)
	}
	now := time.Now()
	if err := validateFocusClock(segments[len(segments)-1], now); err != nil {
		return err
	}
	if _, err := bookFocus(tx, session, segments, now); err != nil {
		return err
	}
	if err := insertFocus(tx, taskID, now); err != nil {
		return err
	}
	return tx.Commit()
}

func insertFocus(tx *sql.Tx, taskID int64, now time.Time) error {
	result, err := tx.Exec(`INSERT INTO focus_sessions(task_id,started_at) SELECT id,? FROM tasks WHERE id=?`, focusStamp(now), taskID)
	if err := affected(result, err); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("task %d does not exist", taskID)
		}
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO focus_segments(session_id,started_at) VALUES(?,?)`, id, focusStamp(now))
	return err
}

func (d *DB) ActiveFocus() (domain.FocusSession, error) {
	session, _, err := readFocus(d.Conn)
	return session, err
}

func (d *DB) StopFocus() (int64, error) {
	return d.ChangeFocus(domain.FocusStop, 0)
}

// expectedID guards actions based on a previously displayed session.
func (d *DB) ChangeFocus(action domain.FocusAction, expectedID int64) (int64, error) {
	return d.changeFocusAt(action, expectedID, time.Now())
}

func (d *DB) changeFocusAt(action domain.FocusAction, expectedID int64, now time.Time) (int64, error) {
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
	last := segments[len(segments)-1]
	if err := validateFocusClock(last, now); err != nil {
		return 0, err
	}
	stamp := focusStamp(now)
	switch action {
	case domain.FocusPause:
		if session.Paused() {
			return 0, fmt.Errorf("focus is already paused")
		}
		_, err = tx.Exec(`UPDATE focus_segments SET ended_at=? WHERE id=?`, stamp, last.id)
	case domain.FocusResume:
		if !session.Paused() {
			return 0, fmt.Errorf("focus is already running")
		}
		_, err = tx.Exec(`INSERT INTO focus_segments(session_id,started_at) VALUES(?,?)`, session.ID, stamp)
	case domain.FocusStop, domain.FocusComplete:
		var seconds int64
		seconds, err = bookFocus(tx, session, segments, now)
		if err != nil {
			return 0, err
		}
		if action == domain.FocusComplete {
			if err := affected(tx.Exec(`UPDATE tasks SET done=1 WHERE id=?`, session.TaskID)); err != nil {
				return 0, err
			}
		}
		return seconds, tx.Commit()
	default:
		return 0, fmt.Errorf("invalid focus action %q", action)
	}
	if err != nil {
		return 0, err
	}
	return int64(session.Elapsed(now) / time.Second), tx.Commit()
}

type focusSegment struct {
	id         int64
	start, end time.Time
}

func validateFocusClock(last focusSegment, now time.Time) error {
	transition := last.start
	if !last.end.IsZero() {
		transition = last.end
	}
	if now.Before(transition) {
		return fmt.Errorf("system clock is earlier than the last focus transition")
	}
	return nil
}

type focusReader interface {
	Query(string, ...any) (*sql.Rows, error)
}

func readFocus(reader focusReader) (domain.FocusSession, []focusSegment, error) {
	var session domain.FocusSession
	rows, err := reader.Query(`SELECT s.id,s.task_id,s.started_at,p.id,p.started_at,p.ended_at
		FROM focus_sessions s JOIN focus_segments p ON p.session_id=s.id
		WHERE s.stopped_at IS NULL ORDER BY p.id`)
	if err != nil {
		return session, nil, err
	}
	defer rows.Close()
	var segments []focusSegment
	for rows.Next() {
		var segment focusSegment
		var started, from string
		var to sql.NullString
		if err := rows.Scan(&session.ID, &session.TaskID, &started, &segment.id, &from, &to); err != nil {
			return session, nil, err
		}
		if len(segments) == 0 {
			session.StartedAt, err = time.Parse(time.RFC3339Nano, started)
			if err != nil {
				return session, nil, err
			}
		}
		segment.start, err = time.Parse(time.RFC3339Nano, from)
		if err != nil {
			return session, nil, err
		}
		if to.Valid {
			segment.end, err = time.Parse(time.RFC3339Nano, to.String)
			if err != nil {
				return session, nil, err
			}
			session.Worked += segment.end.Sub(segment.start)
		} else {
			session.RunningSince = segment.start
		}
		segments = append(segments, segment)
	}
	if err := rows.Err(); err != nil {
		return session, nil, err
	}
	if len(segments) == 0 {
		return session, nil, sql.ErrNoRows
	}
	return session, segments, nil
}

func bookFocus(tx *sql.Tx, session domain.FocusSession, segments []focusSegment, now time.Time) (int64, error) {
	if !session.Paused() {
		last := &segments[len(segments)-1]
		last.end = now
		if _, err := tx.Exec(`UPDATE focus_segments SET ended_at=? WHERE id=?`, focusStamp(now), last.id); err != nil {
			return 0, err
		}
	}
	var total time.Duration
	var booked int64
	for _, segment := range segments {
		total += segment.end.Sub(segment.start)
		seconds := int64(total / time.Second)
		if _, err := tx.Exec(`INSERT INTO time_entries(task_id,quest_id,started_at,ended_at,seconds,focus_segment_id)
			SELECT id,quest_id,?,?,?,? FROM tasks WHERE id=?`,
			focusStamp(segment.start), focusStamp(segment.end), seconds-booked, segment.id, session.TaskID); err != nil {
			return 0, err
		}
		booked = seconds
	}
	if _, err := tx.Exec(`UPDATE focus_sessions SET stopped_at=? WHERE id=?`, focusStamp(now), session.ID); err != nil {
		return 0, err
	}
	return booked, nil
}

func focusStamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}
