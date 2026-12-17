package storage

import (
	"github.com/schmitzillas/quest-tui/internal/domain"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConcurrentRestoreAndBatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mission.db")
	a, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	b, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	id, e := a.AddTask(domain.Task{Title: "old"})
	if e != nil {
		t.Fatal(e)
	}
	undo, e := a.DeleteTaskRestorable(id)
	if e != nil {
		t.Fatal(e)
	}
	rev, e := a.Revision()
	if e != nil {
		t.Fatal(e)
	}
	newID, e := b.AddTask(domain.Task{Title: "new"})
	if e != nil || newID != id {
		t.Fatal(newID, e)
	}
	if e = a.Batch(rev, []domain.Task{{ID: id}}, "delete"); e == nil {
		t.Fatal("stale batch")
	}
	if undo() == nil {
		t.Fatal("overwritten")
	}
	if task, e := a.Task(id); e != nil || task.Title != "new" {
		t.Fatal(task, e)
	}
	if e = b.DeleteTask(id); e != nil {
		t.Fatal(e)
	}
	if e = undo(); e != nil {
		t.Fatal(e)
	}
}
func TestDailyRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mission.db")
	db, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	for i := 0; i < 10; i++ {
		if e = db.DailyBackup(path, time.Date(2026, 1, i+1, 0, 0, 0, 0, time.UTC)); e != nil {
			t.Fatal(e)
		}
	}
	files, e := os.ReadDir(path + ".backups")
	if e != nil || len(files) != 7 || files[0].Name() != "mission-2026-01-04.db" {
		t.Fatal(files, e)
	}
}
func TestSyncConflictRollsBack(t *testing.T) {
	db, e := Open(filepath.Join(t.TempDir(), "sync.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a := ExternalTask{Key: "a", Title: "Original"}
	if e = db.SyncTasks("x", []ExternalTask{a}); e != nil {
		t.Fatal(e)
	}
	a.Title = "Updated"
	if e = db.SyncTasks("x", []ExternalTask{a}); e != nil {
		t.Fatal(e)
	}
	if e = db.SetDone(1, true); e != nil {
		t.Fatal(e)
	}
	a.Title = "Conflict"
	if db.SyncTasks("x", []ExternalTask{{Key: "b", Title: "B"}, a}) == nil {
		t.Fatal("conflict ignored")
	}
	tasks, e := db.Tasks("")
	if e != nil || len(tasks) != 1 || !tasks[0].Done || tasks[0].Title != "Updated" {
		t.Fatal(tasks, e)
	}
}
