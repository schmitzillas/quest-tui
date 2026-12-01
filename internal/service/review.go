package service

import (
	"fmt"
	"math/bits"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

const historyWeeks = 4

func ParseMinutes(input string) (int64, error) {
	input = strings.TrimSpace(input)
	if minutes, err := strconv.ParseInt(input, 10, 64); err == nil && minutes >= 0 {
		return minutes, nil
	}
	duration, err := time.ParseDuration(input)
	if err != nil || duration < 0 || duration%time.Minute != 0 {
		return 0, fmt.Errorf("enter whole minutes or a duration such as 20h or 1h30m")
	}
	return int64(duration / time.Minute), nil
}

func (s Service) SetWeeklyGoal(input string) error {
	minutes, err := ParseMinutes(input)
	if err != nil {
		return err
	}
	return s.DB.SetWeeklyGoal(minutes)
}

func (s Service) Review(at time.Time) (domain.Review, error) {
	start := domain.WeekStart(at)
	from, to := start.AddDate(0, 0, -7*(historyWeeks-1)), start.AddDate(0, 0, 7)
	report := domain.Review{ReviewWeek: domain.ReviewWeek{Start: start}}
	goals, err := s.DB.WeeklyGoal()
	if err != nil {
		return report, err
	}
	report.GoalSeconds = goals * 60
	if err := s.DB.ExpandRecurrences(to.AddDate(0, 0, -1)); err != nil {
		return report, err
	}
	entries, err := s.DB.WorkIntervals(from, to)
	if err != nil {
		return report, err
	}
	blocks, err := s.DB.PlannedBlocks(from, to)
	if err != nil {
		return report, err
	}
	estimates, err := s.DB.UnblockedEstimates(from.Format(DayLayout), to.Format(DayLayout))
	if err != nil {
		return report, err
	}
	quests, err := s.DB.Quests()
	if err != nil {
		return report, err
	}
	tasks, err := s.DB.Tasks("")
	if err != nil {
		return report, err
	}

	var actualByQuest, actualByTask = map[int64]int64{}, map[int64]int64{}
	plannedTasks := make(map[int64]bool)
	days := make(map[string]domain.WorkTotals, historyWeeks*7)
	for _, entry := range entries {
		splitDays(entry.Start, entry.End, from, to, entry.Seconds, func(date time.Time, seconds int64) {
			key := date.Format(DayLayout)
			totals := days[key]
			addWork(&totals, entry.QuestID, seconds)
			days[key] = totals
			if !date.Before(start) {
				actualByTask[entry.TaskID] += seconds
				actualByQuest[entry.QuestID] += seconds
			}
		})
	}
	for _, block := range blocks {
		splitDays(block.Start, block.End, from, to, int64(block.End.Sub(block.Start)/time.Second), func(date time.Time, seconds int64) {
			key := date.Format(DayLayout)
			totals := days[key]
			totals.Planned += seconds
			days[key] = totals
			if !date.Before(start) {
				plannedTasks[block.TaskID] = true
			}
		})
	}
	for _, task := range estimates {
		totals := days[task.Day]
		totals.Planned += int64(task.EstimateMin) * 60
		days[task.Day] = totals
	}

	for week := from; week.Before(to); week = week.AddDate(0, 0, 7) {
		summary := domain.ReviewWeek{Start: week}
		for i := range 7 {
			day := week.AddDate(0, 0, i)
			totals := days[day.Format(DayLayout)]
			summary.QuestSeconds += totals.QuestSeconds
			summary.OtherSeconds += totals.OtherSeconds
			summary.Planned += totals.Planned
			if week.Equal(start) {
				report.Days = append(report.Days, domain.ReviewDay{Date: day, WorkTotals: totals})
			}
		}
		report.History = append(report.History, summary)
	}
	report.ReviewWeek = report.History[len(report.History)-1]
	for _, quest := range quests {
		if seconds := actualByQuest[quest.ID]; seconds > 0 {
			report.Quests = append(report.Quests, domain.ReviewQuest{ID: quest.ID, Name: quest.Name, Seconds: seconds})
		}
	}
	sort.SliceStable(report.Quests, func(i, j int) bool { return report.Quests[i].Seconds > report.Quests[j].Seconds })
	startDay, endDay := start.Format(DayLayout), to.Format(DayLayout)
	for _, task := range tasks {
		actual := actualByTask[task.ID]
		if actual > 0 || plannedTasks[task.ID] || (task.Day >= startDay && task.Day < endDay && task.EstimateMin > 0) {
			report.Tasks = append(report.Tasks, taskTime(task, actual))
		}
	}
	return report, nil
}

func (s Service) CurrentWork(now time.Time) (today int64, weekQuest int64, err error) {
	start := domain.WeekStart(now)
	end := start.AddDate(0, 0, 7)
	entries, err := s.DB.WorkIntervals(start, end)
	if err != nil {
		return 0, 0, err
	}
	key := now.Format(DayLayout)
	for _, entry := range entries {
		splitDays(entry.Start, entry.End, start, end, entry.Seconds, func(day time.Time, seconds int64) {
			if day.Format(DayLayout) == key {
				today += seconds
			}
			if entry.QuestID != 0 {
				weekQuest += seconds
			}
		})
	}
	return today, weekQuest, nil
}

func (s Service) QuestProgress(at time.Time) ([]domain.QuestProgress, error) {
	quests, err := s.DB.Quests()
	if err != nil {
		return nil, err
	}
	tasks, err := s.DB.Tasks("")
	if err != nil {
		return nil, err
	}
	entries, err := s.DB.WorkIntervals(time.Time{}, time.Time{})
	if err != nil {
		return nil, err
	}
	out := make([]domain.QuestProgress, len(quests))
	lookup := make(map[int64]int, len(quests))
	for i, quest := range quests {
		out[i].Quest = quest
		lookup[quest.ID] = i
	}
	start := domain.WeekStart(at)
	last, next := start.AddDate(0, 0, -7), start.AddDate(0, 0, 7)
	byTask := make(map[int64]int64)
	for _, entry := range entries {
		byTask[entry.TaskID] += entry.Seconds
		if i, ok := lookup[entry.QuestID]; ok {
			out[i].TotalSeconds += entry.Seconds
			out[i].WeekSeconds += clippedSeconds(entry, start, next)
			out[i].PreviousWeek += clippedSeconds(entry, last, start)
		}
	}
	for _, task := range tasks {
		if task.QuestID != nil {
			if i, ok := lookup[*task.QuestID]; ok {
				out[i].Tasks = append(out[i].Tasks, taskTime(task, byTask[task.ID]))
			}
		}
	}
	return out, nil
}

func taskTime(task domain.Task, seconds int64) domain.TaskTime {
	return domain.TaskTime{ID: task.ID, Title: task.Title, Estimate: int64(task.EstimateMin) * 60, Actual: seconds}
}

func addWork(totals *domain.WorkTotals, questID int64, seconds int64) {
	if questID == 0 {
		totals.OtherSeconds += seconds
	} else {
		totals.QuestSeconds += seconds
	}
}

func splitDays(start, end, from, to time.Time, seconds int64, add func(time.Time, int64)) {
	startInRange, endInRange := clip(start, end, from, to)
	if !startInRange.Before(endInRange) {
		return
	}
	y, m, d := startInRange.In(from.Location()).Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, from.Location())
	for day.Before(endInRange) {
		next := day.AddDate(0, 0, 1)
		chunk, bound := clip(startInRange, endInRange, day, next)
		add(day, cumulativeSeconds(start, end, bound, seconds)-cumulativeSeconds(start, end, chunk, seconds))
		day = next
	}
}

