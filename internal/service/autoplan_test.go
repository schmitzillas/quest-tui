package service

import (
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/storage"
	"path/filepath"
	"testing"
	"time"
)

func TestPlanWithCalendar(t *testing.T) {
	db, e := storage.Open(filepath.Join(t.TempDir(), "day.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := Service{DB: db}
	day := time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC)
	for _, task := range []domain.Task{{Title: "yesterday", Day: "2026-03-28"}, {Title: "first", Day: "2026-03-29", Priority: 1, EstimateMin: 60}, {Title: "fixed", Day: "2026-03-29", StartAt: "10:00"}, {Title: "long", Day: "2026-03-29", EstimateMin: 600}} {
		if _, e = db.AddTask(task); e != nil {
			t.Fatal(e)
		}
	}
	if e = db.SetSetting("busy", `[{"Start":"2026-03-29T09:00:00Z","End":"2026-03-29T09:30:00Z"}]`); e != nil {
		t.Fatal(e)
	}
	p, e := s.Plan(day, day, true)
	if e != nil || len(p.Tasks) != 2 || p.Tasks[0].StartAt != "10:30" || p.Tasks[1].StartAt != "09:30" || p.FreeMinutes != 330 || len(p.Waiting) != 1 {
		t.Fatal(p, e)
	}
	if e = db.Batch(p.Revision, p.Tasks, "plan"); e != nil {
		t.Fatal(e)
	}
}
func TestDSTSplit(t *testing.T) {
	loc, e := time.LoadLocation("Europe/Berlin")
	if e != nil {
		t.Skip(e)
	}
	for _, tc := range []struct {
		m      time.Month
		day, h int
	}{{3, 29, 23}, {10, 25, 25}} {
		start := time.Date(2026, tc.m, tc.day, 0, 0, 0, 0, loc)
		end := start.AddDate(0, 0, 1)
		var sum int64
		splitDays(start, end, start, end, int64(end.Sub(start).Seconds()), func(d time.Time, n int64) { sum += n })
		if sum != int64(tc.h*3600) {
			t.Fatal(sum)
		}
	}
}
