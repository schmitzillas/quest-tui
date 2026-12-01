package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func withTheme(t *testing.T, kind themeKind) {
	t.Helper()
	applyTheme(kind)
	t.Cleanup(func() { applyTheme(themeNeon); themeAuto = true })
}

var (
	trueColor = regexp.MustCompile(`\x1b\[[0-9;]*[34]8;2;`)
	anyColor  = regexp.MustCompile(`\x1b\[[0-9;]*(3[0-7]|4[0-7]|9[0-7]|10[0-7]|[34]8;[25];)`)
)

func renderAll(t *testing.T) []string {
	t.Helper()
	var frames []string
	for tab := 0; tab < tabCount; tab++ {
		m := layoutModel(t, 120, 35)
		m.tab = tab
		m.refresh()
		frames = append(frames, m.View().Content)
	}
	return frames
}

func TestTerminalThemeUsesOnlyANSIColors(t *testing.T) {
	withTheme(t, themeTerminal)
	for tab, frame := range renderAll(t) {
		if trueColor.MatchString(frame) {
			t.Fatalf("tab %d uses truecolor in the terminal theme", tab)
		}
		if strings.Contains(frame, "48;5;") || strings.Contains(frame, "48;2;") {
			t.Fatalf("tab %d paints backgrounds in the terminal theme", tab)
		}
	}
}

func TestMonoThemeHasNoColorsButKeepsMeaning(t *testing.T) {
	withTheme(t, themeMono)
	frames := renderAll(t)
	for tab, frame := range frames {
		if loc := anyColor.FindStringIndex(frame); loc != nil {
			t.Fatalf("tab %d still has color %q", tab, frame[loc[0]:min(len(frame), loc[1]+8)])
		}
	}
	// The active tab and the calendar cursor are shown with reverse video.
	if !strings.Contains(frames[tabCalendar], "\x1b[1;7m") && !strings.Contains(frames[tabCalendar], "\x1b[7m") &&
		!strings.Contains(frames[tabCalendar], "7m ") {
		t.Fatal("reverse video missing in mono theme")
	}
	if review := ansi.Strip(frames[tabReview]); !strings.Contains(review, "·") {
		t.Fatalf("empty meter parts need a visible glyph without colors:\n%s", review)
	}
}

func TestChooseThemeAndBackground(t *testing.T) {
	t.Cleanup(func() { applyTheme(themeNeon); themeAuto = true })
	t.Setenv("QUEST_THEME", "")
	t.Setenv("NO_COLOR", "")
	chooseTheme("")
	if theme != themeNeon || !themeAuto {
		t.Fatal("default should be automatic neon")
	}
	adaptToBackground(false)
	if theme != themeTerminal {
		t.Fatal("a light background should switch to terminal colors")
	}
	chooseTheme("neon")
	adaptToBackground(false)
	if theme != themeNeon {
		t.Fatal("an explicit neon choice must stay")
	}
	t.Setenv("QUEST_THEME", "terminal")
	chooseTheme("neon")
	if theme != themeTerminal {
		t.Fatal("QUEST_THEME should win over the setting")
	}
	t.Setenv("NO_COLOR", "yes please")
	chooseTheme("neon")
	if theme != themeMono {
		t.Fatal("any non-empty NO_COLOR disables colors")
	}
}
