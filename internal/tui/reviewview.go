package tui

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

// eighths draws fractional bar heights.
var eighths = []string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

// reviewLines renders the weekly review dashboard as lines for the scrolling viewport.
func (m model) reviewLines() []string {
	r := m.weeklyReview
	width := max(20, m.width)
	blocks := []string{m.weekHeading(T("WEEKLY REVIEW")), m.reviewTiles(width)}
	if width >= 100 {
		left := width*58/100 - 1
		right := width - left - 2
		chartHeight := 7
		bottom := 2 + max(len(m.weeklyReview.History)+2, min(len(m.weeklyReview.Tasks), 6)+3) + 2
		blocks = append(blocks,
			lipgloss.JoinHorizontal(lipgloss.Top,
				boxTight(m.weekChart(boxInner(left), chartHeight), left, chartHeight+7), "  ",
				boxTight(m.questBars(boxInner(right)), right, chartHeight+7)),
			lipgloss.JoinHorizontal(lipgloss.Top,
				boxTight(m.trend(boxInner(left)), left, bottom), "  ",
				boxTight(m.estimateTable(boxInner(right), 6), right, bottom)))
	} else {
		blocks = append(blocks,
			boxTight(m.weekChart(boxInner(width), 6), width, 0),
			boxTight(m.questBars(boxInner(width)), width, 0),
			boxTight(m.trend(boxInner(width)), width, 0),
			boxTight(m.estimateTable(boxInner(width), 8), width, 0))
	}
	if r.Actual() == 0 && r.Planned == 0 {
		blocks = append(blocks, dim(T("No time tracked or planned this week. f starts a focus timer, a logs time.")))
	}
	return strings.Split(strings.Join(blocks, "\n"), "\n")
}

func (m model) reviewTiles(width int) string {
	r := m.weeklyReview
	d := domain.HumanDuration
	var previous domain.WorkTotals
	if len(r.History) >= 2 {
		previous = r.History[len(r.History)-2].WorkTotals
	}
	change := r.Actual() - previous.Actual()
	arrow, changeColor := "▲", teal
	if change < 0 {
		arrow, changeColor = "▼", amber
	}
	if change == 0 {
		arrow, changeColor = "=", muted
	}
	delta := r.Delta()
	deltaColor := teal
	if delta < 0 {
		deltaColor = amber
	}
	goal := r.GoalProgress(r.GoalSeconds)
	tiles := []struct {
		label, value, detail string
		bar                  string
	}{
		{T("Quest work"), d(r.QuestSeconds), fmt.Sprintf(T("of %s goal"), d(r.GoalSeconds)), meter(goal, orange)},
		{T("Planned → actual"), d(r.Planned) + " → " + d(r.Actual()), colored(deltaColor, domain.SignedDuration(delta)), ""},
		{T("Quest share"), fmt.Sprintf("%d%%", r.QuestShare()), T("Other") + " " + d(r.OtherSeconds), meter(r.QuestShare(), teal)},
		{T("vs previous week"), colored(changeColor, arrow+" "+domain.SignedDuration(change)), T("Previous week ") + d(previous.Actual()), ""},
	}
	columns := 4
	switch {
	case width < 60:
		columns = 1
	case width < 100:
		columns = 2
	}
	tileWidth := (width - (columns-1)*2) / columns
	var rows, row []string
	for i, tile := range tiles {
		inner := boxInner(tileWidth)
		content := section(tile.label) + "\n" + lipgloss.NewStyle().Foreground(pale).Bold(true).Render(tile.value) + "\n" + dim(tile.detail)
		if tile.bar != "" {
			content += "\n" + fitMeter(tile.bar, inner)
		} else {
			content += "\n"
		}
		row = append(row, boxTight(content, tileWidth, 6))
		if len(row) == columns || i == len(tiles)-1 {
			parts := make([]string, 0, len(row)*2)
			for k, tile := range row {
				if k > 0 {
					parts = append(parts, "  ")
				}
				parts = append(parts, tile)
			}
			rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, parts...))
			row = nil
		}
	}
	return strings.Join(rows, "\n")
}

func colored(c color.Color, s string) string {
	return lipgloss.NewStyle().Foreground(c).Bold(true).Render(s)
}

