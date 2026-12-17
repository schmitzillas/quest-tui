package tui

import (
	"fmt"
	"time"
	"unicode"

	"github.com/schmitzillas/quest-tui/internal/domain"
)

const undoLimit = 30

// undoEntry reverts one change. Entries are applied newest first.
type undoEntry struct {
	label string
	run   func() error
}

// confirmState asks y/N before a destructive action.
type confirmState struct {
	prompt string
	run    func(current *model) // receives the live model, not the one that asked
}

func (m *model) pushUndo(label string, run func() error) {
	m.history = append(m.history, undoEntry{label: label, run: run})
	if len(m.history) > undoLimit {
		m.history = m.history[len(m.history)-undoLimit:]
	}
}

func (m *model) undoLast() {
	if len(m.history) == 0 {
		m.message = T("Nothing to undo")
		return
	}
	last := m.history[len(m.history)-1]
	if err := last.run(); err != nil {
		m.message = T("Undo failed: ") + errText(err)
	} else {
		m.history = m.history[:len(m.history)-1]
		m.message = T("Undone: ") + last.label
	}
	m.refresh()
}

func (m *model) ask(prompt string, run func(*model)) {
	m.confirm = &confirmState{prompt: prompt, run: run}
	m.message = ""
}

// answerConfirm runs the pending action on y and cancels on any other key.
func (m *model) answerConfirm(key string) {
	pending := m.confirm
	m.confirm = nil
	if key == "y" || key == "Y" {
		pending.run(m)
		m.refresh()
		return
	}
	m.message = T("Cancelled")
}

func (m *model) toggleDone(t domain.Task) {
	if err := m.db.SetDone(t.ID, !t.Done); err != nil {
		m.message = errText(err)
		return
	}
	label := "Done"
	if t.Done {
		label = "Reopened"
	}
	m.pushUndo(T(label)+" "+singleLine(t.Title), func() error { return m.db.SetDone(t.ID, t.Done) })
	m.message = fmt.Sprintf(T("%s %s · u undo"), T(label), singleLine(t.Title))
	m.refresh()
}

func (m *model) confirmDeleteTask(t domain.Task) {
	m.ask(fmt.Sprintf(T("Delete task %q?"), singleLine(t.Title)), func(m *model) {
		restore, err := m.db.DeleteTaskRestorable(t.ID)
		if err != nil {
			m.message = errText(err)
			return
		}
		m.pushUndo(T("delete ")+singleLine(t.Title), restore)
		m.message = T("Deleted · u undo")
	})
}

func (m *model) confirmDeleteBlock(block domain.CalendarItem) {
	if block.ID == 0 {
		// Blocks derived from a task's start time live on the task.
		m.message = T("This block comes from the task's start time · e on Home clears it")
		return
	}
	m.ask(fmt.Sprintf(T("Delete block %q %s?"), singleLine(block.Title), block.Start.In(m.day.Location()).Format("15:04")), func(m *model) {
		if err := m.db.DeleteBlock(block.ID); err != nil {
			m.message = errText(err)
			return
		}
		restored := block.TimeBlock
		restored.ID = 0
		m.pushUndo(T("delete block"), func() error { _, err := m.db.SaveBlock(restored); return err })
		m.message = T("Block deleted · u undo")
	})
}

// moveTask changes a task's day and remembers the previous state.
func (m *model) moveTask(t domain.Task, day string) error {
	if err := m.svc.MoveTask(t.ID, day); err != nil {
		return err
	}
	m.pushUndo(T("move ")+singleLine(t.Title), func() error {
		if err := m.db.MoveTask(t.ID, t.Day); err != nil {
			return err
		}
		// Moving to the inbox clears the start time; put it back.
		current, err := m.db.Task(t.ID)
		if err != nil {
			return err
		}
		current.StartAt = t.StartAt
		return m.db.UpdateTask(current)
	})
	return nil
}

// undoBlock remembers a block's state before it was created or changed.
func (m *model) undoBlock(label string, before domain.TimeBlock, savedID int64) {
	m.pushUndo(label, func() error {
		if before.ID == 0 {
			return m.db.DeleteBlock(savedID)
		}
		_, err := m.db.SaveBlock(before)
		return err
	})
}

func (m *model) questStatus(q domain.Quest, action string) {
	var err error
	var revert func() error
	switch action {
	case "complete":
		err, revert = m.db.CompleteQuest(q.ID), func() error { return m.db.ReopenQuest(q.ID) }
	case "reopen":
		err, revert = m.db.ReopenQuest(q.ID), func() error { return m.db.CompleteQuest(q.ID) }
	case "archive":
		err, revert = m.db.ArchiveQuest(q.ID, true), func() error { return m.db.ArchiveQuest(q.ID, false) }
	case "restore":
		err, revert = m.db.ArchiveQuest(q.ID, false), func() error { return m.db.ArchiveQuest(q.ID, true) }
	}
	if err != nil {
		m.message = errText(err)
		return
	}
	m.pushUndo(T(action)+" "+singleLine(q.Name), revert)
	m.message = fmt.Sprintf(T("%s %s · u undo"), T(capitalize(pastTense(action))), singleLine(q.Name))
	m.refresh()
}

func pastTense(action string) string {
	switch action {
	case "complete":
		return "completed"
	case "archive":
		return "archived"
	case "restore":
		return "restored"
	case "reopen":
		return "reopened"
	}
	return action
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return string(unicode.ToUpper(r[0])) + string(r[1:])
}

func (m *model) confirmDeleteWork(item domain.CalendarItem) {
	loc := m.day.Location()
	span := localDate(item.Start.In(loc), "Mon 02") + " " + item.Start.In(loc).Format("15:04") + "–" + item.End.In(loc).Format("15:04")
	length := domain.HumanDuration(int64(item.End.Sub(item.Start) / time.Second))
	m.ask(fmt.Sprintf(T("Delete worked time %q %s (%s)?"), singleLine(item.Title), span, length), func(m *model) {
		restore, err := m.db.DeleteWorkEntry(item.ID)
		if err != nil {
			m.message = errText(err)
			return
		}
		m.pushUndo(T("delete worked time"), restore)
		m.message = T("Worked time deleted · u undo")
	})
}
