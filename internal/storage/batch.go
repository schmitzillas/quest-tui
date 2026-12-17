package storage

import (
	"database/sql"
	"fmt"
	"github.com/schmitzillas/quest-tui/internal/domain"
)

func (d *DB) Dependency(id, need int64, remove bool) error {
	if remove {
		return affected(d.Conn.Exec("DELETE FROM dependencies WHERE task_id=? AND requires=?", id, need))
	}
	return affected(d.Conn.Exec(`WITH RECURSIVE chain(id) AS (SELECT ?2 UNION SELECT requires FROM dependencies JOIN chain ON task_id=chain.id)
 INSERT INTO dependencies SELECT ?1,?2 WHERE NOT EXISTS(SELECT 1 FROM chain WHERE id=?1)`, id, need))
}

func (d *DB) Blocked() (map[int64][]int64, error) {
	rows, err := d.Conn.Query("SELECT task_id,requires FROM dependencies JOIN tasks ON tasks.id=requires WHERE done=0 ORDER BY requires")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := map[int64][]int64{}
	for rows.Next() {
		var id, need int64
		if e := rows.Scan(&id, &need); e != nil {
			return nil, e
		}
		res[id] = append(res[id], need)
	}
	return res, rows.Err()
}

// Revision covers writes by this connection and commits from other connections.
func revision(q interface{ QueryRow(string, ...any) *sql.Row }) (string, error) {
	var v string
	e := q.QueryRow("SELECT data_version || ':' || total_changes() FROM pragma_data_version").Scan(&v)
	return v, e
}
func (d *DB) Revision() (string, error) { return revision(d.Conn) }
func (d *DB) Batch(rev string, tasks []domain.Task, action string) error {
	tx, e := d.Conn.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := revision(tx)
	if e != nil {
		return e
	}
	if rev != v {
		return fmt.Errorf("database changed, preview again")
	}
	for _, t := range tasks {
		switch action {
		case "delete":
			e = affected(tx.Exec("DELETE FROM tasks WHERE id=?", t.ID))
		case "assign":
			e = affected(tx.Exec("UPDATE tasks SET quest_id=? WHERE id=?", t.QuestID, t.ID))
		case "move", "plan":
			if err := domain.ValidateTask(t); err != nil {
				return err
			}
			e = affected(tx.Exec("UPDATE tasks SET day=?,start_at=?,sort_position=NULL WHERE id=?", t.Day, t.StartAt, t.ID))
		default:
			return fmt.Errorf("invalid action")
		}
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}
