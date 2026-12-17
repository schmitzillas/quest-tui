package tui

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

// moveState picks a task's new day with the keyboard instead of typing a date.
type moveState struct {
	task   domain.Task
	target time.Time
	inbox  bool
	block  *domain.CalendarItem // set when moving a calendar block instead of a task
	batch  *toolPanel           // set when moving the marked tasks together
}

func (m *model) beginMove(target time.Time) {
	task, ok := m.selected()
	if !ok {
		return
	}
	m.mover = &moveState{task: task, target: target}
	m.message = ""
}

func (m model) updateMover(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	mv := m.mover
	today := time.Now()
	switch msg.String() {
	case "esc", "q":
		m.mover = nil
		m.message = T("Cancelled")
	case "h", "left":
		mv.target, mv.inbox = mv.target.AddDate(0, 0, -1), false
	case "l", "right":
		mv.target, mv.inbox = mv.target.AddDate(0, 0, 1), false
	case "[":
		mv.target, mv.inbox = mv.target.AddDate(0, 0, -7), false
	case "]":
		mv.target, mv.inbox = mv.target.AddDate(0, 0, 7), false
	case "t":
		mv.target, mv.inbox = today, false
	case "T":
		mv.target, mv.inbox = today.AddDate(0, 0, 1), false
	case "w":
		// Next Monday.
		mv.target, mv.inbox = domain.WeekStart(today).AddDate(0, 0, 7), false
	case "i":
		mv.inbox = mv.block == nil
	case "enter", "m", "p":
		day := mv.target.Format(service.DayLayout)
		if mv.inbox {
			day = ""
		}
		m.mover = nil
		if mv.batch != nil {
			for i := range mv.batch.tasks {
				mv.batch.tasks[i].Day, mv.batch.tasks[i].StartAt = day, ""
			}
			m.applyBatch(mv.batch, "move")
			break
		}
		if mv.block != nil {
			from := mv.block.Start.In(m.day.Location())
			days := civilDays(from, mv.target)
			if days != 0 {
				m.shiftBlock(days*24*60, false)
			}
			break
		}
		if err := m.moveTask(mv.task, day); err != nil {
			m.message = errText(err)
			break
		}
		m.message = T("Moved to ") + m.moveLabel(mv) + T(" · u undo")
		m.refresh()
	}
	return m, nil
}

// civilDays counts calendar days from a to b, ignoring DST hour shifts.
func civilDays(a, b time.Time) int {
	ua := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	ub := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(ub.Sub(ua).Hours() / 24)
}

func (m model) moveLabel(mv *moveState) string {
	if mv.inbox {
		return "Inbox"
	}
	label := localDate(mv.target, "Mon 02 Jan")
	switch mv.target.Format(service.DayLayout) {
	case m.now.Format(service.DayLayout):
		label += T(" (today)")
	case m.now.AddDate(0, 0, 1).Format(service.DayLayout):
		label += T(" (tomorrow)")
	}
	return label
}

// moverPrompt is the status-bar line while a move is pending.
func (m model) moverPrompt() string {
	mv := m.mover
	strip := ""
	start := domain.WeekStart(mv.target)
	for i := 0; i < 7; i++ {
		day := start.AddDate(0, 0, i)
		label := localDate(day, "Mon 02")
		switch {
		case !mv.inbox && day.Format(service.DayLayout) == mv.target.Format(service.DayLayout):
			strip += m.mark("mvday:"+day.Format(service.DayLayout), activeTab(label)) + " "
		case m.isToday(day):
			strip += m.mark("mvday:"+day.Format(service.DayLayout), cyan(" "+label+" ")) + " "
		default:
			strip += m.mark("mvday:"+day.Format(service.DayLayout), dim(" "+label+" ")) + " "
		}
	}
	inbox := dim(" Inbox ")
	switch {
	case mv.block != nil:
		inbox = ""
	case mv.inbox:
		inbox = activeTab("Inbox")
	}
	inbox = m.mark("mvinbox", inbox)
	return fmt.Sprintf("  %s %s → %s\n  %s %s",
		accent(T("MOVE")), text(singleLine(mv.task.Title)), accent(m.moveLabel(mv)), strip, inbox)
}
