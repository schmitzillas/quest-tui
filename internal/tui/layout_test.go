package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"unicode"

	tea "charm.land/bubbletea/v2"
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
	m := model{db: db, svc: svc, day: day, now: day, width: width, height: height, calendarMin: 840, calendarStep: 30}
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
	m.tab = tabPlan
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
	m.message, m.inputMode = "Minutes worked on A", inputLog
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
	if nav := ansi.Strip(m.navBar()); !strings.Contains(nav, "A rather long") || !strings.Contains(nav, "● ") {
		t.Fatalf("missing focus badge: %q", nav)
	}
	m.tab = tabFocus
	if strings.Contains(ansi.Strip(m.navBar()), "A rather long") {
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

func press(t *testing.T, m model, keys ...string) model {
	t.Helper()
	for _, key := range keys {
		var msg tea.KeyPressMsg
		switch key {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		default:
			r := []rune(key)[0]
			msg = tea.KeyPressMsg{Code: r, Text: key}
			if unicode.IsUpper(r) {
				msg = tea.KeyPressMsg{Code: unicode.ToLower(r), ShiftedCode: r, Text: key, Mod: tea.ModShift}
			}
		}
		next, _ := m.Update(msg)
		m = next.(model)
	}
	return m
}

func TestPickerPlansUnplannedTaskWithEstimate(t *testing.T) {
	m := layoutModel(t, 120, 35)
	inboxID, err := m.svc.QuickAdd("Inbox idea", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.svc.QuickAdd("Unplanned work 2026-12-01 45m", ""); err != nil {
		t.Fatal(err)
	}
	m.tab, m.calendarMin = 2, 13*60
	m.refresh()
	m = press(t, m, "n")
	if m.picker == nil {
		t.Fatal("n should open the task picker")
	}
	items := m.pickerItems()
	if len(items) != 5 || items[0].group != groupUnplanned || items[0].task.Title != "Unplanned work" || items[1].group != groupPlanned {
		t.Fatalf("unexpected picker order: %+v", items)
	}
	m = press(t, m, "I", "n", "b", "o", "x", "enter")
	block, ok := m.selectedCalendarBlock()
	if m.picker != nil || !ok || block.TaskID != inboxID || block.Start.In(time.Local).Hour() != 13 || block.End.Sub(block.Start) != 30*time.Minute {
		t.Fatalf("block=%+v ok=%v message=%q", block, ok, m.message)
	}
	task, err := m.db.Task(inboxID)
	if err != nil || task.Day != "2026-12-01" {
		t.Fatalf("planned inbox task should move to the day: %+v %v", task, err)
	}

	m = press(t, m, "J", "J", "+")
	block, ok = m.selectedCalendarBlock()
	if !ok || block.Start.In(time.Local).Format("15:04") != "14:00" || block.End.In(time.Local).Format("15:04") != "15:00" || m.calendarMin != 14*60 {
		t.Fatalf("J/K and + should move and extend the block: %+v cursor=%d %q", block, m.calendarMin, m.message)
	}
	m = press(t, m, "L")
	block, ok = m.selectedCalendarBlock()
	if !ok || block.Start.In(time.Local).Day() != 2 || m.day.Day() != 2 {
		t.Fatalf("L should move the block to the next day: %+v", block)
	}
}

func TestZoomChangesRowsAndAlignsCursor(t *testing.T) {
	m := layoutModel(t, 120, 35)
	m.tab, m.calendarMin = 2, 14*60+30
	m = press(t, m, "z")
	if m.step() != 60 || m.calendarMin != 14*60 {
		t.Fatalf("zoom 60: step=%d cursor=%d", m.step(), m.calendarMin)
	}
	if view := ansi.Strip(m.calendar()); !strings.Contains(view, "07:00") || strings.Contains(view, "07:30") {
		t.Fatalf("hour rows expected:\n%s", view)
	}
	m = press(t, m, "z", "j")
	if m.step() != 15 || m.calendarMin != 14*60+15 {
		t.Fatalf("zoom 15: step=%d cursor=%d", m.step(), m.calendarMin)
	}
}

func TestMoverPicksDayWithKeys(t *testing.T) {
	m := layoutModel(t, 120, 35)
	m = press(t, m, "m")
	if m.mover == nil || m.mover.target.Day() != 2 {
		t.Fatal("m should open the day picker on tomorrow")
	}
	m = press(t, m, "l", "enter")
	task, err := m.db.Task(1)
	if err != nil || task.Day != "2026-12-03" || m.mover != nil {
		t.Fatalf("task should move two days: %+v %v", task, err)
	}
	m = press(t, m, "l", "l", "m", "i", "enter")
	if task, _ := m.db.Task(1); task.Day != "" {
		t.Fatalf("i should send the task to the inbox: %+v", task)
	}
}

func TestLogMinutesForSelectedTask(t *testing.T) {
	m := layoutModel(t, 120, 35)
	m = press(t, m, "a", "1", "h", "3", "0", "m", "enter")
	if m.inputMode != inputNone {
		t.Fatalf("log prompt still open: %q", m.message)
	}
	seconds, _, err := m.svc.CurrentWork(time.Now())
	if err != nil || seconds != 90*60 {
		t.Fatalf("logged %d seconds, err %v", seconds, err)
	}
}

func TestKeyHintsNeverCutTheHelpPointer(t *testing.T) {
	for width := 40; width <= 140; width += 3 {
		m := layoutModel(t, width, 30)
		hints := ansi.Strip(m.footerKeys())
		if ansi.StringWidth(hints) > width || strings.HasSuffix(hints, "…") {
			t.Fatalf("width %d: %q", width, hints)
		}
		if !strings.Contains(hints, "?") {
			t.Fatalf("width %d: help pointer missing: %q", width, hints)
		}
	}
}
