package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
)

// forgottenModel books a 14h30 entry on Monday, as left by a forgotten timer.
func forgottenModel(t *testing.T) (model, int64) {
	t.Helper()
	m := layoutModel(t, 120, 40)
	start := time.Date(2026, 11, 30, 9, 0, 0, 0, time.Local)
	if err := m.db.LogInterval(2, start, start.Add(14*time.Hour+30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	entries, err := m.db.WorkEntries(start, start.Add(24*time.Hour))
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries %+v %v", entries, err)
	}
	m.day, m.calendarMin = start, 9*60
	m.tab = tabCalendar
	m.refresh()
	return m, entries[0].ID
}

func TestWorkedEntryCanBeCorrectedInTheCalendar(t *testing.T) {
	m, id := forgottenModel(t)
	item, ok := m.selectedCalendarItem()
	if !ok || !item.Actual || item.ID != id {
		t.Fatalf("worked entry should be selectable: %+v", item)
	}
	if view := ansi.Strip(m.calendar()); !strings.Contains(view, "14h 30m") || !strings.Contains(view, "e correct") {
		t.Fatalf("detail line should describe the worked entry:\n%s", view)
	}
	m = press(t, m, "e")
	if m.form == nil || m.form.kind != "worked" || m.form.index != 1 {
		t.Fatalf("e should open the correction form on the end field: %+v", m.form)
	}
	next, _ := m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m = next.(model)
	m = paste(m, "2026-11-30 17:30")
	m = press(t, m, "enter")
	entry, err := m.db.WorkEntry(id)
	if err != nil || entry.Seconds != 8*3600+30*60 {
		t.Fatalf("entry should end at 17:30: %+v %v (%q)", entry, err, m.message)
	}
	m = press(t, m, "u")
	if entry, _ := m.db.WorkEntry(id); entry.Seconds != 14*3600+30*60 {
		t.Fatalf("undo should restore 14h 30m: %+v", entry)
	}
}

func TestWorkedEntryMoveAndDeleteWithUndo(t *testing.T) {
	m, id := forgottenModel(t)
	m = press(t, m, "-", "-")
	if entry, _ := m.db.WorkEntry(id); entry.Seconds != 13*3600+30*60 {
		t.Fatalf("- should shorten worked time by a row: %+v", entry)
	}
	m = press(t, m, "x")
	if m.confirm == nil || !strings.Contains(m.confirm.prompt, "worked time") {
		t.Fatal("x should ask before deleting worked time")
	}
	m = press(t, m, "y")
	if _, err := m.db.WorkEntry(id); err == nil {
		t.Fatal("y should delete the entry")
	}
	m = press(t, m, "u")
	if entry, err := m.db.WorkEntry(id); err != nil || entry.Seconds != 13*3600+30*60 {
		t.Fatalf("undo should bring it back: %+v %v", entry, err)
	}
}

func TestOCyclesPlannedAndWorkedEntries(t *testing.T) {
	m, _ := forgottenModel(t)
	if _, err := m.db.SaveBlock(domain.TimeBlock{TaskID: 1, Start: time.Date(2026, 11, 30, 9, 0, 0, 0, time.Local),
		End: time.Date(2026, 11, 30, 10, 0, 0, 0, time.Local)}); err != nil {
		t.Fatal(err)
	}
	m.refresh()
	first, _ := m.selectedCalendarItem()
	m = press(t, m, "o")
	second, _ := m.selectedCalendarItem()
	if first.Actual || !second.Actual {
		t.Fatalf("planned first, then worked: %+v / %+v", first, second)
	}
}

func TestReviewWarnsAndJumpsToLongEntries(t *testing.T) {
	m, id := forgottenModel(t)
	m.day = time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	m = press(t, m, "6")
	if len(m.longEntries) != 1 || !strings.Contains(ansi.Strip(strings.Join(m.reviewLines(), "\n")), "1 entry longer than 8h") {
		t.Fatalf("review should warn about the long entry: %+v", m.longEntries)
	}
	m = press(t, m, "c")
	item, ok := m.selectedCalendarItem()
	if m.tab != tabCalendar || !ok || item.ID != id || !item.Actual {
		t.Fatalf("c should open the entry in the calendar: tab %d %+v", m.tab, item)
	}
}

func TestStoppingALongTimerAsksForTheEnd(t *testing.T) {
	m := layoutModel(t, 120, 40)
	if err := m.db.StartFocus(1); err != nil {
		t.Fatal(err)
	}
	m.refresh()
	// Pretend the timer was started yesterday morning.
	m.active.StartedAt = time.Now().Add(-26 * time.Hour)
	m.active.RunningSince = m.active.StartedAt
	m = press(t, m, "s")
	if m.form == nil || m.form.kind != "stop" || !strings.Contains(m.form.note, "running since") {
		t.Fatalf("s on a forgotten timer should ask for the end: %+v", m.form)
	}
	next, _ := m.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	m = next.(model)
	m = press(t, m, "y")
	if _, err := m.db.ActiveFocus(); err == nil {
		t.Fatalf("Ctrl+X and y should discard the timer (%q)", m.message)
	}
}

func TestShortTimerStopsWithoutQuestion(t *testing.T) {
	m := layoutModel(t, 120, 40)
	if err := m.db.StartFocus(1); err != nil {
		t.Fatal(err)
	}
	m.refresh()
	m = press(t, m, "s")
	if m.form != nil {
		t.Fatal("a normal stop must not ask")
	}
	if _, err := m.db.ActiveFocus(); err == nil {
		t.Fatal("timer should be stopped")
	}
}
