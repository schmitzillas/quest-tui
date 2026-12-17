package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"time"
)

type ExternalTask struct {
	Key, Title, Day string
	Minutes         int
	Done            bool
}

func (t ExternalTask) snapshot() string { b, _ := json.Marshal(t); return string(b) }

// SyncTasks merges a named feed without deleting omitted rows or overwriting local edits.
func (d *DB) SyncTasks(source string, items []ExternalTask) error {
	if source == "" {
		return fmt.Errorf("source required")
	}
	tx, e := d.Conn.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	seen := map[string]bool{}
	for _, t := range items {
		if seen[t.Key] || t.Key == "" {
			return fmt.Errorf("duplicate or empty key %q", t.Key)
		}
		seen[t.Key] = true
		if e := domain.ValidateTask(domain.Task{Title: t.Title, Day: t.Day, EstimateMin: t.Minutes}); e != nil {
			return e
		}
		var id int64
		var base string
		local := ExternalTask{Key: t.Key}
		e = tx.QueryRow(`SELECT t.id,i.baseline,t.title,t.day,t.estimate_min,t.done FROM imported_tasks i JOIN tasks t ON i.task_id=t.id WHERE source=? AND external_id=?`, source, t.Key).Scan(&id, &base, &local.Title, &local.Day, &local.Minutes, &local.Done)
		switch e {
		case sql.ErrNoRows:
			result, e := tx.Exec("INSERT INTO tasks(title,day,estimate_min,done,created_at) VALUES(?,?,?,?,?)", t.Title, t.Day, t.Minutes, t.Done, time.Now().Format(time.RFC3339))
			if e != nil {
				return e
			}
			id, e = result.LastInsertId()
			if e != nil {
				return e
			}
		case nil:
			if base == t.snapshot() {
				continue
			}
			if local != t {
				if local.snapshot() != base {
					return fmt.Errorf("local changes conflict with %q", t.Key)
				}
				if _, e = tx.Exec("UPDATE tasks SET title=?,start_at=CASE WHEN day=? THEN start_at ELSE '' END,day=?,estimate_min=?,done=? WHERE id=?", t.Title, t.Day, t.Day, t.Minutes, t.Done, id); e != nil {
					return e
				}
			}
		default:
			return e
		}
		if _, e = tx.Exec("INSERT INTO imported_tasks VALUES(?,?,?,?) ON CONFLICT(source,external_id) DO UPDATE SET baseline=excluded.baseline", source, t.Key, id, t.snapshot()); e != nil {
			return e
		}
	}
	return tx.Commit()
}
