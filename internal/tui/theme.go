package tui

import (
	"image/color"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
)

// Palette in use. applyTheme fills it; the defaults are the neon theme.
var (
	orange    color.Color // selection, primary accent
	amber     color.Color // secondary warm accent
	teal      color.Color // headings, brand, structure
	pale      color.Color // body text
	muted     color.Color // secondary text
	red       color.Color // warnings and conflicts
	panel     color.Color // box background
	border    color.Color // box borders and rules
	columnBG  color.Color // selected calendar day
	cursorBG  color.Color // selected calendar cell
	ink       color.Color // text on bright backgrounds
	legacyRed = "#e86b72" // database default before theming
)

// questPalette assigns distinct colors to quests that still use the default color.
var questPalette []string

type themeKind int

const (
	// themeNeon is the truecolor teal/orange look for dark terminals.
	themeNeon themeKind = iota
	// themeTerminal uses the 16 ANSI colors, so the terminal's own theme decides,
	// light or dark, and backgrounds stay the terminal's.
	themeTerminal
	// themeMono has no colors (NO_COLOR); bold, reverse and glyphs carry meaning.
	themeMono
)

var (
	theme = themeNeon
	// themeAuto lets a light terminal background switch neon to terminal colors.
	themeAuto = true
)

func init() { applyTheme(themeNeon) }

func applyTheme(kind themeKind) {
	theme = kind
	none := lipgloss.NoColor{}
	switch kind {
	case themeTerminal:
		orange, amber, teal = lipgloss.Color("3"), lipgloss.Color("11"), lipgloss.Color("6")
		pale, muted, red = none, lipgloss.Color("8"), lipgloss.Color("1")
		panel, border, columnBG, cursorBG, ink = none, lipgloss.Color("8"), none, none, none
		questPalette = []string{"3", "6", "5", "4", "2", "1", "11", "14", "13"}
	case themeMono:
		orange, amber, teal, pale, muted, red = none, none, none, none, none, none
		panel, border, columnBG, cursorBG, ink = none, none, none, none, none
		questPalette = []string{""}
	default:
		orange, amber, teal = lipgloss.Color("#FF8A3D"), lipgloss.Color("#FFB454"), lipgloss.Color("#2CE5D9")
		pale, muted, red = lipgloss.Color("#E4F1EF"), lipgloss.Color("#5F8A90"), lipgloss.Color("#FF5A4E")
		panel, border = lipgloss.Color("#0A1418"), lipgloss.Color("#1D4B53")
		columnBG, cursorBG, ink = lipgloss.Color("#0E2329"), lipgloss.Color("#3A1F0E"), lipgloss.Color("#071013")
		questPalette = []string{"#FF8A3D", "#2CE5D9", "#FFB454", "#FF4F8B", "#4FA3FF", "#B488FF", "#7CF29A"}
	}
}

// chooseTheme picks the theme at startup: NO_COLOR, then QUEST_THEME, then the stored setting.
func chooseTheme(stored string) {
	if os.Getenv("NO_COLOR") != "" {
		themeAuto = false
		applyTheme(themeMono)
		return
	}
	choice := strings.ToLower(os.Getenv("QUEST_THEME"))
	if choice == "" {
		choice = strings.ToLower(stored)
	}
	themeAuto = false
	switch choice {
	case "terminal":
		applyTheme(themeTerminal)
	case "mono":
		applyTheme(themeMono)
	case "neon":
		applyTheme(themeNeon)
	default:
		themeAuto = true
		applyTheme(themeNeon)
	}
}

// adaptToBackground switches the automatic theme to terminal colors on light backgrounds,
// where the neon palette's pale text would vanish.
func adaptToBackground(dark bool) {
	if themeAuto && theme == themeNeon && !dark {
		applyTheme(themeTerminal)
	}
}

func themeName() string {
	switch {
	case theme == themeMono:
		return "mono"
	case themeAuto:
		return "auto"
	case theme == themeTerminal:
		return "terminal"
	}
	return "neon"
}

