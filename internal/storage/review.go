package storage

import (
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

func (d *DB) WeeklyGoal() (int64, error) {
	var minutes int64
	err := d.Conn.QueryRow(`SELECT value FROM settings WHERE key='weekly_goal_minutes'`).Scan(&minutes)
	return minutes, err
}

func (d *DB) SetWeeklyGoal(minutes int64) error {
	if minutes < 1 || minutes > 7*24*60 {
		return fmt.Errorf("weekly goal must be between 1 minute and 168 hours")
	}
	_, err := d.Conn.Exec(`INSERT INTO settings(key,value) VALUES('weekly_goal_minutes',?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, strconv.FormatInt(minutes, 10))
	return err
}

func (d *DB) WorkIntervals(from, to time.Time) ([]domain.WorkInterval, error) {
	query := `SELECT task_id,COALESCE(quest_id,0),started_at,ended_at,seconds FROM time_entries
		WHERE ended_at IS NOT NULL AND seconds>0 AND julianday(ended_at)>julianday(started_at)`
	var args []any
	if !from.IsZero() && !to.IsZero() {
		query += ` AND julianday(started_at)<julianday(?) AND julianday(ended_at)>julianday(?)`
		args = append(args, to.Format(time.RFC3339Nano), from.Format(time.RFC3339Nano))
	}
	rows, err := d.Conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.WorkInterval
	for rows.Next() {
		var entry domain.WorkInterval
		var start, end string
		if err := rows.Scan(&entry.TaskID, &entry.QuestID, &start, &end, &entry.Seconds); err != nil {
			return nil, err
		}
		entry.Start, err = time.Parse(time.RFC3339Nano, start)
		if err != nil {
			return nil, fmt.Errorf("invalid work start for task %d: %w", entry.TaskID, err)
		}
		entry.End, err = time.Parse(time.RFC3339Nano, end)
		if err != nil {
			return nil, fmt.Errorf("invalid work end for task %d: %w", entry.TaskID, err)
		}
		if entry.End.After(entry.Start) {
			out = append(out, entry)
		}
	}
	return out, rows.Err()
}

func (d *DB) PlannedBlocks(from, to time.Time) ([]domain.CalendarItem, error) {
	rows, err := d.Conn.Query(`SELECT b.id,b.task_id,b.start_unix,b.end_unix,t.title
		FROM time_blocks b JOIN tasks t ON t.id=b.task_id WHERE b.start_unix < ? AND b.end_unix > ? ORDER BY b.start_unix,b.id`,
		to.Unix(), from.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.CalendarItem
	for rows.Next() {
		var item domain.CalendarItem
		var start, end int64
		if err := rows.Scan(&item.ID, &item.TaskID, &start, &end, &item.Title); err != nil {
			return nil, err
		}
		item.Start, item.End = time.Unix(start, 0).UTC(), time.Unix(end, 0).UTC()
		out = append(out, item)
	}
	return out, rows.Err()
}

// UnblockedEstimates returns dated task estimates without an explicit time block.
func (d *DB) UnblockedEstimates(from, to string) ([]domain.Task, error) {
	return d.listTasks(taskSelect+` WHERE t.day>=? AND t.day<? AND t.estimate_min>0
		AND NOT EXISTS (SELECT 1 FROM time_blocks b WHERE b.task_id=t.id)`, from, to)
}

// Setting returns a stored preference, or "" when it was never set.
func (d *DB) Setting(key string) (string, error) {
	var value string
	err := d.Conn.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return value, err
}

func (d *DB) SetSetting(key, value string) error {
	_, err := d.Conn.Exec(`INSERT INTO settings(key,value) VALUES(?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}
