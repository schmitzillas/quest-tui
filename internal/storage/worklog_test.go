package storage

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

func worklogDB(t *testing.T) (*DB, int64) {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "worklog.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	id, err := db.AddTask(domain.Task{Title: "Report", Day: "2026-11-30"})
	if err != nil {
		t.Fatal(err)
	}
	return db, id
}

func TestEditAndDeleteWorkEntriesWithRestore(t *testing.T) {
	db, task := worklogDB(t)
	start := time.Now().Add(-20 * time.Hour).Truncate(time.Second)
	if err := db.LogInterval(task, start, start.Add(14*time.Hour)); err != nil {
		t.Fatal(err)
	}
	entries, err := db.WorkEntries(start.Add(-time.Hour), time.Now())
	if err != nil || len(entries) != 1 || entries[0].Seconds != 14*3600 {
		t.Fatalf("entries %+v %v", entries, err)
	}
	id := entries[0].ID
	restore, err := db.UpdateWorkEntry(id, start, start.Add(90*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if entry, _ := db.WorkEntry(id); entry.Seconds != 5400 || !entry.End.Equal(start.Add(90*time.Minute)) {
		t.Fatalf("not corrected: %+v", entry)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if entry, _ := db.WorkEntry(id); entry.Seconds != 14*3600 {
		t.Fatalf("restore failed: %+v", entry)
	}
	if _, err := db.UpdateWorkEntry(id, start, start); err == nil {
		t.Fatal("empty interval must be rejected")
	}
	if _, err := db.UpdateWorkEntry(id, start, time.Now().Add(time.Hour)); err == nil {
		t.Fatal("future end must be rejected")
	}

	if _, err := db.DeleteWorkEntry(id); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteTask(task); err != nil {
		t.Fatalf("a task without booked time should be deletable again: %v", err)
	}
}

func TestDeleteWorkEntryRestoresSameRow(t *testing.T) {
	db, task := worklogDB(t)
	start := time.Now().Add(-3 * time.Hour).Truncate(time.Second)
	if err := db.LogInterval(task, start, start.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	entries, _ := db.WorkEntries(start, time.Now())
	restore, err := db.DeleteWorkEntry(entries[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := db.WorkEntries(start, time.Now()); len(left) != 0 {
		t.Fatal("entry should be gone")
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if back, _ := db.WorkEntries(start, time.Now()); len(back) != 1 || back[0].ID != entries[0].ID {
		t.Fatalf("restored %+v", back)
	}
}

func TestStopFocusAtBooksOnlyUntilTheRealEnd(t *testing.T) {
	db, task := worklogDB(t)
	start := time.Now().Add(-15 * time.Hour)
	if err := db.startFocusAt(task, start); err != nil {
		t.Fatal(err)
	}
	// Paused after 2h, resumed 10h later and forgotten.
	if _, err := db.changeFocusAt(domain.FocusPause, 0, start.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.changeFocusAt(domain.FocusResume, 0, start.Add(12*time.Hour)); err != nil {
		t.Fatal(err)
	}
	seconds, err := db.StopFocusAt(0, start.Add(3*time.Hour), true)
	if err != nil {
		t.Fatal(err)
	}
	if seconds != 2*3600 {
		t.Fatalf("booked %ds, want 2h (the resumed segment began after the real end)", seconds)
	}
	if _, err := db.ActiveFocus(); err == nil {
		t.Fatal("session should be closed")
	}
	if got, _ := db.Task(task); !got.Done {
		t.Fatal("complete should mark the task done")
	}
	entries, _ := db.WorkEntries(start.Add(-time.Hour), time.Now())
	if len(entries) != 1 || entries[0].Seconds != 2*3600 {
		t.Fatalf("entries %+v", entries)
	}
}

func TestStopFocusAtRejectsTimesBeforeStart(t *testing.T) {
	db, task := worklogDB(t)
	start := time.Now().Add(-time.Hour)
	if err := db.startFocusAt(task, start); err != nil {
		t.Fatal(err)
	}
	if _, err := db.StopFocusAt(0, start.Add(-time.Minute), false); err == nil {
		t.Fatal("an end before the start must fail")
	}
	if _, err := db.ActiveFocus(); err != nil {
		t.Fatal("a failed stop must keep the session")
	}
}

func TestDiscardFocusBooksNothing(t *testing.T) {
	db, task := worklogDB(t)
	start := time.Now().Add(-9 * time.Hour)
	if err := db.startFocusAt(task, start); err != nil {
		t.Fatal(err)
	}
	if err := db.DiscardFocus(0); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ActiveFocus(); err == nil {
		t.Fatal("session should be gone")
	}
	if entries, _ := db.WorkEntries(start.Add(-time.Hour), time.Now()); len(entries) != 0 {
		t.Fatalf("nothing should be booked: %+v", entries)
	}
	if err := db.DeleteTask(task); err != nil {
		t.Fatalf("task should be deletable: %v", err)
	}
}
