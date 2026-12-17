package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
	"time"
)

func TestRetryUndo(t *testing.T) {
	m := layoutModel(t, 100, 30)
	calls := 0
	m.pushUndo("retry", func() error {
		calls++
		if calls == 1 {
			return fmt.Errorf("busy")
		}
		return nil
	})
	m.undoLast()
	m.undoLast()
	if calls != 2 || len(m.history) != 0 {
		t.Fatal(calls)
	}
}
func TestToolPanels(t *testing.T) {
	m := layoutModel(t, 100, 30)
	m.width, m.height = 24, 6
	for _, kind := range []string{"welcome", "saved", "trends"} {
		m.openTool(kind)
		if m.panel == nil {
			t.Fatal(kind, m.message)
		}
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) != m.height {
			t.Fatal(kind, len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > m.width {
				t.Fatal(kind, line)
			}
		}
		next, _ := m.toolKey(tea.KeyPressMsg{Code: tea.KeyEscape})
		m = next.(model)
		if m.panel != nil {
			t.Fatal(kind)
		}
	}
}
func TestBatchAndFilters(t *testing.T) {
	m := layoutModel(t, 110, 30)
	m.openTool("mark")
	m = press(t, m, "j")
	m.openTool("mark")
	m.openTool("batch")
	m = press(t, m, "#", "1", "enter")
	if len(m.marked) != 0 {
		t.Fatal(m.message)
	}
	task, e := m.db.Task(2)
	if e != nil || task.QuestID == nil || *task.QuestID != 1 {
		t.Fatal(task, e)
	}
	m.search = "Second"
	m.openTool("saved")
	m = press(t, m, "5", "6")
	m.search = ""
	m.openTool("saved")
	m = press(t, m, "6")
	if m.search != "Second" {
		t.Fatal(m.search)
	}
	m.openTool("saved")
	m = press(t, m, "1", "enter")
	if m.panel != nil || m.tab != tabHome {
		t.Fatal(m.panel)
	}
}
func TestPreviewAndZen(t *testing.T) {
	m := layoutModel(t, 90, 30)
	m.day = time.Now().AddDate(0, 0, 2)
	id, e := m.svc.QuickAdd("Draft 20m", m.day.Format("2006-01-02"))
	if e != nil {
		t.Fatal(e)
	}
	m.refresh()
	next, _ := m.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	m = next.(model)
	if m.panel == nil || len(m.panel.tasks) != 1 {
		t.Fatal(m.message, m.panel)
	}
	m = press(t, m, "enter")
	task, e := m.db.Task(id)
	if e != nil || task.StartAt != "09:00" {
		t.Fatal(task, e, m.message)
	}
	m.openTool("zen")
	if m.panel == nil || !m.hasFocus {
		t.Fatal(m.message)
	}
	_ = m.View()
	m = press(t, m, "esc")
	if !m.hasFocus {
		t.Fatal("timer stopped")
	}
}
