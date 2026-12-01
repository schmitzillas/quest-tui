package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
	"github.com/schmitzillas/quest-tui/internal/storage"
)

func layoutModel(t *testing.T, width, height int) model {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "layout.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc := service.Service{DB: db}
	if _, err := db.AddQuest("Website"); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 1, 14, 10, 0, 0, time.Local)
	for _, entry := range []string{
		"A rather long task title that must not wrap 2026-12-01 09:00 90m #1",
		"Second 2026-12-01 10:00 60m",
		"Third task 2026-12-02",
	} {
		if _, err := svc.QuickAdd(entry, ""); err != nil {
			t.Fatal(err)
		}
	}
	m := model{db: db, svc: svc, day: day, now: day, width: width, height: height, calendarSlot: 28}
	if err := m.load(); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestViewsFitTerminalAndPinFooter(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 35}} {
		for tab := 0; tab < 6; tab++ {
			m := layoutModel(t, size[0], size[1])
			m.tab = tab
			m.refresh()
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) != size[1] {
				t.Fatalf("%dx%d tab %d: %d lines, want %d", size[0], size[1], tab, len(lines), size[1])
			}
			for i, line := range lines {
				if w := ansi.StringWidth(line); w > size[0] {
					t.Fatalf("%dx%d tab %d line %d is %d wide", size[0], size[1], tab, i, w)
				}
			}
			if strings.TrimSpace(ansi.Strip(lines[len(lines)-1])) == "" {
				t.Fatalf("%dx%d tab %d: status bar is not on the last line", size[0], size[1], tab)
			}
		}
	}
}

func TestPlanColumnsTruncateInsteadOfWrapping(t *testing.T) {
	m := layoutModel(t, 120, 35)
	m.tab = 1
	m.refresh()
	view := ansi.Strip(m.plan())
	if !strings.Contains(view, "MON 30") || !strings.Contains(view, "SUN 06") {
		t.Fatalf("120 columns should show the whole week:\n%s", view)
	}
	if !strings.Contains(view, "○ A rather") || strings.Contains(view, "wrap") {
		t.Fatalf("long titles should be truncated on one line:\n%s", view)
	}
}

func TestWorkedTimeDuringPlannedBlockIsNoConflict(t *testing.T) {
	m := layoutModel(t, 120, 35)
	loc := time.Local
	at := func(h, min int) time.Time { return time.Date(2026, 12, 1, h, min, 0, 0, loc) }
	m.calendarItems = []domain.CalendarItem{
		{TimeBlock: domain.TimeBlock{ID: 1, TaskID: 1, Start: at(9, 0), End: at(10, 0)}, Title: "Plan"},
		{TimeBlock: domain.TimeBlock{TaskID: 1, Start: at(9, 0), End: at(9, 45)}, Title: "Plan", Actual: true},
	}
	if _, overlap := m.itemsInSlot(m.day, 18); overlap {
		t.Fatal("planned versus worked time was flagged as a conflict")
	}
	m.calendarItems = append(m.calendarItems, domain.CalendarItem{TimeBlock: domain.TimeBlock{ID: 2, TaskID: 2, Start: at(9, 30), End: at(10, 30)}, Title: "Other"})
	if _, overlap := m.itemsInSlot(m.day, 19); !overlap {
		t.Fatal("two planned blocks should conflict")
	}
}

func TestTimelineLabelsBlocksOnceAndShowsWorkday(t *testing.T) {
	m := layoutModel(t, 120, 35)
	lines := m.timeline(30, 80, false)
	joined := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(joined, "07:00") || strings.Contains(joined, "01:00") {
		t.Fatalf("timeline should open on the workday:\n%s", joined)
	}
	if strings.Count(joined, "◇ 09:00") != 1 || !strings.Contains(joined, "▸ 14:00") {
		t.Fatalf("unexpected timeline:\n%s", joined)
	}
	compact := ansi.Strip(strings.Join(m.timeline(30, 80, true), "\n"))
	if strings.Contains(compact, "07:00") {
		t.Fatalf("compact timeline should list only busy hours:\n%s", compact)
	}
}

func TestStatusMessageExpires(t *testing.T) {
	m := layoutModel(t, 80, 24)
	m.message = "Saved"
	m.expireMessage()
	m.now = m.now.Add(messageTTL)
	m.expireMessage()
	if m.message != "" {
		t.Fatal("message should clear after its TTL")
	}
	m.message, m.inputMode = "Type 1 to delete", "delete"
	m.expireMessage()
	m.now = m.now.Add(time.Minute)
	m.expireMessage()
	if m.message == "" {
		t.Fatal("prompt instructions must stay while input is pending")
	}
}

func TestFocusBadgeAppearsOutsideFocusView(t *testing.T) {
	m := layoutModel(t, 120, 35)
	if err := m.db.StartFocus(1); err != nil {
		t.Fatal(err)
	}
	m.refresh()
	if nav := ansi.Strip(m.navBar()); !strings.Contains(nav, "A rather long") || !strings.Contains(nav, "00:00") {
		t.Fatalf("missing focus badge: %q", nav)
	}
	m.tab = 3
	if strings.Contains(ansi.Strip(m.navBar()), "00:00") {
		t.Fatal("focus view should not repeat the badge")
	}
}

func TestLegacyQuestColorGetsPaletteColor(t *testing.T) {
	if questColor(1, legacyRed) == questColor(2, legacyRed) {
		t.Fatal("quests with the legacy default color should be told apart")
	}
	if questColor(1, "#123456") != questColor(9, "#123456") {
		t.Fatal("custom colors must be kept")
	}
}
