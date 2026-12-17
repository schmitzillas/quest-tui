package tui

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
	"github.com/schmitzillas/quest-tui/internal/storage"
)

var tabs = []string{"HOME", "PLAN", "CALENDAR", "FOCUS", "QUESTS", "REVIEW"}

type model struct {
	panel           *toolPanel
	questOpen       map[int64]questTasks // Quests view: open tasks per quest
	marked          map[int64]bool
	blocked         map[int64][]int64
	db              *storage.DB
	svc             service.Service
	width, height   int
	tab             int
	day             time.Time
	tasks           []domain.Task
	quests          []domain.Quest
	selection       int
	inputMode       inputKind
	longEntries     []domain.WorkEntry // review: booked entries worth checking
	reviewYear      bool               // review shows the year instead of the week
	yearReview      domain.YearReview
	yearErr         error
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
	planInbox       bool // Plan: the inbox column has the selection
	calendarDayView bool
	history         []undoEntry
	confirm         *confirmState
	reviewErr       error
	todaySeconds    int64
	weekQuestTime   int64
	weekGoalSeconds int64
	calendarItems   []domain.CalendarItem
	calendarErr     error
	calendarMin     int // cursor row start, minutes after midnight
	calendarStep    int // minutes per calendar row (zoom)
	picker          *pickerState
	zones           *zones // click areas of the last frame
	mouseOff        bool
	questPicker     *questPickerState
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
	stored, err := db.Setting("language")
	if err != nil {
		return err
	}
	setLanguage(stored)
	storedTheme, err := db.Setting("theme")
	if err != nil {
		return err
	}
	chooseTheme(storedTheme)
	mouse, err := db.Setting("mouse")
	if err != nil {
		return err
	}
	m := model{db: db, svc: service.Service{DB: db}, zones: &zones{}, mouseOff: mouse == "off", day: time.Now(), now: time.Now(), width: 100, height: 32, calendarStep: 30, calendarMin: (time.Now().Hour()*60 + time.Now().Minute()) / 30 * 30}
	if err := m.load(); err != nil {
		return err
	}
	if len(m.tasks) == 0 {
		seen, e := db.Setting("welcome")
		if e != nil {
			return e
		}
		if seen == "" {
			m.openTool("welcome")
		}
	}
	_, err = tea.NewProgram(m).Run()
	return err
}
func (m model) Init() tea.Cmd {
	if themeAuto {
		// The reply tells whether the terminal is light, see adaptToBackground.
		return tea.Batch(tick(), tea.RequestBackgroundColor)
	}
	return tick()
}
func (m *model) refresh() {
	if err := m.load(); err != nil {
		m.message = errText(err)
	}
}