func clippedSeconds(entry domain.WorkInterval, from, to time.Time) int64 {
	start, end := clip(entry.Start, entry.End, from, to)
	if !start.Before(end) {
		return 0
	}
	return cumulativeSeconds(entry.Start, entry.End, end, entry.Seconds) - cumulativeSeconds(entry.Start, entry.End, start, entry.Seconds)
}

func clip(start, end, from, to time.Time) (time.Time, time.Time) {
	if start.Before(from) {
		start = from
	}
	if end.After(to) {
		end = to
	}
	return start, end
}

// Cumulative integer rounding gives adjacent slices an exact sum.
func cumulativeSeconds(start, end, at time.Time, total int64) int64 {
	if !at.Before(end) {
		return total
	}
	if !at.After(start) {
		return 0
	}
	high, low := bits.Mul64(uint64(at.Sub(start)), uint64(total))
	seconds, _ := bits.Div64(high, low, uint64(end.Sub(start)))
	return int64(seconds)
}

// Year sums worked time per local day of the given year, split at midnight like Review.
func (s Service) Year(year int, loc *time.Location) (domain.YearReview, error) {
	report := domain.YearReview{Year: year}
	from := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	to := from.AddDate(1, 0, 0)
	entries, err := s.DB.WorkIntervals(from, to)
	if err != nil {
		return report, err
	}
	days := make(map[string]domain.WorkTotals, 366)
	for _, entry := range entries {
		splitDays(entry.Start, entry.End, from, to, entry.Seconds, func(date time.Time, seconds int64) {
			key := date.Format(DayLayout)
			totals := days[key]
			addWork(&totals, entry.QuestID, seconds)
			days[key] = totals
		})
	}
	for day := from; day.Before(to); day = day.AddDate(0, 0, 1) {
		totals := days[day.Format(DayLayout)]
		report.Days = append(report.Days, domain.ReviewDay{Date: day, WorkTotals: totals})
		report.QuestSeconds += totals.QuestSeconds
		report.OtherSeconds += totals.OtherSeconds
		if totals.Actual() > 0 {
			report.WorkDays++
		}
		if totals.Actual() > report.Best.Actual() {
			report.Best = domain.ReviewDay{Date: day, WorkTotals: totals}
		}
	}
	return report, nil
}
