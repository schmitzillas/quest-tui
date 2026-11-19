package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

func reviewCommand(svc service.Service, out *commandOutput, args []string) error {
	if len(args) > 0 && args[0] == "goal" {
		switch len(args) {
		case 1:
			minutes, err := svc.DB.WeeklyGoal()
			if err != nil {
				return err
			}
			if out.json {
				return out.encode(map[string]int64{"minutes": minutes})
			}
			fmt.Println(domain.HumanDuration(minutes * 60))
			return nil
		case 2:
			return svc.SetWeeklyGoal(args[1])
		default:
			return fmt.Errorf("usage: quest review goal [DURATION]")
		}
	}

	at := time.Now()
	if len(args) == 1 {
		day, err := service.ParseDay(args[0], at)
		if err != nil {
			return err
		}
		at, err = time.ParseInLocation(service.DayLayout, day, at.Location())
		if err != nil {
			return err
		}
	} else if len(args) > 1 {
		return fmt.Errorf("usage: quest review [DATE]")
	}
	r, err := svc.Review(at)
	if err != nil {
		return err
	}
	if out.json {
		r.Quests, r.Tasks = nonNil(r.Quests), nonNil(r.Tasks)
		return out.encode(struct {
			domain.Review
			ActualSeconds     int64 `json:"actual_seconds"`
			DeltaSeconds      int64 `json:"delta_seconds"`
			GoalPercent       int   `json:"goal_percent"`
			QuestSharePercent int   `json:"quest_share_percent"`
		}{r, r.Actual(), r.Delta(), r.GoalProgress(r.GoalSeconds), r.QuestShare()})
	}
	d := domain.HumanDuration
	fmt.Printf("Week %s · Quest Work %s / %s (%d%%) · Other %s (%d%% Quest Work)\n",
		r.Start.Format(service.DayLayout), d(r.QuestSeconds), d(r.GoalSeconds), r.GoalProgress(r.GoalSeconds), d(r.OtherSeconds), r.QuestShare())
	fmt.Printf("Planned %s · Actual %s (%s) · Daily average %s\n", d(r.Planned), d(r.Actual()), domain.SignedDuration(r.Delta()), d(r.Actual()/7))
	for _, day := range r.Days {
		fmt.Printf("%s  Quest %s  Other %s  Planned %s\n", day.Date.Format("Mon 02"), d(day.QuestSeconds), d(day.OtherSeconds), d(day.Planned))
	}
	for _, q := range r.Quests {
		fmt.Printf("Quest #%d %s  %s\n", q.ID, q.Name, d(q.Seconds))
	}
	for _, week := range r.History {
		fmt.Printf("Week %s  Quest %s  Actual %s  Planned %s\n", week.Start.Format(service.DayLayout), d(week.QuestSeconds), d(week.Actual()), d(week.Planned))
	}
	for _, task := range r.Tasks {
		printTaskTime(task)
	}
	return nil
}

func questProgress(svc service.Service, out *commandOutput, args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("usage: quest quest progress [ID]")
	}
	var filter int64
	if len(args) == 1 {
		var err error
		filter, err = strconv.ParseInt(args[0], 10, 64)
		if err != nil || filter <= 0 {
			return fmt.Errorf("invalid quest ID %q", args[0])
		}
	}
	quests, err := svc.QuestProgress(time.Now())
	if err != nil {
		return err
	}
	if out.json && filter == 0 {
		return out.encode(nonNil(quests))
	}
	for _, q := range quests {
		if filter != 0 && filter != q.ID {
			continue
		}
		if out.json {
			return out.encode(q)
		}
		status := q.Status
		if q.ArchivedAt != "" {
			status += ", archived"
		}
		fmt.Printf("#%d  %s  %s  ·  %s total  ·  %s this week  ·  %s last week",
			q.ID, status, q.Name, domain.HumanDuration(q.TotalSeconds), domain.HumanDuration(q.WeekSeconds),
			domain.HumanDuration(q.PreviousWeek))
		if q.BudgetMin > 0 {
			budget := int64(q.BudgetMin) * 60
			fmt.Printf("  ·  %s budget (%d%% used)", domain.HumanDuration(budget), domain.Percent(q.TotalSeconds, budget))
		}
		fmt.Println()
		if filter != 0 {
			for _, task := range q.Tasks {
				printTaskTime(task)
			}
			return nil
		}
	}
	if filter != 0 {
		return fmt.Errorf("quest %d does not exist", filter)
	}
	return nil
}

func printTaskTime(task domain.TaskTime) {
	fmt.Printf("Task #%d %s  estimated %s  actual %s (%s)\n", task.ID, task.Title,
		domain.HumanDuration(task.Estimate), domain.HumanDuration(task.Actual), domain.SignedDuration(task.Actual-task.Estimate))
}
