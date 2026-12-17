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
	label := strings.ToUpper(localDate(day, "Mon 02"))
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
	// The inbox sits left of the days so tasks can be pulled onto them.
	// Below 130 columns the inbox column appears only while it has the selection.
	inboxWidth := 0
	if m.width >= 130 || m.planInbox && m.width >= 60 {
		inboxWidth = max(18, m.width/8)
	}
	first, count, width := m.weekColumns(m.width-inboxWidth, 16)
	height := max(6, m.bodyHeight()-2)
	// Border, heading, day total and the range line leave the rest for tasks.
	limit := max(1, height-5)
	columns := make([]string, 0, count+1)
	if inboxWidth > 0 || m.planInbox {
		if inboxWidth == 0 {
			// Too narrow for both: show only the inbox while it has the selection.
			inboxWidth, count = m.width, 0
		}
		var inbox []domain.Task
		for _, task := range m.tasks {
			if task.Day == "" && m.matchesSearch(task) {
				inbox = append(inbox, task)
			}
		}
		heading := lipgloss.NewStyle().Foreground(muted).Bold(true).Render(fmt.Sprintf(T("INBOX %d"), len(inbox)))
		if m.planInbox {
			heading = accent(fmt.Sprintf(T("INBOX %d"), len(inbox)))
		}
		columns = append(columns, m.planColumn("inbox", m.mark("inboxcol", heading), inbox, inboxWidth, height, limit, m.planInbox))
	}
	for i := 0; i < count; i++ {
		day := first.AddDate(0, 0, i)
		date := day.Format(service.DayLayout)
		var tasks []domain.Task
		for _, task := range m.tasks {
			if task.Day == date && m.matchesSearch(task) {
				tasks = append(tasks, task)
			}
		}
		selected := !m.planInbox && date == m.day.Format(service.DayLayout)
		columns = append(columns, m.planColumn(date, m.mark("day:"+date, m.dayHeading(day)), tasks, width, height, limit, selected))
	}
	heading := m.weekHeading("PLAN")
	if inboxWidth == 0 {
		open := 0
		for _, task := range m.tasks {
			if task.Day == "" && !task.Done {
				open++
			}
		}
		heading += dim(fmt.Sprintf(T("  ·  Inbox %d "), open)) + cyan("i")
	}
	return heading + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, columns...)
}

func (m model) matchesSearch(task domain.Task) bool {
	return strings.Contains(strings.ToLower(task.Title), strings.ToLower(m.search))
}

// planColumn renders one boxed task list; selected marks the column holding the cursor.
func (m model) planColumn(column string, heading string, tasks []domain.Task, width, height, limit int, selected bool) string {
	inner := max(1, width-4)
	lines := []string{heading, dim(ansi.Truncate(planTotal(tasks), inner, ""))}
	start, end := 0, min(len(tasks), limit)
	if selected {
		start, end = m.visibleRange(len(tasks), limit)
	}
	// Titles take two lines when every task of the column still fits.
	wrap := 2*len(tasks) <= limit
	for index := start; index < end; index++ {
		task := tasks[index]
		marker := "○"
		switch {
		case task.Done:
			marker = "✓"
		case len(m.blocked[task.ID]) > 0:
			marker = blockedGlyph
		case task.Recurring:
			marker = "↻"
		}
		title := singleLine(task.Title)
		rows := []string{ansi.Truncate(title, max(1, inner-2), "…")}
		if wrap && ansi.StringWidth(title) > inner-2 {
			wrapped := strings.Split(ansi.Wordwrap(title, max(1, inner-2), ""), "\n")
			rows = []string{ansi.Truncate(wrapped[0], max(1, inner-2), "…")}
			if len(wrapped) > 1 {
				rows = append(rows, ansi.Truncate(strings.Join(wrapped[1:], " "), max(1, inner-2), "…"))
			}
		}
		paint := text
		switch {
		case selected && index == m.selection:
			paint = accent
		case task.Done:
			paint = dim
		}
		dot := m.mark(fmt.Sprintf("done:%d", task.ID), lipgloss.NewStyle().Foreground(m.taskQuestColor(task.QuestID)).Render(marker))
		if m.marked[task.ID] {
			dot = cyan(markGlyph)
		}
		lines = append(lines, m.mark(taskZone(column, task), dot+" "+paint(rows[0])))
		for _, row := range rows[1:] {
			lines = append(lines, m.mark(taskZone(column, task), "  "+paint(row)))
		}
	}
	if len(tasks) == 0 {
		lines = append(lines, dim("·"))
	}
	if len(tasks) > limit {
		lines = append(lines, dim(fmt.Sprintf("%d–%d/%d", start+1, end, len(tasks))))
	}
	style := lipgloss.NewStyle().Width(width).Height(height).Padding(0, 1).
		Border(lipgloss.RoundedBorder()).BorderForeground(border).Background(panel)
	if selected {
		style = style.BorderForeground(orange)
		if theme != themeNeon {
			// Without the neon border color, a heavier line shows the selected column.
			style = style.Border(lipgloss.ThickBorder())
		}
	}
	return style.Render(strings.Join(lines, "\n"))
}

