package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

const ClockLayout = "2006-01-02 15:04"

func ParseInstant(input string, loc *time.Location) (time.Time, error) {
	if instant, err := time.Parse(time.RFC3339, input); err == nil {
		return instant, nil
	}
	instant, err := time.ParseInLocation(ClockLayout, input, loc)
	if err != nil || instant.Format(ClockLayout) != input {
		return time.Time{}, fmt.Errorf("invalid local time %q (use YYYY-MM-DD HH:MM or RFC3339)", input)
	}
	_, offset := instant.Zone()
	for _, direction := range []time.Duration{-24 * time.Hour, 24 * time.Hour} {
		_, nearby := instant.Add(direction).Zone()
		if nearby != offset && instant.Add(time.Duration(offset-nearby)*time.Second).In(loc).Format(ClockLayout) == input {
			return time.Time{}, fmt.Errorf("ambiguous local time %q (include an RFC3339 offset)", input)
		}
	}
	return instant, nil
}

func ParseInterval(start, end string, loc *time.Location) (time.Time, time.Time, error) {
	from, err := ParseInstant(strings.TrimSpace(start), loc)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	to, err := ParseInstant(strings.TrimSpace(end), loc)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if !to.After(from) {
		return time.Time{}, time.Time{}, fmt.Errorf("end must be after start")
	}
	return from, to, nil
}

func (s Service) SaveBlock(id int64, task, start, end string, loc *time.Location) (int64, error) {
	taskID, err := strconv.ParseInt(strings.TrimSpace(task), 10, 64)
	if err != nil || taskID <= 0 {
		return 0, fmt.Errorf("enter a valid task ID")
	}
	from, to, err := ParseInterval(start, end, loc)
	if err != nil {
		return 0, err
	}
	return s.DB.SaveBlock(domain.TimeBlock{ID: id, TaskID: taskID, Start: from, End: to})
}

func (s Service) SetRecurrence(id int64, frequency string) error {
	return s.DB.SetRecurrence(id, domain.Frequency(strings.ToLower(strings.TrimSpace(frequency))))
}

func (s Service) Tasks(day string, through time.Time) ([]domain.Task, error) {
	if err := s.DB.ExpandRecurrences(through); err != nil {
		return nil, err
	}
	return s.DB.Tasks(day)
}

// ParseEndTime reads the real end of a forgotten timer: "now"/"jetzt", a full
// local time or RFC3339, or just "HH:MM" on the day the session started (the
// next day when that time lies before the start). The result is never later than now.
func ParseEndTime(input string, start, now time.Time, loc *time.Location) (time.Time, error) {
	input = strings.TrimSpace(strings.ToLower(input))
	if input == "now" || input == "jetzt" || input == "" {
		return now, nil
	}
	var end time.Time
	if clock, err := time.ParseInLocation("15:04", input, loc); err == nil {
		day := start.In(loc)
		end = time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), 0, 0, loc)
		if end.Before(start) {
			end = end.AddDate(0, 0, 1)
		}
	} else {
		end, err = ParseInstant(input, loc)
		if err != nil {
			return time.Time{}, fmt.Errorf("enter a time such as 17:30, %s or now", start.In(loc).Format(ClockLayout))
		}
	}
	if end.Before(start) {
		return time.Time{}, fmt.Errorf("the end must be after the start (%s)", start.In(loc).Format(ClockLayout))
	}
	if end.After(now) {
		return now, nil
	}
	return end, nil
}
