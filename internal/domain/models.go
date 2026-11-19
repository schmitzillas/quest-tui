package domain

import (
	"errors"
	"strings"
	"time"
)

type Quest struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
	Icon        string `json:"icon,omitempty"`
	BudgetMin   int    `json:"budget_min,omitempty"`
	CompletedAt string `json:"completed_at,omitempty"`
	ArchivedAt  string `json:"archived_at,omitempty"`
}

type Task struct {
	ID          int64  `json:"id"`
	QuestID     *int64 `json:"quest_id,omitempty"`
	Title       string `json:"title"`
	Notes       string `json:"notes"`
	Day         string `json:"day"`
	StartAt     string `json:"start_at"`
	EstimateMin int    `json:"estimate_min"`
	Priority    int    `json:"priority"`
	Done        bool   `json:"done"`
	CreatedAt   string `json:"created_at"`
	Recurring   bool   `json:"recurring,omitempty"`
	QuestName   string `json:"quest_name,omitempty"`
}

type TimeEntry struct {
	ID      int64  `json:"id"`
	TaskID  int64  `json:"task_id"`
	Start   string `json:"start"`
	End     string `json:"end,omitempty"`
	Seconds int64  `json:"seconds"`
}

func ValidDay(s string) bool { _, err := time.Parse("2006-01-02", s); return err == nil }
func ValidateTask(t Task) error {
	if strings.TrimSpace(t.Title) == "" {
		return errors.New("task title cannot be empty")
	}
	if t.Day != "" && !ValidDay(t.Day) {
		return errors.New("day must be YYYY-MM-DD")
	}
	if t.StartAt != "" {
		if t.Day == "" {
			return errors.New("choose a date before setting a start time")
		}
		if _, err := time.Parse("15:04", t.StartAt); err != nil {
			return errors.New("time must be HH:MM")
		}
	}
	if t.EstimateMin < 0 {
		return errors.New("estimate cannot be negative")
	}
	return nil
}
func WeekStart(t time.Time) time.Time {
	y, m, d := t.Date()
	local := time.Date(y, m, d, 0, 0, 0, 0, t.Location())
	n := (int(local.Weekday()) + 6) % 7
	return local.AddDate(0, 0, -n)
}
func HumanDuration(seconds int64) string {
	if seconds <= 0 {
		return "0m"
	}
	h := seconds / 3600
	min := (seconds % 3600) / 60
	if h > 0 {
		if min > 0 {
			return itoa(h) + "h " + itoa(min) + "m"
		}
		return itoa(h) + "h"
	}
	if min == 0 {
		return "<1m"
	}
	return itoa(min) + "m"
}
func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [32]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte(n%10) + '0'
		n /= 10
	}
	return string(b[i:])
}
