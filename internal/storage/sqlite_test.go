package storage

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

func TestOpenMigratesExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	if _, err := legacy.Exec(`CREATE TABLE quests (
		id INTEGER PRIMARY KEY, name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '',
		color TEXT NOT NULL DEFAULT '#e86b72', status TEXT NOT NULL DEFAULT 'active',
		created_at TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`INSERT INTO quests(id, name, created_at)
		VALUES (42, 'Existing quest', '2026-11-18T12:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int
	if err := db.Conn.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != len(migrations) {
		t.Fatalf("schema version = %d, error = %v", version, err)
	}
	quests, err := db.Quests()
	if err != nil || len(quests) != 1 || quests[0].ID != 42 {
		t.Fatalf("quests = %+v, error = %v", quests, err)
	}
	missing := int64(99)
	if _, err := db.AddTask(domain.Task{Title: "Task", Day: "2026-11-18", QuestID: &missing}); err == nil {
		t.Fatal("task with missing quest was accepted")
	}
}

func TestTaskAndFocusSurviveReopening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "focus.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	quest, err := db.AddQuest("Project")
	if err != nil {
		t.Fatal(err)
	}
	id, err := db.AddTask(domain.Task{Title: "Draft", Day: "2026-11-18", QuestID: &quest})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetDone(id, true); err != nil {
		t.Fatal(err)
	}
	if err := db.StartFocus(id); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	task, err := reopened.Task(id)
	if err != nil || !task.Done || task.QuestID == nil || *task.QuestID != quest {
		t.Fatalf("task = %+v, error = %v", task, err)
	}
	session, err := reopened.ActiveFocus()
	if err != nil || session.TaskID != id {
		t.Fatalf("active focus = %+v, error = %v", session, err)
	}
	if _, err := reopened.StopFocus(); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.StopFocus(); err != sql.ErrNoRows {
		t.Fatalf("second stop = %v, want %v", err, sql.ErrNoRows)
	}
}
