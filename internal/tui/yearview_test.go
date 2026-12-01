package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func yearModel(t *testing.T, width, height int) model {
	t.Helper()
	m := mouseModel(t, width, height)
	// 3h quest work on Nov 30 (task 1 belongs to the quest), 1h other work on Nov 24.
	for _, e := range []struct {
		task  int64
		start time.Time
		hours int
	}{
		{1, time.Date(2026, 11, 30, 9, 0, 0, 0, time.Local), 3},
		{2, time.Date(2026, 11, 24, 14, 0, 0, 0, time.Local), 1},
	} {
		if err := m.db.LogInterval(e.task, e.start, e.start.Add(time.Duration(e.hours)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	m = press(t, m, "6", "y")
	return m
}

func TestYearViewShowsAllMonthsAndTotals(t *testing.T) {
	for _, size := range [][2]int{{80, 30}, {120, 42}} {
		m := yearModel(t, size[0], size[1])
		if !m.reviewYear || len(m.yearReview.Days) != 365 {
			t.Fatalf("y should switch to the year: %v %d", m.reviewYear, len(m.yearReview.Days))
		}
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) != size[1] {
			t.Fatalf("%v: %d lines", size, len(lines))
		}
		for i, line := range lines {
			if ansi.StringWidth(line) > size[0] {
				t.Fatalf("%v line %d too wide", size, i)
			}
		}
		view := ansi.Strip(m.View().Content)
		for _, want := range []string{"YEAR 2026", "DECEMBER", "Quest work 3h", "Other 1h", "2 days with work"} {
			if !strings.Contains(view, want) {
				t.Fatalf("%v: missing %q:\n%s", size, want, view)
			}
		}
	}
}

func TestYearKeysMoveAndOpenDay(t *testing.T) {
	m := yearModel(t, 120, 42)
	m = press(t, m, "h", "k") // Dec 1 → Nov 30 → Nov 23
	if m.day.Format("2006-01-02") != "2026-11-23" {
		t.Fatalf("h/k should move by day and week: %s", m.day.Format("2006-01-02"))
	}
	m = press(t, m, "j", "enter") // → Nov 30
	if m.tab != tabCalendar || !m.calendarDayView || m.day.Format("2006-01-02") != "2026-11-30" || m.calendarMin != 9*60 {
		t.Fatalf("Enter should open the day view at the first work: tab %d day %s min %d", m.tab, m.day.Format("2006-01-02"), m.calendarMin)
	}
	if item, ok := m.selectedCalendarItem(); !ok || !item.Actual {
		t.Fatalf("the worked entry should be under the cursor: %+v", item)
	}
}

func TestClickOnYearDayOpensCalendar(t *testing.T) {
	m := yearModel(t, 120, 42)
	m = clickOn(t, m, "yday:2026-11-24")
	if m.tab != tabCalendar || !m.calendarDayView || m.day.Format("2006-01-02") != "2026-11-24" || m.calendarMin != 14*60 {
		t.Fatalf("click should open Nov 24 at 14:00: tab %d %s %d", m.tab, m.day.Format("2006-01-02"), m.calendarMin)
	}
}

func TestYearSwitchesYearsAndBack(t *testing.T) {
	m := yearModel(t, 120, 42)
	m = press(t, m, "[")
	if m.yearReview.Year != 2025 || len(m.yearReview.Days) != 365 || m.yearReview.WorkDays != 0 {
		t.Fatalf("[ should show 2025: %+v", m.yearReview.Year)
	}
	m = press(t, m, "y")
	if m.reviewYear || !strings.Contains(ansi.Strip(m.View().Content), "WEEKLY REVIEW") {
		t.Fatal("y should return to the week")
	}
}