// planTotal sums the estimates of a column's open tasks.
func planTotal(tasks []domain.Task) string {
	minutes := 0
	for _, t := range tasks {
		if !t.Done {
			minutes += t.EstimateMin
		}
	}
	if minutes == 0 {
		return ""
	}
	return "Σ " + domain.HumanDuration(int64(minutes)*60)
}

// cellPainter styles every fragment of a calendar cell with the same background,
// so nested colors cannot reset the column highlight.
type cellPainter struct {
	bg      color.Color
	reverse bool // marks the cursor where the theme has no background colors
}

func (p cellPainter) paint(fg color.Color, bold bool, s string) string {
	style := lipgloss.NewStyle().Foreground(fg).Bold(bold)
	if p.reverse {
		style = style.Reverse(true)
	}
	if p.bg != nil {
		style = style.Background(p.bg)
	}
	return style.Render(s)
}

func (m model) calendarCell(day time.Time, minute, width int, cursor bool) string {
	date := day.Format(service.DayLayout)
	selectedDay := date == m.day.Format(service.DayLayout)
	painter := cellPainter{}
	switch {
	case cursor:
		painter.bg, painter.reverse = cursorBG, theme != themeNeon
	case selectedDay:
		painter.bg = columnBG
	}
	items, overlap := m.itemsInRange(day, minute, m.step())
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
		if chosen, ok := m.selectedCalendarItem(); ok {
			if i := slices.Index(items, chosen); i > 0 {
				items = append([]domain.CalendarItem{chosen}, slices.Delete(slices.Clone(items), i, i+1)...)
			}
		}
	}
	nowMinute := m.now.Hour()*60 + m.now.Minute()
	nowSlot := m.isToday(day) && nowMinute >= minute && nowMinute < minute+m.step()

	var out strings.Builder
	used := 0
	// Week columns keep their last cell free so neighbouring days never touch.
	limit := width
	if !m.calendarDayView && width > 6 {
		limit = width - 1
	}
	write := func(fg color.Color, bold bool, s string) {
		s = ansi.Truncate(s, max(0, limit-used), "…")
		used += ansi.StringWidth(s)
		out.WriteString(painter.paint(fg, bold, s))
	}
	if cursor {
		write(orange, true, "›")
	}
	if overlap {
		write(red, true, "!")
	}
	if m.calendarDayView && len(items) > 0 {
		// Day view has room for every item with times and quest.
		loc := day.Location()
		for n, item := range items {
			if n > 0 {
				write(muted, false, "   ")
			}
			fg := m.itemColor(item).GetForeground()
			if item.Start.In(loc).Before(clockAt(day, minute)) {
				write(fg, false, "┃ ")
				write(muted, false, singleLine(item.Title))
				continue
			}
			write(fg, true, itemMarker(item)+" ")
			write(muted, false, item.Start.In(loc).Format("15:04")+"–"+item.End.In(loc).Format("15:04")+" ")
			write(pale, true, singleLine(item.Title))
			if task, ok := m.taskByID(item.TaskID); ok && task.QuestName != "" {
				write(fg, false, "  ● "+singleLine(task.QuestName))
			}
		}
	} else if len(items) > 0 {
		item := items[0]
		fg := m.itemColor(item).GetForeground()
		start := item.Start.In(day.Location())
		slotStart := clockAt(day, minute)
		more := ""
		if len(items) > 1 {
			more = fmt.Sprintf(" +%d", len(items)-1)
		}
		titleWidth := max(1, limit-used-2-ansi.StringWidth(more))
		if start.Before(slotStart) {
			// Continuation of a block that began earlier: draw a bar instead of repeating the title.
			write(fg, false, "┃")
			if more != "" {
				write(muted, false, more)
			}
			if nowSlot {
				// The now line runs on through blocks that are in progress.
				write(orange, false, " "+strings.Repeat("━", max(0, limit-used-1)))
			}
		} else {
			write(fg, true, itemMarker(item)+" ")
			write(pale, false, ansi.Truncate(singleLine(item.Title), titleWidth, "…"))
			write(muted, false, more)
		}
	} else if nowSlot {
		write(orange, false, strings.Repeat("━", max(0, limit-used)))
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
	sidebar := 0
	if m.calendarDayView && m.width >= 80 || m.width >= 140 {
		sidebar = min(40, max(26, m.width/4))
	}
	if sidebar == 0 {
		return m.calendarGrid(m.width)
	}
	grid := m.calendarGrid(m.width - sidebar - 2)
	height := strings.Count(grid, "\n") + 1
	return lipgloss.JoinHorizontal(lipgloss.Top, grid, "  ", m.calendarSidebar(sidebar, height))
}

