package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/schmitzillas/quest-tui/internal/service"
	"github.com/schmitzillas/quest-tui/internal/storage"
)

func TestFocusKeyboardPauseAndComplete(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "focus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now()
	svc := service.Service{DB: db}
	id, err := svc.QuickAdd("Draft", now.Format(service.DayLayout))
	if err != nil {
		t.Fatal(err)
	}
	m := model{db: db, svc: svc, day: now, now: now, width: 80, height: 25}
	if err := m.load(); err != nil {
		t.Fatal(err)
	}
	press := func(code rune, text string) {
		next, _ := m.Update(tea.KeyPressMsg{Code: code, Text: text})
		m = next.(model)
	}
	press('f', "f")
	press('p', "p")
	if m.tab != tabFocus || !m.hasFocus || !m.active.Paused() || !strings.Contains(m.View().Content, "Paused") {
		t.Fatalf("focus did not pause: %s", m.message)
	}
	press(tea.KeySpace, " ")
	task, err := db.Task(id)
	if err != nil || !task.Done || m.hasFocus {
		t.Fatalf("task=%+v active=%v error=%v", task, m.hasFocus, err)
	}
}
