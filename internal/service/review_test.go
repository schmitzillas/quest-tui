package service

import (
	"path/filepath"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/storage"
)

func TestReviewCountsStoredWorkAndSplitsAtWeekBoundary(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "review.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	s := Service{DB: db}
	if err := s.SetWeeklyGoal("2h"); err != nil {
		t.Fatal(err)
	}
	quest, err := db.AddQuest("Project")
	if err != nil {
		t.Fatal(err)
	}
	qTask, err := db.AddTask(domain.Task{Title: "Write", QuestID: &quest, Day: "2026-01-05", EstimateMin: 60})
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.AddTask(domain.Task{Title: "Admin", Day: "2026-01-05", EstimateMin: 30})
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 1, 5, 0, 0, 0, 0, loc)
	if _, err := db.SaveBlock(domain.TimeBlock{TaskID: qTask, Start: monday.Add(-time.Hour), End: monday.Add(90 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if err := db.LogInterval(qTask, monday.Add(-30*time.Minute), monday.Add(95*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := db.LogInterval(other, monday.Add(2*time.Hour), monday.Add(150*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := db.StartFocus(other); err != nil {
		t.Fatal(err)
	}

	// The old booking keeps the quest attribution after its task is unlinked.
	task, err := db.Task(qTask)
	if err != nil {
		t.Fatal(err)
	}
	task.QuestID = nil
	if err := db.UpdateTask(task); err != nil {
		t.Fatal(err)
	}

	r, err := s.Review(monday)
	if err != nil {
		t.Fatal(err)
	}
	if r.QuestSeconds != 95*60 || r.OtherSeconds != 30*60 || r.Planned != 120*60 ||
		r.GoalSeconds != 120*60 || r.GoalProgress(r.GoalSeconds) != 79 || r.QuestShare() != 76 || r.Delta() != 5*60 {
		t.Fatalf("incorrect week totals: %+v", r)
	}
	if len(r.Days) != 7 || r.Days[0].WorkTotals != r.WorkTotals || r.Days[1].Actual() != 0 {
		t.Fatalf("incorrect day totals: %+v", r.Days)
	}
	if len(r.History) != 4 || r.History[2].QuestSeconds != 30*60 || r.History[2].Planned != 60*60 {
		t.Fatalf("incorrect history: %+v", r.History)
	}
	if len(r.Quests) != 1 || r.Quests[0].ID != quest || r.Quests[0].Seconds != 95*60 {
		t.Fatalf("incorrect quest attribution: %+v", r.Quests)
	}
	if len(r.Tasks) != 2 {
		t.Fatalf("incorrect task comparison: %+v", r.Tasks)
	}
	for _, task := range r.Tasks {
		if task.ID == qTask && (task.Estimate != 60*60 || task.Actual-task.Estimate != 35*60) {
			t.Fatalf("incorrect estimate delta: %+v", task)
		}
	}
	progress, err := s.QuestProgress(monday)
	if err != nil || len(progress) != 1 || progress[0].TotalSeconds != 125*60 || progress[0].PreviousWeek != 30*60 ||
		progress[0].WeekSeconds != 95*60 || len(progress[0].Tasks) != 0 {
		t.Fatalf("incorrect quest progress: %+v, error=%v", progress, err)
	}
	today, week, err := s.CurrentWork(monday)
	if err != nil || today != 125*60 || week != 95*60 {
		t.Fatalf("incorrect Home totals: today=%d week=%d error=%v", today, week, err)
	}
}

func TestSplitDaysAcrossDSTPreservesSeconds(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 3, 28, 23, 30, 0, 0, loc)
	end := time.Date(2026, 3, 30, 0, 15, 0, 0, loc)
	seconds := int64(end.Sub(start) / time.Second)
	var got []int64
	splitDays(start, end, start, end, seconds, func(_ time.Time, value int64) { got = append(got, value) })
	if len(got) != 3 || got[0] != 1800 || got[1] != 23*3600 || got[2] != 900 || got[0]+got[1]+got[2] != seconds {
		t.Fatalf("wrong civil day split: %v", got)
	}
}

func TestEmptyReviewAndGoalValidation(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := Service{DB: db}
	for _, input := range []string{"0", "-2h", "169h", "12s", "garbage"} {
		if err := s.SetWeeklyGoal(input); err == nil {
			t.Errorf("accepted invalid goal %q", input)
		}
	}
	r, err := s.Review(time.Now())
	if err != nil || r.GoalSeconds != 20*3600 || r.Actual() != 0 || r.Planned != 0 || len(r.Quests) != 0 || len(r.Days) != 7 {
		t.Fatalf("empty report = %+v, error=%v", r, err)
	}
}

func TestYearSplitsAtMidnightAndFindsBestDay(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "year.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := Service{DB: db}
	quest, _ := db.AddQuest("Book")
	questTask, _ := db.AddTask(domain.Task{Title: "Write", Day: "2025-03-14", QuestID: &quest})
	otherTask, _ := db.AddTask(domain.Task{Title: "Taxes", Day: "2025-03-14"})
	loc := time.Local
	at := func(m time.Month, d, h int) time.Time { return time.Date(2025, m, d, h, 0, 0, 0, loc) }
	for _, e := range []struct {
		task       int64
		start, end time.Time
	}{
		{questTask, at(3, 14, 9), at(3, 14, 15)},  // 6h quest
		{otherTask, at(3, 14, 16), at(3, 14, 17)}, // 1h other
		{questTask, at(12, 31, 22), at(12, 31, 23)},
		{questTask, at(6, 1, 22), at(6, 2, 2)}, // across midnight: 2h + 2h
	} {
		if err := db.LogInterval(e.task, e.start, e.end); err != nil {
			t.Fatal(err)
		}
	}
	year, err := svc.Year(2025, loc)
	if err != nil {
		t.Fatal(err)
	}
	if len(year.Days) != 365 || year.Days[0].Date.Format(DayLayout) != "2025-01-01" {
		t.Fatalf("days: %d first %v", len(year.Days), year.Days[0].Date)
	}
	if year.QuestSeconds != 11*3600 || year.OtherSeconds != 3600 || year.WorkDays != 4 {
		t.Fatalf("totals %+v workdays %d", year.WorkTotals, year.WorkDays)
	}
	if year.Best.Date.Format(DayLayout) != "2025-03-14" || year.Best.Actual() != 7*3600 {
		t.Fatalf("best %+v", year.Best)
	}
	june1 := year.Days[151]
	if june1.Date.Format(DayLayout) != "2025-06-01" || june1.QuestSeconds != 2*3600 {
		t.Fatalf("midnight split: %+v", june1)
	}
}