func (m model) taskByID(id int64) (domain.Task, bool) {
	for _, task := range m.tasks {
		if task.ID == id {
			return task, true
		}
	}
	return domain.Task{}, false
}

// unplannedTasks are the open tasks listed on day without a planned block that day.
func (m model) unplannedTasks(day time.Time) []domain.Task {
	date := day.Format(service.DayLayout)
	planned := map[int64]bool{}
	for _, item := range m.calendarItems {
		if !item.Actual && item.Start.In(day.Location()).Format(service.DayLayout) == date {
			planned[item.TaskID] = true
		}
	}
	var out []domain.Task
	for _, task := range m.tasks {
		if task.Day == date && !task.Done && !planned[task.ID] {
			out = append(out, task)
		}
	}
	return out
}

func (m model) calendarSidebar(width, height int) string {
	inner := boxInner(width)
	line := func(task domain.Task) string {
		estimate := ""
		if task.EstimateMin > 0 {
			estimate = "  " + domain.HumanDuration(int64(task.EstimateMin)*60)
		}
		title := ansi.Truncate(singleLine(task.Title), max(1, inner-2-ansi.StringWidth(estimate)), "…")
		return lipgloss.NewStyle().Foreground(m.taskQuestColor(task.QuestID)).Render("○") + " " + text(title) + dim(estimate)
	}
	lines := []string{section(T("Not yet planned")), dim(localDate(m.day, "Mon 02 Jan")), ""}
	unplanned := m.unplannedTasks(m.day)
	var total int
	for _, task := range unplanned {
		total += task.EstimateMin
	}
	room := max(1, height-12)
	for i, task := range unplanned {
		if i == room {
			lines = append(lines, dim(fmt.Sprintf(T("+%d more"), len(unplanned)-room)))
			break
		}
		lines = append(lines, m.mark(fmt.Sprintf("plantask:%d", task.ID), line(task)))
	}
	if len(unplanned) == 0 {
		lines = append(lines, dim(T("Everything is planned ✓")))
	} else if total > 0 {
		lines = append(lines, dim("Σ "+domain.HumanDuration(int64(total)*60)))
	}
	var inbox int
	for _, task := range m.tasks {
		if task.Day == "" && !task.Done {
			inbox++
		}
	}
	lines = append(lines, "", section("Inbox")+dim(fmt.Sprintf(T("  %d open"), inbox)), "",
		cyan("n")+dim(T(" plans at ")+minuteLabel(m.calendarMin)))
	return boxSized(strings.Join(lines, "\n"), width, height)
}

