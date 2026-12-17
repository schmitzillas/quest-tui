package storage

import (
	"database/sql"
	"fmt"
)

var exportTables = []struct {
	name, columns, order string
}{
	{"quests", "id,name,description,color,status,created_at,icon,budget_min,completed_at,archived_at", "id"},
	{"tasks", "id,quest_id,title,notes,day,start_at,estimate_min,priority,done,created_at,sort_position", "id"},
	{"time_entries", "id,task_id,started_at,ended_at,seconds,focus_segment_id,quest_id", "id"},
	{"recurrence_rules", "id,task_id,rule,next_day,anchor_day", "id"},
	{"dependencies", "task_id,requires", "task_id,requires"},
	{"imported_tasks", "source,external_id,task_id,baseline", "source,external_id"},
	{"settings", "key,value", "key"},
	{"time_blocks", "id,task_id,start_unix,end_unix", "id"},
	{"recurrence_occurrences", "template_id,day,task_id", "template_id,day"},
	{"focus_sessions", "id,task_id,started_at,stopped_at", "id"},
	{"focus_segments", "id,session_id,started_at,ended_at", "id"},
	{"sqlite_sequence", "name,seq", "name"},
}

func verifyExportSchema(conn *sql.DB) error {
	for _, table := range exportTables {
		rows, err := conn.Query("SELECT " + table.columns + " FROM " + table.name + " LIMIT 0")
		if err != nil {
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return nil
}

type ExportTable struct {
	Name    string
	Columns []string
	Rows    [][]any
}

func (d *DB) Export() (int, []ExportTable, error) {
	tx, err := d.Conn.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return 0, nil, err
	}
	tables := make([]ExportTable, 0, len(exportTables))
	for _, spec := range exportTables {
		table, err := readExportTable(tx, spec.name, spec.order)
		if err != nil {
			return 0, nil, fmt.Errorf("export %s: %w", spec.name, err)
		}
		tables = append(tables, table)
	}
	return version, tables, tx.Commit()
}

func readExportTable(tx *sql.Tx, name, order string) (ExportTable, error) {
	t := ExportTable{Name: name}
	rows, err := tx.Query("SELECT * FROM " + name + " ORDER BY " + order)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	t.Columns, err = rows.Columns()
	if err != nil {
		return t, err
	}
	for rows.Next() {
		values := make([]any, len(t.Columns))
		dest := make([]any, len(t.Columns))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return t, err
		}
		for i, name := range t.Columns {
			if number, ok := values[i].(int64); name == "done" && ok {
				values[i] = number != 0
			}
		}
		t.Rows = append(t.Rows, values)
	}
	return t, rows.Err()
}
