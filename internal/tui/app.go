package tui

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
	"github.com/schmitzillas/quest-tui/internal/storage"
)

var tabs = []string{"HOME", "PLAN", "CALENDAR", "FOCUS", "QUESTS", "REVIEW"}

type model struct {
	db              *storage.DB
	svc             service.Service
	width, height   int
	tab             int
	day             time.Time
	tasks           []domain.Task
	quests          []domain.Quest
	selection       int
	inputMode       string
	editTaskID      int64
	input           string
	inbox           bool
	palette         *paletteState
	helpOpen        bool
	helpOffset      int
	form            *editForm
	message         string
	search          string
	active          domain.FocusSession
	hasFocus        bool
	now             time.Time
	weeklyReview    domain.Review
	questProgress   []domain.QuestProgress
	reportOffset    int
	questDetails    bool
	questAction     string
	reviewErr       error
	todaySeconds    int64
	weekQuestTime   int64
	weekGoalSeconds int64
	calendarItems   []domain.CalendarItem
	calendarErr     error
	calendarMin     int // cursor row start, minutes after midnight
	calendarStep    int // minutes per calendar row (zoom)
	picker          *pickerState
	mover           *moveState
	calendarOverlap int
	focusTitle      string
	shownMessage    string
	messageSince    time.Time
}

// messageTTL is how long a status message stays visible without user input pending.
const messageTTL = 4 * time.Second

type tickMsg time.Time

func tick() tea.Cmd { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }) }
func Run(db *storage.DB) error {
	m := model{db: db, svc: service.Service{DB: db}, day: time.Now(), now: time.Now(), width: 100, height: 32, calendarStep: 30, calendarMin: (time.Now().Hour()*60 + time.Now().Minute()) / 30 * 30}
	if err := m.load(); err != nil {
		return err
	}
	_, err := tea.NewProgram(m).Run()
	return err
}
func (m model) Init() tea.Cmd { return tick() }
func (m *model) refresh() {
	if err := m.load(); err != nil {
		m.message = err.Error()
	}
}

func (m *model) load() error {
	through := m.day
	if m.tab == 1 || m.tab == 2 {
		through = domain.WeekStart(m.day).AddDate(0, 0, 6)
	}
	tasks, err := m.svc.Tasks("", through)
	if err != nil {
		return fmt.Errorf("load tasks: %w", err)
	}
	quests, err := m.db.Quests()
	if err != nil {
		return fmt.Errorf("load quests: %w", err)
	}
	active, err := m.db.ActiveFocus()
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("load focus session: %w", err)
	}
	hasFocus := err == nil
	if m.tab == 0 {
		m.todaySeconds, m.weekQuestTime, err = m.svc.CurrentWork(time.Now())
		if err != nil {
			return fmt.Errorf("load current totals: %w", err)
		}
		goal, err := m.db.WeeklyGoal()
		if err != nil {
			return err
		}
		m.weekGoalSeconds = goal * 60
	}
	if m.tab == 4 {
		m.questProgress, err = m.svc.QuestProgress(m.day)
		if err != nil {
			return fmt.Errorf("load quest progress: %w", err)
		}
	}
	m.tasks, m.quests = tasks, quests
	m.active, m.hasFocus = active, hasFocus
	m.loadFocusTitle()
	count := len(m.visibleTasks())
	if m.tab == 4 {
		count = len(m.quests)
	}
	m.selection = min(m.selection, max(0, count-1))
	m.loadReview()
	m.loadCalendar()
	return nil
}

func (m *model) loadReview() {
	if m.tab != 5 {
		return
	}
	m.weeklyReview, m.reviewErr = m.svc.Review(m.day)
}

