package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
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

func (m model) dayHeading(day time.Time) string {
	label := day.Format("Mon 02")
	if day.Format(service.DayLayout) == m.now.Format(service.DayLayout) {
		label += " •"
	}
	if day.Format(service.DayLayout) == m.day.Format(service.DayLayout) {
		return accent(label)
	}
	return section(label)
}

func (m model) plan() string {
	first, count, width := m.weekColumns(m.width, 17)
	columns := make([]string, 0, count)
	limit := max(1, m.height-13)
	for i := 0; i < count; i++ {
		day := first.AddDate(0, 0, i)
		date := day.Format(service.DayLayout)
		selected := date == m.day.Format(service.DayLayout)
		column := []string{m.dayHeading(day), ""}
		var tasks []domain.Task
		for _, task := range m.tasks {
			if task.Day == date && strings.Contains(strings.ToLower(task.Title), strings.ToLower(m.search)) {
				tasks = append(tasks, task)
			}
		}
		start, end := 0, min(len(tasks), limit)
		if selected {
			start, end = m.visibleRange(len(tasks), limit)
		}
		for index := start; index < end; index++ {
			task := tasks[index]
			marker := "○ "
			switch {
			case task.Done:
				marker = "✓ "
			case task.Recurring:
				marker = "↻ "
			}
			line := ansi.Truncate(marker+singleLine(task.Title), max(2, width-6), "…")
			if selected && index == m.selection {
				line = accent(line)
			}
			column = append(column, line)
		}
		if len(tasks) > limit {
			column = append(column, dim(fmt.Sprintf("%d–%d/%d", start+1, end, len(tasks))))
		}
		columns = append(columns, box(strings.Join(column, "\n"), max(1, width-6)))
	}
	return m.weekHeading("PLAN") + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, columns...)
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

func (m model) calendar() string {
	if m.calendarErr != nil {
		return m.calendarErr.Error()
	}
	first, count, width := m.weekColumns(m.width-8, 15)
	out := m.weekHeading("CALENDAR") + "\n" + dim("◇ planned   ◆ actual   ! overlap   ━ now") + "\n        "
	for i := 0; i < count; i++ {
		out += lipgloss.NewStyle().Width(width).Render(m.dayHeading(first.AddDate(0, 0, i)))
	}
	out += "\n"
	rows := min(48, max(1, m.height-13))
	start := max(0, min(48-rows, m.calendarSlot-rows/2))
	selected, hasSelected := m.selectedCalendarBlock()
	date := m.day.Format(service.DayLayout)
	for slot := start; slot < start+rows; slot++ {
		label := slotLabel(slot) + " │ "
		if slot == m.calendarSlot {
			label = accent(label)
		}
		out += label
		for i := 0; i < count; i++ {
			day := first.AddDate(0, 0, i)
			key := day.Format(service.DayLayout)
			items, overlap := m.itemsInSlot(day, slot)
			var parts []string
			cursor := key == date && slot == m.calendarSlot
			if key == m.now.Format(service.DayLayout) && slot == m.now.Hour()*2+m.now.Minute()/30 {
				parts = append(parts, "━")
			}
			if overlap {
				parts = append(parts, "!")
			}
			for _, item := range items {
				mark := "◇"
				if item.Actual {
					mark = "◆"
				}
				parts = append(parts, mark+singleLine(item.Title))
			}
			cell := ansi.Truncate(strings.Join(parts, " "), max(2, width-1), "…")
			if cursor {
				cell = accent("›" + ansi.Truncate(cell, max(1, width-2), "…"))
			}
			out += lipgloss.NewStyle().Width(width).Render(cell)
		}
		out += "\n"
	}
	if hasSelected {
		out += dim(fmt.Sprintf("  ◇ %s · task #%d · %s–%s", singleLine(selected.Title), selected.TaskID,
			selected.Start.In(m.day.Location()).Format("15:04"), selected.End.In(m.day.Location()).Format("15:04")))
	} else {
		out += dim("  " + date + " " + slotLabel(m.calendarSlot))
	}
	return out
}
