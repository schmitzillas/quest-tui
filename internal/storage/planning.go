package storage

import (
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

const civilDay = "2006-01-02"

func (d *DB) ReorderTask(id int64, direction int, sameSection bool) error {
	if direction != -1 && direction != 1 {
		return fmt.Errorf("reorder direction must be up or down")
	}
	tx, err := d.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var day string
	var done, linked bool
	if err := tx.QueryRow(`SELECT day,done,quest_id IS NOT NULL FROM tasks WHERE id=?`, id).Scan(&day, &done, &linked); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT t.id, t.quest_id IS NOT NULL FROM tasks t WHERE t.day=? AND t.done=? ORDER BY `+taskOrder, day, done)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int64
	var positions []int
	for rows.Next() {
		var candidate int64
		var candidateLinked bool
		if err := rows.Scan(&candidate, &candidateLinked); err != nil {
			return err
		}
		if !sameSection || linked == candidateLinked {
			positions = append(positions, len(ids))
		}
		ids = append(ids, candidate)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	index := slices.Index(positions, slices.Index(ids, id))
	if index < 0 || index+direction < 0 || index+direction >= len(positions) {
		return nil
	}
	a, b := positions[index], positions[index+direction]
	ids[a], ids[b] = ids[b], ids[a]
	for i, taskID := range ids {
		if _, err := tx.Exec(`UPDATE tasks SET sort_position=? WHERE id=?`, i, taskID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) SaveBlock(block domain.TimeBlock) (int64, error) {
	if block.TaskID <= 0 || !block.End.After(block.Start) || block.End.Sub(block.Start) > 7*24*time.Hour {
		return 0, fmt.Errorf("choose a task and an interval of up to seven days")
	}
	start, end := block.Start.Unix(), block.End.Unix()
	if block.ID == 0 {
		result, err := d.Conn.Exec(`INSERT INTO time_blocks(task_id,start_unix,end_unix) VALUES(?,?,?)`, block.TaskID, start, end)
		if err != nil {
			return 0, err
		}
		return result.LastInsertId()
	}
	return block.ID, affected(d.Conn.Exec(`UPDATE time_blocks SET task_id=?, start_unix=?, end_unix=? WHERE id=?`, block.TaskID, start, end, block.ID))
}

func (d *DB) DeleteBlock(id int64) error {
	return affected(d.Conn.Exec(`DELETE FROM time_blocks WHERE id=?`, id))
}

func (d *DB) CalendarItems(start, end time.Time) ([]domain.CalendarItem, error) {
	items, err := d.PlannedBlocks(start, end)
	if err != nil {
		return nil, err
	}
	actual, err := d.Conn.Query(`SELECT e.id,e.task_id,e.started_at,e.ended_at,t.title
		FROM time_entries e JOIN tasks t ON t.id=e.task_id
		WHERE e.ended_at IS NOT NULL AND e.seconds>0
		AND julianday(e.started_at)<julianday(?) AND julianday(e.ended_at)>julianday(?)
		ORDER BY julianday(e.started_at),e.id`, end.Format(time.RFC3339Nano), start.Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer actual.Close()
	for actual.Next() {
		item := domain.CalendarItem{Actual: true}
		var from, to string
		if err := actual.Scan(&item.ID, &item.TaskID, &from, &to, &item.Title); err != nil {
			return nil, err
		}
		item.Start, err = time.Parse(time.RFC3339Nano, from)
		if err != nil {
			return nil, err
		}
		item.End, err = time.Parse(time.RFC3339Nano, to)
		if err != nil {
			return nil, err
		}
		if item.End.After(item.Start) {
			items = append(items, item)
		}
	}
	return items, actual.Err()
}

func (d *DB) SetRecurrence(id int64, frequency domain.Frequency) error {
	tx, err := d.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var templateID int64
	if err := tx.QueryRow(`SELECT COALESCE(
		(SELECT template_id FROM recurrence_occurrences WHERE task_id=t.id AND template_id<>t.id),
		t.id) FROM tasks t WHERE t.id=?`, id).Scan(&templateID); err != nil {
		return err
	}
	id = templateID
	if frequency == "off" {
		if _, err := tx.Exec(`DELETE FROM recurrence_rules WHERE task_id=?`, id); err != nil {
			return err
		}
		return tx.Commit()
	}

	var day string
	if err := tx.QueryRow(`SELECT day FROM tasks WHERE id=?`, id).Scan(&day); err != nil {
		return err
	}
	anchor, err := time.Parse(civilDay, day)
	if err != nil {
		return fmt.Errorf("schedule the task before setting recurrence")
	}
	next, err := domain.NextOccurrence(anchor, anchor, frequency)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO recurrence_occurrences(template_id,day,task_id) VALUES(?,?,?)
		ON CONFLICT(template_id,day) DO NOTHING`, id, day, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO recurrence_rules(task_id,rule,next_day,anchor_day) VALUES(?,?,?,?)
		ON CONFLICT(task_id) DO UPDATE SET rule=excluded.rule,next_day=excluded.next_day,anchor_day=excluded.anchor_day
		WHERE recurrence_rules.rule<>excluded.rule OR recurrence_rules.anchor_day<>excluded.anchor_day`,
		id, frequency, next.Format(civilDay), day); err != nil {
		return err
	}
	return tx.Commit()
}

type recurrenceCursor struct {
	template   int64
	frequency  domain.Frequency
	next, base string
}

func (d *DB) ExpandRecurrences(through time.Time) error {
	tx, err := d.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT task_id,rule,next_day,anchor_day FROM recurrence_rules
		WHERE anchor_day<>'' AND next_day<=? ORDER BY task_id`, through.Format(civilDay))
	if err != nil {
		return err
	}
	defer rows.Close()
	var rules []recurrenceCursor
	for rows.Next() {
		var rule recurrenceCursor
		if err := rows.Scan(&rule.template, &rule.frequency, &rule.next, &rule.base); err != nil {
			return err
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, rule := range rules {
		if err := expandRule(tx, rule, through.Format(civilDay)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func expandRule(tx *sql.Tx, rule recurrenceCursor, through string) error {
	anchor, err := time.Parse(civilDay, rule.base)
	if err != nil {
		return err
	}
	for rule.next <= through {
		day, err := time.Parse(civilDay, rule.next)
		if err != nil {
			return err
		}
		result, err := tx.Exec(`INSERT INTO recurrence_occurrences(template_id,day) VALUES(?,?)
			ON CONFLICT(template_id,day) DO NOTHING`, rule.template, rule.next)
		if err != nil {
			return err
		}
		inserted, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if inserted > 0 {
			task, err := tx.Exec(`INSERT INTO tasks(quest_id,title,notes,day,start_at,estimate_min,priority,created_at)
				SELECT quest_id,title,notes,?,start_at,estimate_min,priority,? FROM tasks WHERE id=?`,
				rule.next, time.Now().UTC().Format(time.RFC3339), rule.template)
			if err != nil {
				return err
			}
			id, err := task.LastInsertId()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE recurrence_occurrences SET task_id=? WHERE template_id=? AND day=?`, id, rule.template, rule.next); err != nil {
				return err
			}
		}
		next, err := domain.NextOccurrence(day, anchor, rule.frequency)
		if err != nil {
			return err
		}
		rule.next = next.Format(civilDay)
	}
	_, err = tx.Exec(`UPDATE recurrence_rules SET next_day=? WHERE task_id=?`, rule.next, rule.template)
	return err
}
