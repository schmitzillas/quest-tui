package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/service"
	"github.com/schmitzillas/quest-tui/internal/storage"
)

func TestPaletteFindsTaskAndRunsViewCommand(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "palette.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now()
	svc := service.Service{DB: db}
	id, err := svc.QuickAdd("Überarbeitung der Notizen", "")
	if err != nil {
		t.Fatal(err)
	}
	m := model{db: db, svc: svc, day: now, now: now, width: 40, height: 12}
	if err := m.load(); err != nil {
		t.Fatal(err)
	}
	send := func(msg tea.Msg) {
		next, _ := m.Update(msg)
		m = next.(model)
	}
	send(tea.KeyPressMsg{Code: '/', Text: "/"})
	send(tea.PasteMsg{Content: "Übdn"})
	items := m.paletteItems()
	if len(items) == 0 || items[0].kind != "Task" || items[0].id != id {
		t.Fatalf("missing fuzzy task match: %+v", items)
	}
	send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if task, ok := m.selected(); !ok || task.ID != id || !m.inbox {
		t.Fatalf("palette did not select inbox task: %+v", task)
	}
	send(tea.KeyPressMsg{Code: ':', Text: ":"})
	send(tea.PasteMsg{Content: "review"})
	send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.tab != tabReview || m.palette != nil {
		t.Fatal("palette did not open Review")
	}
	content := m.View().Content
	lines := strings.Split(content, "\n")
	if len(lines) > m.height {
		t.Fatalf("view exceeds terminal height: %d > %d", len(lines), m.height)
	}
	for _, line := range lines {
		if ansi.StringWidth(line) > m.width {
			t.Fatalf("view exceeds terminal width: %q", line)
		}
	}
}
