package tui

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
	"github.com/schmitzillas/quest-tui/internal/storage"
)

var (
	gold   = lipgloss.Color("#F0B85A")
	pale   = lipgloss.Color("#F3F3F5")
	muted  = lipgloss.Color("#888891")
	red    = lipgloss.Color("#E36E79")
	panel  = lipgloss.Color("#17171B")
	border = lipgloss.Color("#35353D")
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
	calendarSlot    int
	calendarOverlap int
}

type tickMsg time.Time

func tick() tea.Cmd { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }) }
func Run(db *storage.DB) error {
	m := model{db: db, svc: service.Service{DB: db}, day: time.Now(), now: time.Now(), width: 100, height: 32, calendarSlot: time.Now().Hour()*2 + time.Now().Minute()/30}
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
		if m.tab == 3 {
			m.refreshFocus()
		}
		return m, tick()
	case tea.PasteMsg:
		if m.palette != nil {
			m.palette.query += singleLine(msg.Content)
			m.palette.index = 0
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
				m.calendarSlot = min(47, m.calendarSlot+1)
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
				m.calendarSlot = max(0, m.calendarSlot-1)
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
			m.reorder(key)
		case "o":
			if m.tab == 2 {
				m.calendarOverlap++
			}
		case "t":
			m.day = time.Now()
			m.calendarSlot = m.day.Hour()*2 + m.day.Minute()/30
			m.calendarOverlap, m.selection = 0, 0
		case "i":
			m.inbox = m.tab != 0 || !m.inbox
			m.tab, m.selection = 0, 0
		case "n":
			if m.tab == 2 {
				m.beginCalendarForm("block", false)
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
			if t, ok := m.selected(); ok {
				m.inputMode = "move"
				m.input = fmt.Sprintf("%d %s", t.ID, m.day.Format(service.DayLayout))
			}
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
				m.beginCalendarForm("actual", false)
				break
			}
			if t, ok := m.selected(); ok {
				m.inputMode = "log"
				m.input = fmt.Sprintf("%d ", t.ID)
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
			if t, ok := m.selected(); ok {
				m.inputMode = "move"
				m.input = fmt.Sprintf("%d %s", t.ID, m.day.AddDate(0, 0, 1).Format("2006-01-02"))
			}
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
		var id int64
		var minutes int
		_, e := fmt.Sscanf(raw, "%d %d", &id, &minutes)
		if e != nil {
			err = e
		} else {
			err = m.db.LogTime(id, minutes)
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
func text(s string) string   { return lipgloss.NewStyle().Foreground(pale).Render(s) }
func dim(s string) string    { return lipgloss.NewStyle().Foreground(muted).Render(s) }
func accent(s string) string { return lipgloss.NewStyle().Foreground(gold).Bold(true).Render(s) }
func section(s string) string {
	return lipgloss.NewStyle().Foreground(muted).Bold(true).Render(strings.ToUpper(s))
}
func box(content string, w int) string {
	return lipgloss.NewStyle().Width(max(1, w)).Padding(1, 2).Border(lipgloss.RoundedBorder()).BorderForeground(border).Background(panel).Render(content)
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
	nav := accent("◉ QUEST") + "  "
	for i, t := range tabs {
		if m.width < 55 {
			t = strconv.Itoa(i + 1)
			if i == m.tab && m.width >= 30 {
				t += " " + tabs[i]
			}
		}
		if i == m.tab {
			nav += accent("["+t+"]") + "  "
		} else {
			nav += dim(t) + "  "
		}
	}
	if m.tab == 3 {
		nav = accent("◉ FOCUS")
	}
	footer := dim("  / search · ? help · n new · e edit · i inbox · p plan · j/k select · q quit")
	if m.tab == 1 {
		footer = dim("  h/l day · [/] week · J/K reorder · n add · m move · r repeat · i inbox")
	}
	if m.tab == 2 {
		footer = dim("  h/l day · [/] week · j/k time · n block · e edit · o overlap · a log · x delete")
	}
	if m.tab == 3 {
		footer = dim("  p pause/resume · s stop · Space complete · Esc home · q quit")
	}
	if m.tab == 4 {
		footer = dim("  j/k select · v details · n new · e edit · Space complete/reopen · z archive/restore")
		if m.questDetails {
			footer = dim("  j/k scroll · v/Esc back · e edit")
		}
	}
	if m.tab == 5 {
		footer = dim("  h/l week · j/k scroll · g set goal · t current week")
	}
	if m.message != "" {
		footer += "\n  " + accent(m.message)
	}
	if m.inputMode != "" {
		footer += "\n" + accent("  "+strings.ToUpper(m.inputMode)+" > ") + text(m.input+"█") + dim("   [Enter save / Esc cancel]")
	}
	switch {
	case m.palette != nil:
		body, footer = m.paletteView(), dim("  ↑/↓ select · Enter open · Esc close")
	case m.helpOpen:
		body, footer = m.helpView(), dim("  j/k scroll · Esc close")
	case m.form != nil:
		body = m.form.view()
	}
	content := m.fitView(nav, body, footer)
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}
func (m model) fitView(nav, body, footer string) string {
	width := max(1, m.width)
	height := max(3, m.height)
	head := []string{nav, dim(strings.Repeat("─", min(width, 140)))}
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
	lines = append(append(head, lines[:min(available, len(lines))]...), tail...)
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}
	return strings.Join(lines, "\n")
}

func (m model) home() string {
	if m.inbox {
		lines := []string{accent("INBOX"), ""}
		tasks := m.visibleTasks()
		first, last := m.visibleRange(len(tasks), max(1, m.height-10))
		for i := first; i < last; i++ {
			lines = append(lines, m.taskLine(tasks[i], i))
		}
		if len(lines) == 2 {
			lines = append(lines, dim("No unscheduled tasks. Press n to add one."))
		}
		return strings.Join(lines, "\n")
	}
	title := accent(m.day.Format("Monday, January 02")) + "\n" +
		dim(fmt.Sprintf("Today %s · Week %s / %s (%d%%)", domain.HumanDuration(m.todaySeconds),
			domain.HumanDuration(m.weekQuestTime), domain.HumanDuration(m.weekGoalSeconds), domain.Percent(m.weekQuestTime, m.weekGoalSeconds)))
	left := section("QUEST WORK") + "\n"
	right := section("TIMELINE") + "\n"
	if m.calendarErr != nil {
		right += dim(m.calendarErr.Error()) + "\n"
	}
	tasks := m.visibleTasks()
	q := []string{}
	other := []string{}
	limit := max(1, m.height-18)
	if m.width < 95 {
		limit = max(1, m.height/2-6)
	}
	first, last := m.visibleRange(len(tasks), limit)
	for i := first; i < last; i++ {
		t := tasks[i]
		line := m.taskLine(t, i)
		if t.QuestID != nil {
			q = append(q, line)
		} else {
			other = append(other, line)
		}
	}
	if first > 0 || last < len(tasks) {
		left += dim(fmt.Sprintf("  Tasks %d–%d of %d", first+1, last, len(tasks))) + "\n"
	}
	if len(q) == 0 {
		q = append(q, dim("  No quest work. Press n to add."))
	}
	if len(other) == 0 {
		other = append(other, dim("  No other tasks."))
	}
	left += strings.Join(q, "\n") + "\n\n" + section("OTHER") + "\n" + strings.Join(other, "\n")
	hours := min(24, max(1, m.height-12))
	if m.width < 95 {
		hours = min(24, max(1, m.height-limit-17))
	}
	startHour := min(7, 24-hours)
	if m.day.Format(service.DayLayout) == m.now.Format(service.DayLayout) {
		startHour = max(0, min(24-hours, m.now.Hour()-hours/2))
	}
	for h := startHour; h < startHour+hours; h++ {
		stamp := fmt.Sprintf("%02d:00", h)
		labels := []string{}
		first, _ := m.itemsInSlot(m.day, h*2)
		second, _ := m.itemsInSlot(m.day, h*2+1)
		for _, item := range first {
			labels = append(labels, calendarItemLabel(item, m.day.Location()))
		}
		for _, item := range second {
			if !slices.Contains(first, item) {
				labels = append(labels, calendarItemLabel(item, m.day.Location()))
			}
		}
		line := fmt.Sprintf(" %s │ %s", dim(stamp), strings.Join(labels, ", "))
		if h == m.now.Hour() && m.day.Format("2006-01-02") == m.now.Format("2006-01-02") {
			line = accent("▸ ") + line
		}
		right += line + "\n"
	}
	if m.width < 95 {
		return title + "\n\n" + left + "\n\n" + right
	}
	w := max(36, m.width*55/100-5)
	return title + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, box(left, w), "  ", box(right, max(24, m.width-w-12)))
}
func calendarItemLabel(item domain.CalendarItem, loc *time.Location) string {
	marker := "◇"
	if item.Actual {
		marker = "◆"
	}
	return marker + " " + item.Start.In(loc).Format("15:04") + " " + singleLine(item.Title)
}

func (m model) visibleRange(count, limit int) (first, last int) {
	first = max(0, min(m.selection-limit+1, count-limit))
	return first, min(count, first+limit)
}

func (m model) taskLine(t domain.Task, index int) string {
	mark := "○"
	if t.Done {
		mark = "✓"
	} else if t.Recurring {
		mark = "↻"
	}
	cursor := "  "
	if index == m.selection {
		cursor = accent("› ")
	}
	name := text(t.Title)
	if t.Done {
		name = dim(t.Title)
	}
	tag := ""
	if t.QuestName != "" {
		tag = "  " + lipgloss.NewStyle().Foreground(red).Render("● "+t.QuestName)
	}
	return cursor + dim(mark+" ") + name + tag + dim(fmt.Sprintf("  #%d", t.ID))
}
