package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
)

func (m model) dayStep(direction int) int {
	if m.tab == 5 || m.tab == 4 {
		return direction * 7
	}
	return direction
}

func (m *model) confirmQuest(action string) {
	q := m.quests[m.selection]
	m.questAction, m.editTaskID = action, q.ID
	m.inputMode, m.input = "quest status", ""
	m.message = fmt.Sprintf("Type yes to %s %s", action, singleLine(q.Name))
}

func (m *model) updateQuestStatus(answer string) error {
	if !strings.EqualFold(answer, "yes") {
		return fmt.Errorf("type yes to confirm or Esc to cancel")
	}
	switch m.questAction {
	case "complete":
		return m.db.CompleteQuest(m.editTaskID)
	case "reopen":
		return m.db.ReopenQuest(m.editTaskID)
	case "archive", "restore":
		return m.db.ArchiveQuest(m.editTaskID, m.questAction == "archive")
	default:
		return fmt.Errorf("unknown quest action")
	}
}

func (m model) questView() string {
	if len(m.questProgress) == 0 {
		return accent("QUESTS") + "\n\n" + dim("No quests. Press n to add one.")
	}
	if m.questDetails {
		return m.reportViewport(m.questLines())
	}
	lines := []string{m.weekHeading("QUESTS"), ""}
	first, last := m.visibleRange(len(m.questProgress), max(1, m.height-12))
	for i := first; i < last; i++ {
		q := m.questProgress[i]
		status := "●"
		if q.Status == "completed" {
			status = "✓"
		}
		if q.ArchivedAt != "" {
			status += " archived"
		}
		if q.Icon != "" {
			status += " " + singleLine(q.Icon)
		}
		cursor := "  "
		if i == m.selection {
			cursor = accent("› ")
		}
		head := lipgloss.NewStyle().Foreground(questColor(q.ID, q.Color)).Render(status)
		summary := fmt.Sprintf("  #%d · %s week · %s total", q.ID, domain.HumanDuration(q.WeekSeconds), domain.HumanDuration(q.TotalSeconds))
		lines = append(lines, ansi.Truncate(cursor+head+" "+text(singleLine(q.Name))+dim(summary), max(1, m.width), "…"))
	}
	return strings.Join(lines, "\n")
}

func (m model) questLines() []string {
	if m.selection >= len(m.questProgress) {
		return nil
	}
	q := m.questProgress[m.selection]
	d := domain.HumanDuration
	lines := []string{accent(singleLine(q.Name)) + dim(fmt.Sprintf("  #%d · %s", q.ID, q.Status))}
	if q.Description != "" {
		for _, line := range strings.Split(q.Description, "\n") {
			lines = append(lines, text(singleLine(line)))
		}
	}
	lines = append(lines, "", "Total "+d(q.TotalSeconds),
		fmt.Sprintf("Week of %s  %s (%s vs previous)", domain.WeekStart(m.day).Format("02 Jan"),
			d(q.WeekSeconds), domain.SignedDuration(q.WeekSeconds-q.PreviousWeek)),
		"Previous week  "+d(q.PreviousWeek))
	if q.BudgetMin > 0 {
		budget := int64(q.BudgetMin) * 60
		lines = append(lines, fmt.Sprintf("Budget  %s / %s (%d%%)", d(q.TotalSeconds), d(budget), domain.Percent(q.TotalSeconds, budget)))
	}
	if q.CompletedAt != "" {
		lines = append(lines, "Completed "+q.CompletedAt[:min(10, len(q.CompletedAt))])
	}
	if q.ArchivedAt != "" {
		lines = append(lines, "Archived "+q.ArchivedAt[:min(10, len(q.ArchivedAt))])
	}
	if len(q.Tasks) > 0 {
		lines = append(lines, "", section("Linked tasks · estimate / actual"))
		for _, task := range q.Tasks {
			lines = append(lines, taskTimeLine(task))
		}
	}
	return lines
}

func (m model) review() string {
	if m.reviewErr != nil {
		return "Review error: " + m.reviewErr.Error()
	}
	return m.reportViewport(m.reviewLines())
}

func (m model) reviewLines() []string {
	r := m.weeklyReview
	d := domain.HumanDuration
	lines := []string{m.weekHeading("WEEKLY REVIEW"), "",
		fmt.Sprintf("Quest Work  %s / %s  (%d%% of goal)", d(r.QuestSeconds), d(r.GoalSeconds), r.GoalProgress(r.GoalSeconds)),
		fmt.Sprintf("Other  %s   ·   Quest Work share  %d%%", d(r.OtherSeconds), r.QuestShare()),
		"Daily average  " + d(r.Actual()/7),
		fmt.Sprintf("Planned  %s   ·   Actual  %s   ·   Difference  %s", d(r.Planned), d(r.Actual()), domain.SignedDuration(r.Delta())),
		"", section("Daily work · █ quest · ░ other"),
	}
	var dailyPeak, weeklyPeak int64
	for _, day := range r.Days {
		dailyPeak = max(dailyPeak, day.Actual())
	}
	for _, week := range r.History {
		weeklyPeak = max(weeklyPeak, week.Actual())
	}
	barWidth := max(3, min(25, m.width-30))
	for _, day := range r.Days {
		lines = append(lines, day.Date.Format("Mon")+"  "+workBar(day.WorkTotals, dailyPeak, barWidth)+
			fmt.Sprintf("  %s  ·  %s planned", d(day.Actual()), d(day.Planned)))
	}
	if len(r.Quests) > 0 {
		lines = append(lines, "", section("Hours by quest"))
		for _, q := range r.Quests {
			lines = append(lines, d(q.Seconds)+"  "+singleLine(q.Name))
		}
	}
	lines = append(lines, "", section("Four weeks"))
	for _, week := range r.History {
		lines = append(lines, week.Start.Format("02 Jan")+"  "+workBar(week.WorkTotals, weeklyPeak, barWidth)+
			fmt.Sprintf("  %s  ·  %s planned", d(week.Actual()), d(week.Planned)))
	}
	if len(r.Tasks) > 0 {
		lines = append(lines, "", section("Tasks · estimate / actual this week"))
		for _, task := range r.Tasks {
			lines = append(lines, taskTimeLine(task))
		}
	}
	return lines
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

func (m model) reportHeight() int {
	height := m.height - 9
	if m.message != "" {
		height--
	}
	if m.inputMode != "" {
		height--
	}
	return max(1, height)
}

func (m model) reportMaxOffset() int {
	if m.tab == 4 {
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
		visible = append(visible, dim(fmt.Sprintf("  %d–%d / %d", first+1, last, len(lines))))
	}
	return strings.Join(visible, "\n")
}
