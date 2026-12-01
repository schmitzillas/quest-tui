package tui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

func (m *model) reorder(key string) {
	if (m.tab != 0 && m.tab != 1) || m.search != "" {
		return
	}
	task, ok := m.selected()
	if !ok {
		return
	}
	direction := 1
	if key == "K" {
		direction = -1
	}
	m.message = displayErr(m.db.ReorderTask(task.ID, direction, m.tab == 0 && !m.inbox))
	m.refresh()
	for i, candidate := range m.visibleTasks() {
		if candidate.ID == task.ID {
			m.selection = i
			break
		}
	}
}

func (m model) weekColumns(available, minimum int) (time.Time, int, int) {
	start := domain.WeekStart(m.day)
	count := max(1, min(7, available/minimum))
	selected := (int(m.day.Weekday()) + 6) % 7
	first := min(selected, 7-count)
	return start.AddDate(0, 0, first), count, max(8, available/count)
}

func (m model) weekHeading(title string) string {
	start := domain.WeekStart(m.day)
	year, week := start.ISOWeek()
	return accent(title) + "  " + dim(fmt.Sprintf("%d-W%02d · %s – %s", year, week, start.Format("02 Jan"), start.AddDate(0, 0, 6).Format("02 Jan")))
}

func (m *model) loadCalendar() {
	if m.tab != 0 && m.tab != 2 {
		return
	}
	from := domain.WeekStart(m.day)
	m.calendarItems, m.calendarErr = m.db.CalendarItems(from, from.AddDate(0, 0, 7))
	// Preserve the schedule of tasks created before independent blocks existed.
	for _, task := range m.tasks {
		if task.StartAt == "" {
			continue
		}
		start, err := service.ParseInstant(task.Day+" "+task.StartAt, m.day.Location())
		if err != nil || start.Before(from) || !start.Before(from.AddDate(0, 0, 7)) {
			continue
		}
		explicit := false
		for _, item := range m.calendarItems {
			if !item.Actual && item.TaskID == task.ID && item.Start.In(m.day.Location()).Format(service.DayLayout) == task.Day {
				explicit = true
				break
			}
		}
		if !explicit {
			minutes := task.EstimateMin
			if minutes <= 0 || minutes > 7*24*60 {
				minutes = 30
			}
			m.calendarItems = append(m.calendarItems, domain.CalendarItem{
				TimeBlock: domain.TimeBlock{TaskID: task.ID, Start: start, End: start.Add(time.Duration(minutes) * time.Minute)},
				Title:     task.Title,
			})
		}
	}
}

func slotLabel(slot int) string {
	return fmt.Sprintf("%02d:%02d", slot/2, slot%2*30)
}

func (m model) itemsInSlot(day time.Time, slot int) ([]domain.CalendarItem, bool) {
	year, month, date := day.Date()
	start := time.Date(year, month, date, 0, 0, 0, 0, day.Location())
	end := start.AddDate(0, 0, 1)
	var intervals [][2]time.Time
	for candidate := start; candidate.Before(end); candidate = candidate.Add(30 * time.Minute) {
		if candidate.Hour()*2+candidate.Minute()/30 == slot {
			intervals = append(intervals, [2]time.Time{candidate, candidate.Add(30 * time.Minute)})
		}
	}

	var items []domain.CalendarItem
	overlap := false
	for _, item := range m.calendarItems {
		matches := false
		for _, interval := range intervals {
			if !item.Start.Before(interval[1]) || !item.End.After(interval[0]) {
				continue
			}
			matches = true
			for _, previous := range items {
				if item.Actual || previous.Actual {
					// Work booked during a planned block is expected, not a conflict.
					continue
				}
				from := latestTime(item.Start, previous.Start, interval[0])
				if from.Before(item.End) && from.Before(previous.End) && from.Before(interval[1]) {
					overlap = true
				}
			}
		}
		if matches {
			items = append(items, item)
		}
	}
	return items, overlap
}

func latestTime(first, second, third time.Time) time.Time {
	if second.After(first) {
		first = second
	}
	if third.After(first) {
		first = third
	}
	return first
}

func (m model) selectedCalendarBlock() (domain.CalendarItem, bool) {
	var planned []domain.CalendarItem
	items, _ := m.itemsInSlot(m.day, m.calendarSlot)
	for _, item := range items {
		if !item.Actual {
			planned = append(planned, item)
		}
	}
	if len(planned) == 0 {
		return domain.CalendarItem{}, false
	}
	return planned[m.calendarOverlap%len(planned)], true
}

func (m *model) beginCalendarForm(kind string, edit bool) {
	date := m.day.Format(service.DayLayout)
	start := date + " " + slotLabel(m.calendarSlot)
	end := date + " " + slotLabel(m.calendarSlot+1)
	if m.calendarSlot == 47 {
		end = m.day.AddDate(0, 0, 1).Format(service.DayLayout) + " 00:00"
	}
	var taskID string
	var blockID int64
	item, ok := m.selectedCalendarBlock()
	if ok {
		taskID = strconv.FormatInt(item.TaskID, 10)
	}
	if edit {
		if !ok {
			m.message = "No planned block in this slot"
			return
		}
		blockID = item.ID
		start = item.Start.In(m.day.Location()).Format(time.RFC3339)
		end = item.End.In(m.day.Location()).Format(time.RFC3339)
	}
	m.form = &editForm{kind: kind, blockID: blockID, fields: []editField{
		{"Task ID", taskID}, {"Start", start}, {"End", end},
	}, cursor: len(taskID)}
	m.message = ""
}
