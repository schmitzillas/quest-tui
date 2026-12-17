package tui

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

// Views, in tab order.
const (
	tabHome = iota
	tabPlan
	tabCalendar
	tabFocus
	tabQuests
	tabReview
	tabCount
)

// inputKind is the single-line prompt shown in the status bar.
type inputKind int

const (
	inputNone inputKind = iota
	inputTask
	inputQuest
	inputSearch
	inputGoal
	inputRepeat
	inputLog
)

var inputLabels = map[inputKind]string{
	inputTask: "NEW TASK", inputQuest: "NEW QUEST", inputSearch: "FILTER",
	inputGoal: "WEEKLY GOAL", inputRepeat: "REPEAT", inputLog: "LOG",
}

// binding documents one key. Footer bindings appear in the status bar;
// all bindings appear in help. Each key means the same thing in every view.
type binding struct {
	keys, label string
	footer      bool
}

var globalBindings = []binding{
	{"1–6 Tab", "switch view", false},
	{"/ Ctrl+K", "search tasks, quests, commands", false},
	{":", "command palette", false},
	{"t", "jump to today / now", false},
	{"i", "inbox", false},
	{"f", "focus on selected task", false},
	{"F", "switch focus to selected task", false},
	{"s", "stop focus and save time", false},
	{"u", "undo last change", false},
	{"Z Ctrl+Z", "zen focus", false},
	{"Ctrl+P", "auto-plan day", false},
	{"Ctrl+R", "reschedule overdue tasks", false},
	{"Ctrl+Y", "saved filters", false},
	{"Ctrl+G", "weekly review", false},
	{"N", "new quest", false},
	{"Esc", "back / cancel", false},
	{"?", "help", false},
	{"q", "quit", false},
}

var listBindings = []binding{
	{"n", "new", true},
	{"e/Enter", "edit", true},
	{"Space", "done", true},
	{"m", "move", true},
	{"f", "focus", true},
	{"a", "log time", false},
	{"r", "repeat", false},
	{"#", "choose quest", true},
	{"x", "delete", false},
	{"M Alt+M", "mark for batch actions", false},
	{"B Ctrl+B", "batch actions on marked tasks", false},
	{"J/K", "reorder", false},
	{"j/k", "select", false},
	{"h/l", "day", false},
	{"[/]", "week", false},
	{"u", "undo", true},
}

// batchHint puts the batch key first in the footer while tasks are marked.
func (m model) batchHint(head []binding) []binding {
	if len(m.marked) == 0 {
		return head
	}
	return append([]binding{{"B", fmt.Sprintf(T("%d marked: batch actions"), len(m.marked)), true}}, head...)
}

func (m model) viewBindings() []binding {
	switch m.tab {
	case tabHome:
		return append(m.batchHint([]binding{{"i", "inbox", true}}), listBindings...)
	case tabPlan:
		label := T("inbox column")
		if m.planInbox {
			label = T("back to days")
		}
		return append(m.batchHint([]binding{{"h/l", "day", true}, {"i", label, true}}), listBindings...)
	case tabCalendar:
		view := T("day view")
		if m.calendarDayView {
			view = T("week view")
		}
		return []binding{
			{"n", T("plan block"), true},
			{"J/K", T("move block"), true},
			{"+/-", "length", true},
			{"H/L", T("block ±day"), true},
			{"d", view, true},
			{"z", "zoom", true},
			{"e/Enter", T("edit block"), true},
			{"m", T("move block to day"), false},
			{"#", T("choose quest"), false},
			{"Space", T("task done"), false},
			{"a", T("log work"), true},
			{"x", T("delete block"), true},
			{"o", "next entry in this row", true},
			{"j/k", "time", false},
			{"h/l", "day", false},
			{"[/]", "week", false},
			{"u", "undo", true},
		}
	case tabFocus:
		if !m.hasFocus {
			return []binding{{"j/k", "select", true}, {"f/Enter", T("start focus"), true}}
		}
		return []binding{{"p", "pause/resume", true}, {"Space", T("save and complete"), true}, {"s", T("save and stop"), true}, {"Esc", T("home, timer keeps running"), true}}
	case tabQuests:
		if m.questDetails {
			return []binding{{"j/k", "scroll", true}, {"v/Esc", "back", true}, {"e", "edit", true}}
		}
		return []binding{
			{"v/Enter", "details", true}, {"n", "new", true}, {"e", "edit", true},
			{"Space", "complete/reopen", true}, {"x", "archive/restore", true},
			{"j/k", "select", false}, {"h/l", "week", false}, {"u", "undo", true},
		}
	case tabReview:
		if m.reviewYear {
			return []binding{{"h/l", "day", true}, {"j/k", "week", true}, {"Enter", "open day", true}, {"[/]", "year", true},
				{"y", "week review", true}, {"t", "today", false}}
		}
		return []binding{{"h/l", "week", true}, {"j/k", "scroll", true}, {"y", "year", true}, {"g", T("weekly goal"), true},
			{"t", T("this week"), true}, {"c", "check long entries", true}}
	}
	return nil
}

