package tui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

func (m *model) reorder(key string) {
	if (m.tab != tabHome && m.tab != tabPlan) || m.search != "" {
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
	same := m.tab == tabHome && !m.inbox
	err := m.db.ReorderTask(task.ID, direction, same)
	if err == nil {
		m.pushUndo("reorder", func() error { return m.db.ReorderTask(task.ID, -direction, same) })
	}
	m.message = displayErr(err)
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
	return accent(title) + "  " + dim(fmt.Sprintf("%d-W%02d · %s – %s", year, week, localDate(start, "02 Jan"), localDate(start.AddDate(0, 0, 6), "02 Jan")))
}

func (m *model) loadCalendar() {
	if m.tab != tabHome && m.tab != tabCalendar {
		return
	}
	from := domain.WeekStart(m.day)
	m.calendarItems, m.calendarErr = m.db.CalendarItems(from, from.AddDate(0, 0, 7))
	if m.calendarErr != nil {
		return
	}
	busy, err := m.svc.BusyTimes()
	if err != nil {
		m.calendarErr = err
		return
	}
	for _, b := range busy {
		if b.End.After(from) && b.Start.Before(from.AddDate(0, 0, 7)) {
			m.calendarItems = append(m.calendarItems, domain.CalendarItem{TimeBlock: domain.TimeBlock{Start: b.Start, End: b.End}, Title: T("Busy")})
		}
	}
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

// Calendar zoom levels in minutes per row; 30 is the default.
var calendarSteps = []int{30, 60, 15}

func (m model) step() int {
	if m.calendarStep <= 0 {
		return 30
	}
	return m.calendarStep
}

func minuteLabel(minute int) string {
	return fmt.Sprintf("%02d:%02d", minute/60%24, minute%60)
}

// clockAt is the wall-clock instant minute minutes after midnight on day.
func clockAt(day time.Time, minute int) time.Time {
	year, month, date := day.Date()
	return time.Date(year, month, date, minute/60, minute%60, 0, 0, day.Location())
}

func (m model) itemsInSlot(day time.Time, slot int) ([]domain.CalendarItem, bool) {
	return m.itemsInRange(day, slot*30, 30)
}

// itemsInRange returns items overlapping the wall-clock rows [from, from+length) minutes on day.
// Rows are matched by wall-clock time, so repeated hours at a DST change are both included.
func (m model) itemsInRange(day time.Time, from, length int) ([]domain.CalendarItem, bool) {
	year, month, date := day.Date()
	start := time.Date(year, month, date, 0, 0, 0, 0, day.Location())
	end := start.AddDate(0, 0, 1)
	var intervals [][2]time.Time
	for candidate := start; candidate.Before(end); candidate = candidate.Add(15 * time.Minute) {
		minute := candidate.Hour()*60 + candidate.Minute()
		if minute >= from && minute < from+length {
			intervals = append(intervals, [2]time.Time{candidate, candidate.Add(15 * time.Minute)})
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

// cursorItems are the entries in the cursor row: planned blocks first, then worked time.
func (m model) cursorItems() []domain.CalendarItem {
	items, _ := m.itemsInRange(m.day, m.calendarMin, m.step())
	ordered := make([]domain.CalendarItem, 0, len(items))
	for _, actual := range []bool{false, true} {
		for _, item := range items {
			if item.Actual == actual {
				ordered = append(ordered, item)
			}
		}
	}
	return ordered
}

// selectedCalendarItem is the entry chosen in the cursor row; o cycles through them.
func (m model) selectedCalendarItem() (domain.CalendarItem, bool) {
	items := m.cursorItems()
	if len(items) == 0 {
		return domain.CalendarItem{}, false
	}
	item := items[m.calendarOverlap%len(items)]
	return item, item.TaskID != 0
}

// selectedCalendarBlock is the selected entry when it is a planned block.
func (m model) selectedCalendarBlock() (domain.CalendarItem, bool) {
	item, ok := m.selectedCalendarItem()
	if !ok || item.Actual {
		return domain.CalendarItem{}, false
	}
	return item, true
}

// editCalendarSelection opens the form for the selected planned block or worked entry.
func (m *model) editCalendarSelection() bool {
	item, ok := m.selectedCalendarItem()
	if !ok {
		return false
	}
	if item.Actual {
		m.beginWorkForm(item)
	} else {
		m.beginCalendarForm("block", true)
	}
	return true
}

func (m *model) beginWorkForm(item domain.CalendarItem) {
	loc := m.day.Location()
	m.form = &editForm{kind: "worked", blockID: item.ID, task: domain.Task{ID: item.TaskID, Title: item.Title},
		fields: []editField{{T("Start"), formatInstant(item.Start, loc)}, {T("End"), formatInstant(item.End, loc)}},
		index:  1, note: fmt.Sprintf(T("Booked %s · correct start or end, x in the calendar deletes it"), domain.HumanDuration(int64(item.End.Sub(item.Start)/time.Second)))}
	m.form.cursor = len([]rune(m.form.fields[1].value))
	m.message = ""
}

// formatInstant prefers readable local time and falls back to RFC3339 when ambiguous.
func formatInstant(t time.Time, loc *time.Location) string {
	local := t.In(loc).Format(service.ClockLayout)
	if parsed, err := service.ParseInstant(local, loc); err == nil && parsed.Equal(t) {
		return local
	}
	return t.In(loc).Format(time.RFC3339)
}

func (m *model) beginCalendarForm(kind string, edit bool) {
	loc := m.day.Location()
	start := formatInstant(clockAt(m.day, m.calendarMin), loc)
	end := formatInstant(clockAt(m.day, m.calendarMin+m.step()), loc)
	var taskID string
	var blockID int64
	item, ok := m.selectedCalendarBlock()
	if ok {
		taskID = strconv.FormatInt(item.TaskID, 10)
	}
	if edit {
		if !ok {
			m.message = T("No planned block here · n plans one")
			return
		}
		blockID = item.ID
		start, end = formatInstant(item.Start, loc), formatInstant(item.End, loc)
	}
	m.form = &editForm{kind: kind, blockID: blockID, fields: []editField{
		{T("Task ID"), taskID}, {"Start", start}, {T("End"), end},
	}, cursor: len(taskID)}
	m.message = ""
}

// shiftBlock moves (delta to start and end) or resizes (delta to end only) the selected block.
func (m *model) shiftBlock(minutes int, resize bool) {
	item, ok := m.selectedCalendarItem()
	if !ok {
		m.message = T("No planned block here")
		return
	}
	loc := m.day.Location()
	block := item.TimeBlock
	switch {
	case !resize && minutes%(24*60) == 0:
		// Whole days keep the wall-clock time across DST changes.
		days := minutes / (24 * 60)
		block.Start = block.Start.In(loc).AddDate(0, 0, days)
		block.End = block.End.In(loc).AddDate(0, 0, days)
	case resize:
		block.End = block.End.Add(time.Duration(minutes) * time.Minute)
	default:
		block.Start = block.Start.Add(time.Duration(minutes) * time.Minute)
		block.End = block.End.Add(time.Duration(minutes) * time.Minute)
	}
	if !block.End.After(block.Start) {
		m.message = T("A block needs at least a few minutes")
		return
	}
	if item.Actual {
		// Worked time is corrected in place; u restores the booked interval.
		restore, err := m.db.UpdateWorkEntry(item.ID, block.Start, block.End)
		if err != nil {
			m.message = errText(err)
			return
		}
		m.pushUndo(T("correct worked time"), restore)
		m.message = fmt.Sprintf(T("%s  %s–%s · u undo"), singleLine(item.Title), block.Start.In(loc).Format("15:04"), block.End.In(loc).Format("15:04"))
		if !resize {
			start := block.Start.In(loc)
			m.day = start
			m.calendarMin = (start.Hour()*60 + start.Minute()) / m.step() * m.step()
		}
		m.refresh()
		m.selectItem(item.ID, true)
		return
	}
	id, err := m.db.SaveBlock(block)
	if err != nil {
		m.message = errText(err)
		return
	}
	label := T("move block")
	if resize {
		label = T("resize block")
	}
	m.undoBlock(label, item.TimeBlock, id)
	m.message = fmt.Sprintf(T("%s  %s–%s · u undo"), singleLine(item.Title), block.Start.In(loc).Format("15:04"), block.End.In(loc).Format("15:04"))
	if !resize {
		// Keep the cursor on the block, also when it crosses midnight.
		start := block.Start.In(loc)
		m.day = start
		m.calendarMin = (start.Hour()*60 + start.Minute()) / m.step() * m.step()
	}
	m.refresh()
	m.selectBlock(id)
}

// selectBlock points the selection at planned block id in the cursor row.
func (m *model) selectBlock(id int64) { m.selectItem(id, false) }

// selectItem points the selection at a planned block or worked entry in the cursor row.
func (m *model) selectItem(id int64, actual bool) {
	for i, item := range m.cursorItems() {
		if item.ID == id && item.Actual == actual {
			m.calendarOverlap = i
			return
		}
	}
}

func (m *model) cycleZoom() {
	current := 0
	for i, step := range calendarSteps {
		if step == m.step() {
			current = i
		}
	}
	m.calendarStep = calendarSteps[(current+1)%len(calendarSteps)]
	m.calendarMin = m.calendarMin / m.calendarStep * m.calendarStep
	m.calendarOverlap = 0
	m.message = fmt.Sprintf(T("Zoom: %d minutes per row"), m.calendarStep)
}