func (m model) visibleTasks() []domain.Task {
	day := m.day.Format("2006-01-02")
	out := []domain.Task{}
	for _, t := range m.tasks {
		if m.tab == 0 && m.inbox && t.Day != "" {
			continue
		}
		if m.tab == 0 && m.inbox || m.tab == 4 || m.tab == 5 || m.tab == 3 || t.Day == day {
			if m.search == "" || strings.Contains(strings.ToLower(t.Title), strings.ToLower(m.search)) {
				out = append(out, t)
			}
		}
	}
	if m.tab == 0 && !m.inbox {
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].QuestID != nil && out[j].QuestID == nil
		})
	}
	return out
}
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tickMsg:
		m.now = time.Time(msg)
		if m.tab == 3 || (m.hasFocus && m.now.Second()%5 == 0) {
			m.refreshFocus()
		}
		m.expireMessage()
		return m, tick()
	case tea.PasteMsg:
		if m.palette != nil {
			m.palette.query += singleLine(msg.Content)
			m.palette.index = 0
		} else if m.picker != nil {
			m.picker.query += singleLine(msg.Content)
			m.picker.index = 0
		} else if m.form != nil {
			m.form.insert(singleLine(msg.Content))
		} else if m.inputMode != "" {
			m.input += singleLine(msg.Content)
		}
	case tea.KeyPressMsg:
		key := msg.String()
		if m.palette != nil {
			return m.updatePalette(msg)
		}
		if m.picker != nil {
			return m.updatePicker(msg)
		}
		if m.mover != nil {
			return m.updateMover(msg)
		}
		if m.helpOpen {
			switch key {
			case "esc", "?":
				m.helpOpen = false
			case "j", "down":
				m.helpOffset = min(m.helpOffset+1, max(0, len(shortcutLines)-max(1, m.height-10)))
			case "k", "up":
				m.helpOffset = max(0, m.helpOffset-1)
			}
			return m, nil
		}
		oldTab, oldDay := m.tab, m.day.Format(service.DayLayout)
		if m.form != nil {
			m.updateForm(msg)
			return m, nil
		}
		if m.inputMode != "" {
			switch key {
			case "esc":
				m.inputMode = ""
				m.input = ""
				m.message = "Cancelled"
			case "enter":
				m.submitInput()
			case "backspace":
				if len(m.input) > 0 {
					_, size := utf8.DecodeLastRuneInString(m.input)
					m.input = m.input[:len(m.input)-size]
				}
			case "space":
				m.input += " "
			default:
				if utf8.RuneCountInString(key) == 1 && len(key) > 0 {
					m.input += key
				}
			}
			return m, nil
		}
		switch key {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "1", "2", "3", "4", "5", "6":
			m.tab = int(key[0] - '1')
			if m.tab == 0 {
				m.inbox = false
			}
			m.selection = 0
		case "tab":
			m.tab = (m.tab + 1) % 6
			m.selection = 0
		case "shift+tab":
			m.tab = (m.tab + 5) % 6
			m.selection = 0
		case "j", "down":
			if m.tab == 5 || (m.tab == 4 && m.questDetails) {
				m.reportOffset = min(m.reportOffset+1, m.reportMaxOffset())
				break
			}
			if m.tab == 2 {
				m.calendarMin = min(24*60-m.step(), m.calendarMin+m.step())
				m.calendarOverlap = 0
				break
			}
			count := len(m.visibleTasks())
			if m.tab == 4 {
				count = len(m.quests)
			}
			if m.selection < count-1 {
				m.selection++
			}
		case "k", "up":
			if m.tab == 5 || (m.tab == 4 && m.questDetails) {
				m.reportOffset = max(0, m.reportOffset-1)
				break
			}
			if m.tab == 2 {
				m.calendarMin = max(0, m.calendarMin-m.step())
				m.calendarOverlap = 0
				break
			}
			if m.selection > 0 {
				m.selection--
			}
		case "h", "left":
			m.day = m.day.AddDate(0, 0, m.dayStep(-1))
			m.selection = 0
		case "l", "right":
			m.day = m.day.AddDate(0, 0, m.dayStep(1))
			m.selection = 0
		case "[", "]":
			delta := 7
			if key == "[" {
				delta = -7
			}
			m.day = m.day.AddDate(0, 0, delta)
			m.selection = 0
		case "J", "K":
			if m.tab == 2 {
				delta := m.step()
				if key == "K" {
					delta = -delta
				}
				m.shiftBlock(delta, false)
				break
			}
			m.reorder(key)
		case "H", "L":
			if m.tab == 2 {
				delta := 24 * 60
				if key == "H" {
					delta = -delta
				}
				m.shiftBlock(delta, false)
			}
		case "+", "=", "-":
			if m.tab == 2 {
				delta := m.step()
				if key == "-" {
					delta = -delta
				}
				m.shiftBlock(delta, true)
			}
		case "o":
			if m.tab == 2 {
				m.calendarOverlap++
			}
		case "t":
			m.day = time.Now()
			m.calendarMin = (m.day.Hour()*60 + m.day.Minute()) / m.step() * m.step()
			m.calendarOverlap, m.selection = 0, 0
		case "i":
			m.inbox = m.tab != 0 || !m.inbox
			m.tab, m.selection = 0, 0
		case "n":
			if m.tab == 2 {
				m.openPicker("block")
				break
			}
			m.inputMode = "task"
			if m.tab == 4 {
				m.inputMode = "quest"
			}
			m.input = ""
		case "e", "enter":
			if m.tab == 2 {
				m.beginCalendarForm("block", true)
			} else {
				m.beginEdit()
			}
		case "p":
			if m.tab == 3 {
				m.toggleFocusPause()
				break
			}
			if m.tab == 2 {
				break
			}
			m.beginMove(m.day)
		case "N":
			m.inputMode = "quest"
			m.input = ""
			m.tab = 4
			m.selection = 0
		case "/", "ctrl+k", ":":
			m.refresh()
			m.palette = &paletteState{commandsOnly: key == ":"}
		case "esc":
			if m.tab == 4 {
				m.questDetails = false
				m.reportOffset = 0
			}
			if m.tab == 3 {
				m.tab, m.selection = 0, 0
			}
			if m.tab == 0 && m.inbox {
				m.inbox, m.selection = false, 0
			}
			m.search = ""
			m.message = ""
		case "space":
			if m.tab == 3 {
				m.changeFocus(domain.FocusComplete)
				break
			}
			if m.tab == 4 && m.selection < len(m.quests) {
				action := "complete"
				if m.quests[m.selection].Status == "completed" {
					action = "reopen"
				}
				m.confirmQuest(action)
			} else if t, ok := m.selected(); ok {
				m.message = displayErr(m.db.SetDone(t.ID, !t.Done))
				m.refresh()
			}
		case "v":
			if m.tab == 4 && m.selection < len(m.quests) {
				m.questDetails = !m.questDetails
				m.reportOffset = 0
			}
		case "z":
			if m.tab == 2 {
				m.cycleZoom()
			}
			if m.tab == 4 && m.selection < len(m.quests) {
				action := "archive"
				if m.quests[m.selection].ArchivedAt != "" {
					action = "restore"
				}
				m.confirmQuest(action)
			}
		case "g":
			if m.tab == 5 && m.reviewErr == nil {
				m.inputMode, m.input = "weekly goal", ""
				m.message = "Enter whole minutes or a duration such as 20h"
			}
		case "f":
			if m.hasFocus {
				m.tab = 3
			} else if task, ok := m.selected(); ok {
				err := m.db.StartFocus(task.ID)
				m.message = displayErr(err)
				if err == nil {
					m.tab = 3
					m.refresh()
				}
			}
		case "F":
			if task, ok := m.selected(); ok && m.hasFocus && m.tab != 3 {
				err := m.db.SwitchFocus(task.ID, m.active.ID)
				m.message = displayErr(err)
				if err == nil {
					m.tab = 3
				}
				m.refresh()
			}
		case "s":
			m.changeFocus(domain.FocusStop)
		case "a":
			if m.tab == 2 {
				m.openPicker("actual")
				break
			}
			if t, ok := m.selected(); ok {
				m.inputMode, m.input, m.editTaskID = "log", "", t.ID
				m.message = fmt.Sprintf("Minutes worked on %s, e.g. 45 or 1h30m", singleLine(t.Title))
			}
		case "m":
			if m.tab == 2 {
				m.beginCalendarForm("block", true)
				if m.form != nil {
					m.form.index = 1
					m.form.cursor = len(m.form.fields[1].value)
				}
				break
			}
			m.beginMove(m.day.AddDate(0, 0, 1))
		case "r":
			if t, ok := m.selected(); ok && (m.tab == 0 || m.tab == 1) {
				m.inputMode = "repeat"
				m.input = ""
				m.message = "daily / weekdays / weekly / monthly / off"
				m.editTaskID = t.ID
			}
		case "x":
			if m.tab == 2 {
				if block, ok := m.selectedCalendarBlock(); ok && block.ID != 0 {
					m.inputMode, m.input = "delete block", ""
					m.message = fmt.Sprintf("Type %d to delete this planned block", block.ID)
					m.editTaskID = block.ID
				}
				break
			}
			if t, ok := m.selected(); ok {
				m.inputMode = "delete"
				m.input = ""
				m.message = fmt.Sprintf("Type %d to delete this task", t.ID)
			}
		case "?":
			m.helpOpen, m.helpOffset = true, 0
		}
		if oldTab != m.tab || oldDay != m.day.Format(service.DayLayout) {
			m.calendarOverlap = 0
			m.reportOffset = 0
			if oldTab != m.tab {
				m.questDetails = false
			}
			m.refresh()
		}
	}
	return m, nil
}
func (m *model) submitInput() {
	raw := strings.TrimSpace(m.input)
	mode := m.inputMode
	m.inputMode = ""
	m.input = ""
	var err error
	switch mode {
	case "task":
		day := m.day.Format(service.DayLayout)
		if m.tab == 0 && m.inbox {
			day = ""
		}
		_, err = m.svc.QuickAdd(raw, day)
	case "quest":
		if raw != "" {
			_, err = m.db.AddQuest(raw)
		}
	case "search":
		m.search = raw
	case "weekly goal":
		err = m.svc.SetWeeklyGoal(raw)
	case "quest status":
		err = m.updateQuestStatus(raw)
	case "repeat":
		err = m.svc.SetRecurrence(m.editTaskID, raw)
	case "delete block":
		var id int64
		id, err = strconv.ParseInt(raw, 10, 64)
		if err == nil {
			if id != m.editTaskID {
				err = fmt.Errorf("confirmation does not match the selected block")
			} else {
				err = m.db.DeleteBlock(id)
			}
		}
	case "log":
		var minutes int64
		minutes, err = service.ParseMinutes(raw)
		if err == nil && minutes <= 0 {
			err = fmt.Errorf("enter more than zero minutes")
		}
		if err == nil {
			err = m.db.LogTime(m.editTaskID, int(minutes))
		}
	case "move":
		var id int64
		var day string
		_, e := fmt.Sscanf(raw, "%d %s", &id, &day)
		if e != nil {
			err = e
		} else {
			err = m.svc.MoveTask(id, day)
		}
	case "delete":
		var id int64
		_, e := fmt.Sscanf(raw, "%d", &id)
		if e != nil {
			err = e
		} else if task, ok := m.selected(); ok && task.ID == id {
			err = m.db.DeleteTask(id)
		} else {
			err = fmt.Errorf("confirmation does not match the selected task")
		}
	}
	if err != nil {
		m.message = err.Error()
		m.inputMode, m.input = mode, raw
	} else {
		m.message = "Saved"
	}
	m.refresh()
}
func (m model) selected() (domain.Task, bool) {
	switch m.tab {
	case 4, 5:
		return domain.Task{}, false
	case 2:
		if block, ok := m.selectedCalendarBlock(); ok {
			for _, task := range m.tasks {
				if task.ID == block.TaskID {
					return task, true
				}
			}
		}
		return domain.Task{}, false
	case 3:
		for _, task := range m.tasks {
			if m.hasFocus && task.ID == m.active.TaskID {
				return task, true
			}
		}
		return domain.Task{}, false
	}
	v := m.visibleTasks()
	if m.selection >= 0 && m.selection < len(v) {
		return v[m.selection], true
	}
	return domain.Task{}, false
}
func displayErr(err error) string {
	if err == nil {
		return "Saved"
	}
	return err.Error()
}
func (m model) View() tea.View {
	var body string
	switch m.tab {
	case 0:
		body = m.home()
	case 1:
		body = m.plan()
	case 2:
		body = m.calendar()
	case 3:
		body = m.focus()
	case 4:
		body = m.questView()
	case 5:
		body = m.review()
	}
	nav := m.navBar()
	footer := m.footerKeys()
	if m.message != "" {
		footer = "  " + accent(m.message) + "\n" + footer
	}
	if m.inputMode != "" {
		footer = accent("  "+strings.ToUpper(m.inputMode)+" › ") + text(m.input+"█") + dim("   Enter save · Esc cancel") + "\n" + footer
	}
	switch {
	case m.picker != nil:
		body, footer = m.pickerView(), m.keyHints([][2]string{{"type", "filter"}, {"↑/↓", "select"}, {"Enter", "choose"}, {"Esc", "cancel"}})
	case m.mover != nil:
		footer = m.moverPrompt() + "\n" + m.keyHints([][2]string{{"h/l", "day"}, {"[/]", "week"}, {"t", "today"}, {"T", "tomorrow"}, {"w", "next week"}, {"i", "inbox"}, {"Enter", "move"}, {"Esc", "cancel"}})
	case m.palette != nil:
		body, footer = m.paletteView(), m.keyHints([][2]string{{"↑/↓", "select"}, {"Enter", "open"}, {"Esc", "close"}})
	case m.helpOpen:
		body, footer = m.helpView(), m.keyHints([][2]string{{"j/k", "scroll"}, {"Esc", "close"}})
	case m.form != nil:
		body = m.form.view()
	}
	content := m.fitView(nav, body, footer)
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}
func (m model) navBar() string {
	badge := m.focusBadge()
	nav := m.tabBar(false)
	if badge != "" && ansi.StringWidth(nav)+ansi.StringWidth(badge)+2 > m.width {
		nav = m.tabBar(true)
	}
	if badge == "" {
		return nav
	}
	gap := m.width - ansi.StringWidth(nav) - ansi.StringWidth(badge)
	if gap < 2 {
		// Narrow terminals: the timer matters more than tab names.
		return ansi.Truncate(nav, max(0, m.width-ansi.StringWidth(badge)-2), "…") + "  " + badge
	}
	return nav + strings.Repeat(" ", gap) + badge
}

