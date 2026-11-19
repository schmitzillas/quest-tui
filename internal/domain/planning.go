package domain

import (
	"fmt"
	"time"
)

type TimeBlock struct {
	ID     int64     `json:"id"`
	TaskID int64     `json:"task_id"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
}

type CalendarItem struct {
	TimeBlock
	Title  string `json:"title"`
	Actual bool   `json:"actual"`
}

type Frequency string

const (
	Daily    Frequency = "daily"
	Weekdays Frequency = "weekdays"
	Weekly   Frequency = "weekly"
	Monthly  Frequency = "monthly"
)

func NextOccurrence(day, anchor time.Time, frequency Frequency) (time.Time, error) {
	switch frequency {
	case Daily:
		return day.AddDate(0, 0, 1), nil
	case Weekdays:
		next := day.AddDate(0, 0, 1)
		for next.Weekday() == time.Saturday || next.Weekday() == time.Sunday {
			next = next.AddDate(0, 0, 1)
		}
		return next, nil
	case Weekly:
		return day.AddDate(0, 0, 7), nil
	case Monthly:
		year, month, _ := day.Date()
		last := time.Date(year, month+2, 0, 0, 0, 0, 0, day.Location())
		return time.Date(year, month+1, min(anchor.Day(), last.Day()), 0, 0, 0, 0, day.Location()), nil
	default:
		return time.Time{}, fmt.Errorf("unknown recurrence %q (use daily, weekdays, weekly, monthly or off)", frequency)
	}
}
