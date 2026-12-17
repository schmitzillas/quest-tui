package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

// toolPanel is a full-screen overlay for the planning tools. All panels share
// one frame: the tab bar stays, the title is a heading, the content sits in a
// box and the footer lists the keys like every other view.
type toolPanel struct {
	kind, title, rev string
	detail           string // shown after the title as it is, not in capitals
	lines            []string
	offset           int // first visible line; the selected line for results
	tasks            []domain.Task
	keys             [][2]string
	pick             bool // lines are a selectable list of tasks
}

func (m model) capacityLabel() string {
	minutes := 0
	for _, t := range m.tasks {
		// Capacity covers 09:00–17:00, so tasks fixed outside it do not count.
		outside := t.StartAt != "" && (t.StartAt < "09:00" || t.StartAt >= "17:00")
		if t.Day == m.day.Format(service.DayLayout) && !t.Done && !outside {
			n := t.EstimateMin
			if n == 0 {
				n = 30
			}
			minutes += n
		}
	}
	start := time.Date(m.day.Year(), m.day.Month(), m.day.Day(), 9, 0, 0, 0, m.day.Location())
	var reserved [480]bool
	capacity := 480
	for _, b := range m.calendarItems {
		if b.TaskID != 0 || !b.End.After(start) || !b.Start.Before(start.Add(8*time.Hour)) {
			continue
		}
		for i := max(0, int(b.Start.Sub(start)/time.Minute)); i < min(480, int((b.End.Sub(start)-1)/time.Minute)+1); i++ {
			if !reserved[i] {
				reserved[i] = true
				capacity--
			}
		}
	}
	planned, free := domain.HumanDuration(int64(minutes)*60), domain.HumanDuration(int64(capacity)*60)
	if minutes > capacity {
		return dim("  ·  ") + warn(fmt.Sprintf(T("planned %s of %s free"), planned, free)+" !")
	}
	return dim("  ·  " + fmt.Sprintf(T("planned %s of %s free"), planned, free))
}

// dayLabel is a task's day as the rest of the UI writes it.
func dayLabel(day string, loc *time.Location) string {
	if day == "" {
		return "Inbox"
	}
	t, err := time.ParseInLocation(service.DayLayout, day, loc)
	if err != nil {
		return day
	}
	return localDate(t, "Mon 02 Jan")
}