// meter is a placeholder carrying percent and color; fitMeter draws it at the final width.
func meter(percent int, c color.Color) string {
	return fmt.Sprintf("%d|%s", percent, colorHex(c))
}

func colorHex(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02X%02X%02X", r>>8, g>>8, b>>8)
}

func fitMeter(spec string, width int) string {
	var percent int
	var hex string
	fmt.Sscanf(strings.Replace(spec, "|", " ", 1), "%d %s", &percent, &hex)
	label := fmt.Sprintf(" %d%%", percent)
	bar := max(4, width-ansi.StringWidth(label))
	filled := min(bar, percent*bar/100)
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Render(strings.Repeat("━", filled)) +
		lipgloss.NewStyle().Foreground(border).Render(strings.Repeat("━", bar-filled)) + dim(label)
}

// weekChart draws one column per weekday: worked time stacked quest (orange) over other (teal),
// with the planned time as a thin bar beside it.
func (m model) weekChart(width, height int) string {
	r := m.weeklyReview
	var peak int64 = 1
	for _, day := range r.Days {
		peak = max(peak, day.Actual(), day.Planned)
	}
	colWidth := max(5, width/max(1, len(r.Days)))
	barWidth := max(2, min(6, colWidth-3))
	cell := func(value int64, level int) int {
		// Eighths filled in this row, counted from the bottom.
		units := int(float64(value) / float64(peak) * float64(height*8))
		return max(0, min(8, units-level*8))
	}
	lines := []string{section(T("Daily work")) + "  " + colored(orange, "█") + dim(" "+T("quest")) + "  " +
		colored(teal, "█") + dim(" "+T("other")) + "  " + dim("▏"+T("planned")), ""}
	for row := height - 1; row >= 0; row-- {
		var line strings.Builder
		for _, day := range r.Days {
			questUnits := int(float64(day.QuestSeconds) / float64(peak) * float64(height*8))
			actual := cell(day.Actual(), row)
			c := teal
			if row*8+actual <= questUnits || row*8 < questUnits {
				c = orange
			}
			bar := lipgloss.NewStyle().Foreground(c).Render(strings.Repeat(eighths[actual], barWidth))
			plan := lipgloss.NewStyle().Foreground(muted).Render(eighths[cell(day.Planned, row)])
			line.WriteString(" " + bar + plan + strings.Repeat(" ", max(0, colWidth-barWidth-2)))
		}
		lines = append(lines, line.String())
	}
	var labels, values strings.Builder
	for _, day := range r.Days {
		label := localDate(day.Date, "Mon")
		if day.Date.Format(service.DayLayout) == m.now.Format(service.DayLayout) {
			label = accent(label)
		} else {
			label = text(label)
		}
		labels.WriteString(" " + label + strings.Repeat(" ", max(0, colWidth-1-ansi.StringWidth(ansi.Strip(label)))))
		value := domain.HumanDuration(day.Actual())
		if day.Actual() == 0 {
			value = "·"
		}
		values.WriteString(" " + dim(ansi.Truncate(value, colWidth-1, "")) + strings.Repeat(" ", max(0, colWidth-1-ansi.StringWidth(ansi.Truncate(value, colWidth-1, "")))))
	}
	lines = append(lines, dim(strings.Repeat("─", min(width, colWidth*len(r.Days)))), labels.String(), values.String())
	return strings.Join(lines, "\n")
}

func (m model) questBars(width int) string {
	r := m.weeklyReview
	lines := []string{section(T("Hours by quest")), ""}
	if len(r.Quests) == 0 {
		return strings.Join(append(lines, dim(T("No quest work this week."))), "\n")
	}
	quests := slices.Clone(r.Quests)
	slices.SortStableFunc(quests, func(a, b domain.ReviewQuest) int { return cmp.Compare(b.Seconds, a.Seconds) })
	var total int64
	for _, q := range quests {
		total += q.Seconds
	}
	for _, q := range quests {
		c := questColor(q.ID, "")
		for _, known := range m.quests {
			if known.ID == q.ID {
				c = questColor(known.ID, known.Color)
			}
		}
		value := fmt.Sprintf("%s  %d%%", domain.HumanDuration(q.Seconds), domain.Percent(q.Seconds, total))
		name := ansi.Truncate(singleLine(q.Name), max(4, width-ansi.StringWidth(value)-3), "…")
		lines = append(lines, colored(c, "● ")+text(name)+
			strings.Repeat(" ", max(1, width-2-ansi.StringWidth(name)-ansi.StringWidth(value)))+dim(value))
		bar := max(1, width)
		filled := max(1, int(float64(q.Seconds)/float64(quests[0].Seconds)*float64(bar)))
		lines = append(lines, lipgloss.NewStyle().Foreground(c).Render(strings.Repeat("▬", filled)))
	}
	return strings.Join(lines, "\n")
}

