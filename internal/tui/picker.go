package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

// pickerState chooses a task for a calendar action instead of typing its ID.
type pickerState struct {
	purpose string // "block" plans a block, "actual" logs worked time
	query   string
	index   int
}

type pickerGroup int

const (
	groupUnplanned pickerGroup = iota // the selected day's tasks without a block that day
	groupPlanned                      // the selected day's tasks that already have one
	groupInbox
	groupOther
)

var pickerGroupNames = []string{"Not yet planned", "Already planned", "Inbox", "Other days"}

type pickerItem struct {
	task  domain.Task
	group pickerGroup
}

func (m *model) openPicker(purpose string) {
	m.picker = &pickerState{purpose: purpose}
	m.message = ""
}

func (m model) pickerItems() []pickerItem {
	date := m.day.Format(service.DayLayout)
	planned := map[int64]bool{}
	for _, item := range m.calendarItems {
		if !item.Actual && item.Start.In(m.day.Location()).Format(service.DayLayout) == date {
			planned[item.TaskID] = true
		}
	}
	query := strings.ToLower(strings.TrimSpace(m.picker.query))
	var items []pickerItem
	for _, task := range m.tasks {
		if task.Done {
			continue
		}
		if query != "" {
			haystack := strings.ToLower(task.Title + " " + task.QuestName + " #" + strconv.FormatInt(task.ID, 10))
			if !strings.Contains(haystack, query) {
				continue
			}
		}
		group := groupOther
		switch {
		case task.Day == date && !planned[task.ID]:
			group = groupUnplanned
		case task.Day == date:
			group = groupPlanned
		case task.Day == "":
			group = groupInbox
		}
		items = append(items, pickerItem{task: task, group: group})
	}
	slices.SortStableFunc(items, func(a, b pickerItem) int {
		if a.group != b.group {
			return int(a.group) - int(b.group)
		}
		// Other days: nearest upcoming first.
		return strings.Compare(a.task.Day, b.task.Day)
	})
	return items
}

func (m model) updatePicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := m.picker
	switch msg.String() {
	case "esc":
		m.picker = nil
	case "enter":
		items := m.pickerItems()
		if p.index < len(items) {
			m.picker = nil
			m.applyPicker(p.purpose, items[p.index].task)
		}
	case "up", "ctrl+p", "ctrl+k":
		p.index = max(0, p.index-1)
	case "down", "ctrl+n", "ctrl+j", "tab":
		p.index = min(p.index+1, max(0, len(m.pickerItems())-1))
	case "backspace":
		if p.query != "" {
			_, size := utf8.DecodeLastRuneInString(p.query)
			p.query = p.query[:len(p.query)-size]
		}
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

// blockLength is the task estimate, or one calendar row without an estimate.
func (m model) blockLength(task domain.Task) time.Duration {
	if task.EstimateMin > 0 && task.EstimateMin <= 24*60 {
		return time.Duration(task.EstimateMin) * time.Minute
	}
	return time.Duration(m.step()) * time.Minute
}

func (m *model) applyPicker(purpose string, task domain.Task) {
	start := clockAt(m.day, m.calendarMin)
	end := start.Add(m.blockLength(task))
	if purpose == "actual" {
		loc := m.day.Location()
		m.form = &editForm{kind: "actual", fields: []editField{
			{T("Task ID"), strconv.FormatInt(task.ID, 10)}, {"Start", formatInstant(start, loc)}, {T("End"), formatInstant(end, loc)},
		}, index: 2}
		m.form.cursor = utf8.RuneCountInString(m.form.fields[2].value)
		return
	}
	id, err := m.db.SaveBlock(domain.TimeBlock{TaskID: task.ID, Start: start, End: end})
	if err != nil {
		m.message = errText(err)
		return
	}
	m.undoBlock(T("plan block"), domain.TimeBlock{}, id)
	if task.Day == "" {
		// A task planned on the calendar leaves the inbox for that day.
		if err := m.moveTask(task, m.day.Format(service.DayLayout)); err != nil {
			m.message = errText(err)
			return
		}
		// One undo removes both the block and the move.
		move, block := m.history[len(m.history)-1], m.history[len(m.history)-2]
		m.history = append(m.history[:len(m.history)-2], undoEntry{label: T("plan block"), run: func() error {
			if err := move.run(); err != nil {
				return err
			}
			return block.run()
		}})
	}
	m.message = fmt.Sprintf(T("Planned %s  %s–%s · J/K move · +/- length"), singleLine(task.Title), start.Format("15:04"), end.Format("15:04"))
	m.refresh()
	m.selectBlock(id)
}

func (m model) pickerView() string {
	p := m.picker
	title := T("PLAN A BLOCK")
	if p.purpose == "actual" {
		title = T("LOG WORKED TIME")
	}
	heading := accent(title) + dim("  "+localDate(m.day, "Mon 02 Jan")+" · "+minuteLabel(m.calendarMin))
	width := max(1, m.width-4)
	prompt := ansi.Truncate(ansi.TruncateLeft(p.query, max(0, ansi.StringWidth(p.query)-width+3), "…")+"▏", width, "…")
	lines := []string{heading, text("› " + prompt), ""}
	items := m.pickerItems()
	if len(items) == 0 {
		return strings.Join(append(lines, dim(T("No open tasks match. Esc closes, n on Home adds one."))), "\n")
	}
	// Render with group headings, scrolled so the selection stays visible.
	var rows []string
	selectedRow := 0
	for i, item := range items {
		if i == 0 || items[i-1].group != item.group {
			if i > 0 {
				rows = append(rows, "")
			}
			rows = append(rows, section(T(pickerGroupNames[item.group])))
		}
		if i == p.index {
			selectedRow = len(rows)
		}
		rows = append(rows, m.mark(fmt.Sprintf("pick:%d", i), m.pickerLine(item, i == p.index)))
	}
	count := max(1, m.bodyHeight()-len(lines))
	first := max(0, min(selectedRow-count+2, len(rows)-count))
	return strings.Join(append(lines, rows[first:min(len(rows), first+count)]...), "\n")
}

func (m model) pickerLine(item pickerItem, selected bool) string {
	task := item.task
	cursor, name := "  ", text(singleLine(task.Title))
	if selected {
		cursor, name = accent("› "), accent(singleLine(task.Title))
	}
	detail := []string{domain.HumanDuration(m.blockLength(task).Milliseconds() / 1000)}
	if task.EstimateMin <= 0 {
		detail[0] += T(" (no estimate)")
	}
	if item.group == groupOther {
		detail = append(detail, task.Day)
	}
	line := cursor + name + dim("  "+strings.Join(detail, " · "))
	if task.QuestName != "" {
		line += "  " + lipgloss.NewStyle().Foreground(m.taskQuestColor(task.QuestID)).Render("● "+singleLine(task.QuestName))
	}
	return line
}