// bar draws a filled/empty meter that stays readable without colors.
func bar(filled, width int, c color.Color) string {
	filled = max(0, min(width, filled))
	full, empty := "━", "─"
	if theme == themeMono {
		full, empty = "█", "·"
	}
	return lipgloss.NewStyle().Foreground(c).Render(strings.Repeat(full, filled)) +
		lipgloss.NewStyle().Foreground(border).Render(strings.Repeat(empty, width-filled))
}

// otherGlyph distinguishes non-quest time from quest time in charts without colors.
func otherGlyph(full string) string {
	if theme == themeMono && full == "█" {
		return "▒"
	}
	return full
}

func text(s string) string   { return lipgloss.NewStyle().Foreground(pale).Render(s) }
func dim(s string) string    { return lipgloss.NewStyle().Foreground(muted).Render(s) }
func accent(s string) string { return lipgloss.NewStyle().Foreground(orange).Bold(true).Render(s) }
func cyan(s string) string   { return lipgloss.NewStyle().Foreground(teal).Bold(true).Render(s) }
func warn(s string) string   { return lipgloss.NewStyle().Foreground(red).Bold(true).Render(s) }
func section(s string) string {
	return lipgloss.NewStyle().Foreground(teal).Bold(true).Render(strings.ToUpper(s))
}

// box renders a bordered panel whose total width, borders and padding included, is w.
func box(content string, w int) string { return boxSized(content, w, 0) }

func boxSized(content string, w, h int) string {
	style := lipgloss.NewStyle().Width(max(1, w)).Padding(1, 2).Border(lipgloss.RoundedBorder()).
		BorderForeground(border).Background(panel)
	if h > 0 {
		style = style.Height(h)
	}
	return style.Render(content)
}

// boxInner is the usable text width inside a box of total width w.
func boxInner(w int) int { return max(1, w-6) }

// questColor returns the quest's own color, or a stable palette color for legacy defaults.
func questColor(id int64, stored string) color.Color {
	stored = strings.TrimSpace(stored)
	if theme == themeMono {
		return lipgloss.NoColor{}
	}
	if stored == "" || strings.EqualFold(stored, legacyRed) || !strings.HasPrefix(stored, "#") {
		return lipgloss.Color(questPalette[int(max(0, id-1))%len(questPalette)])
	}
	return lipgloss.Color(stored)
}

func (m model) taskQuestColor(questID *int64) color.Color {
	if questID == nil {
		return muted
	}
	for _, q := range m.quests {
		if q.ID == *questID {
			return questColor(q.ID, q.Color)
		}
	}
	return questColor(*questID, "")
}

// rule draws a horizontal line; the neon theme fades it from orange into teal.
func rule(width int) string {
	width = max(1, width)
	if theme != themeNeon {
		return lipgloss.NewStyle().Foreground(border).Render(strings.Repeat("─", width))
	}
	var b strings.Builder
	for _, c := range lipgloss.Blend1D(width, orange, teal, border) {
		b.WriteString(lipgloss.NewStyle().Foreground(c).Render("─"))
	}
	return b.String()
}

func activeTab(s string) string {
	if theme != themeNeon {
		// Reverse video works with any terminal palette and without colors.
		return lipgloss.NewStyle().Foreground(orange).Reverse(true).Bold(true).Render(" " + s + " ")
	}
	return lipgloss.NewStyle().Foreground(ink).Background(orange).Bold(true).Render(" " + s + " ")
}

// boxTight is a panel without vertical padding, for dense dashboards.
func boxTight(content string, w, h int) string {
	style := lipgloss.NewStyle().Width(max(1, w)).Padding(0, 2).Border(lipgloss.RoundedBorder()).
		BorderForeground(border).Background(panel)
	if h > 0 {
		style = style.Height(h)
	}
	return style.Render(content)
}
