package tui

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

func (m *model) refreshFocus() {
	session, err := m.db.ActiveFocus()
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		m.message = errText(err)
		return
	}
	m.active, m.hasFocus = session, err == nil
	m.loadFocusTitle()
}

// loadFocusTitle resolves the focused task's title, which may lie outside the loaded days.
func (m *model) loadFocusTitle() {
	if !m.hasFocus {
		m.focusTitle = ""
		return
	}
	for _, task := range m.tasks {
		if task.ID == m.active.TaskID {
			m.focusTitle = task.Title
			return
		}
	}
	if task, err := m.db.Task(m.active.TaskID); err == nil {
		m.focusTitle = task.Title
		return
	}
	m.focusTitle = fmt.Sprintf(T("Task #%d"), m.active.TaskID)
}

// expireMessage clears status messages a few seconds after they appear.
func (m *model) expireMessage() {
	if m.message != m.shownMessage {
		m.shownMessage, m.messageSince = m.message, m.now
		return
	}
	if m.message != "" && m.inputMode == inputNone && m.confirm == nil && m.form == nil && m.now.Sub(m.messageSince) >= messageTTL {
		m.message, m.shownMessage = "", ""
	}
}

func (m *model) toggleFocusPause() {
	action := domain.FocusPause
	if m.active.Paused() {
		action = domain.FocusResume
	}
	m.changeFocus(action)
}

func (m *model) changeFocus(action domain.FocusAction) {
	if !m.hasFocus {
		m.message = T("No active focus session")
		return
	}
	if (action == domain.FocusStop || action == domain.FocusComplete) && m.focusLooksForgotten() {
		m.beginStopForm(action == domain.FocusComplete)
		return
	}
	seconds, err := m.db.ChangeFocus(action, m.active.ID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		m.message = T("No active focus session")
	case err != nil:
		m.message = errText(err)
	case action == domain.FocusStop || action == domain.FocusComplete:
		m.message = T("Tracked ") + domain.HumanDuration(seconds)
	default:
		m.message = ""
	}
	m.now = time.Now()
	m.refresh()
}

func (m model) focus() string {
	if !m.hasFocus {
		return m.focusPicker()
	}
	name := fmt.Sprintf(T("Task #%d"), m.active.TaskID)
	quest := ""
	if task, ok := m.selected(); ok {
		name = singleLine(task.Title)
		if task.QuestName != "" {
			quest = "\n" + lipgloss.NewStyle().Foreground(m.taskQuestColor(task.QuestID)).Render("● "+singleLine(task.QuestName))
		}
	}
	elapsed := m.active.Elapsed(m.now)
	timer := fmt.Sprintf("%02d:%02d:%02d", int64(elapsed/time.Hour), int64(elapsed/time.Minute)%60, int64(elapsed/time.Second)%60)
	state := T("Running")
	if m.active.Paused() {
		state = T("Paused")
	}
	if m.width >= 40 && m.height >= 17 {
		timer = largeTimer(timer)
	}
	if m.active.Paused() {
		timer = dim(timer)
	} else {
		timer = accent(timer)
	}
	body := cyan(name) + quest + "\n\n" + timer + "\n\n" + dim(state)
	return lipgloss.PlaceHorizontal(max(1, m.width), lipgloss.Center, box(body, min(58, m.width-8)))
}

func largeTimer(value string) string {
	glyphs := map[rune][3]string{
		'0': {"╭─╮", "│ │", "╰─╯"},
		'1': {" ╷ ", " │ ", " ╵ "},
		'2': {"╶─╮", "╭─╯", "╰─╴"},
		'3': {"╶─╮", " ─┤", "╶─╯"},
		'4': {"╷ ╷", "╰─┤", "  ╵"},
		'5': {"╭─╴", "╰─╮", "╶─╯"},
		'6': {"╭─╴", "├─╮", "╰─╯"},
		'7': {"╶─╮", "  │", "  ╵"},
		'8': {"╭─╮", "├─┤", "╰─╯"},
		'9': {"╭─╮", "╰─┤", "╶─╯"},
		':': {" ", "·", "·"},
	}
	var rows [3]string
	for _, char := range value {
		for i, line := range glyphs[char] {
			rows[i] += line + " "
		}
	}
	return strings.Join(rows[:], "\n")
}

