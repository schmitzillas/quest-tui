package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func withGerman(t *testing.T) {
	t.Helper()
	previous := language
	language = "de"
	t.Cleanup(func() { language = previous })
}

func TestSetLanguagePrecedence(t *testing.T) {
	previous := language
	t.Cleanup(func() { language = previous })
	t.Setenv("QUEST_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "de_DE.UTF-8")
	setLanguage("")
	if language != "de" {
		t.Fatal("German locale should select German")
	}
	setLanguage("en")
	if language != "en" {
		t.Fatal("stored setting should win over the locale")
	}
	t.Setenv("QUEST_LANG", "de")
	setLanguage("en")
	if language != "de" {
		t.Fatal("QUEST_LANG should win over the stored setting")
	}
}

func TestGermanDates(t *testing.T) {
	withGerman(t)
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for layout, want := range map[string]string{
		"Monday, January 02": "Dienstag, 01. Dezember",
		"Mon 02 Jan":         "Di 01. Dez",
		"Mon 02":             "Di 01",
		"02 Jan":             "01. Dez",
		"Mon":                "Di",
	} {
		if got := localDate(day, layout); got != want {
			t.Errorf("%q: got %q want %q", layout, got, want)
		}
	}
	if got := localDate(time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), "02 Jan"); got != "02. Mär" {
		t.Errorf("March: %q", got)
	}
}

// Every label shown from a table must have a German translation.
func TestTablesAreTranslated(t *testing.T) {
	missing := map[string]bool{}
	check := func(s string) {
		if _, ok := german[s]; !ok {
			missing[s] = true
		}
	}
	m := model{}
	for tab := 0; tab < tabCount; tab++ {
		m.tab = tab
		check(tabs[tab])
		for _, flags := range [][2]bool{{false, false}, {true, true}} {
			m.planInbox, m.calendarDayView, m.questDetails = flags[0], flags[1], flags[0]
			for _, b := range m.viewBindings() {
				check(b.label)
			}
		}
	}
	for _, b := range globalBindings {
		check(b.label)
	}
	for _, item := range paletteCommands {
		check(item.label)
	}
	for _, name := range pickerGroupNames {
		check(name)
	}
	for _, label := range inputLabels {
		check(label)
	}
	if len(missing) > 0 {
		t.Fatalf("missing German translations: %v", missing)
	}
}

func TestGermanViewsHaveNoCommonEnglish(t *testing.T) {
	withGerman(t)
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for tab := 0; tab < tabCount; tab++ {
			m := layoutModel(t, size[0], size[1])
			m.tab = tab
			m.refresh()
			view := ansi.Strip(m.View().Content)
			for _, english := range []string{"Today", "Timeline", "planned", "help", "Weekly", "Not yet", "Other", "select", "week"} {
				if strings.Contains(view, english) {
					t.Errorf("%dx%d tab %d still shows %q:\n%s", size[0], size[1], tab, english, view)
				}
			}
		}
	}
}
