package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

// Working hours the timeline and calendar open on.
const (
	workdayStart = 7
	workdayEnd   = 20
)

// bodyHeight is the number of lines between the header and the pinned status bar.
func (m model) bodyHeight() int {
	head := 2
	if m.height >= 12 {
		head = 3
	}
	foot := 1
	if m.message != "" {
		foot++
	}
	if m.inputMode != inputNone {
		foot++
	}
	if m.confirm != nil {
		foot++
	}
	if m.suggestionLine() != "" {
		foot++
	}
	if m.mover != nil {
		foot += 2
	}
	return max(1, m.height-head-foot)
}

func (m model) isToday(day time.Time) bool {
	return day.Format(service.DayLayout) == m.now.Format(service.DayLayout)
}

func (m model) home() string {
	if m.inbox {
		lines := []string{section("Inbox"), ""}
		tasks := m.visibleTasks()
		first, last := m.visibleRange(len(tasks), max(1, m.bodyHeight()-3))
		for i := first; i < last; i++ {
			lines = append(lines, m.taskLine(tasks[i], i))
		}
		if len(lines) == 2 {
			lines = append(lines, dim(T("No unscheduled tasks. Press n to add one.")))
		}
		return strings.Join(lines, "\n")
	}
	title := accent(localDate(m.day, "Monday, January 02")) + m.capacityLabel() + "\n" +
		dim(T("Today ")) + text(domain.HumanDuration(m.todaySeconds)) + dim(T("  ·  Week ")) +
		text(domain.HumanDuration(m.weekQuestTime)) + dim(" / "+domain.HumanDuration(m.weekGoalSeconds)) +
		"  " + m.goalMeter(12)

	wide := m.width >= 95
	boxHeight := m.bodyHeight() - 3
	inbox := m.inboxPreview(wide)
	limit := max(1, boxHeight-9-len(inbox))
	if !wide {
		limit = max(1, m.bodyHeight()/2-6-len(inbox))
	}
	tasks := m.visibleTasks()
	first, last := m.visibleRange(len(tasks), limit)
	// Lines are cut to the box: a wrapped line would push the layout down.
	lineWidth := m.width
	if wide {
		lineWidth = boxInner(max(36, m.width*55/100))
	}
	var quest, other []string
	for i := first; i < last; i++ {
		line := ansi.Truncate(m.taskLine(tasks[i], i), lineWidth, "…")
		if tasks[i].QuestID != nil {
			quest = append(quest, line)
		} else {
			other = append(other, line)
		}
	}
	left := section(T("Quest work")) + "\n"
	if first > 0 || last < len(tasks) {
		left += dim(fmt.Sprintf(T("  Tasks %d–%d of %d"), first+1, last, len(tasks))) + "\n"
	}
	if len(quest) == 0 {
		quest = append(quest, dim(T("  No quest work. Press n to add.")))
	}
	if len(other) == 0 {
		other = append(other, dim(T("  No other tasks.")))
	}
	left += strings.Join(quest, "\n") + "\n\n" + section(T("Other")) + "\n" + strings.Join(other, "\n")
	if len(inbox) > 0 {
		left += "\n\n" + strings.Join(inbox, "\n")
	}

	if !wide {
		used := 3 + strings.Count(left, "\n") + 1 + 2
		rows := max(1, m.bodyHeight()-used-1)
		right := section(T("Timeline")) + "\n" + strings.Join(m.timeline(rows, m.width-2, true), "\n")
		return title + "\n\n" + left + "\n\n" + right
	}
	w := max(36, m.width*55/100)
	rw := max(24, m.width-w-2)
	right := section(T("Timeline")) + "\n" + strings.Join(m.timeline(max(1, boxHeight-5), boxInner(rw), false), "\n")
	return title + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top,
		boxSized(left, w, boxHeight), "  ", boxSized(right, rw, boxHeight))
}

// inboxPreview reminds Home of unscheduled tasks: a heading with the count
// and, when there is room, the first few titles. Empty when the inbox is.
func (m model) inboxPreview(wide bool) []string {
	var open []domain.Task
	for _, t := range m.tasks {
		if t.Day == "" && !t.Done {
			open = append(open, t)
		}
	}
	if len(open) == 0 {
		return nil
	}
	head := section("Inbox") + "  " + dim(fmt.Sprintf("%d · ", len(open))) + m.mark("key:i", cyan("i")+dim(" "+T("open")))
	if !wide {
		return []string{head}
	}
	lines := []string{head}
	for i, t := range open {
		if i == 3 {
			lines = append(lines, dim(fmt.Sprintf(T("    … %d more"), len(open)-3)))
			break
		}
		lines = append(lines, dim("    · "+singleLine(t.Title)))
	}
	return lines
}

// goalMeter is a small progress bar toward the weekly Quest Work goal.
func (m model) goalMeter(width int) string {
	pct := domain.Percent(m.weekQuestTime, m.weekGoalSeconds)
	filled := min(width, pct*width/100)
	return bar(filled, width, orange) + dim(fmt.Sprintf(" %d%%", pct))
}

