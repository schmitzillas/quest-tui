package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
)

func (m model) dayStep(direction int) int {
	if m.tab == tabReview || m.tab == tabQuests {
		return direction * 7
	}
	return direction
}

func (m model) questView() string {
	if len(m.questProgress) == 0 {
		return accent(T("QUESTS")) + "\n\n" + dim(T("No quests. Press n to add one."))
	}
	if m.questDetails {
		return m.reportViewport(m.questLines())
	}
	lines := []string{m.weekHeading(T("QUESTS")), ""}
	first, last := m.visibleRange(len(m.questProgress), max(1, m.height-12))
	for i := first; i < last; i++ {
		q := m.questProgress[i]
		status := "●"
		if q.Status == "completed" {
			status = "✓"
		}
		if q.ArchivedAt != "" {
			status += T(" archived")
		}
		if q.Icon != "" {
			status += " " + singleLine(q.Icon)
		}
		cursor := "  "
		if i == m.selection {
			cursor = accent("› ")
		}
		head := lipgloss.NewStyle().Foreground(questColor(q.ID, q.Color)).Render(status)
		summary := fmt.Sprintf(T("  #%d · %s week · %s total"), q.ID, domain.HumanDuration(q.WeekSeconds), domain.HumanDuration(q.TotalSeconds))
		lines = append(lines, m.mark(fmt.Sprintf("qrow:%d", i), ansi.Truncate(cursor+head+" "+text(singleLine(q.Name))+dim(summary), max(1, m.width), "…")))
	}
	return strings.Join(lines, "\n")
}

func (m model) questLines() []string {
	if m.selection >= len(m.questProgress) {
		return nil
	}
	q := m.questProgress[m.selection]
	d := domain.HumanDuration
	lines := []string{accent(singleLine(q.Name)) + dim(fmt.Sprintf("  #%d · %s", q.ID, T(q.Status)))}
	if q.Description != "" {
		for _, line := range strings.Split(q.Description, "\n") {
			lines = append(lines, text(singleLine(line)))
		}
	}
	lines = append(lines, "", T("Total ")+d(q.TotalSeconds),
		fmt.Sprintf(T("Week of %s  %s (%s vs previous)"), localDate(domain.WeekStart(m.day), "02 Jan"),
			d(q.WeekSeconds), domain.SignedDuration(q.WeekSeconds-q.PreviousWeek)),
		T("Previous week  ")+d(q.PreviousWeek))
	if q.BudgetMin > 0 {
		budget := int64(q.BudgetMin) * 60
		lines = append(lines, fmt.Sprintf(T("Budget  %s / %s (%d%%)"), d(q.TotalSeconds), d(budget), domain.Percent(q.TotalSeconds, budget)))
	}
	if q.CompletedAt != "" {
		lines = append(lines, T("Completed ")+q.CompletedAt[:min(10, len(q.CompletedAt))])
	}
	if q.ArchivedAt != "" {
		lines = append(lines, T("Archived ")+q.ArchivedAt[:min(10, len(q.ArchivedAt))])
	}
	if len(q.Tasks) > 0 {
		lines = append(lines, "", section(T("Linked tasks · estimate / actual")))
		for _, task := range q.Tasks {
			lines = append(lines, taskTimeLine(task))
		}
	}
	return lines
}

func (m model) review() string {
	if m.reviewErr != nil {
		return T("Review error: ") + m.reviewErr.Error()
	}
	return m.reportViewport(m.reviewLines())
}

func workBar(t domain.WorkTotals, peak int64, width int) string {
	var filled, quest int
	if peak > 0 && t.Actual() > 0 {
		filled = min(width, max(1, int(float64(t.Actual())/float64(peak)*float64(width))))
		quest = min(filled, int(float64(t.QuestSeconds)/float64(t.Actual())*float64(filled)+0.5))
	}
	return accent(strings.Repeat("█", quest)) + lipgloss.NewStyle().Foreground(teal).Render(strings.Repeat("░", filled-quest)) + strings.Repeat(" ", width-filled)
}

func taskTimeLine(task domain.TaskTime) string {
	d := domain.HumanDuration
	return fmt.Sprintf("%s / %s (%s)  #%d %s", d(task.Estimate), d(task.Actual),
		domain.SignedDuration(task.Actual-task.Estimate), task.ID, singleLine(task.Title))
}

// reportHeight leaves one line of the body for the scroll indicator.
func (m model) reportHeight() int {
	return max(1, m.bodyHeight()-1)
}

func (m model) reportMaxOffset() int {
	if m.tab == tabQuests {
		return max(0, len(m.questLines())-m.reportHeight())
	}
	return max(0, len(m.reviewLines())-m.reportHeight())
}

func (m model) reportViewport(lines []string) string {
	height := m.reportHeight()
	first := min(m.reportOffset, max(0, len(lines)-height))
	last := min(len(lines), first+height)
	visible := make([]string, 0, last-first+1)
	for _, line := range lines[first:last] {
		visible = append(visible, ansi.Truncate(line, max(1, m.width), "…"))
	}
	if len(lines) > height {
		visible = append(visible, dim(fmt.Sprintf("  ↕ %d–%d / %d · j/k", first+1, last, len(lines))))
	}
	return strings.Join(visible, "\n")
}
