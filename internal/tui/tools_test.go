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
	for _, kind := range []string{"welcome", "saved"} {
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

func TestTrendsOpensWeeklyReview(t *testing.T) {
	m := layoutModel(t, 100, 30)
	m.openTool("trends")
	if m.panel != nil || m.tab != tabReview || m.reviewYear {
		t.Fatalf("Ctrl+G should open the weekly review, got tab %d panel %v", m.tab, m.panel)
	}
}

func TestBatchMoveUsesMoverAndUndoes(t *testing.T) {
	m := layoutModel(t, 110, 30)
	m.openTool("mark")
	m = press(t, m, "j")
	m.openTool("mark")
	if len(m.marked) != 2 {
		t.Fatalf("marked %v", m.marked)
	}
	m = press(t, m, "B")
	if m.panel == nil || m.panel.kind != "batch" || len(m.panel.tasks) != 2 {
		t.Fatalf("B should open batch actions: %v %q", m.panel, m.message)
	}
	m = press(t, m, "m")
	if m.mover == nil || m.mover.batch == nil {
		t.Fatal("m should open the move dialog for the marked tasks")
	}
	m = press(t, m, "l", "enter")
	for _, id := range []int64{1, 2} {
		task, err := m.db.Task(id)
		if err != nil || task.Day != "2026-12-02" || task.StartAt != "" {
			t.Fatalf("task %d: %+v %v", id, task, err)
		}
	}
	if len(m.marked) != 0 {
		t.Fatal("marks should clear after the batch")
	}
	m = press(t, m, "u")
	if task, _ := m.db.Task(1); task.Day != "2026-12-01" || task.StartAt != "09:00" {
		t.Fatalf("undo should restore day and time: %+v", task)
	}
}

func TestPanelsKeepTabBarAndFooterKeys(t *testing.T) {
	withGerman(t)
	m := layoutModel(t, 100, 30)
	m.openTool("saved")
	view := ansi.Strip(m.View().Content)
	lines := strings.Split(view, "\n")
	if !strings.Contains(lines[0], "MISSION") || !strings.Contains(view, "GESPEICHERTE FILTER") || !strings.Contains(lines[len(lines)-1], "Esc") {
		t.Fatalf("panel should keep the tab bar, a heading and key hints:\n%s", view)
	}
	for _, english := range []string{"This week", "No tasks", "Apply", "close"} {
		if strings.Contains(view, english) {
			t.Fatalf("German panel shows %q:\n%s", english, view)
		}
	}
}

func TestEmptyFocusListsTodaysTasks(t *testing.T) {
	m := layoutModel(t, 100, 30)
	m.tab = tabFocus
	m.refresh()
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "A rather long task title") || strings.Contains(view, "pause/resume") {
		t.Fatalf("empty Focus should list today's tasks without timer keys:\n%s", view)
	}
	m = press(t, m, "j", "enter")
	if !m.hasFocus || m.active.TaskID != 2 {
		t.Fatalf("Enter should start focus on the selected task: %+v %q", m.active, m.message)
	}
}

func TestBlockedAndMarkedTasksKeepTheirOwnGlyphs(t *testing.T) {
	m := layoutModel(t, 120, 35)
	if err := m.db.Dependency(2, 1, false); err != nil {
		t.Fatal(err)
	}
	m.refresh()
	m.marked = map[int64]bool{1: true}
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, blockedGlyph+" 10:00  Second") || !strings.Contains(view, "waits for A rather") {
		t.Fatalf("blocked task should show %s and what it waits for:\n%s", blockedGlyph, view)
	}
	if !strings.Contains(view, "›"+markGlyph+"○") {
		t.Fatalf("marked task should keep its status glyph:\n%s", view)
	}
	if !strings.Contains(view, "B 1 marked") {
		t.Fatalf("footer should offer batch actions while tasks are marked:\n%s", view)
	}
}

func TestPlanColumnsWrapAndSum(t *testing.T) {
	m := layoutModel(t, 120, 35)
	m.tab = tabPlan
	m.refresh()
	view := ansi.Strip(m.plan())
	if !strings.Contains(view, "Σ 2h 30m") {
		t.Fatalf("day column should sum open estimates:\n%s", view)
	}
	if !strings.Contains(view, "○ A rather") || !strings.Contains(view, "  long task") {
		t.Fatalf("titles should continue on a second line when there is room:\n%s", view)
	}
}
