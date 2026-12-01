package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestDeleteNeedsYesAndCanBeUndone(t *testing.T) {
	m := layoutModel(t, 120, 35)
	m = press(t, m, "x")
	if m.confirm == nil || !strings.Contains(ansi.Strip(m.View().Content), "y yes") {
		t.Fatal("x should ask y/N")
	}
	m = press(t, m, "n")
	if _, err := m.db.Task(1); err != nil || m.confirm != nil {
		t.Fatal("any other key must cancel")
	}
	m = press(t, m, "x", "y")
	if _, err := m.db.Task(1); err == nil {
		t.Fatal("y should delete")
	}
	m = press(t, m, "u")
	if task, err := m.db.Task(1); err != nil || task.StartAt != "09:00" {
		t.Fatalf("undo should restore the task: %+v %v (%q)", task, err, m.message)
	}
}

func TestUndoDoneMoveAndQuestArchive(t *testing.T) {
	m := layoutModel(t, 120, 35)
	m = press(t, m, "space")
	if task, _ := m.db.Task(1); !task.Done {
		t.Fatal("space should complete")
	}
	m = press(t, m, "m", "enter")
	if task, _ := m.db.Task(1); task.Day != "2026-12-02" {
		t.Fatalf("m should move to tomorrow: %+v", task)
	}
	m = press(t, m, "u", "u")
	if task, _ := m.db.Task(1); task.Done || task.Day != "2026-12-01" || task.StartAt != "09:00" {
		t.Fatalf("two undos should restore day and state: %+v", task)
	}
	m = press(t, m, "5", "x")
	if quests, _ := m.db.Quests(); quests[0].ArchivedAt == "" {
		t.Fatal("x in Quests should archive")
	}
	m = press(t, m, "u")
	if quests, _ := m.db.Quests(); quests[0].ArchivedAt != "" {
		t.Fatal("undo should restore the quest")
	}
	if m = press(t, m, "u"); m.message != "Nothing to undo" {
		t.Fatalf("history should be empty: %q", m.message)
	}
}

func TestBlockMoveUndoAndDeleteConfirm(t *testing.T) {
	m := layoutModel(t, 120, 35)
	m.tab, m.calendarMin = tabCalendar, 9*60
	m.refresh()
	m = press(t, m, "J")
	block, ok := m.selectedCalendarBlock()
	if !ok || block.ID == 0 || block.Start.In(time.Local).Format("15:04") != "09:30" {
		t.Fatalf("J should turn the start-time block into a real block: %+v", block)
	}
	m = press(t, m, "x", "y")
	if block, ok := m.selectedCalendarBlock(); ok && block.ID != 0 {
		t.Fatalf("block should be deleted, only the start-time block may remain: %+v", block)
	}
	m = press(t, m, "u")
	if block, ok := m.selectedCalendarBlock(); !ok || block.Start.In(time.Local).Format("15:04") != "09:30" {
		t.Fatal("undo should bring the block back")
	}
	m = press(t, m, "u")
	m.calendarMin = 9 * 60
	if block, ok := m.selectedCalendarBlock(); !ok || block.ID != 0 {
		t.Fatalf("second undo should fall back to the task start time: %+v", block)
	}
}

func TestCalendarDayViewAndSidebar(t *testing.T) {
	m := layoutModel(t, 100, 35)
	if _, err := m.svc.QuickAdd("Unplanned work 2026-12-01 45m", ""); err != nil {
		t.Fatal(err)
	}
	m.tab = tabCalendar
	m.refresh()
	if view := ansi.Strip(m.calendar()); strings.Contains(view, "Not yet planned") {
		t.Fatal("week view at 100 columns has no room for the sidebar")
	}
	m = press(t, m, "d")
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"Day view", "09:00–10:30 A rather long", "NOT YET PLANNED", "Unplanned wo", "Σ 45m", "n plans at 14:00"} {
		if !strings.Contains(view, want) {
			t.Fatalf("day view lacks %q:\n%s", want, view)
		}
	}
}

func TestPlanInboxColumnMovesTaskToSelectedDay(t *testing.T) {
	m := layoutModel(t, 140, 35)
	id, err := m.svc.QuickAdd("Someday", "")
	if err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "2", "l", "i")
	if !m.planInbox || !strings.Contains(ansi.Strip(m.plan()), "INBOX 1") {
		t.Fatal("i should focus the inbox column")
	}
	if task, ok := m.selected(); !ok || task.ID != id {
		t.Fatalf("selection should be the inbox task: %+v", task)
	}
	m = press(t, m, "m", "enter")
	if task, _ := m.db.Task(id); task.Day != "2026-12-02" {
		t.Fatalf("m from the inbox column should target the selected day: %+v", task)
	}
}

func TestHelpListsCurrentViewFirst(t *testing.T) {
	m := layoutModel(t, 100, 40)
	m = press(t, m, "3", "?")
	help := ansi.Strip(m.helpView())
	if !strings.Contains(help, "CALENDAR KEYS") || strings.Index(help, "plan block") > strings.Index(help, "EVERYWHERE") {
		t.Fatalf("help should start with calendar keys:\n%s", help)
	}
}
