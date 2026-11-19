package storage

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

func TestFocusPauseResumeAfterReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "focus.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	taskID, err := db.AddTask(domain.Task{Title: "Write"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	if err := db.startFocusAt(taskID, start); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteTask(taskID); err == nil {
		t.Fatal("deleted task during active focus")
	}
	pause := start.Add(30*time.Minute + 500*time.Millisecond)
	if _, err := db.changeFocusAt(domain.FocusPause, 0, pause); err != nil {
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
	resume := pause.Add(20 * time.Minute)
	session, err := reopened.ActiveFocus()
	if err != nil || !session.Paused() || session.Elapsed(resume) != pause.Sub(start) {
		t.Fatalf("paused session = %+v, error = %v", session, err)
	}
	if _, err := reopened.changeFocusAt(domain.FocusResume, session.ID, pause.Add(-time.Second)); err == nil {
		t.Fatal("clock regression accepted")
	}
	if _, err := reopened.changeFocusAt(domain.FocusResume, session.ID, resume); err != nil {
		t.Fatal(err)
	}
	end := resume.Add(15*time.Minute + 500*time.Millisecond)
	seconds, err := reopened.changeFocusAt(domain.FocusComplete, session.ID, end)
	if err != nil || seconds != 2701 {
		t.Fatalf("tracked seconds = %d, error = %v", seconds, err)
	}
	items, err := reopened.CalendarItems(start, end.Add(time.Minute))
	if err != nil || len(items) != 2 || !items[0].End.Equal(pause) || !items[1].Start.Equal(resume) {
		t.Fatalf("booked work = %+v, error = %v", items, err)
	}
	task, err := reopened.Task(taskID)
	if err != nil || !task.Done {
		t.Fatalf("task = %+v, error = %v", task, err)
	}
	if err := reopened.DeleteTask(taskID); err == nil {
		t.Fatal("deleted task with tracked time")
	}
	if _, err := reopened.StopFocus(); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("second stop returned %v", err)
	}
}

func TestConcurrentFocusStopBooksOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concurrent.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	taskID, err := first.AddTask(domain.Task{Title: "Write"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	start := now.Add(-10 * time.Minute)
	if err := first.startFocusAt(taskID, start); err != nil {
		t.Fatal(err)
	}
	if err := second.StartFocus(taskID); err == nil {
		t.Fatal("started a second session")
	}
	results := make(chan error, 2)
	for _, db := range []*DB{first, second} {
		go func() {
			_, err := db.changeFocusAt(domain.FocusStop, 0, now)
			results <- err
		}()
	}
	var successes, noSession int
	for range 2 {
		switch err := <-results; {
		case err == nil:
			successes++
		case errors.Is(err, sql.ErrNoRows):
			noSession++
		default:
			t.Fatal(err)
		}
	}
	items, err := first.CalendarItems(start, now)
	if successes != 1 || noSession != 1 || err != nil || len(items) != 1 {
		t.Fatalf("successes=%d noSession=%d items=%+v err=%v", successes, noSession, items, err)
	}
}

func TestMigrationRecoversLegacyRunningFocus(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	for _, migration := range migrations[:2] {
		for _, stmt := range migration {
			if _, err := legacy.Exec(stmt); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := legacy.Exec(`INSERT INTO tasks(id,title,day,created_at) VALUES(4,'Project','','2026-06-01T08:00:00Z');
		INSERT INTO time_entries(id,task_id,started_at,ended_at,seconds)
		VALUES(11,4,'2026-06-01T08:00:00Z','2026-06-01T08:30:00Z',1800),
		      (12,4,'2026-06-01T09:00:00Z',NULL,0)`); err != nil {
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
	start := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	session, err := db.ActiveFocus()
	if err != nil || session.TaskID != 4 || !session.RunningSince.Equal(start) {
		t.Fatalf("migrated session = %+v, error = %v", session, err)
	}
	end := start.Add(time.Hour)
	if _, err := db.changeFocusAt(domain.FocusStop, session.ID, end); err != nil {
		t.Fatal(err)
	}
	items, err := db.CalendarItems(start.Add(-time.Hour), end)
	if err != nil || len(items) != 2 || items[0].ID != 11 {
		t.Fatalf("migrated actual entries = %+v, error = %v", items, err)
	}
}

func TestFocusSwitchRollsBackForMissingTask(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "switch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	first, err := db.AddTask(domain.Task{Title: "First"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.AddTask(domain.Task{Title: "Second"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(-time.Minute)
	if err := db.startFocusAt(first, start); err != nil {
		t.Fatal(err)
	}
	session, err := db.ActiveFocus()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SwitchFocus(second+1, session.ID); err == nil {
		t.Fatal("switched to a missing task")
	}
	active, err := db.ActiveFocus()
	if err != nil || active.ID != session.ID || active.Paused() {
		t.Fatalf("session after failed switch = %+v, error = %v", active, err)
	}
	if err := db.SwitchFocus(second, session.ID); err != nil {
		t.Fatal(err)
	}
	active, err = db.ActiveFocus()
	if err != nil || active.TaskID != second || active.ID == session.ID {
		t.Fatalf("session after switch = %+v, error = %v", active, err)
	}
	if _, err := db.ChangeFocus(domain.FocusStop, session.ID); err == nil {
		t.Fatal("stale stop accepted")
	}
	items, err := db.CalendarItems(start, time.Now())
	if err != nil || len(items) != 1 || items[0].TaskID != first {
		t.Fatalf("actual work after switch = %+v, error = %v", items, err)
	}
}
