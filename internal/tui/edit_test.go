package tui

import (
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/schmitzillas/quest-tui/internal/service"
	"github.com/schmitzillas/quest-tui/internal/storage"
)

func TestInboxEditingAndSchedulingFromKeyboard(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "tui.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := service.Service{DB: db}
	id, err := svc.QuickAdd("Draft", "")
	if err != nil {
		t.Fatal(err)
	}
	m := model{db: db, svc: svc, day: time.Now()}
	if err := m.load(); err != nil {
		t.Fatal(err)
	}
	press := func(code rune, text string) {
		t.Helper()
		next, _ := m.Update(tea.KeyPressMsg{Code: code, Text: text})
		m = next.(model)
	}
	press('i', "i")
	press('e', "e")
	if m.form == nil {
		t.Fatal("inbox task edit did not open")
	}
	press('q', "q")
	if m.form == nil || m.form.fields[0].value != "Draftq" {
		t.Fatal("typing q did not edit the title")
	}
	press(tea.KeyEnter, "")
	press('m', "m")
	press('t', "t")
	press(tea.KeyEnter, "")

	task, err := db.Task(id)
	if err != nil || task.Title != "Draftq" || task.Day != m.day.Format(service.DayLayout) {
		t.Fatalf("task = %+v, error = %v", task, err)
	}
	if len(m.visibleTasks()) != 0 {
		t.Fatal("scheduled task still appears in inbox")
	}
}

func TestCalendarBlockCreationFromKeyboard(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "calendar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := service.Service{DB: db}
	day := time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)
	_, err = svc.QuickAdd("Draft", day.Format(service.DayLayout))
	if err != nil {
		t.Fatal(err)
	}
	m := model{db: db, svc: svc, day: day, now: day, tab: tabCalendar, calendarMin: 540}
	if err := m.load(); err != nil {
		t.Fatal(err)
	}
	for _, msg := range []tea.Msg{
		tea.KeyPressMsg{Code: 'n', Text: "n"},
		tea.PasteMsg{Content: "1"},
		tea.KeyPressMsg{Code: tea.KeyEnter},
	} {
		next, _ := m.Update(msg)
		m = next.(model)
	}
	block, ok := m.selectedCalendarBlock()
	if m.form != nil || !ok || block.ID == 0 || block.TaskID != 1 || block.Start.Hour() != 9 || block.End.Sub(block.Start) != 30*time.Minute {
		t.Fatalf("block=%+v ok=%v message=%q", block, ok, m.message)
	}
	for _, msg := range []tea.Msg{
		tea.KeyPressMsg{Code: 'e', Text: "e"},
		tea.KeyPressMsg{Code: tea.KeyEnter},
	} {
		next, _ := m.Update(msg)
		m = next.(model)
	}
	if len(m.calendarItems) != 1 || m.calendarItems[0].ID != block.ID {
		t.Fatalf("editing duplicated block: %+v", m.calendarItems)
	}
}
