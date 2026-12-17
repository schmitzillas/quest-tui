package storage

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
	_ "modernc.org/sqlite"
)

type DB struct{ Conn *sql.DB }

func DefaultPath() (string, error) {
	if p := os.Getenv("QUEST_DB"); p != "" {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(base, "quest-tui", "quest.db"), nil
	}
	if x := os.Getenv("XDG_DATA_HOME"); runtime.GOOS != "darwin" && filepath.IsAbs(x) {
		return filepath.Join(x, "quest-tui", "quest.db"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "quest-tui", "quest.db"), nil
	}
	return filepath.Join(home, ".local", "share", "quest-tui", "quest.db"), nil
}
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	dsn, err := sqliteURI(path)
	if err != nil {
		return nil, err
	}
	conn, err := sql.Open("sqlite", dsn+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		conn.Close()
		return nil, fmt.Errorf("database setup: %w", err)
	}
	if err := migrate(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("database migration: %w", err)
	}
	return &DB{conn}, nil
}

func sqliteURI(path string) (string, error) {
	if path == ":memory:" {
		return "file::memory:", nil
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(absolute)}
	if runtime.GOOS == "windows" {
		switch {
		case strings.HasPrefix(uri.Path, "//"):
			uri.Path = "//" + uri.Path
		case len(filepath.VolumeName(absolute)) == 2:
			uri.Path = "/" + uri.Path
		}
	}
	return uri.String(), nil
}