func (m model) footerKeys() string {
	var keys [][2]string
	if m.form != nil {
		keys = [][2]string{{"Tab", "next field"}, {"Ctrl+U", "clear"}, {"Enter", "save"}, {"Esc", "cancel"}}
		if m.form.kind == "stop" {
			keys = [][2]string{{"Enter", "book until this time"}, {"Ctrl+X", "discard timer"}, {"Esc", "keep running"}}
		}
		return m.keyHints(keys)
	}
	for _, b := range m.viewBindings() {
		if b.footer {
			keys = append(keys, [2]string{b.keys, b.label})
		}
	}
	return m.keyHints(append(keys, [2]string{"?", "help"}))
}

func (m model) helpLines() []string {
	lines := []string{section(T(tabs[m.tab]) + T(" keys"))}
	for _, b := range m.viewBindings() {
		lines = append(lines, "  "+cyan(fmt.Sprintf("%-9s", b.keys))+" "+text(T(b.label)))
	}
	lines = append(lines, "", section(T("Everywhere")))
	for _, b := range globalBindings {
		lines = append(lines, "  "+cyan(fmt.Sprintf("%-9s", b.keys))+" "+text(T(b.label)))
	}
	return lines
}

func (m model) helpView() string {
	lines := m.helpLines()
	count := max(1, m.bodyHeight()-2)
	start := min(m.helpOffset, max(0, len(lines)-count))
	return accent(T("KEYBOARD SHORTCUTS")) + "\n\n" + strings.Join(lines[start:min(start+count, len(lines))], "\n")
}

func (m *model) startInput(kind inputKind, value, hint string) {
	m.inputMode, m.input, m.message = kind, value, hint
}

// handleInput edits the status-bar prompt.
func (m *model) handleInput(key string) {
	switch key {
	case "esc":
		m.inputMode, m.input, m.message = inputNone, "", T("Cancelled")
	case "enter":
		m.submitInput()
	case "backspace":
		if len(m.input) > 0 {
			_, size := utf8.DecodeLastRuneInString(m.input)
			m.input = m.input[:len(m.input)-size]
		}
	case "space":
		m.input += " "
	case "tab":
		if m.inputMode == inputTask {
			m.completeQuestTag()
		}
	default:
		if utf8.RuneCountInString(key) == 1 {
			m.input += key
		}
	}
}

