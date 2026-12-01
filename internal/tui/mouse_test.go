package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func mouseModel(t *testing.T, width, height int) model {
	t.Helper()
	m := layoutModel(t, width, height)
	m.zones = &zones{}
	return m
}

// clickOn renders the frame, finds the zone and clicks its last cell (the first may hold a nested zone).
func clickOn(t *testing.T, m model, key string) model {
	t.Helper()
	view := m.View()
	if strings.Contains(view.Content, "\x1b[7777;") {
		t.Fatal("zone markers leaked into the frame")
	}
	for _, r := range m.zones.regions {
		if r.key == key {
			next, _ := m.Update(tea.MouseClickMsg{X: r.end - 1, Y: r.row, Button: tea.MouseLeft})
			return next.(model)
		}
	}
	var keys []string
	for _, r := range m.zones.regions {
		keys = append(keys, r.key)
	}
	t.Fatalf("zone %q not on screen; have %v", key, keys)
	return m
}

func TestMouseZonesMatchScreenPositions(t *testing.T) {
	m := mouseModel(t, 120, 35)
	view := ansi.Strip(m.View().Content)
	lines := strings.Split(view, "\n")
	for _, r := range m.zones.regions {
		if r.key != "tab:2" {
			continue
		}
		text := ansi.Cut(lines[r.row], r.from, r.end)
		if !strings.Contains(text, "CALENDAR") {
			t.Fatalf("tab zone covers %q", text)
		}
		return
	}
	t.Fatal("calendar tab zone missing")
}

func TestClickTabsTasksAndDone(t *testing.T) {
	m := mouseModel(t, 120, 35)
	m = clickOn(t, m, "task:2")
	if task, _ := m.selected(); task.ID != 2 {
		t.Fatalf("click should select task 2, got %+v", task)
	}
	m = clickOn(t, m, "task:2")
	if m.form == nil || m.form.task.ID != 2 {
		t.Fatal("second click should open the task")
	}
	m = press(t, m, "esc")
	m = clickOn(t, m, "done:2")
	if task, _ := m.db.Task(2); !task.Done {
		t.Fatal("clicking the circle should complete the task")
	}
	m = clickOn(t, m, "tab:4")
	if m.tab != tabQuests {
		t.Fatalf("tab click: %d", m.tab)
	}
	m = clickOn(t, m, "key:n")
	if m.inputMode != inputQuest {
		t.Fatal("clicking the n hint should start a new quest")
	}
}

func TestWheelScrollsSelection(t *testing.T) {
	m := mouseModel(t, 120, 35)
	next, _ := m.Update(tea.MouseWheelMsg{X: 10, Y: 10, Button: tea.MouseWheelDown})
	m = next.(model)
	if m.selection != 1 {
		t.Fatalf("wheel down should select the next task: %d", m.selection)
	}
}

func TestClickCalendarCellPlansAndConfirmDelete(t *testing.T) {
	m := mouseModel(t, 120, 35)
	m = press(t, m, "3")
	m = clickOn(t, m, "cal:2026-12-02/660")
	if m.day.Format("2006-01-02") != "2026-12-02" || m.calendarMin != 660 {
		t.Fatalf("click should move the cursor: %s %d", m.day.Format("2006-01-02"), m.calendarMin)
	}
	m = clickOn(t, m, "cal:2026-12-02/660")
	if m.picker == nil {
		t.Fatal("second click on a free cell should open the task list")
	}
	m = clickOn(t, m, "pick:0")
	block, ok := m.selectedCalendarBlock()
	if !ok || block.Start.In(time.Local).Format("15:04") != "11:00" {
		t.Fatalf("clicking a task should plan it: %+v %q", block, m.message)
	}
	m = press(t, m, "x")
	m = clickOn(t, m, "confirm:y")
	if _, ok := m.selectedCalendarBlock(); ok {
		t.Fatal("clicking yes should delete the block")
	}
}

func TestClickPlanColumnsAndMoverDays(t *testing.T) {
	m := mouseModel(t, 140, 35)
	m = press(t, m, "2")
	m = clickOn(t, m, "ptask:2026-12-02/3")
	if task, _ := m.selected(); task.ID != 3 || m.day.Day() != 2 {
		t.Fatalf("plan click should select task 3 on Wed: %+v", task)
	}
	m = press(t, m, "m")
	m = clickOn(t, m, "mvday:2026-12-05")
	m = clickOn(t, m, "mvday:2026-12-05")
	if task, _ := m.db.Task(3); task.Day != "2026-12-05" || m.mover != nil {
		t.Fatalf("two clicks on a day should move the task: %+v", task)
	}
}