func (m *model) openTool(kind string) {
	p := &toolPanel{kind: kind, keys: [][2]string{{"↑/↓", "scroll"}, {"Esc", "close"}}}
	var err error
	switch kind {
	case "welcome":
		p.title = T("Welcome")
		p.lines = []string{
			accent(T("Plan your first day")), "",
			text(T("Enter to edit a sample task")), "",
			cyan(fmt.Sprintf("%-8s", "n")) + text(T("New task")),
			cyan(fmt.Sprintf("%-8s", "f")) + text(T("Start or open focus")),
			cyan(fmt.Sprintf("%-8s", "Ctrl+P")) + text(T("Auto-plan day")),
			cyan(fmt.Sprintf("%-8s", "Ctrl+K")) + text(T("Commands")),
			cyan(fmt.Sprintf("%-8s", "?")) + text(T("Keyboard shortcuts")),
		}
		p.keys = [][2]string{{"Enter", "sample task"}, {"Esc", "skip"}}
	case "zen":
		if !m.hasFocus {
			m.startFocus()
		}
		if !m.hasFocus {
			return
		}
		p.keys = [][2]string{{"Space", "pause/resume"}, {"Esc", T("back, timer keeps running")}}
	case "trends":
		// The weekly review already compares weeks, quests and estimates.
		m.tab, m.reviewYear, m.selection = tabReview, false, 0
		m.refresh()
		return
	case "mark":
		if t, ok := m.selected(); ok && (m.tab == tabHome || m.tab == tabPlan) {
			if m.marked == nil {
				m.marked = map[int64]bool{}
			}
			if m.marked[t.ID] {
				delete(m.marked, t.ID)
			} else {
				m.marked[t.ID] = true
			}
			m.message = fmt.Sprintf(T("%d marked · B batch actions"), len(m.marked))
			if len(m.marked) == 0 {
				m.message = T("No tasks marked")
			}
		}
		return
	case "batch":
		p.rev, err = m.db.Revision()
		latest, e := m.db.Tasks("")
		if e != nil {
			m.message = errText(e)
			return
		}
		for _, t := range latest {
			if m.marked[t.ID] {
				p.tasks = append(p.tasks, t)
				p.lines = append(p.lines, m.panelTaskLine(t))
			}
		}
		if len(p.tasks) == 0 {
			m.message = T("Mark tasks first") + " · M"
			return
		}
		p.title, p.detail = T("Batch actions"), fmt.Sprintf(T("%d tasks"), len(p.tasks))
		p.keys = [][2]string{{"m", "move"}, {"#", "choose quest"}, {"x", "delete"}, {"c", T("clear marks")}, {"Esc", "close"}}
	case "saved":
		p.title = T("Saved filters")
		p.lines = []string{
			cyan("1") + "  " + text(T("This week")),
			cyan("2") + "  " + text(T("15 minutes or less")),
			cyan("3") + "  " + text(T("High priority")),
			cyan("4") + "  " + text(T("Blocked")),
			"", section(T("Saved searches")),
		}
		for i := 1; i <= 4; i++ {
			v, e := m.db.Setting(fmt.Sprintf("filter%d", i))
			if e != nil {
				err = e
				break
			}
			label := dim("—")
			if v != "" {
				label = text(singleLine(v))
			}
			p.lines = append(p.lines, cyan(strconv.Itoa(5+i))+"  "+label)
		}
		p.keys = [][2]string{{"1–4", "filter"}, {"6–9", "search"}, {"Esc", "close"}}
		if m.search != "" {
			p.lines = append(p.lines, "", cyan("s")+"  "+text(fmt.Sprintf(T("Save the current search „%s“"), singleLine(m.search))))
			p.keys = [][2]string{{"1–4", "filter"}, {"6–9", "search"}, {"s", "save"}, {"Esc", "close"}}
		}
	case "plan", "roll":
		var a service.Proposal
		a, err = m.svc.Plan(m.day, time.Now(), kind == "roll")
		if err != nil {
			break
		}
		p.rev, p.tasks = a.Revision, a.Tasks
		title := T("Auto-plan day")
		if kind == "roll" {
			title = T("Reschedule overdue tasks")
		}
		p.title = title
		p.detail = localDate(m.day, "Mon 02 Jan") + " · " +
			fmt.Sprintf(T("%s free after planning"), domain.HumanDuration(int64(a.FreeMinutes)*60))
		if kind == "roll" {
			p.lines = append(p.lines, dim(T("Includes unfinished tasks from earlier days.")), "")
		}
		if len(a.Tasks) > 0 {
			p.lines = append(p.lines, section(T("Proposal")))
		}
		for _, t := range a.Tasks {
			length := t.EstimateMin
			if length == 0 {
				length = 30
			}
			start, _ := time.ParseInLocation("15:04", t.StartAt, m.day.Location())
			slot := t.StartAt + "–" + start.Add(time.Duration(length)*time.Minute).Format("15:04")
			line := accent(slot) + "  " + text(singleLine(t.Title)) + dim("  "+domain.HumanDuration(int64(length)*60))
			if old, e := m.db.Task(t.ID); e == nil && old.Day != t.Day {
				line += dim("  ← " + dayLabel(old.Day, m.day.Location()))
			}
			p.lines = append(p.lines, line)
		}
		if len(a.Waiting) > 0 {
			p.lines = append(p.lines, "", section(T("Not planned")))
			for _, id := range a.Waiting {
				title, reason := fmt.Sprintf("#%d", id), T("does not fit into 09:00–17:00")
				if t, e := m.db.Task(id); e == nil {
					title = singleLine(t.Title)
				}
				if len(m.blocked[id]) > 0 {
					reason = m.waitingLabel(id)
				}
				p.lines = append(p.lines, warn(blockedGlyph)+" "+text(title)+dim("  "+reason))
			}
		}
		if len(a.Tasks) == 0 {
			p.lines = append(p.lines, "", dim(T("Nothing to schedule")))
			p.keys = [][2]string{{"Esc", "close"}}
		} else {
			p.keys = [][2]string{{"Enter", "apply"}, {"↑/↓", "scroll"}, {"Esc", "cancel"}}
		}
	}
	if err != nil {
		m.message = errText(err)
		return
	}
	m.panel = p
}

// panelTaskLine is one task in a panel list: day, title and quest.
func (m model) panelTaskLine(t domain.Task) string {
	line := dim(fmt.Sprintf("%-12s", dayLabel(t.Day, m.day.Location()))) + text(singleLine(t.Title))
	if t.QuestName != "" {
		line += "  " + lipgloss.NewStyle().Foreground(m.taskQuestColor(t.QuestID)).Render("● "+singleLine(t.QuestName))
	}
	if len(m.blocked[t.ID]) > 0 && !t.Done {
		line += "  " + dim(m.waitingLabel(t.ID))
	}
	return line
}