func (m *model) submitInput() {
	raw := strings.TrimSpace(m.input)
	mode := m.inputMode
	m.inputMode, m.input = inputNone, ""
	var err error
	message := T("Saved")
	switch mode {
	case inputTask:
		day := m.day.Format(service.DayLayout)
		if m.inboxMode() {
			day = ""
		}
		var id int64
		raw = m.resolveQuestTags(raw)
		if id, err = m.svc.QuickAdd(raw, day); err == nil {
			m.pushUndo(T("new task"), func() error { _, err := m.db.DeleteTaskRestorable(id); return err })
			message = T("Added · u undo")
		}
	case inputQuest:
		if raw != "" {
			_, err = m.db.AddQuest(raw)
		}
	case inputSearch:
		m.search = raw
	case inputGoal:
		err = m.svc.SetWeeklyGoal(raw)
	case inputRepeat:
		err = m.svc.SetRecurrence(m.editTaskID, raw)
	case inputLog:
		var minutes int64
		minutes, err = service.ParseMinutes(raw)
		if err == nil && minutes <= 0 {
			err = errors.New(T("enter more than zero minutes"))
		}
		if err == nil {
			err = m.db.LogTime(m.editTaskID, int(minutes))
		}
	}
	if err != nil {
		m.message = errText(err)
		m.inputMode, m.input = mode, raw
	} else {
		m.message = message
	}
	m.refresh()
}

// handleKey dispatches a key press: global keys first, then the current view.
func (m model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if tool, ok := map[string]string{"ctrl+p": "plan", "ctrl+r": "roll", "ctrl+z": "zen", "Z": "zen", "ctrl+b": "batch", "B": "batch",
		"ctrl+g": "trends", "alt+m": "mark", "M": "mark", "ctrl+y": "saved"}[key]; ok {
		m.openTool(tool)
		return m, nil
	}
	oldTab, oldDay := m.tab, m.day.Format(service.DayLayout)
	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "1", "2", "3", "4", "5", "6":
		m.tab, m.selection = int(key[0]-'1'), 0
		if m.tab == tabHome {
			m.inbox = false
		}
	case "tab":
		m.tab, m.selection = (m.tab+1)%tabCount, 0
	case "shift+tab":
		m.tab, m.selection = (m.tab+tabCount-1)%tabCount, 0
	case "/", "ctrl+k", ":":
		m.refresh()
		m.palette = &paletteState{commandsOnly: key == ":"}
	case "?":
		m.helpOpen, m.helpOffset = true, 0
	case "u":
		m.undoLast()
	case "N":
		m.tab, m.selection = tabQuests, 0
		m.startInput(inputQuest, "", "")
	case "f":
		m.startFocus()
	case "F":
		if task, ok := m.selected(); ok && m.hasFocus && m.tab != tabFocus {
			err := m.db.SwitchFocus(task.ID, m.active.ID)
			m.message = displayErr(err)
			if err == nil {
				m.tab = tabFocus
			}
			m.refresh()
		}
	case "s":
		m.changeFocus(domain.FocusStop)
	case "t":
		m.day = time.Now()
		m.calendarMin = (m.day.Hour()*60 + m.day.Minute()) / m.step() * m.step()
		m.calendarOverlap, m.selection = 0, 0
	case "i":
		if m.tab == tabPlan {
			m.planInbox, m.selection = !m.planInbox, 0
			break
		}
		m.inbox = m.tab != tabHome || !m.inbox
		m.tab, m.selection = tabHome, 0
	case "esc":
		m.back()
	default:
		switch m.tab {
		case tabHome, tabPlan:
			m.listKey(key)
		case tabCalendar:
			m.calendarKey(key)
		case tabFocus:
			m.focusKey(key)
		case tabQuests:
			m.questKey(key)
		case tabReview:
			m.reviewKey(key)
		}
	}
	if oldTab != m.tab || oldDay != m.day.Format(service.DayLayout) {
		m.calendarOverlap, m.reportOffset = 0, 0
		if oldTab != m.tab {
			m.questDetails = false
		}
		m.refresh()
	}
	return m, nil
}

func (m *model) back() {
	switch {
	case m.tab == tabQuests && m.questDetails:
		m.questDetails, m.reportOffset = false, 0
	case m.tab == tabFocus:
		m.tab, m.selection = tabHome, 0
	case m.tab == tabHome && m.inbox:
		m.inbox, m.selection = false, 0
	case m.tab == tabPlan && m.planInbox:
		m.planInbox, m.selection = false, 0
	}
	m.search, m.message = "", ""
}