// timeline renders one line per hour. Compact mode lists only hours with entries.
func (m model) timeline(rows, width int, compact bool) []string {
	today := m.isToday(m.day)
	labels := make([][]string, 24)
	for h := 0; h < 24; h++ {
		var continued []string
		var seen []domain.CalendarItem
		for _, slot := range []int{h * 2, h*2 + 1} {
			items, _ := m.itemsInSlot(m.day, slot)
			for _, item := range items {
				if slices.Contains(seen, item) {
					continue
				}
				seen = append(seen, item)
				start := item.Start.In(m.day.Location())
				if start.Format(service.DayLayout) == m.day.Format(service.DayLayout) && start.Hour() == h {
					labels[h] = append(labels[h], m.itemLabel(item))
				} else {
					// Long blocks are labelled where they start; later hours show a bar.
					continued = append(continued, m.continuation(item))
				}
			}
		}
		if len(labels[h]) == 0 {
			// Only show running blocks when nothing new starts in this hour.
			labels[h] = continued
		}
	}
	var hours []int
	for h := 0; h < 24; h++ {
		inDay := !compact && h >= workdayStart && h <= workdayEnd
		if inDay || len(labels[h]) > 0 || today && h == m.now.Hour() {
			hours = append(hours, h)
		}
	}
	if len(hours) == 0 {
		return []string{dim(T("  Nothing scheduled."))}
	}
	if len(hours) > rows {
		anchor := 0
		for i, h := range hours {
			if today && h == m.now.Hour() {
				anchor = i - rows/2
			}
		}
		anchor = max(0, min(anchor, len(hours)-rows))
		hours = hours[anchor : anchor+rows]
	}
	out := make([]string, 0, len(hours))
	for _, h := range hours {
		gutter := "  "
		stamp := dim(fmt.Sprintf("%02d:00", h))
		bar := dim(" │ ")
		if today && h == m.now.Hour() {
			gutter, stamp, bar = accent("▸ "), accent(fmt.Sprintf("%02d:00", h)), accent(" ┿ ")
		}
		content := strings.Join(labels[h], dim(", "))
		if content == "" && today && h == m.now.Hour() {
			content = accent(T("now ") + m.now.Format("15:04"))
		}
		out = append(out, ansi.Truncate(gutter+stamp+bar+content, max(1, width), "…"))
	}
	return out
}

// busyGlyph marks imported appointments: they are not blocks of your own.
const busyGlyph = "░" // ▒ already means other work in the mono review

func isBusy(item domain.CalendarItem) bool { return item.TaskID == 0 && !item.Actual }

func itemMarker(item domain.CalendarItem) string {
	switch {
	case item.Actual:
		return "◆"
	case isBusy(item):
		return busyGlyph
	}
	return "◇"
}

func (m model) hasBusyItems() bool {
	for _, item := range m.calendarItems {
		if isBusy(item) {
			return true
		}
	}
	return false
}

func (m model) itemColor(item domain.CalendarItem) lipgloss.Style {
	if isBusy(item) {
		return lipgloss.NewStyle().Foreground(muted)
	}
	if item.Actual {
		return lipgloss.NewStyle().Foreground(teal)
	}
	for _, task := range m.tasks {
		if task.ID == item.TaskID {
			if task.QuestID == nil {
				break
			}
			return lipgloss.NewStyle().Foreground(m.taskQuestColor(task.QuestID))
		}
	}
	return lipgloss.NewStyle().Foreground(amber)
}

func (m model) itemLabel(item domain.CalendarItem) string {
	return m.itemColor(item).Render(itemMarker(item)+" "+item.Start.In(m.day.Location()).Format("15:04")) + " " + text(singleLine(item.Title))
}

func (m model) continuation(item domain.CalendarItem) string {
	return m.itemColor(item).Render("┃ ") + dim(singleLine(item.Title))
}

// Status glyphs that appear nowhere else: the calendar uses ◆ for worked
// time and ! for conflicts.
const (
	blockedGlyph = "⊘"
	markGlyph    = "▪"
)

// waitingLabel names what a blocked task waits for.
func (m model) waitingLabel(id int64) string {
	var names []string
	for _, need := range m.blocked[id] {
		if t, ok := m.taskByID(need); ok {
			names = append(names, ansi.Truncate(singleLine(t.Title), 24, "…"))
		} else {
			names = append(names, fmt.Sprintf("#%d", need))
		}
	}
	return T("waits for ") + strings.Join(names, ", ")
}

func (m model) taskLine(t domain.Task, index int) string {
	mark := "○"
	if t.Done {
		mark = "✓"
	} else if t.Recurring {
		mark = "↻"
	}
	blocked := len(m.blocked[t.ID]) > 0 && !t.Done
	if blocked {
		mark = blockedGlyph
	}
	// The cursor column carries the selection and the batch mark, so the
	// status glyph keeps showing whether a task is done, recurring or blocked.
	pointer, flag := " ", " "
	name := text(singleLine(t.Title))
	if index == m.selection {
		pointer, name = accent("›"), accent(singleLine(t.Title))
	}
	if m.marked[t.ID] {
		flag = cyan(markGlyph)
	}
	cursor := pointer + flag
	if t.Done {
		name = lipgloss.NewStyle().Foreground(muted).Strikethrough(true).Render(singleLine(t.Title))
	}
	when := "     "
	if t.StartAt != "" {
		when = t.StartAt
	}
	line := cursor + m.mark(fmt.Sprintf("done:%d", t.ID), dim(mark)) + dim(" "+when+"  ") + name
	if t.EstimateMin > 0 {
		line += dim("  " + domain.HumanDuration(int64(t.EstimateMin)*60))
	}
	if t.QuestName != "" {
		line += "  " + lipgloss.NewStyle().Foreground(m.taskQuestColor(t.QuestID)).Render("● "+singleLine(t.QuestName))
	}
	if blocked {
		line += "  " + dim(m.waitingLabel(t.ID))
	}
	return m.mark(fmt.Sprintf("task:%d", t.ID), line)
}
