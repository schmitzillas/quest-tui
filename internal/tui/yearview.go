package tui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

// Each day is two bar glyphs (mission work, other work) and a space.
const (
	yearCell     = 3
	yearMonthGap = 3
	yearBlock    = 7 * yearCell // width of one month block
)

func (m *model) loadYear() {
	m.yearReview, m.yearErr = m.svc.Year(m.day.Year(), m.day.Location())
}

// openDay jumps from the year to the calendar's day view of that day.
func (m *model) openDay(day time.Time) {
	m.tab, m.day = tabCalendar, day
	m.calendarDayView, m.calendarOverlap = true, 0
	m.calendarMin = workdayStart * 60
	// Start on the first booked work of the day when there is some.
	y, mo, d := day.Date()
	from := time.Date(y, mo, d, 0, 0, 0, 0, day.Location())
	if entries, err := m.db.WorkEntries(from, from.AddDate(0, 0, 1)); err == nil && len(entries) > 0 {
		first := entries[0].Start.In(day.Location())
		if !first.Before(from) {
			m.calendarMin = (first.Hour()*60 + first.Minute()) / m.step() * m.step()
		}
	}
	m.refresh()
}

// yearLines renders the year as a fixed header, the month grid and a fixed summary;
// focus is the grid line where the selected day's month row starts.
func (m model) yearLines() (header, lines, summary []string, focus int) {
	if m.yearErr != nil {
		return []string{warn(m.yearErr.Error())}, nil, nil, 0
	}
	r := m.yearReview
	width := max(24, m.width)
	columns := max(1, min(4, (width+yearMonthGap)/(yearBlock+yearMonthGap)))
	legend := colored(orange, "▆") + dim(" "+T("quest")) + "  " + colored(teal, otherGlyph("▆")) + dim(" "+T("other")) +
		"  " + dim("· "+T("no work"))
	header = []string{accent(fmt.Sprintf(T("YEAR %d"), r.Year)) + "  " + legend, ""}

	var peak int64 = 1
	for _, day := range r.Days {
		peak = max(peak, day.Actual())
	}
	byDate := make(map[string]domain.ReviewDay, len(r.Days))
	for _, day := range r.Days {
		byDate[day.Date.Format(service.DayLayout)] = day
	}
	loc := m.day.Location()
	for first := 1; first <= 12; first += columns {
		blocks := make([][]string, 0, columns)
		for month := first; month < first+columns && month <= 12; month++ {
			start := time.Date(r.Year, time.Month(month), 1, 0, 0, 0, 0, loc)
			if start.Month() == m.day.Month() {
				focus = len(lines)
			}
			blocks = append(blocks, m.monthBlock(start, byDate, peak))
		}
		for row := 0; row < len(blocks[0]); row++ {
			parts := make([]string, 0, len(blocks))
			for _, block := range blocks {
				parts = append(parts, block[row])
			}
			lines = append(lines, strings.Join(parts, strings.Repeat(" ", yearMonthGap)))
		}
		lines = append(lines, "")
	}
	return header, lines, m.yearSummary(byDate), focus
}

// monthBlock is a fixed 8-line block: name, weekday initials and six week rows.
func (m model) monthBlock(start time.Time, byDate map[string]domain.ReviewDay, peak int64) []string {
	name := localDate(start, "January")
	title := section(name)
	if start.Month() == m.day.Month() {
		title = accent(strings.ToUpper(name))
	}
	block := []string{pad(title, yearBlock)}
	var initials strings.Builder
	monday := domain.WeekStart(start)
	for i := 0; i < 7; i++ {
		initials.WriteString(fmt.Sprintf("%-3s", string([]rune(localDate(monday.AddDate(0, 0, i), "Mon"))[:2])))
	}
	block = append(block, dim(initials.String()))
	day := monday
	for week := 0; week < 6; week++ {
		var row strings.Builder
		for i := 0; i < 7; i++ {
			if day.Month() == start.Month() {
				row.WriteString(m.yearDay(day, byDate[day.Format(service.DayLayout)], peak))
			} else {
				row.WriteString(strings.Repeat(" ", yearCell))
			}
			day = day.AddDate(0, 0, 1)
		}
		block = append(block, row.String())
	}
	return block
}

// yearDay draws one day: an orange bar for mission work and a teal bar for other work.
func (m model) yearDay(day time.Time, totals domain.ReviewDay, peak int64) string {
	selected := day.Format(service.DayLayout) == m.day.Format(service.DayLayout)
	today := m.isToday(day)
	level := func(seconds int64) int {
		if seconds <= 0 {
			return 0
		}
		return max(1, min(8, int((seconds*8+peak-1)/peak)))
	}
	style := func(c color.Color) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(c)
		if selected {
			s = s.Reverse(true).Bold(true)
		}
		return s
	}
	var cell string
	switch {
	case totals.Actual() == 0 && day.After(m.now):
		cell = style(border).Render("  ")
	case totals.Actual() == 0:
		c := muted
		if today {
			c = orange
		}
		cell = style(c).Render("· ")
	default:
		quest, other := eighths[level(totals.QuestSeconds)], otherGlyph(eighths[level(totals.OtherSeconds)])
		if quest == " " {
			quest = "▁"
			cell = style(border).Render(quest) + style(teal).Render(other)
		} else {
			cell = style(orange).Render(quest) + style(teal).Render(other)
		}
	}
	marker := " "
	if today {
		marker = accent("•")
	}
	return m.mark("yday:"+day.Format(service.DayLayout), cell) + marker
}

func (m model) yearSummary(byDate map[string]domain.ReviewDay) []string {
	r := m.yearReview
	d := domain.HumanDuration
	lines := []string{text(fmt.Sprintf(T("Quest work %s  ·  Other %s  ·  %d days with work"),
		d(r.QuestSeconds), d(r.OtherSeconds), r.WorkDays))}
	if r.Best.Actual() > 0 {
		lines[0] += dim(fmt.Sprintf(T("  ·  best day %s (%s)"), localDate(r.Best.Date, "Mon 02 Jan"), d(r.Best.Actual())))
	}
	selected := byDate[m.day.Format(service.DayLayout)]
	info := accent(localDate(m.day, "Monday, January 02")) + "  "
	if selected.Actual() == 0 {
		info += dim(T("no work booked"))
	} else {
		info += text(d(selected.Actual())) + dim(fmt.Sprintf(T(" (quest %s, other %s)"), d(selected.QuestSeconds), d(selected.OtherSeconds)))
	}
	lines = append(lines, "", info+dim("  ·  "+T("Enter or click opens the day")))
	return lines
}

// yearView keeps header and summary fixed and scrolls the months so the selected one stays visible.
func (m model) yearView() string {
	header, grid, summary, focus := m.yearLines()
	room := max(1, m.bodyHeight()-len(header)-len(summary))
	first := 0
	if len(grid) > room {
		first = max(0, min(focus-1, len(grid)-room))
	}
	grid = grid[first:min(len(grid), first+room)]
	for len(grid) < room {
		grid = append(grid, "")
	}
	lines := append(append(append([]string{}, header...), grid...), summary...)
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, max(1, m.width), "…")
	}
	return strings.Join(lines, "\n")
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}
