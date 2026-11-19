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