func (m model) calendarGrid(totalWidth int) string {
	const gutter = 8
	first, count, width := m.weekColumns(totalWidth-gutter, 15)
	heading := m.weekHeading(T("CALENDAR"))
	if m.calendarDayView {
		first, count, width = clockAt(m.day, 0), 1, max(10, totalWidth-gutter)
		heading = accent(T("CALENDAR")) + "  " + dim(T("Day view · ")+localDate(m.day, "Monday, 02 January"))
	}
	legend := lipgloss.NewStyle().Foreground(amber).Render("◇") + dim(T(" planned   ")) +
		lipgloss.NewStyle().Foreground(teal).Render("◆") + dim(T(" worked   ")) +
		lipgloss.NewStyle().Foreground(red).Render("!") + dim(T(" conflict   ")) +
		accent("━") + dim(T(" now"))
	if m.hasBusyItems() {
		legend += "   " + lipgloss.NewStyle().Foreground(muted).Render(busyGlyph) + dim(" "+T("Busy"))
	}
	legend += dim(fmt.Sprintf(T("   ·   %d min per row"), m.step()))
	out := heading + "\n" + legend + "\n" + strings.Repeat(" ", gutter)
	for i := 0; i < count; i++ {
		day := first.AddDate(0, 0, i)
		out += m.mark("day:"+day.Format(service.DayLayout), lipgloss.NewStyle().Width(width).Render(m.dayHeading(day)))
	}
	out += "\n"
	step := m.step()
	total := 24 * 60 / step
	rows := min(total, max(1, m.bodyHeight()-5))
	cursorRow := m.calendarMin / step
	// Open on the working day and scroll only as far as the cursor needs.
	start := min(workdayStart*60/step, total-rows)
	switch {
	case cursorRow < start:
		start = cursorRow
	case cursorRow >= start+rows:
		start = cursorRow - rows + 1
	}
	date := m.day.Format(service.DayLayout)
	nowRow := -1
	if !m.now.Before(first) && m.now.Before(first.AddDate(0, 0, count)) {
		nowRow = (m.now.Hour()*60 + m.now.Minute()) / step
	}
	for row := start; row < start+rows; row++ {
		minute := row * step
		stamp := minuteLabel(minute)
		switch {
		case row == cursorRow:
			out += accent(stamp + " ▸ ")
		case row == nowRow:
			out += accent(stamp) + accent(" ━ ")
		case minute%60 == 0:
			out += text(stamp) + dim(" │ ")
		default:
			out += dim(stamp + " ┊ ")
		}
		for i := 0; i < count; i++ {
			day := first.AddDate(0, 0, i)
			cursor := day.Format(service.DayLayout) == date && row == cursorRow
			out += m.mark(fmt.Sprintf("cal:%s/%d", day.Format(service.DayLayout), minute), m.calendarCell(day, minute, width, cursor))
		}
		out += "\n"
	}
	if worked, ok := m.selectedCalendarItem(); ok && worked.Actual {
		loc := m.day.Location()
		length := worked.End.Sub(worked.Start)
		detail := m.itemColor(worked).Render("◆ ") + text(singleLine(worked.Title)) +
			dim(fmt.Sprintf("  ·  %s – %s  ·  %s", localDate(worked.Start.In(loc), "Mon 02")+" "+worked.Start.In(loc).Format("15:04"),
				localDate(worked.End.In(loc), "Mon 02")+" "+worked.End.In(loc).Format("15:04"), domain.HumanDuration(int64(length/time.Second))))
		if length > domain.SuspiciousWork {
			detail += "  " + warn(T("! very long"))
		}
		out += "  " + detail + dim("  ·  "+T("e correct · x delete"))
	} else if selected, ok := m.selectedCalendarBlock(); ok {
		loc := m.day.Location()
		detail := m.itemColor(selected).Render("◇ ") + text(singleLine(selected.Title)) +
			dim(fmt.Sprintf("  ·  %s–%s", selected.Start.In(loc).Format("15:04"), selected.End.In(loc).Format("15:04")))
		if _, overlap := m.itemsInRange(m.day, m.calendarMin, step); overlap {
			detail += "  " + warn(T("! conflict")) + dim(T(" · o next block"))
		}
		out += "  " + detail
	} else {
		out += dim("  " + localDate(m.day, "Mon 02 Jan") + " " + minuteLabel(m.calendarMin) + T(" · free · n plans a block here"))
	}
	return out
}