// focusLooksForgotten reports a running timer that has been going for hours or
// since an earlier day, which is usually a forgotten stop.
func (m model) focusLooksForgotten() bool {
	if !m.hasFocus || m.active.Paused() {
		return false
	}
	now := time.Now()
	started := m.active.StartedAt.In(m.day.Location())
	return m.active.Elapsed(now) > domain.LongFocus || started.Format("2006-01-02") != now.In(m.day.Location()).Format("2006-01-02")
}

// beginStopForm asks when work really ended before booking a long-running timer.
func (m *model) beginStopForm(complete bool) {
	loc := m.day.Location()
	now := time.Now()
	since := m.active.RunningSince
	// Suggest an hour after the last start, rounded down to five minutes; the user corrects it.
	suggestion := since.Add(time.Hour)
	if suggestion.After(now) {
		suggestion = now
	}
	suggestion = suggestion.In(loc).Truncate(5 * time.Minute)
	if suggestion.Before(since) {
		suggestion = now
	}
	m.form = &editForm{kind: "stop", complete: complete, task: domain.Task{ID: m.active.TaskID, Title: m.focusTitle},
		fields: []editField{{T("Worked until"), formatInstant(suggestion, loc)}},
		note: fmt.Sprintf(T("The timer has been running since %s (%s)."), localDate(since.In(loc), "Mon 02 Jan")+" "+since.In(loc).Format("15:04"),
			domain.HumanDuration(int64(m.active.Elapsed(now)/time.Second))) + "\n" +
			T("When did you really stop? Enter a time such as 17:30, or now to book everything.")}
	m.form.cursor = len([]rune(m.form.fields[0].value))
	m.message = ""
}

// focusCandidates are the open tasks of the selected day, quest work first.
func (m model) focusCandidates() []domain.Task {
	day := m.day.Format(service.DayLayout)
	var quest, other []domain.Task
	for _, t := range m.tasks {
		if t.Day != day || t.Done {
			continue
		}
		if t.QuestID != nil {
			quest = append(quest, t)
		} else {
			other = append(other, t)
		}
	}
	return append(quest, other...)
}

// focusPicker replaces an empty Focus view with the day's tasks to start from.
func (m model) focusPicker() string {
	width := min(72, max(20, m.width-8))
	candidates := m.focusCandidates()
	lines := []string{dim(T("No active focus session.")), ""}
	if len(candidates) == 0 {
		lines = append(lines, text(T("Nothing open today. Plan a task on Home or Plan, then press f.")))
		return lipgloss.PlaceHorizontal(max(1, m.width), lipgloss.Center, box(strings.Join(lines, "\n"), width))
	}
	lines = append(lines, section(T("Start with")), "")
	limit := max(1, m.bodyHeight()-10)
	first, last := m.visibleRange(len(candidates), limit)
	for i := first; i < last; i++ {
		t := candidates[i]
		cursor, name := "  ", text(singleLine(t.Title))
		if i == m.selection {
			cursor, name = accent("› "), accent(singleLine(t.Title))
		}
		line := cursor + name
		if t.EstimateMin > 0 {
			line += dim("  " + domain.HumanDuration(int64(t.EstimateMin)*60))
		}
		if t.QuestName != "" {
			line += "  " + lipgloss.NewStyle().Foreground(m.taskQuestColor(t.QuestID)).Render("● "+singleLine(t.QuestName))
		}
		lines = append(lines, m.mark(fmt.Sprintf("task:%d", t.ID), ansi.Truncate(line, boxInner(width), "…")))
	}
	return lipgloss.PlaceHorizontal(max(1, m.width), lipgloss.Center, box(strings.Join(lines, "\n"), width))
}