func (m *model) load() error {
	through := m.day
	if m.tab == tabPlan || m.tab == tabCalendar {
		through = domain.WeekStart(m.day).AddDate(0, 0, 6)
	}
	tasks, err := m.svc.Tasks("", through)
	if err != nil {
		return fmt.Errorf("load tasks: %w", err)
	}
	m.blocked, err = m.db.Blocked()
	if err != nil {
		return err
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
	if m.tab == tabHome {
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
	if m.tab == tabQuests {
		m.questProgress, err = m.svc.QuestProgress(m.day)
		if err != nil {
			return fmt.Errorf("load quest progress: %w", err)
		}
		all, err := m.db.Tasks("")
		if err != nil {
			return fmt.Errorf("load quest tasks: %w", err)
		}
		m.questOpen = openByQuest(all)
	}
	m.tasks, m.quests = tasks, quests
	m.active, m.hasFocus = active, hasFocus
	m.loadFocusTitle()
	count := len(m.visibleTasks())
	if m.tab == tabQuests {
		count = len(m.quests)
	}
	m.selection = min(m.selection, max(0, count-1))
	m.loadReview()
	m.loadCalendar()
	return nil
}

func (m *model) loadReview() {
	if m.tab != tabReview {
		return
	}
	if m.reviewYear {
		m.loadYear()
		return
	}
	m.weeklyReview, m.reviewErr = m.svc.Review(m.day)
	m.longEntries = nil
	from := domain.WeekStart(m.day)
	entries, err := m.db.WorkEntries(from, from.AddDate(0, 0, 7))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if time.Duration(entry.Seconds)*time.Second > domain.SuspiciousWork {
			m.longEntries = append(m.longEntries, entry)
		}
	}
}

func (m model) visibleTasks() []domain.Task {
	day := m.day.Format("2006-01-02")
	out := []domain.Task{}
	for _, t := range m.tasks {
		if m.inboxMode() && t.Day != "" {
			continue
		}
		if m.inboxMode() || m.tab == tabQuests || m.tab == tabReview || m.tab == tabFocus || t.Day == day {
			if m.search == "" || strings.Contains(strings.ToLower(t.Title), strings.ToLower(m.search)) {
				out = append(out, t)
			}
		}
	}
	if m.tab == tabHome && !m.inbox {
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
		if m.tab == tabFocus || (m.hasFocus && m.now.Second()%5 == 0) {
			m.refreshFocus()
			if m.panel != nil && m.panel.kind == "zen" && !m.hasFocus {
				m.panel = nil
			}
		}
		m.expireMessage()
		return m, tick()
	case tea.PasteMsg:
		if m.palette != nil {
			m.palette.query += singleLine(msg.Content)
			m.palette.index = 0
		} else if m.questPicker != nil {
			m.questPicker.query += singleLine(msg.Content)
			m.questPicker.index = min(1, len(m.pickableQuests())-1)
		} else if m.picker != nil {
			m.picker.query += singleLine(msg.Content)
			m.picker.index = 0
		} else if m.form != nil {
			m.form.insert(singleLine(msg.Content))
		} else if m.inputMode != inputNone {
			m.input += singleLine(msg.Content)
		}
	case tea.BackgroundColorMsg:
		adaptToBackground(msg.IsDark())
	case tea.MouseClickMsg, tea.MouseWheelMsg:
		if m.panel != nil {
			return m.toolMouse(msg)
		}
		return m.updateMouse(msg)
	case tea.KeyPressMsg:
		key := msg.String()
		if m.panel != nil {
			return m.toolKey(msg)
		}
		switch {
		case m.palette != nil:
			return m.updatePalette(msg)
		case m.questPicker != nil:
			return m.updateQuestPicker(msg)
		case m.picker != nil:
			return m.updatePicker(msg)
		case m.mover != nil:
			return m.updateMover(msg)
		case m.confirm != nil:
			m.answerConfirm(key)
		case m.helpOpen:
			switch key {
			case "esc", "?", "q":
				m.helpOpen = false
			case "j", "down":
				m.helpOffset = min(m.helpOffset+1, max(0, len(m.helpLines())-max(1, m.bodyHeight()-2)))
			case "k", "up":
				m.helpOffset = max(0, m.helpOffset-1)
			}
		case m.form != nil:
			m.updateForm(msg)
		case m.inputMode != inputNone:
			m.handleInput(key)
		default:
			return m.handleKey(msg)
		}
	}
	return m, nil
}

// inboxMode reports whether the task list shows unscheduled tasks.
func (m model) inboxMode() bool {
	return m.tab == tabHome && m.inbox || m.tab == tabPlan && m.planInbox
}

func (m model) selected() (domain.Task, bool) {
	switch m.tab {
	case tabQuests, tabReview:
		return domain.Task{}, false
	case tabCalendar:
		if block, ok := m.selectedCalendarItem(); ok {
			for _, task := range m.tasks {
				if task.ID == block.TaskID {
					return task, true
				}
			}
		}
		return domain.Task{}, false
	case tabFocus:
		if !m.hasFocus {
			candidates := m.focusCandidates()
			if m.selection < len(candidates) {
				return candidates[m.selection], true
			}
			return domain.Task{}, false
		}
		for _, task := range m.tasks {
			if task.ID == m.active.TaskID {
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
		return T("Saved")
	}
	return errText(err)
}
func (m model) View() tea.View {
	var body string
	switch m.tab {
	case tabHome:
		body = m.home()
	case tabPlan:
		body = m.plan()
	case tabCalendar:
		body = m.calendar()
	case tabFocus:
		body = m.focus()
	case tabQuests:
		body = m.questView()
	case tabReview:
		body = m.review()
		if m.reviewYear {
			body = m.yearView()
		}
	}
	nav := m.navBar()
	footer := m.footerKeys()
	if m.message != "" {
		footer = "  " + accent(m.message) + "\n" + footer
	}
	if m.confirm != nil {
		footer = "  " + warn("? ") + text(m.confirm.prompt) + "  " + m.mark("confirm:y", activeTab("y "+T("yes"))) + "  " +
			m.mark("confirm:n", dim(" "+T("no")+" ")) + dim(T(" · any other key cancels")) + "\n" + footer
	}
	if m.inputMode != inputNone {
		footer = accent("  "+T(inputLabels[m.inputMode])+" › ") + text(m.input+"█") + dim(T("   Enter save · Esc cancel")) + "\n" + footer
	}
	if line := m.suggestionLine(); line != "" {
		footer = line + "\n" + footer
	}
	switch {
	case m.questPicker != nil:
		body, footer = m.questPickerView(), m.keyHints([][2]string{{"a–z", "filter"}, {"↑/↓", "select"}, {"Enter", "choose"}, {"Esc", "cancel"}})
	case m.picker != nil:
		body, footer = m.pickerView(), m.keyHints([][2]string{{"a–z", "filter"}, {"↑/↓", "select"}, {"Enter", "choose"}, {"Esc", "cancel"}})
	case m.mover != nil:
		footer = m.moverPrompt() + "\n" + m.keyHints([][2]string{{"h/l", "day"}, {"[/]", "week"}, {"t", "today"}, {"T", "tomorrow"}, {"w", T("next week")}, {"i", "inbox"}, {"Enter", "move"}, {"Esc", "cancel"}})
	case m.palette != nil:
		body, footer = m.paletteView(), m.keyHints([][2]string{{"↑/↓", "select"}, {"Enter", "open"}, {"Esc", "close"}})
	case m.helpOpen:
		body, footer = m.helpView(), m.keyHints([][2]string{{"j/k", "scroll"}, {"Esc", "close"}})
	case m.form != nil:
		body = m.form.view(m)
	}
	if m.panel != nil {
		nav, body, footer = m.toolView()
	}
	content := m.zones.scan(m.fitView(nav, body, footer))
	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = "Mission"
	if !m.mouseOff {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}
func (m model) navBar() string {
	badge := m.mark("badge", m.focusBadge())
	nav := m.tabBar(false)
	if ansi.StringWidth(nav) > m.width || badge != "" && ansi.StringWidth(nav)+ansi.StringWidth(badge)+2 > m.width {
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
	nav := cyan("◉ MISSION") + "  "
	for i := range tabs {
		t := T(tabs[i])
		label := strconv.Itoa(i+1) + " " + t
		if m.width < 70 || compact && i != m.tab {
			label = strconv.Itoa(i + 1)
			if i == m.tab && m.width >= 30 {
				label += " " + t
			}
		}
		if i == m.tab {
			nav += m.mark(fmt.Sprintf("tab:%d", i), activeTab(label)) + " "
		} else {
			nav += m.mark(fmt.Sprintf("tab:%d", i), dim(" "+label+" ")) + " "
		}
	}
	return nav
}

// focusBadge shows the running timer in every view.
func (m model) focusBadge() string {
	if !m.hasFocus || m.tab == tabFocus {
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

// keyHints fits as many hints as the width allows and points to help for the rest.
func (m model) keyHints(keys [][2]string) string {
	more := m.mark("key:?", " "+cyan("?")+" "+dim(T("more")))
	out := " "
	for i, k := range keys {
		hint := " " + cyan(k[0]) + " " + dim(T(k[1])) + " "
		if key := hintKey(k[0]); key != "" {
			hint = m.mark("key:"+key, hint)
		}
		// Keep room for the "? more" pointer unless this is the last hint.
		reserve := ""
		if i < len(keys)-1 {
			reserve = more
		}
		if ansi.StringWidth(out+hint+reserve) > m.width {
			return out + more
		}
		out += hint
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
	if nav == "" {
		head = nil // Zen mode: nothing but the timer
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
