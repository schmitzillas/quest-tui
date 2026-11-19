package storage

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

func TestBackupAndRestorePreserveLiveWALData(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "live.db")
	backup := filepath.Join(dir, "backup #1.sqlite3")
	restored := filepath.Join(dir, "recovered.db")
	db, err := Open(live)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	questID, err := db.AddQuest("Project")
	if err != nil {
		t.Fatal(err)
	}
	taskID, err := db.AddTask(domain.Task{Title: "Write", Day: "2026-11-18", QuestID: &questID})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(-time.Hour)
	if err := db.LogInterval(taskID, now.Add(-time.Minute), now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveBlock(domain.TimeBlock{TaskID: taskID, Start: now, End: now.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetRecurrence(taskID, domain.Weekly); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWeeklyGoal(480); err != nil {
		t.Fatal(err)
	}
	if err := db.startFocusAt(taskID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.changeFocusAt(domain.FocusPause, 0, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	originalVersion, original, err := db.Export()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Backup(backup); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWeeklyGoal(490); err != nil {
		t.Fatal(err)
	}
	if err := db.Backup(backup); err == nil {
		t.Fatal("overwrote an existing backup")
	}
	if err := Restore(backup, live); err == nil {
		t.Fatal("overwrote the live database")
	}
	if err := Restore(backup, restored); err != nil {
		t.Fatal(err)
	}
	copyDB, err := Open(restored)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	version, copyData, err := copyDB.Export()
	if err != nil || originalVersion != version || !reflect.DeepEqual(original, copyData) {
		t.Fatalf("snapshot did not round-trip: version=%d err=%v; data=%+v", version, err, copyData)
	}
	active, err := copyDB.ActiveFocus()
	if err != nil || !active.Paused() || active.Worked != time.Minute {
		t.Fatalf("recovered focus = %+v, error = %v", active, err)
	}
	liveGoal, err := db.WeeklyGoal()
	if err != nil || liveGoal != 490 {
		t.Fatalf("original database changed: goal=%d error=%v", liveGoal, err)
	}
}

func TestRestoreRejectsUnrelatedDatabase(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "other.db")
	target := filepath.Join(dir, "restored.db")
	conn, err := sql.Open("sqlite", source)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`CREATE TABLE unrelated (id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if err := Restore(source, target); err == nil {
		t.Fatal("accepted an unrelated database")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("failed restore left a database: %v", err)
	}
}

func TestRestoreMigratesOriginalSchema(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "legacy.db")
	target := filepath.Join(dir, "restored.db")
	conn, err := sql.Open("sqlite", source)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, stmt := range migrations[0] {
		if _, err := conn.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.Exec(`PRAGMA user_version=0`); err != nil {
		t.Fatal(err)
	}
	if err := Restore(source, target); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := conn.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 0 {
		t.Fatalf("source changed: version=%d error=%v", version, err)
	}
}
