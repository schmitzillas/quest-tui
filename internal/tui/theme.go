package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// Neon noir palette: teal haze over deep night, with sodium-orange highlights.
var (
	orange    = lipgloss.Color("#FF8A3D") // selection, primary accent
	amber     = lipgloss.Color("#FFB454") // secondary warm accent
	teal      = lipgloss.Color("#2CE5D9") // headings, brand, structure
	pale      = lipgloss.Color("#E4F1EF") // body text
	muted     = lipgloss.Color("#5F8A90") // secondary text
	red       = lipgloss.Color("#FF5A4E") // warnings and conflicts
	panel     = lipgloss.Color("#0A1418") // box background
	border    = lipgloss.Color("#1D4B53") // box borders and rules
	columnBG  = lipgloss.Color("#0E2329") // selected calendar day
	cursorBG  = lipgloss.Color("#3A1F0E") // selected calendar cell
	ink       = lipgloss.Color("#071013") // text on bright backgrounds
	legacyRed = "#e86b72"                 // database default before theming
)

// questPalette assigns distinct neon colors to quests that still use the default color.
var questPalette = []string{"#FF8A3D", "#2CE5D9", "#FFB454", "#FF4F8B", "#4FA3FF", "#B488FF", "#7CF29A"}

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

// rule draws a horizontal line fading from orange into teal.
func rule(width int) string {
	width = max(1, width)
	colors := lipgloss.Blend1D(width, orange, teal, border)
	var b strings.Builder
	for _, c := range colors {
		b.WriteString(lipgloss.NewStyle().Foreground(c).Render("─"))
	}
	return b.String()
}

func activeTab(s string) string {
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