// tabBar lists the views; compact mode shows only numbers for inactive tabs.
func (m model) tabBar(compact bool) string {
	nav := cyan("◉ QUEST") + "  "
	for i, t := range tabs {
		label := strconv.Itoa(i+1) + " " + t
		if m.width < 70 || compact && i != m.tab {
			label = strconv.Itoa(i + 1)
			if i == m.tab && m.width >= 30 {
				label += " " + tabs[i]
			}
		}
		if i == m.tab {
			nav += activeTab(label) + " "
		} else {
			nav += dim(" "+label+" ") + " "
		}
	}
	return nav
}

// focusBadge shows the running timer in every view.
func (m model) focusBadge() string {
	if !m.hasFocus || m.tab == 3 {
		return ""
	}
	elapsed := m.active.Elapsed(m.now)
	clock := fmt.Sprintf("%02d:%02d:%02d", int64(elapsed/time.Hour), int64(elapsed/time.Minute)%60, int64(elapsed/time.Second)%60)
	title := ansi.Truncate(singleLine(m.focusTitle), max(8, min(28, m.width/5)), "…")
	if m.active.Paused() {
		return dim("Ⅱ "+clock) + " " + dim(title)
	}
	blink := "●"
	if m.now.Second()%2 == 1 {
		blink = "○"
	}
	return accent(blink+" "+clock) + " " + text(title)
}

