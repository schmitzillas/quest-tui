package domain

import (
	"testing"
	"time"
)

func TestWeekStart(t *testing.T) {
	d := time.Date(2026, 11, 18, 18, 0, 0, 0, time.UTC)
	got := WeekStart(d).Format("2006-01-02")
	if got != "2026-11-16" {
		t.Fatal(got)
	}
}
func TestValidateTask(t *testing.T) {
	if ValidateTask(Task{Title: "work", Day: "2026-11-18"}) != nil {
		t.Fatal("valid rejected")
	}
	if ValidateTask(Task{Title: "", Day: "2026-11-18"}) == nil {
		t.Fatal("empty accepted")
	}
	if ValidateTask(Task{Title: "work", Day: "2026-99-18"}) == nil {
		t.Fatal("invalid day accepted")
	}
}
func TestHumanDuration(t *testing.T) {
	if HumanDuration(5400) != "1h 30m" {
		t.Fatal(HumanDuration(5400))
	}
}

func TestNextOccurrence(t *testing.T) {
	friday := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	for rule, days := range map[Frequency]int{Daily: 1, Weekdays: 3, Weekly: 7, Monthly: 30} {
		got, err := NextOccurrence(friday, friday, rule)
		if err != nil || !got.Equal(friday.AddDate(0, 0, days)) {
			t.Errorf("%s: got %s, %v", rule, got, err)
		}
	}
}
