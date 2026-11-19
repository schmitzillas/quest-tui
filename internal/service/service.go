package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/storage"
)

type Service struct{ DB *storage.DB }

const DayLayout = "2006-01-02"

func ParseDay(input string, now time.Time) (string, error) {
	switch day := strings.ToLower(strings.TrimSpace(input)); day {
	case "", "inbox":
		return "", nil
	case "today", "heute":
		return now.Format(DayLayout), nil
	case "tomorrow", "morgen":
		return now.AddDate(0, 0, 1).Format(DayLayout), nil
	case "übermorgen", "day-after-tomorrow":
		return now.AddDate(0, 0, 2).Format(DayLayout), nil
	default:
		if domain.ValidDay(day) {
			return day, nil
		}
		return "", fmt.Errorf("invalid date %q (use YYYY-MM-DD, today, tomorrow or inbox)", input)
	}
}

func (s Service) ResolveQuest(input string) (*int64, error) {
	tag := strings.TrimPrefix(strings.TrimSpace(input), "#")
	if tag == "" {
		return nil, nil
	}
	quests, err := s.DB.Quests()
	if err != nil {
		return nil, err
	}
	id, numeric := strconv.ParseInt(tag, 10, 64)
	var match *int64
	for _, q := range quests {
		if numeric == nil {
			if q.ID == id {
				return &q.ID, nil
			}
		} else if strings.EqualFold(q.Name, tag) {
			if match != nil {
				return nil, fmt.Errorf("ambiguous quest %q (use a quest ID)", tag)
			}
			match = &q.ID
		}
	}
	if match == nil {
		return nil, fmt.Errorf("unknown quest %q", tag)
	}
	return match, nil
}

func (s Service) QuickAdd(line, defaultDay string) (int64, error) {
	task, tag, err := parseQuickAdd(line, defaultDay, time.Now())
	if err != nil {
		return 0, err
	}
	task.QuestID, err = s.ResolveQuest(tag)
	if err != nil {
		return 0, err
	}
	return s.DB.AddTask(task)
}

func parseQuickAdd(line, defaultDay string, now time.Time) (domain.Task, string, error) {
	task := domain.Task{Day: defaultDay}
	words := strings.Fields(line)
	var tag string
	var dateSeen, estimateSeen bool
	for len(words) > 1 {
		last := len(words) - 1
		token := words[last]
		day, dayErr := ParseDay(token, now)
		minutes, minutesErr := strconv.Atoi(strings.TrimSuffix(token, "m"))
		switch {
		case token == "--":
			words = words[:last]
			goto title
		case strings.HasPrefix(token, "#"):
			if tag != "" || token == "#" {
				return task, "", fmt.Errorf("specify exactly one quest tag")
			}
			tag = token
		case dayErr == nil:
			if dateSeen {
				return task, "", fmt.Errorf("specify only one date")
			}
			task.Day, dateSeen = day, true
		case len(token) == 5 && token[2] == ':':
			if task.StartAt != "" {
				return task, "", fmt.Errorf("specify only one start time")
			}
			task.StartAt = token
		case strings.HasSuffix(token, "m") && minutesErr == nil:
			if estimateSeen || minutes <= 0 {
				return task, "", fmt.Errorf("specify one positive estimate")
			}
			task.EstimateMin, estimateSeen = minutes, true
		case len(token) == 10 && token[4] == '-' && token[7] == '-':
			return task, "", dayErr
		default:
			goto title
		}
		words = words[:last]
	}
title:
	task.Title = strings.Join(words, " ")
	return task, tag, domain.ValidateTask(task)
}

func (s Service) MoveTask(id int64, input string) error {
	day, err := ParseDay(input, time.Now())
	if err != nil {
		return err
	}
	return s.DB.MoveTask(id, day)
}
