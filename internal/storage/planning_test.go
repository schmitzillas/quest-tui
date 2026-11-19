package storage

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

func TestRecurrencePersistedAndIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recurrence.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	template, err := db.AddTask(domain.Task{Day: "2026-01-31", Title: "Monthly review", EstimateMin: 30})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetRecurrence(template, domain.Monthly); err != nil {
		t.Fatal(err)
	}
	until := time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC)
	if err := db.ExpandRecurrences(until); err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2026-02-28", "2026-03-31", "2026-04-30"} {
		tasks, err := db.Tasks(day)
		if err != nil || len(tasks) != 1 || !tasks[0].Recurring || tasks[0].EstimateMin != 30 {
			t.Fatalf("%s: tasks=%+v err=%v", day, tasks, err)
		}
		if day == "2026-03-31" {
			if err := db.DeleteTask(tasks[0].ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for _, rule := range []domain.Frequency{"off", domain.Monthly} {
		if err := reopened.SetRecurrence(template, rule); err != nil {
			t.Fatal(err)
		}
	}
	if err := reopened.ExpandRecurrences(until); err != nil {
		t.Fatal(err)
	}
	tasks, err := reopened.Tasks("")
	if err != nil || len(tasks) != 3 {
		t.Fatalf("tasks=%+v err=%v", tasks, err)
	}
}

func TestReorderAndCalendarKeepActualTime(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "calendar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const day = "2026-01-01"
	first, err := db.AddTask(domain.Task{Day: day, Title: "First"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.AddTask(domain.Task{Day: day, Title: "Second"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.ReorderTask(second, -1, false); err != nil {
		t.Fatal(err)
	}
	tasks, err := db.Tasks(day)
	if err != nil || len(tasks) != 2 || tasks[0].ID != second {
		t.Fatalf("tasks=%+v err=%v", tasks, err)
	}
	start := time.Date(2026, 1, 1, 23, 45, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	block, err := db.SaveBlock(domain.TimeBlock{TaskID: first, Start: start, End: end})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.LogInterval(first, start, end); err != nil {
		t.Fatal(err)
	}
	midnight := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	items, err := db.CalendarItems(midnight, midnight.AddDate(0, 0, 1))
	if err != nil || len(items) != 2 || items[0].Actual || !items[1].Actual {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	if _, err := db.SaveBlock(domain.TimeBlock{ID: block, TaskID: first, Start: start.AddDate(0, 0, 2), End: end.AddDate(0, 0, 2)}); err != nil {
		t.Fatal(err)
	}
	if err := db.MoveTask(first, "2026-01-03"); err != nil {
		t.Fatal(err)
	}
	items, err = db.CalendarItems(midnight, midnight.AddDate(0, 0, 1))
	if err != nil || len(items) != 1 || !items[0].Actual || !items[0].Start.Equal(start) {
		t.Fatalf("actual after move=%+v err=%v", items, err)
	}
}