func (m model) toolView() (string, string, string) {
	p := m.panel
	footer := m.keyHints(p.keys)
	if p.kind == "zen" {
		return "", m.zenView(), footer
	}
	width := min(100, max(20, m.width-2))
	// Title, blank line, box border and padding take six lines.
	rows := max(1, m.bodyHeight()-6)
	first := p.offset
	if p.pick {
		first = max(0, min(p.offset-rows+1, len(p.lines)-rows))
	}
	first = max(0, min(first, len(p.lines)-1))
	last := min(len(p.lines), first+rows)
	lines := make([]string, 0, last-first)
	for i := first; i < last; i++ {
		line := p.lines[i]
		if p.pick {
			cursor := "  "
			if i == p.offset {
				cursor = accent("› ")
			}
			line = m.mark(fmt.Sprintf("toolrow:%d", i), cursor+line)
		}
		lines = append(lines, ansi.Truncate(line, boxInner(width), "…"))
	}
	title := accent(strings.ToUpper(p.title))
	if p.detail != "" {
		title += dim("  ·  " + p.detail)
	}
	if first > 0 || last < len(p.lines) {
		title += dim(fmt.Sprintf("   ↕ %d–%d / %d", first+1, last, len(p.lines)))
	}
	return m.navBar(), title + "\n\n" + box(strings.Join(lines, "\n"), width), footer
}

// zenView is the timer alone, centered, with nothing else on screen.
func (m model) zenView() string {
	elapsed := m.active.Elapsed(m.now)
	clock := fmt.Sprintf("%02d:%02d:%02d", int64(elapsed/time.Hour), int64(elapsed/time.Minute)%60, int64(elapsed/time.Second)%60)
	if m.width >= 40 && m.height >= 12 {
		clock = largeTimer(clock)
	}
	state := T("Running")
	if m.active.Paused() {
		clock, state = dim(clock), T("Paused")
	} else {
		clock = accent(clock)
	}
	body := cyan(singleLine(m.focusTitle)) + "\n\n" + clock + "\n\n" + dim(state)
	height := max(1, m.height-1)
	return lipgloss.Place(max(1, m.width), height, lipgloss.Center, lipgloss.Center,
		lipgloss.NewStyle().Align(lipgloss.Center).Render(body))
}

// toolMouse scrolls panels with the wheel and follows clicks on rows and key hints.
func (m model) toolMouse(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelDown:
			return m.toolKey(keyPress("down"))
		case tea.MouseWheelUp:
			return m.toolKey(keyPress("up"))
		}
	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft {
			return m, nil
		}
		zone, ok := m.zones.at(msg.X, msg.Y)
		if !ok {
			return m, nil
		}
		kind, arg, _ := strings.Cut(zone, ":")
		switch kind {
		case "toolrow":
			row, _ := strconv.Atoi(arg)
			if row == m.panel.offset {
				return m.toolKey(keyPress("enter"))
			}
			m.panel.offset = row
		case "key":
			return m.toolKey(keyPress(arg))
		}
	}
	return m, nil
}

func (m model) toolKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := m.panel
	k := msg.String()
	if k == "ctrl+c" {
		return m, tea.Quit
	}
	if p.kind == "welcome" && (k == "enter" || k == "esc") {
		if e := m.db.SetSetting("welcome", "seen"); e != nil {
			m.message = errText(e)
		}
		if k == "enter" {
			m.tab = tabHome
			m.inbox = false
			m.startInput(inputTask, T("Plan my week")+" 15m", "")
		}
		m.panel = nil
		return m, nil
	}
	switch k {
	case "esc", "q":
		m.panel = nil
		return m, nil
	case "down", "j":
		p.offset = min(max(0, len(p.lines)-1), p.offset+1)
		return m, nil
	case "up", "k":
		p.offset = max(0, p.offset-1)
		return m, nil
	}
	switch p.kind {
	case "zen":
		if k == "space" || k == "p" {
			m.toggleFocusPause()
		}
	case "results":
		if k == "enter" && p.offset < len(p.tasks) {
			m.panel = nil
			return m.openPaletteItem(paletteItem{kind: "Task", id: p.tasks[p.offset].ID})
		}
	case "saved":
		m.applyFilter(k, p)
	case "save":
		if len(k) == 1 && k >= "6" && k <= "9" {
			m.message = displayErr(m.db.SetSetting(fmt.Sprintf("filter%d", k[0]-'5'), m.search))
			m.panel = nil
		}
	case "plan", "roll":
		if k == "enter" && len(p.tasks) > 0 {
			m.panel = nil
			m.applyBatch(p, "plan")
		}
	case "batch":
		m.batchKey(k, p)
	}
	return m, nil
}