func (m *model) startFocus() {
	if m.hasFocus {
		m.tab = tabFocus
		return
	}
	task, ok := m.selected()
	if !ok {
		return
	}
	err := m.db.StartFocus(task.ID)
	m.message = displayErr(err)
	if err == nil {
		m.tab = tabFocus
		m.refresh()
	}
}

func (m *model) moveSelection(delta, count int) {
	m.selection = max(0, min(count-1, m.selection+delta))
}

// listKey handles Home, Inbox and Plan.
func (m *model) listKey(key string) {
	switch key {
	case "j", "down":
		m.moveSelection(1, len(m.visibleTasks()))
	case "k", "up":
		m.moveSelection(-1, len(m.visibleTasks()))
	case "h", "left", "l", "right":
		if m.tab == tabPlan && m.planInbox {
			// The inbox column sits left of the days; l returns to them.
			if key == "l" || key == "right" {
				m.planInbox, m.selection = false, 0
			}
			return
		}
		step := 1
		if key == "h" || key == "left" {
			step = -1
		}
		m.day, m.selection = m.day.AddDate(0, 0, step), 0
	case "[", "]":
		step := 7
		if key == "[" {
			step = -7
		}
		m.day, m.selection = m.day.AddDate(0, 0, step), 0
	case "J", "K":
		m.reorder(key)
	case "n":
		m.startInput(inputTask, "", "")
	case "e", "enter":
		m.beginEdit()
	case "space":
		if t, ok := m.selected(); ok {
			m.toggleDone(t)
		}
	case "m":
		target := m.day.AddDate(0, 0, 1)
		if m.tab == tabPlan && m.planInbox {
			target = m.day
		}
		m.beginMove(target)
	case "a":
		if t, ok := m.selected(); ok {
			m.editTaskID = t.ID
			m.startInput(inputLog, "", fmt.Sprintf(T("Minutes worked on %s, e.g. 45 or 1h30m"), singleLine(t.Title)))
		}
	case "r":
		if t, ok := m.selected(); ok {
			m.editTaskID = t.ID
			m.startInput(inputRepeat, "", T("daily / weekdays / weekly / monthly / off"))
		}
	case "x":
		if t, ok := m.selected(); ok {
			m.confirmDeleteTask(t)
		}
	case "#":
		if t, ok := m.selected(); ok {
			m.openQuestPicker(t, false)
		}
	}
}

func (m *model) calendarKey(key string) {
	switch key {
	case "j", "down":
		m.calendarMin, m.calendarOverlap = min(24*60-m.step(), m.calendarMin+m.step()), 0
	case "k", "up":
		m.calendarMin, m.calendarOverlap = max(0, m.calendarMin-m.step()), 0
	case "h", "left":
		m.day = m.day.AddDate(0, 0, -1)
	case "l", "right":
		m.day = m.day.AddDate(0, 0, 1)
	case "[":
		m.day = m.day.AddDate(0, 0, -7)
	case "]":
		m.day = m.day.AddDate(0, 0, 7)
	case "J":
		m.shiftBlock(m.step(), false)
	case "K":
		m.shiftBlock(-m.step(), false)
	case "L":
		m.shiftBlock(24*60, false)
	case "H":
		m.shiftBlock(-24*60, false)
	case "+", "=":
		m.shiftBlock(m.step(), true)
	case "-":
		m.shiftBlock(-m.step(), true)
	case "o":
		m.calendarOverlap++
	case "z":
		m.cycleZoom()
	case "d":
		m.calendarDayView = !m.calendarDayView
	case "n":
		m.openPicker("block")
	case "a":
		m.openPicker("actual")
	case "e", "enter":
		if !m.editCalendarSelection() {
			m.message = T("No planned block here · n plans one")
		}
	case "m":
		if item, ok := m.selectedCalendarItem(); ok && item.Actual {
			m.message = T("Worked time: e corrects it, J/K and H/L move it")
		} else if block, ok := m.selectedCalendarBlock(); ok {
			m.mover = &moveState{task: domain.Task{ID: block.TaskID, Title: block.Title}, target: block.Start.In(m.day.Location()), block: &block}
		} else {
			m.message = T("No planned block here")
		}
	case "space":
		if t, ok := m.selected(); ok {
			m.toggleDone(t)
		}
	case "x":
		if item, ok := m.selectedCalendarItem(); ok {
			if item.Actual {
				m.confirmDeleteWork(item)
			} else {
				m.confirmDeleteBlock(item)
			}
		}
	case "#":
		if t, ok := m.selected(); ok {
			m.openQuestPicker(t, false)
		}
	}
}

