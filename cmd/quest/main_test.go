package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/schmitzillas/quest-tui/internal/storage"
)

func TestCLISharedDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cli.db")
	for _, command := range [][]string{
		{"quest", "add", "Project"},
		{"add", "Draft today 09:00 30m #1"},
		{"done", "1"},
	} {
		if err := run(append([]string{"--db", path}, command...)); err != nil {
			t.Fatalf("%v: %v", command, err)
		}
	}
	db, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	task, err := db.Task(1)
	if err != nil || task.Title != "Draft" || !task.Done || task.QuestName != "Project" || task.EstimateMin != 30 {
		t.Fatalf("task = %+v, error = %v", task, err)
	}
}

func TestHelpDoesNotCreateDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "help.db")
	if err := run([]string{"--db", path, "--help"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat database after help = %v, want missing file", err)
	}
}

func TestCLIInboxEditingAndScheduling(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.db")
	for _, command := range [][]string{
		{"quest", "add", "Project"},
		{"quest", "edit", "1", "--name", "Renamed"},
		{"add", "Unscheduled"},
		{"add", "Scheduled", "--date", "2026-11-17"},
		{"task", "edit", "1", "--title", "Edited", "--notes", "Details", "--quest", "1", "--minutes", "90"},
	} {
		if err := run(append([]string{"--db", path}, command...)); err != nil {
			t.Fatalf("%v: %v", command, err)
		}
	}
	db, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	inbox, err := db.Inbox()
	if err != nil || len(inbox) != 1 {
		t.Fatalf("inbox = %+v, error = %v", inbox, err)
	}
	task := inbox[0]
	if task.Title != "Edited" || task.Notes != "Details" || task.QuestName != "Renamed" || task.EstimateMin != 90 {
		t.Fatalf("task = %+v", task)
	}
	if err := run([]string{"--db", path, "task", "move", "1", "2026-11-18"}); err != nil {
		t.Fatal(err)
	}
	tasks, err := db.Tasks("2026-11-18")
	if err != nil || len(tasks) != 1 || tasks[0].ID != task.ID {
		t.Fatalf("scheduled = %+v, error = %v", tasks, err)
	}
}

func TestCLIFocusLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "focus.db")
	for _, command := range [][]string{
		{"add", "Write"},
		{"focus", "1"},
		{"focus", "pause"},
		{"focus", "status"},
		{"focus", "resume"},
		{"focus", "complete"},
	} {
		if err := run(append([]string{"--db", path}, command...)); err != nil {
			t.Fatalf("%v: %v", command, err)
		}
	}
	db, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	task, err := db.Task(1)
	if err != nil || !task.Done {
		t.Fatalf("task = %+v, error = %v", task, err)
	}
}

func TestCLIReviewAndQuestBudget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.db")
	for _, command := range [][]string{
		{"quest", "add", "Project"},
		{"quest", "edit", "1", "--budget", "12h30m", "--icon", "★"},
		{"review", "goal", "6h"},
		{"quest", "complete", "1"},
		{"quest", "archive", "1"},
		{"quest", "restore", "1"},
		{"quest", "progress", "1"},
		{"review", "2026-01-05"},
	} {
		if err := run(append([]string{"--db", path}, command...)); err != nil {
			t.Fatalf("%v: %v", command, err)
		}
	}
	db, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	quests, err := db.Quests()
	if err != nil || len(quests) != 1 || quests[0].BudgetMin != 750 || quests[0].CompletedAt == "" ||
		quests[0].ArchivedAt != "" || quests[0].Icon != "★" {
		t.Fatalf("quests=%+v err=%v", quests, err)
	}
	goal, err := db.WeeklyGoal()
	if err != nil || goal != 360 {
		t.Fatalf("goal=%d err=%v", goal, err)
	}
}
