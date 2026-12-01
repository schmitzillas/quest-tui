package domain

import "time"

const MaxBudgetMinutes = 100_000_000

type WorkInterval struct {
	TaskID  int64
	QuestID int64
	Start   time.Time
	End     time.Time
	Seconds int64
}

type WorkTotals struct {
	QuestSeconds int64 `json:"quest_seconds"`
	OtherSeconds int64 `json:"other_seconds"`
	Planned      int64 `json:"planned_seconds"`
}

func (t WorkTotals) Actual() int64   { return t.QuestSeconds + t.OtherSeconds }
func (t WorkTotals) Delta() int64    { return t.Actual() - t.Planned }
func (t WorkTotals) QuestShare() int { return Percent(t.QuestSeconds, t.Actual()) }
func (t WorkTotals) GoalProgress(goalSeconds int64) int {
	return Percent(t.QuestSeconds, goalSeconds)
}

func Percent(value, target int64) int {
	if target <= 0 {
		return 0
	}
	return int(float64(value) / float64(target) * 100)
}

type ReviewDay struct {
	Date time.Time `json:"date"`
	WorkTotals
}

type ReviewWeek struct {
	Start time.Time `json:"start"`
	WorkTotals
}

type ReviewQuest struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Seconds int64  `json:"seconds"`
}

type TaskTime struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Estimate int64  `json:"estimate_seconds"`
	Actual   int64  `json:"actual_seconds"`
}

type Review struct {
	ReviewWeek
	GoalSeconds int64         `json:"goal_seconds"`
	Days        []ReviewDay   `json:"days"`
	Quests      []ReviewQuest `json:"quests"`
	History     []ReviewWeek  `json:"history"`
	Tasks       []TaskTime    `json:"tasks"`
}

type QuestProgress struct {
	Quest
	TotalSeconds int64      `json:"total_seconds"`
	WeekSeconds  int64      `json:"week_seconds"`
	PreviousWeek int64      `json:"previous_week_seconds"`
	Tasks        []TaskTime `json:"tasks"`
}

func SignedDuration(seconds int64) string {
	switch {
	case seconds < 0:
		return "−" + HumanDuration(-seconds)
	case seconds > 0:
		return "+" + HumanDuration(seconds)
	default:
		return HumanDuration(0)
	}
}

// YearReview holds worked time for every day of a calendar year.
type YearReview struct {
	Year int         `json:"year"`
	Days []ReviewDay `json:"days"` // January 1 to December 31
	WorkTotals
	WorkDays int       `json:"work_days"`
	Best     ReviewDay `json:"best_day"`
}
