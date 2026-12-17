package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
	"strconv"
	"strings"
	"time"
)

type toolPanel struct {
	kind, title, hint, input, rev string
	lines                         []string
	offset                        int
	tasks                         []domain.Task
}

func (m model) capacityLabel() string {
	minutes := 0
	for _, t := range m.tasks {
		if t.Day == m.day.Format(service.DayLayout) && !t.Done {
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
	label := fmt.Sprintf("  ·  %s / %s", domain.HumanDuration(int64(minutes)*60), domain.HumanDuration(int64(capacity)*60))
	if minutes > capacity {
		return warn(label + " !")
	}
	return dim(label)
}
func (m *model) openTool(kind string) {
	p := &toolPanel{kind: kind, hint: "↑ ↓ · Esc"}
	var err error
	switch kind {
	case "welcome":
		p.title = "Mission"
		p.lines = []string{T("Plan your first day"), "", T("Enter to edit a sample task"), "", "n   " + T("New task"), "f   " + T("Start or open focus"), "Ctrl+P   " + T("Auto-plan day"), "Ctrl+K   " + T("Commands"), "?   " + T("Keyboard shortcuts")}
		p.hint = "Enter · Esc"
	case "zen":
		if !m.hasFocus {
			m.startFocus()
		}
		if !m.hasFocus {
			return
		}
		p.hint = "Space  ⏯   ·   Esc"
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
			m.message = fmt.Sprintf("◆ %d · Ctrl+B", len(m.marked))
		}
		return
	case "batch":
		p.title = T("Batch actions")
		p.rev, err = m.db.Revision()
		latest, e := m.db.Tasks("")
		if e != nil {
			m.message = errText(e)
			return
		}
		for _, t := range latest {
			if m.marked[t.ID] {
				p.tasks = append(p.tasks, t)
				p.lines = append(p.lines, fmt.Sprintf("#%d  %s", t.ID, singleLine(t.Title)))
			}
		}
		if len(p.tasks) == 0 {
			m.message = T("Mark tasks first")
			return
		}
		p.hint = "YYYY-MM-DD · #QuestID · delete · Esc"
	case "saved":
		p.title = T("Saved filters")
		p.lines = []string{"1   " + T("This week"), "2   ≤ 15 min", "3   " + T("High priority"), "4   " + T("Blocked"), "", "5   " + T("Save current search") + "  " + singleLine(m.search)}
		for i := 1; i <= 4; i++ {
			v, e := m.db.Setting(fmt.Sprintf("filter%d", i))
			if e != nil {
				err = e
				break
			}
			p.lines = append(p.lines, fmt.Sprintf("%d   %s", 5+i, singleLine(v)))
		}
		p.hint = "1–9 · Esc"
	case "plan", "roll":
		var a service.Proposal
		a, err = m.svc.Plan(m.day, time.Now(), kind == "roll")
		p.rev, p.tasks = a.Revision, a.Tasks
		p.title = fmt.Sprintf("%s   ·   %d min %s", m.day.Format(service.DayLayout), a.FreeMinutes, T("free"))
		for _, t := range a.Tasks {
			p.lines = append(p.lines, t.StartAt+"   "+singleLine(t.Title)+"   ← "+t.Day)
		}
		if len(a.Waiting) > 0 {
			p.lines = append(p.lines, fmt.Sprintf("%s %v", T("Waiting"), a.Waiting))
		}
		if len(a.Tasks) == 0 {
			p.lines = append(p.lines, T("Nothing to schedule"))
		} else {
			p.hint = "Enter  " + T("Apply") + " · ↑ ↓ · Esc"
		}
	case "trends":
		var r domain.Review
		r, err = m.svc.Review(m.day)
		p.title = T("Weekly trends")
		p.lines = []string{T("Week     Planned / Actual     Difference")}
		for _, w := range r.History {
			p.lines = append(p.lines, fmt.Sprintf("%s   %9s / %-9s  %s", w.Start.Format("02 Jan"), domain.HumanDuration(w.Planned), domain.HumanDuration(w.Actual()), domain.SignedDuration(w.Delta())))
		}
		p.lines = append(p.lines, "", T("Quests"))
		for _, q := range r.Quests {
			p.lines = append(p.lines, domain.HumanDuration(q.Seconds)+"   "+singleLine(q.Name))
		}
		p.lines = append(p.lines, "", T("Estimate / Actual"))
		for _, t := range r.Tasks {
			p.lines = append(p.lines, domain.HumanDuration(t.Estimate)+" / "+domain.HumanDuration(t.Actual)+"   "+singleLine(t.Title))
		}
	}
	if err != nil {
		m.message = errText(err)
		return
	}
	m.panel = p
}
func (m model) toolView() (string, string, string) {
	p := m.panel
	if p.kind == "zen" {
		state := "●"
		if m.active.Paused() {
			state = "Ⅱ"
		}
		return "", strings.Repeat("\n", max(0, m.height/2-4)) + "   " + text(singleLine(m.focusTitle)) + "\n\n   " + accent(state+"  "+m.active.Elapsed(m.now).Truncate(time.Second).String()), dim(p.hint)
	}
	hint := dim(p.hint)
	if p.kind == "batch" {
		hint = accent(p.input+"█") + "  " + hint
	}
	prefix := "  "
	if p.kind == "results" && len(p.tasks) > 0 {
		prefix = accent("› ")
	}
	return accent("  " + p.title), prefix + strings.Join(p.lines[p.offset:], "\n  "), hint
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
	case "esc":
		m.panel = nil
	case "down":
		p.offset = min(max(0, len(p.lines)-1), p.offset+1)
	case "up":
		p.offset = max(0, p.offset-1)
	case "space":
		if p.kind == "zen" {
			m.toggleFocusPause()
		}
	case "backspace":
		if len(p.input) > 0 {
			p.input = string([]rune(p.input)[:len([]rune(p.input))-1])
		}
	case "enter":
		if len(p.tasks) == 0 {
			return m, nil
		}
		if p.kind == "results" {
			m.panel = nil
			return m.openPaletteItem(paletteItem{kind: "Task", id: p.tasks[p.offset].ID})
		}
		action := "plan"
		if p.kind == "batch" {
			switch {
			case p.input == "delete":
				action = "delete"
			case domain.ValidDay(p.input):
				action = "move"
				for i := range p.tasks {
					p.tasks[i].Day = p.input
					p.tasks[i].StartAt = ""
				}
			case strings.HasPrefix(p.input, "#"):
				id, e := strconv.ParseInt(p.input[1:], 10, 64)
				if e != nil || id < 1 {
					return m, nil
				}
				action = "assign"
				for i := range p.tasks {
					p.tasks[i].QuestID = &id
				}
			default:
				return m, nil
			}
		}
		m.panel = nil
		apply := func(m *model) {
			if e := m.db.Batch(p.rev, p.tasks, action); e != nil {
				m.message = errText(e)
				return
			}
			if p.kind == "batch" {
				m.marked = nil
			}
			m.message = T("Saved")
			m.refresh()
		}
		if action == "delete" {
			m.ask(fmt.Sprintf("%s %d? (%s)", T("Delete"), len(p.tasks), T("No undo")), apply)
		} else {
			apply(&m)
		}
	default:
		if p.kind == "batch" && len(p.input) < 24 {
			p.input += singleLine(msg.Text)
		}
		if p.kind == "save" && len(k) == 1 && k >= "6" && k <= "9" {
			m.message = displayErr(m.db.SetSetting(fmt.Sprintf("filter%d", k[0]-'5'), m.search))
			m.panel = nil
		}
		if p.kind == "saved" {
			m.applyFilter(k, p)
		}
	}
	return m, nil
}
func (m *model) applyFilter(k string, p *toolPanel) {
	if k == "5" {
		p.kind = "save"
		p.hint = "6–9 · Esc"
		return
	}
	n, e := strconv.Atoi(k)
	if e != nil || n < 1 || n > 9 {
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
	p.kind = "results"
	p.lines = nil
	p.offset = 0
	p.hint = "↑ ↓ · Enter · Esc"
	for _, t := range m.tasks {
		if !t.Done && (n == 1 && t.Day >= start.Format(service.DayLayout) && t.Day < end.Format(service.DayLayout) || n == 2 && t.EstimateMin > 0 && t.EstimateMin <= 15 || n == 3 && t.Priority > 0 || n == 4 && len(m.blocked[t.ID]) > 0) {
			p.tasks = append(p.tasks, t)
			p.lines = append(p.lines, fmt.Sprintf("#%d  %s  %s", t.ID, t.Day, singleLine(t.Title)))
		}
	}
	if len(p.lines) == 0 {
		p.lines = []string{T("No tasks")}
	}
}