func (m model) footerKeys() string {
	var keys [][2]string
	switch m.tab {
	case 0:
		keys = [][2]string{{"n", "new"}, {"e", "edit"}, {"Space", "done"}, {"f", "focus"}, {"m", "move"}, {"i", "inbox"}, {"/", "search"}, {"?", "help"}, {"q", "quit"}}
	case 1:
		keys = [][2]string{{"h/l", "day"}, {"[/]", "week"}, {"n", "add"}, {"J/K", "reorder"}, {"m", "move"}, {"r", "repeat"}, {"i", "inbox"}, {"?", "help"}}
	case 2:
		keys = [][2]string{{"n", "plan"}, {"J/K", "move"}, {"+/-", "length"}, {"H/L", "day"}, {"z", "zoom"}, {"e", "edit"}, {"a", "log"}, {"x", "delete"}, {"o", "next overlap"}, {"t", "now"}, {"?", "help"}}
	case 3:
		keys = [][2]string{{"p", "pause/resume"}, {"s", "stop"}, {"Space", "complete"}, {"Esc", "home"}, {"q", "quit"}}
	case 4:
		keys = [][2]string{{"j/k", "select"}, {"v", "details"}, {"n", "new"}, {"e", "edit"}, {"Space", "complete"}, {"z", "archive"}, {"?", "help"}}
		if m.questDetails {
			keys = [][2]string{{"j/k", "scroll"}, {"v/Esc", "back"}, {"e", "edit"}}
		}
	case 5:
		keys = [][2]string{{"h/l", "week"}, {"j/k", "scroll"}, {"g", "goal"}, {"t", "this week"}, {"?", "help"}}
	}
	if m.form != nil {
		keys = [][2]string{{"Tab", "next field"}, {"Ctrl+U", "clear"}, {"Enter", "save"}, {"Esc", "cancel"}}
	}
	return m.keyHints(keys)
}