func (m *model) focusKey(key string) {
	if !m.hasFocus {
		switch key {
		case "j", "down":
			m.moveSelection(1, len(m.focusCandidates()))
		case "k", "up":
			m.moveSelection(-1, len(m.focusCandidates()))
		case "enter", "space":
			m.startFocus()
		}
		return
	}
	switch key {
	case "p":
		m.toggleFocusPause()
	case "space":
		m.changeFocus(domain.FocusComplete)
	}
}

func (m *model) questKey(key string) {
	if m.questDetails {
		switch key {
		case "j", "down":
			m.reportOffset = min(m.reportOffset+1, m.reportMaxOffset())
		case "k", "up":
			m.reportOffset = max(0, m.reportOffset-1)
		case "v", "enter":
			m.questDetails, m.reportOffset = false, 0
		case "e":
			m.beginEdit()
		}
		return
	}
	switch key {
	case "j", "down":
		m.moveSelection(1, len(m.quests))
	case "k", "up":
		m.moveSelection(-1, len(m.quests))
	case "h", "left":
		m.day = m.day.AddDate(0, 0, -7)
	case "l", "right":
		m.day = m.day.AddDate(0, 0, 7)
	case "v", "enter":
		if m.selection < len(m.quests) {
			m.questDetails, m.reportOffset = true, 0
		}
	case "n":
		m.startInput(inputQuest, "", "")
	case "e":
		m.beginEdit()
	case "space":
		if m.selection < len(m.quests) {
			q := m.quests[m.selection]
			if q.Status == "completed" {
				m.questStatus(q, "reopen")
			} else {
				m.questStatus(q, "complete")
			}
		}
	case "x":
		if m.selection < len(m.quests) {
			q := m.quests[m.selection]
			if q.ArchivedAt != "" {
				m.questStatus(q, "restore")
			} else {
				m.questStatus(q, "archive")
			}
		}
	}
}

func (m *model) reviewKey(key string) {
	if key == "y" {
		m.reviewYear, m.reportOffset = !m.reviewYear, 0
		m.refresh()
		return
	}
	if m.reviewYear {
		switch key {
		case "h", "left":
			m.day = m.day.AddDate(0, 0, -1)
		case "l", "right":
			m.day = m.day.AddDate(0, 0, 1)
		case "k", "up":
			m.day = m.day.AddDate(0, 0, -7)
		case "j", "down":
			m.day = m.day.AddDate(0, 0, 7)
		case "[":
			m.day = m.day.AddDate(-1, 0, 0)
		case "]":
			m.day = m.day.AddDate(1, 0, 0)
		case "enter":
			m.openDay(m.day)
		}
		return
	}
	switch key {
	case "j", "down":
		m.reportOffset = min(m.reportOffset+1, m.reportMaxOffset())
	case "k", "up":
		m.reportOffset = max(0, m.reportOffset-1)
	case "h", "left":
		m.day = m.day.AddDate(0, 0, -7)
	case "l", "right":
		m.day = m.day.AddDate(0, 0, 7)
	case "c":
		m.jumpToLongEntry(0)
	case "g":
		if m.reviewErr == nil {
			m.startInput(inputGoal, "", T("Enter whole minutes or a duration such as 20h"))
		}
	}
}