// batchKey hands marked tasks to the same move dialog and quest picker that
// single tasks use, so nobody has to type dates or quest IDs.
func (m *model) batchKey(k string, p *toolPanel) {
	label := fmt.Sprintf(T("%d tasks"), len(p.tasks))
	switch k {
	case "m":
		m.panel = nil
		m.mover = &moveState{task: domain.Task{Title: label}, target: m.day, batch: p}
	case "#":
		m.panel = nil
		m.openQuestPicker(domain.Task{Title: label}, false)
		m.questPicker.batch = p
	case "x", "delete":
		m.panel = nil
		m.ask(fmt.Sprintf(T("Delete %d tasks? This cannot be undone."), len(p.tasks)), func(m *model) { m.applyBatch(p, "delete") })
	case "c":
		m.panel, m.marked = nil, nil
		m.message = T("Marks cleared")
	}
}

// applyBatch writes the panel's tasks in one transaction. Moves and quest
// changes can be undone with u; deleting asks first and cannot.
func (m *model) applyBatch(p *toolPanel, action string) {
	before := make([]domain.Task, 0, len(p.tasks))
	for _, t := range p.tasks {
		if old, e := m.db.Task(t.ID); e == nil {
			before = append(before, old)
		}
	}
	if e := m.db.Batch(p.rev, p.tasks, action); e != nil {
		m.message = errText(e)
		m.refresh()
		return
	}
	if p.kind == "batch" {
		m.marked = nil
	}
	if action != "delete" {
		m.pushUndo(fmt.Sprintf(T("%d tasks"), len(before)), func() error {
			for _, t := range before {
				if e := m.db.UpdateTask(t); e != nil {
					return e
				}
			}
			return nil
		})
		m.message = fmt.Sprintf(T("%d tasks changed · u undo"), len(p.tasks))
	} else {
		m.message = fmt.Sprintf(T("%d tasks deleted"), len(p.tasks))
	}
	m.refresh()
}

func (m *model) applyFilter(k string, p *toolPanel) {
	if k == "s" || k == "5" {
		if m.search == "" {
			return
		}
		p.kind = "save"
		p.title, p.detail = T("Save search"), fmt.Sprintf(T("„%s“ in slot 6–9"), singleLine(m.search))
		p.keys = [][2]string{{"6–9", "slot"}, {"Esc", "cancel"}}
		return
	}
	n, e := strconv.Atoi(k)
	if e != nil || n < 1 || n > 9 || n == 5 {
		return
	}
	if n >= 6 {
		value, e := m.db.Setting(fmt.Sprintf("filter%d", n-5))
		if e != nil {
			m.message = errText(e)
			m.panel = nil
			return
		}
		if value != "" {
			m.search = value
			m.selection = 0
			m.panel = nil
		}
		return
	}
	start := domain.WeekStart(m.day)
	end := start.AddDate(0, 0, 7)
	if n == 1 {
		all, e := m.svc.Tasks("", domain.WeekStart(m.day).AddDate(0, 0, 6))
		if e != nil {
			m.panel = nil
			m.message = errText(e)
			return
		}
		m.tasks = all
	}
	p.kind, p.pick = "results", true
	p.title = T([]string{"This week", "15 minutes or less", "High priority", "Blocked"}[n-1])
	p.lines, p.tasks, p.offset = nil, nil, 0
	p.keys = [][2]string{{"↑/↓", "select"}, {"Enter", "open"}, {"Esc", "close"}}
	for _, t := range m.tasks {
		if !t.Done && (n == 1 && t.Day >= start.Format(service.DayLayout) && t.Day < end.Format(service.DayLayout) || n == 2 && t.EstimateMin > 0 && t.EstimateMin <= 15 || n == 3 && t.Priority > 0 || n == 4 && len(m.blocked[t.ID]) > 0) {
			p.tasks = append(p.tasks, t)
			p.lines = append(p.lines, m.panelTaskLine(t))
		}
	}
	if len(p.lines) == 0 {
		p.pick = false
		p.lines = []string{dim(T("No tasks"))}
		p.keys = [][2]string{{"Esc", "close"}}
	}
}