// keyHints fits as many hints as the width allows and points to help for the rest.
func (m model) keyHints(keys [][2]string) string {
	out := " "
	for i, k := range keys {
		hint := " " + cyan(k[0]) + " " + dim(k[1])
		rest := ""
		if i < len(keys)-1 {
			rest = "  " + cyan("?") + " " + dim("more")
		}
		if ansi.StringWidth(out+hint+rest) > m.width {
			return out + "  " + cyan("?") + " " + dim("more")
		}
		out += hint + " "
	}
	return out
}

func (m model) fitView(nav, body, footer string) string {
	width := max(1, m.width)
	height := max(3, m.height)
	head := []string{nav, rule(width)}
	if height >= 12 {
		head = append(head, "")
	}
	tail := strings.Split(footer, "\n")
	if len(tail) >= height-len(head) {
		tail = tail[len(tail)-min(len(tail), height-len(head)):]
	}
	lines := strings.Split(body, "\n")
	available := height - len(head) - len(tail)
	if m.form != nil && len(lines) > available && available > 2 {
		// Keep the active field visible even on short terminals.
		index := m.form.index + 2
		start := max(0, min(index-available+2, len(lines)-available))
		lines = lines[start:]
	}
	lines = lines[:min(available, len(lines))]
	// Pin the status bar to the bottom edge.
	for len(lines) < available {
		lines = append(lines, "")
	}
	lines = append(append(head, lines...), tail...)
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}
	return strings.Join(lines, "\n")
}

func (m model) visibleRange(count, limit int) (first, last int) {
	first = max(0, min(m.selection-limit+1, count-limit))
	return first, min(count, first+limit)
}
