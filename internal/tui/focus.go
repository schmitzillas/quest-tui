package tui

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/schmitzillas/quest-tui/internal/domain"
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
		return box(T("No active focus session.\n\nSelect a task on Home or Plan and press f."), min(60, m.width-8))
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