func (m model) trend(width int) string {
	r := m.weeklyReview
	lines := []string{section(T("Four weeks")), ""}
	var peak int64 = 1
	for _, week := range r.History {
		peak = max(peak, week.Actual(), week.Planned)
	}
	labelWidth := 8
	valueWidth := 16
	bar := max(4, width-labelWidth-valueWidth)
	for i, week := range r.History {
		label := localDate(week.Start, "02 Jan")
		filled := int(float64(week.Actual()) / float64(peak) * float64(bar))
		quest := 0
		if week.Actual() > 0 {
			quest = int(float64(week.QuestSeconds) / float64(week.Actual()) * float64(filled))
		}
		plan := int(float64(week.Planned) / float64(peak) * float64(bar))
		var b strings.Builder
		for x := 0; x < bar; x++ {
			switch {
			case x < quest:
				b.WriteString(colored(orange, "█"))
			case x < filled:
				b.WriteString(colored(teal, "█"))
			case x == plan-1 || x < plan && x == bar-1:
				b.WriteString(dim("▏"))
			default:
				b.WriteString(lipgloss.NewStyle().Foreground(border).Render("·"))
			}
		}
		stamp := text(label)
		if i == len(r.History)-1 {
			stamp = accent(label)
		}
		value := fmt.Sprintf(" %s / %s", domain.HumanDuration(week.Actual()), domain.HumanDuration(week.Planned))
		lines = append(lines, stamp+strings.Repeat(" ", max(1, labelWidth-ansi.StringWidth(label)))+b.String()+dim(value))
	}
	lines = append(lines, "", dim(T("actual / planned · ▏ marks the plan")))
	return strings.Join(lines, "\n")
}

// estimateTable lists the tasks whose actual time differs most from the estimate.
func (m model) estimateTable(width, limit int) string {
	tasks := slices.Clone(m.weeklyReview.Tasks)
	lines := []string{section(T("Estimate vs actual")), ""}
	if len(tasks) == 0 {
		return strings.Join(append(lines, dim(T("No tasks with time this week."))), "\n")
	}
	abs := func(v int64) int64 {
		if v < 0 {
			return -v
		}
		return v
	}
	slices.SortStableFunc(tasks, func(a, b domain.TaskTime) int {
		return cmp.Compare(abs(b.Actual-b.Estimate), abs(a.Actual-a.Estimate))
	})
	const numbers = 25
	titleWidth := max(6, width-numbers)
	header := fmt.Sprintf("%-*s %7s %7s %8s", titleWidth, T("Task"), T("Est."), T("Actual"), "Δ ")
	lines = append(lines, dim(ansi.Truncate(header, width, "")))
	for i, task := range tasks {
		if i == limit {
			lines = append(lines, dim(fmt.Sprintf(T("+%d more"), len(tasks)-limit)))
			break
		}
		estimate := domain.HumanDuration(task.Estimate)
		delta := dim("—")
		if task.Estimate <= 0 {
			estimate = "—"
		} else {
			diff := task.Actual - task.Estimate
			c := teal
			if diff > 0 {
				c = amber
			}
			if abs(diff)*4 > task.Estimate {
				// More than 25 % off.
				c = red
				if diff < 0 {
					c = teal
				}
			}
			delta = colored(c, domain.SignedDuration(diff))
		}
		title := ansi.Truncate(singleLine(task.Title), titleWidth, "…")
		row := text(title) + strings.Repeat(" ", max(0, titleWidth-ansi.StringWidth(title))) +
			dim(fmt.Sprintf(" %7s %7s ", estimate, domain.HumanDuration(task.Actual)))
		lines = append(lines, row+strings.Repeat(" ", max(0, 8-ansi.StringWidth(ansi.Strip(delta))))+delta)
	}
	return strings.Join(lines, "\n")
}
