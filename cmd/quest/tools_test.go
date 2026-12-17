package main

import (
	"github.com/schmitzillas/quest-tui/internal/storage"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPlanningWorkflow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mission.db")
	feed := filepath.Join(dir, "feed.csv")
	busy := filepath.Join(dir, "busy.csv")
	day := time.Now().AddDate(0, 0, 2).Format("2006-01-02")
	if e := os.WriteFile(feed, []byte("a,A,"+day+",60,false\nb,B,"+day+",20,false\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(busy, []byte(day+"T09:00:00Z,"+day+"T10:00:00Z\n"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, a := range [][]string{{"sync", "test", feed}, {"sync", "test", feed}, {"depends", "2", "1"}, {"blocked"}, {"busy", busy}, {"plan", day}, {"plan", day, "--roll", "--apply"}, {"template", "save", "morning", "1"}, {"template", "use", "morning", day}, {"unblock", "2", "1"}, {"--json", "blocked"}, {"--json", "plan", day}} {
		if e := run(append([]string{"--db", path}, a...)); e != nil {
			t.Fatal(a, e)
		}
	}
	db, e := storage.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tasks, e := db.Tasks("")
	if e != nil || len(tasks) != 3 {
		t.Fatal(tasks, e)
	}
	for _, task := range tasks {
		if (task.ID == 2) != (task.StartAt == "") {
			t.Fatal(task)
		}
	}
	if e = db.Dependency(1, 2, false); e != nil {
		t.Fatal(e)
	}
	if db.Dependency(2, 1, false) == nil {
		t.Fatal("cycle")
	}
}
