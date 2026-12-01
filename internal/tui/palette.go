package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/service"
)

type paletteState struct {
	query        string
	index        int
	commandsOnly bool
}

type paletteItem struct {
	label, detail, kind, key string
	id                       int64
	score                    int
}

var paletteCommands = []paletteItem{
	{label: "New task", key: "new task"},
	{label: "New quest", key: "N"},
	{label: "Open inbox", key: "inbox"},
	{label: "Go to today", key: "t"},
	{label: "Edit selection", key: "e"},
	{label: "Start or open focus", key: "f"},
	{label: "Stop focus session", key: "s"},
	{label: "Filter tasks in this view", key: "filter"},
	{label: "Keyboard shortcuts", key: "?"},
}

func (m model) paletteItems() []paletteItem {
	state := m.palette
	terms := strings.Fields(strings.ToLower(state.query))
	results := make([]paletteItem, 0, 20)
	add := func(item paletteItem) {
		rank := paletteScore(terms, item.label+" "+item.detail+" "+item.kind)
		if rank >= 0 {
			item.score = rank
			results = append(results, item)
		}
	}
	for i, tab := range tabs {
		add(paletteItem{label: tab, kind: "View", key: strconv.Itoa(i + 1)})
	}
	for _, item := range paletteCommands {
		item.kind = "Command"
		add(item)
	}
	if !state.commandsOnly && len(terms) > 0 {
		for _, task := range m.tasks {
			day := task.Day
			if day == "" {
				day = "Inbox"
			}
			add(paletteItem{label: task.Title, detail: fmt.Sprintf("#%d · %s · %s", task.ID, day, task.QuestName), kind: "Task", id: task.ID})
		}
		for _, quest := range m.quests {
			add(paletteItem{label: quest.Name, detail: fmt.Sprintf("#%d · %s", quest.ID, quest.Status), kind: "Quest", id: quest.ID})
		}
	}
	slices.SortStableFunc(results, func(a, b paletteItem) int { return b.score - a.score })
	return results
}

func paletteScore(terms []string, candidate string) int {
	candidate = strings.ToLower(candidate)
	var score int
	for _, term := range terms {
		if strings.HasPrefix(term, "#") {
			found := false
			for _, token := range strings.Fields(candidate) {
				if token == term {
					found = true
					break
				}
			}
			if !found {
				return -1
			}
			score += 30
			continue
		}
		switch {
		case strings.HasPrefix(candidate, term):
			score += 20
		case strings.Contains(candidate, term):
			score += 12
		default:
			chars := []rune(term)
			matched := 0
			for _, r := range candidate {
				if r == chars[matched] {
					matched++
					if matched == len(chars) {
						break
					}
				}
			}
			if matched < len(chars) {
				return -1
			}
			score++
		}
	}
	return score
}

func (m model) updatePalette(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := m.palette
	switch msg.String() {
	case "esc", "ctrl+k":
		m.palette = nil
	case "enter":
		results := m.paletteItems()
		if p.index < len(results) {
			m.palette = nil
			return m.openPaletteItem(results[p.index])
		}
	case "up", "ctrl+p":
		p.index = max(0, p.index-1)
	case "down", "ctrl+n":
		p.index = min(p.index+1, max(0, len(m.paletteItems())-1))
	case "backspace":
		_, size := utf8.DecodeLastRuneInString(p.query)
		p.query = p.query[:len(p.query)-size]
		p.index = 0
	case "ctrl+u":
		p.query, p.index = "", 0
	default:
		if text := singleLine(msg.Key().Text); text != "" {
			p.query += text
			p.index = 0
		}
	}
	return m, nil
}

func (m model) openPaletteItem(item paletteItem) (tea.Model, tea.Cmd) {
	m.message = ""
	switch item.kind {
	case "Task":
		task, err := m.db.Task(item.id)
		if err != nil {
			m.message = err.Error()
			return m, nil
		}
		m.tab, m.selection, m.search = 0, 0, ""
		m.inbox = task.Day == ""
		if !m.inbox {
			m.day, err = time.ParseInLocation(service.DayLayout, task.Day, m.day.Location())
			if err != nil {
				m.message = err.Error()
				return m, nil
			}
		}
		m.refresh()
		for i, candidate := range m.visibleTasks() {
			if candidate.ID == task.ID {
				m.selection = i
				break
			}
		}
		return m, nil
	case "Quest":
		m.tab, m.selection, m.reportOffset, m.questDetails = 4, 0, 0, false
		m.refresh()
		for i, quest := range m.quests {
			if quest.ID == item.id {
				m.selection, m.questDetails = i, true
				break
			}
		}
		return m, nil
	}
	switch item.key {
	case "new task", "inbox":
		m.tab, m.inbox, m.selection, m.search = 0, true, 0, ""
		m.refresh()
		if item.key == "new task" {
			m.inputMode, m.input = "task", ""
		}
	case "filter":
		m.inputMode, m.input = "search", m.search
	default:
		key, _ := utf8.DecodeRuneInString(item.key)
		return m.Update(tea.KeyPressMsg{Code: key, Text: item.key})
	}
	return m, nil
}

func (m model) paletteView() string {
	p := m.palette
	label := "Search tasks, quests and commands"
	if p.commandsOnly {
		label = "Commands"
	}
	width := max(1, m.width-4)
	prompt := ansi.Truncate(ansi.TruncateLeft(p.query, max(0, ansi.StringWidth(p.query)-width+3), "…")+"▏", width, "…")
	lines := []string{accent(label), text("› " + prompt), ""}
	items := m.paletteItems()
	count := max(1, m.height-11)
	first := max(0, min(p.index-count+1, len(items)-count))
	for i := first; i < min(first+count, len(items)); i++ {
		item := items[i]
		cursor := "  "
		title := text(singleLine(item.label))
		if i == p.index {
			cursor, title = accent("› "), accent(singleLine(item.label))
		}
		label := item.kind
		if item.detail != "" {
			label += " · " + singleLine(item.detail)
		}
		lines = append(lines, cursor+title+dim("  "+label))
	}
	if len(items) == 0 {
		lines = append(lines, dim("No matches"))
	}
	return strings.Join(lines, "\n")
}

var shortcutLines = []string{
	"1–6   Home, Plan, Calendar, Focus, Quests, Review",
	"/ or Ctrl+K   Search tasks, quests, views and commands",
	":     Command palette",
	"j/k   Select or scroll      h/l   Change day or week",
	"[/]   Previous/next week   t     Today",
	"n     New item             e     Edit selection",
	"i     Inbox                p     Move to the shown day",
	"m     Move (h/l picks day) J/K   Reorder tasks",
	"r     Repeat task          x     Delete with confirmation",
	"Space Complete/reopen",
	"f     Focus task           F     Switch focus task",
	"Focus   p Pause/resume · s Stop · Space Save and complete",
	"Calendar   n Plan block from task list · a Log work",
	"           J/K move ±1 row · +/- length · H/L ±1 day",
	"           z zoom 30/60/15 min · o cycle overlaps · e edit",
	"Move      h/l day · [/] week · t today · T tomorrow",
	"           w next week · i inbox · Enter confirm",
	"Quests   v Details · z Archive/restore",
	"Review   g Set weekly goal",
	"Esc   Back or cancel       q     Quit",
}

func (m model) helpView() string {
	count := max(1, m.height-10)
	start := min(m.helpOffset, max(0, len(shortcutLines)-count))
	lines := shortcutLines[start:min(start+count, len(shortcutLines))]
	return accent("KEYBOARD SHORTCUTS") + "\n\n" + strings.Join(lines, "\n")
}