func migrate(conn *sql.DB) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > len(migrations) {
		return fmt.Errorf("unsupported schema version %d", version)
	}
	for _, migration := range migrations[version:] {
		for _, stmt := range migration {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

var migrations = [][]string{
	{
		// The original schema did not record a version. Adopt existing tables.
		`CREATE TABLE IF NOT EXISTS quests (id INTEGER PRIMARY KEY, name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '', color TEXT NOT NULL DEFAULT '#e86b72', status TEXT NOT NULL DEFAULT 'active', created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS tasks (id INTEGER PRIMARY KEY, quest_id INTEGER REFERENCES quests(id) ON DELETE SET NULL, title TEXT NOT NULL, notes TEXT NOT NULL DEFAULT '', day TEXT NOT NULL, start_at TEXT NOT NULL DEFAULT '', estimate_min INTEGER NOT NULL DEFAULT 0, priority INTEGER NOT NULL DEFAULT 0, done INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS time_entries (id INTEGER PRIMARY KEY, task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE, started_at TEXT NOT NULL, ended_at TEXT, seconds INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS recurrence_rules (id INTEGER PRIMARY KEY, task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE, rule TEXT NOT NULL, next_day TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_day ON tasks(day)`,
		`CREATE INDEX IF NOT EXISTS idx_entries_task ON time_entries(task_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_single_active_focus ON time_entries((1)) WHERE ended_at IS NULL`,
		`PRAGMA user_version = 1`,
	},
	{
		`ALTER TABLE tasks ADD COLUMN sort_position INTEGER`,
		`ALTER TABLE recurrence_rules ADD COLUMN anchor_day TEXT NOT NULL DEFAULT ''`,
		`CREATE UNIQUE INDEX recurrence_task ON recurrence_rules(task_id)`,
		`CREATE TABLE recurrence_occurrences (
			template_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			day TEXT NOT NULL,
			task_id INTEGER REFERENCES tasks(id) ON DELETE SET NULL,
			PRIMARY KEY(template_id,day)
		)`,
		`CREATE INDEX recurrence_occurrence_task ON recurrence_occurrences(task_id)`,
		`CREATE TABLE time_blocks (
			id INTEGER PRIMARY KEY,
			task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			start_unix INTEGER NOT NULL,
			end_unix INTEGER NOT NULL CHECK (end_unix > start_unix)
		)`,
		`CREATE INDEX time_blocks_start ON time_blocks(start_unix)`,
		`PRAGMA user_version = 2`,
	},
	{
		`CREATE TABLE focus_sessions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			started_at TEXT NOT NULL,
			stopped_at TEXT
		)`,
		`CREATE UNIQUE INDEX focus_one_active ON focus_sessions((1)) WHERE stopped_at IS NULL`,
		`CREATE TABLE focus_segments (
			id INTEGER PRIMARY KEY,
			session_id INTEGER NOT NULL REFERENCES focus_sessions(id) ON DELETE CASCADE,
			started_at TEXT NOT NULL,
			ended_at TEXT
		)`,
		`CREATE INDEX focus_segments_session ON focus_segments(session_id,id)`,
		`CREATE UNIQUE INDEX focus_one_open_segment ON focus_segments(session_id) WHERE ended_at IS NULL`,
		`ALTER TABLE time_entries ADD COLUMN focus_segment_id INTEGER REFERENCES focus_segments(id)`,
		`CREATE UNIQUE INDEX time_entries_focus_segment ON time_entries(focus_segment_id) WHERE focus_segment_id IS NOT NULL`,
		`INSERT INTO focus_sessions(task_id,started_at)
			SELECT task_id,started_at FROM time_entries WHERE ended_at IS NULL`,
		`INSERT INTO focus_segments(session_id,started_at)
			SELECT id,started_at FROM focus_sessions`,
		`DELETE FROM time_entries WHERE ended_at IS NULL`,
		`CREATE TRIGGER protect_task_time BEFORE DELETE ON tasks
			WHEN EXISTS (SELECT 1 FROM time_entries WHERE task_id=OLD.id)
				OR EXISTS (SELECT 1 FROM focus_sessions WHERE task_id=OLD.id AND stopped_at IS NULL)
			BEGIN SELECT RAISE(ABORT,'task has tracked time or an active focus session'); END`,
		`PRAGMA user_version = 3`,
	},
	{
		`ALTER TABLE quests ADD COLUMN icon TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE quests ADD COLUMN budget_min INTEGER NOT NULL DEFAULT 0 CHECK (budget_min>=0)`,
		`ALTER TABLE quests ADD COLUMN completed_at TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE quests ADD COLUMN archived_at TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE time_entries ADD COLUMN quest_id INTEGER REFERENCES quests(id) ON DELETE SET NULL`,
		`UPDATE time_entries SET quest_id=(SELECT quest_id FROM tasks WHERE tasks.id=time_entries.task_id)`,
		`CREATE INDEX time_entries_quest ON time_entries(quest_id)`,
		`INSERT INTO settings(key,value) VALUES('weekly_goal_minutes','1200') ON CONFLICT(key) DO NOTHING`,
		`PRAGMA user_version = 4`,
	},
	{
		`CREATE TABLE dependencies(task_id INTEGER REFERENCES tasks(id) ON DELETE RESTRICT, requires INTEGER REFERENCES tasks(id) ON DELETE RESTRICT, PRIMARY KEY(task_id,requires))`,
		`CREATE TABLE imported_tasks(source TEXT, external_id TEXT, task_id INTEGER REFERENCES tasks(id) ON DELETE CASCADE, baseline TEXT NOT NULL, PRIMARY KEY(source,external_id))`,
		`PRAGMA user_version = 5`,
	},
}

func (d *DB) Close() error { return d.Conn.Close() }
func (d *DB) AddQuest(name string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, fmt.Errorf("quest name cannot be empty")
	}
	r, err := d.Conn.Exec(`INSERT INTO quests(name,created_at) VALUES(?,?)`, name, time.Now().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}
func (d *DB) Quests() ([]domain.Quest, error) {
	rows, err := d.Conn.Query(`SELECT id,name,description,color,icon,status,created_at,completed_at,archived_at,budget_min FROM quests
		ORDER BY archived_at<>'',status<>'active',id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Quest
	for rows.Next() {
		var q domain.Quest
		if err := rows.Scan(&q.ID, &q.Name, &q.Description, &q.Color, &q.Icon, &q.Status, &q.CreatedAt, &q.CompletedAt, &q.ArchivedAt, &q.BudgetMin); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}
func (d *DB) CompleteQuest(id int64) error {
	return affected(d.Conn.Exec(`UPDATE quests SET completed_at=CASE WHEN status='completed' THEN completed_at ELSE ? END,
		status='completed' WHERE id=?`, time.Now().UTC().Format(time.RFC3339), id))
}
func (d *DB) ReopenQuest(id int64) error {
	return affected(d.Conn.Exec(`UPDATE quests SET status='active',completed_at='' WHERE id=?`, id))
}

func (d *DB) ArchiveQuest(id int64, archive bool) error {
	stamp := ""
	if archive {
		stamp = time.Now().UTC().Format(time.RFC3339)
	}
	return affected(d.Conn.Exec(`UPDATE quests SET archived_at=? WHERE id=?`, stamp, id))
}

func (d *DB) AddTask(t domain.Task) (int64, error) {
	if err := domain.ValidateTask(t); err != nil {
		return 0, err
	}
	r, err := d.Conn.Exec(`INSERT INTO tasks(quest_id,title,notes,day,start_at,estimate_min,priority,created_at) VALUES(?,?,?,?,?,?,?,?)`, t.QuestID, t.Title, t.Notes, t.Day, t.StartAt, t.EstimateMin, t.Priority, time.Now().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

const taskSelect = `SELECT t.id,t.quest_id,t.title,t.notes,t.day,t.start_at,t.estimate_min,t.priority,t.done,t.created_at,COALESCE(q.name,''), EXISTS(SELECT 1 FROM recurrence_rules r WHERE r.task_id=t.id) OR EXISTS(SELECT 1 FROM recurrence_occurrences o WHERE o.task_id=t.id AND o.template_id<>t.id) FROM tasks t LEFT JOIN quests q ON q.id=t.quest_id`

func (d *DB) UpdateTask(t domain.Task) error {
	if err := domain.ValidateTask(t); err != nil {
		return err
	}
	return affected(d.Conn.Exec(`UPDATE tasks SET quest_id=?,title=?,notes=?,sort_position=CASE WHEN day=? THEN sort_position END,
		day=?,start_at=?,estimate_min=?,priority=? WHERE id=?`,
		t.QuestID, t.Title, t.Notes, t.Day, t.Day, t.StartAt, t.EstimateMin, t.Priority, t.ID))
}

func (d *DB) UpdateQuest(q domain.Quest) error {
	q.Name = strings.TrimSpace(q.Name)
	if q.Name == "" {
		return fmt.Errorf("quest name cannot be empty")
	}
	if q.BudgetMin < 0 || q.BudgetMin > domain.MaxBudgetMinutes {
		return fmt.Errorf("quest budget must be between 0 and %d minutes", domain.MaxBudgetMinutes)
	}
	return affected(d.Conn.Exec(`UPDATE quests SET name=?,description=?,color=?,icon=?,budget_min=? WHERE id=?`,
		q.Name, q.Description, q.Color, strings.TrimSpace(q.Icon), q.BudgetMin, q.ID))
}

func scanTask(rows *sql.Rows) (domain.Task, error) {
	var t domain.Task
	var q sql.NullInt64
	var done int
	err := rows.Scan(&t.ID, &q, &t.Title, &t.Notes, &t.Day, &t.StartAt, &t.EstimateMin, &t.Priority, &done, &t.CreatedAt, &t.QuestName, &t.Recurring)
	if q.Valid {
		t.QuestID = &q.Int64
	}
	t.Done = done != 0
	return t, err
}
func (d *DB) Tasks(day string) ([]domain.Task, error) {
	if day == "" {
		return d.listTasks(taskSelect)
	}
	return d.listTasks(taskSelect+` WHERE t.day=?`, day)
}

func (d *DB) Inbox() ([]domain.Task, error) {
	return d.listTasks(taskSelect + ` WHERE t.day=''`)
}

const taskOrder = `t.done, t.sort_position IS NULL, t.sort_position, t.priority DESC,
	CASE WHEN t.start_at='' THEN 1 ELSE 0 END,t.start_at,t.id`

func (d *DB) listTasks(query string, args ...any) ([]domain.Task, error) {
	query += ` ORDER BY ` + taskOrder
	rows, err := d.Conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Task
	for rows.Next() {
		t, e := scanTask(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (d *DB) Task(id int64) (domain.Task, error) {
	rows, err := d.Conn.Query(taskSelect+` WHERE t.id=?`, id)
	if err != nil {
		return domain.Task{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return domain.Task{}, err
		}
		return domain.Task{}, sql.ErrNoRows
	}
	return scanTask(rows)
}
func affected(r sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
func (d *DB) SetDone(id int64, done bool) error {
	v := 0
	if done {
		v = 1
	}
	r, err := d.Conn.Exec(`UPDATE tasks SET done=? WHERE id=?`, v, id)
	return affected(r, err)
}
func (d *DB) MoveTask(id int64, day string) error {
	if day != "" && !domain.ValidDay(day) {
		return fmt.Errorf("invalid date")
	}
	r, err := d.Conn.Exec(`UPDATE tasks SET sort_position=CASE WHEN day=? THEN sort_position END, day=?, start_at=CASE WHEN ?='' THEN '' ELSE start_at END WHERE id=?`, day, day, day, id)
	return affected(r, err)
}
func (d *DB) DeleteTask(id int64) error {
	r, err := d.Conn.Exec(`DELETE FROM tasks WHERE id=?`, id)
	return affected(r, err)
}
func (d *DB) LogTime(id int64, minutes int) error {
	if minutes <= 0 {
		return fmt.Errorf("minutes must be positive")
	}
	if minutes > 7*24*60 {
		return fmt.Errorf("log up to seven days at a time")
	}
	end := time.Now()
	return d.LogInterval(id, end.Add(-time.Duration(minutes)*time.Minute), end)
}

func (d *DB) LogInterval(id int64, start, end time.Time) error {
	duration := end.Sub(start)
	if duration < time.Second || duration > 7*24*time.Hour || end.After(time.Now()) {
		return fmt.Errorf("log a past interval of one second to seven days")
	}
	return affected(d.Conn.Exec(`INSERT INTO time_entries(task_id,quest_id,started_at,ended_at,seconds)
		SELECT id,quest_id,?,?,? FROM tasks WHERE id=?`,
		start.UTC().Format(time.RFC3339Nano), end.UTC().Format(time.RFC3339Nano), int64(duration/time.Second), id))
}
