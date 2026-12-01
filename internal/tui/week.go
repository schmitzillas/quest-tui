package tui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

func (m model) dayHeading(day time.Time) string {
	label := strings.ToUpper(day.Format("Mon 02"))
	if m.isToday(day) {
		label += " •"
	}
	switch {
	case day.Format(service.DayLayout) == m.day.Format(service.DayLayout):
		return accent(label)
	case m.isToday(day):
		return cyan(label)
	}
	return lipgloss.NewStyle().Foreground(muted).Bold(true).Render(label)
}

func (m model) plan() string {
	first, count, width := m.weekColumns(m.width, 16)
	height := max(6, m.bodyHeight()-2)
	inner := boxInner(width)
	limit := max(1, height-7)
	columns := make([]string, 0, count)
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
			marker := "○"
			switch {
			case task.Done:
				marker = "✓"
			case task.Recurring:
				marker = "↻"
			}
			title := ansi.Truncate(singleLine(task.Title), max(1, inner-2), "…")
			name := text(title)
			switch {
			case selected && index == m.selection:
				name = accent(title)
			case task.Done:
				name = dim(title)
			}
			column = append(column, lipgloss.NewStyle().Foreground(m.taskQuestColor(task.QuestID)).Render(marker)+" "+name)
		}
		if len(tasks) == 0 {
			column = append(column, dim("·"))
		}
		if len(tasks) > limit {
			column = append(column, dim(fmt.Sprintf("%d–%d/%d", start+1, end, len(tasks))))
		}
		style := lipgloss.NewStyle().Width(width).Height(height).Padding(1, 2).
			Border(lipgloss.RoundedBorder()).BorderForeground(border).Background(panel)
		if selected {
			style = style.BorderForeground(orange)
		}
		columns = append(columns, style.Render(strings.Join(column, "\n")))
	}
	return m.weekHeading("PLAN") + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, columns...)
}

// cellPainter styles every fragment of a calendar cell with the same background,
// so nested colors cannot reset the column highlight.
type cellPainter struct{ bg color.Color }

func (p cellPainter) paint(fg color.Color, bold bool, s string) string {
	style := lipgloss.NewStyle().Foreground(fg).Bold(bold)
	if p.bg != nil {
		style = style.Background(p.bg)
	}
	return style.Render(s)
}

func (m model) calendarCell(day time.Time, slot, width int, cursor bool) string {
	date := day.Format(service.DayLayout)
	selectedDay := date == m.day.Format(service.DayLayout)
	painter := cellPainter{}
	switch {
	case cursor:
		painter.bg = cursorBG
	case selectedDay:
		painter.bg = columnBG
	}
	items, overlap := m.itemsInSlot(day, slot)
	// Planned blocks first; the block chosen with o leads in the cursor cell.
	slices.SortStableFunc(items, func(a, b domain.CalendarItem) int {
		switch {
		case a.Actual == b.Actual:
			return 0
		case a.Actual:
			return 1
		}
		return -1
	})
	if cursor {
		if chosen, ok := m.selectedCalendarBlock(); ok {
			if i := slices.Index(items, chosen); i > 0 {
				items = append([]domain.CalendarItem{chosen}, slices.Delete(slices.Clone(items), i, i+1)...)
			}
		}
	}
	nowSlot := m.isToday(day) && slot == m.now.Hour()*2+m.now.Minute()/30

	var out strings.Builder
	used := 0
	write := func(fg color.Color, bold bool, s string) {
		s = ansi.Truncate(s, max(0, width-used), "…")
		used += ansi.StringWidth(s)
		out.WriteString(painter.paint(fg, bold, s))
	}
	if cursor {
		write(orange, true, "›")
	}
	if overlap {
		write(red, true, "!")
	}
	if len(items) > 0 {
		item := items[0]
		fg := m.itemColor(item).GetForeground()
		start := item.Start.In(day.Location())
		slotStart := time.Date(day.Year(), day.Month(), day.Day(), slot/2, slot%2*30, 0, 0, day.Location())
		more := ""
		if len(items) > 1 {
			more = fmt.Sprintf(" +%d", len(items)-1)
		}
		titleWidth := max(1, width-used-2-ansi.StringWidth(more))
		if start.Before(slotStart) {
			// Continuation of a block that began earlier: draw a bar instead of repeating the title.
			write(fg, false, "┃")
			if more != "" {
				write(muted, false, more)
			}
		} else {
			marker := "◇"
			if item.Actual {
				marker = "◆"
			}
			write(fg, true, marker+" ")
			write(pale, false, ansi.Truncate(singleLine(item.Title), titleWidth, "…"))
			write(muted, false, more)
		}
	} else if nowSlot {
		write(orange, false, strings.Repeat("━", max(0, width-used-1)))
	}
	if pad := width - used; pad > 0 {
		out.WriteString(painter.paint(pale, false, strings.Repeat(" ", pad)))
	}
	return out.String()
}

func (m model) calendar() string {
	if m.calendarErr != nil {
		return warn(m.calendarErr.Error())
	}
	const gutter = 8
	first, count, width := m.weekColumns(m.width-gutter, 15)
	legend := lipgloss.NewStyle().Foreground(amber).Render("◇") + dim(" planned   ") +
		lipgloss.NewStyle().Foreground(teal).Render("◆") + dim(" worked   ") +
		lipgloss.NewStyle().Foreground(red).Render("!") + dim(" conflict   ") +
		accent("━") + dim(" now")
	out := m.weekHeading("CALENDAR") + "\n" + legend + "\n" + strings.Repeat(" ", gutter)
	for i := 0; i < count; i++ {
		out += lipgloss.NewStyle().Width(width).Render(m.dayHeading(first.AddDate(0, 0, i)))
	}
	out += "\n"
	rows := min(48, max(1, m.bodyHeight()-5))
	start := max(0, min(48-rows, m.calendarSlot-rows/2))
	date := m.day.Format(service.DayLayout)
	nowSlot := -1
	if !m.now.Before(first) && m.now.Before(first.AddDate(0, 0, count)) {
		nowSlot = m.now.Hour()*2 + m.now.Minute()/30
	}
	for slot := start; slot < start+rows; slot++ {
		stamp := slotLabel(slot)
		switch {
		case slot == m.calendarSlot:
			out += accent(stamp + " ▸ ")
		case slot == nowSlot:
			out += accent(stamp) + accent(" ━ ")
		case slot%2 == 0:
			out += text(stamp) + dim(" │ ")
		default:
			out += dim(stamp + " ┊ ")
		}
		for i := 0; i < count; i++ {
			day := first.AddDate(0, 0, i)
			cursor := day.Format(service.DayLayout) == date && slot == m.calendarSlot
			out += m.calendarCell(day, slot, width, cursor)
		}
		out += "\n"
	}
	if selected, ok := m.selectedCalendarBlock(); ok {
		loc := m.day.Location()
		detail := m.itemColor(selected).Render("◇ ") + text(singleLine(selected.Title)) +
			dim(fmt.Sprintf("  ·  %s–%s  ·  task #%d", selected.Start.In(loc).Format("15:04"), selected.End.In(loc).Format("15:04"), selected.TaskID))
		if _, overlap := m.itemsInSlot(m.day, m.calendarSlot); overlap {
			detail += "  " + warn("! conflict") + dim(" · o next block")
		}
		out += "  " + detail
	} else {
		out += dim("  " + m.day.Format("Mon 02 Jan") + " " + slotLabel(m.calendarSlot) + " · free · n to plan a block")
	}
	return out
}
