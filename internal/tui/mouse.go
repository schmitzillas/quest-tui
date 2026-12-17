package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

// Clickable areas are wrapped in invisible CSI markers while rendering. After the
// frame is composed, View records where each marker ended up and strips it, so
// hit-testing follows the real layout of boxes, columns and truncation.
const (
	zoneOpen  = 7777
	zoneClose = 7778
)

var zoneMarker = regexp.MustCompile(`\x1b\[(7777|7778);(\d+)z`)

type region struct {
	key            string
	row, from, end int // end is exclusive
}

// zones is shared by all copies of the model through a pointer.
type zones struct {
	keys    []string
	regions []region
}

// mark makes s clickable under key. Without a registry (tests, CLI) it is a no-op.
func (m model) mark(key, s string) string {
	if m.zones == nil || s == "" {
		return s
	}
	id := len(m.zones.keys)
	m.zones.keys = append(m.zones.keys, key)
	return fmt.Sprintf("\x1b[%d;%dz%s\x1b[%d;%dz", zoneOpen, id, s, zoneClose, id)
}

// scan records marker positions in the final frame and returns it without markers.
func (z *zones) scan(frame string) string {
	if z == nil {
		return frame
	}
	z.regions = z.regions[:0]
	lines := strings.Split(frame, "\n")
	for row, line := range lines {
		if !strings.Contains(line, "\x1b[777") {
			continue
		}
		open := map[int]int{}
		var clean strings.Builder
		rest := line
		for {
			loc := zoneMarker.FindStringSubmatchIndex(rest)
			if loc == nil {
				clean.WriteString(rest)
				break
			}
			clean.WriteString(rest[:loc[0]])
			x := ansi.StringWidth(clean.String())
			id, _ := strconv.Atoi(rest[loc[4]:loc[5]])
			if rest[loc[2]:loc[3]] == strconv.Itoa(zoneOpen) {
				open[id] = x
			} else if from, ok := open[id]; ok && id < len(z.keys) {
				z.regions = append(z.regions, region{key: z.keys[id], row: row, from: from, end: x})
				delete(open, id)
			}
			rest = rest[loc[1]:]
		}
		// Truncation can cut a closing marker; such zones reach the end of the line.
		width := ansi.StringWidth(clean.String())
		for id, from := range open {
			if id < len(z.keys) {
				z.regions = append(z.regions, region{key: z.keys[id], row: row, from: from, end: width})
			}
		}
		lines[row] = clean.String()
	}
	z.keys = z.keys[:0]
	return strings.Join(lines, "\n")
}

// at returns the innermost zone under the pointer.
func (z *zones) at(x, y int) (string, bool) {
	if z == nil {
		return "", false
	}
	best, width := "", -1
	for _, r := range z.regions {
		if r.row == y && x >= r.from && x < r.end && (width < 0 || r.end-r.from < width) {
			best, width = r.key, r.end-r.from
		}
	}
	return best, width >= 0
}

// keyPress builds the message a typed key would produce.
func keyPress(key string) tea.KeyPressMsg {
	switch key {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	}
	r := []rune(key)[0]
	if r >= 'A' && r <= 'Z' {
		return tea.KeyPressMsg{Code: r + 'a' - 'A', ShiftedCode: r, Text: key, Mod: tea.ModShift}
	}
	return tea.KeyPressMsg{Code: r, Text: key}
}

// hintKey turns a key label from the status bar into a key, or "" when it names several.
func hintKey(label string) string {
	first := strings.Fields(label)[0]
	// "e/Enter" names one action with two keys; "h/l" names two actions.
	if key, alt, ok := strings.Cut(first, "/"); ok && len([]rune(alt)) > 1 {
		first = key
	}
	switch first {
	case "Space":
		return "space"
	case "Enter":
		return "enter"
	case "Esc":
		return "esc"
	case "Tab":
		return "tab"
	}
	if len([]rune(first)) == 1 {
		return first
	}
	return ""
}

func (m model) updateMouse(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		key := ""
		switch msg.Button {
		case tea.MouseWheelDown:
			key = "j"
		case tea.MouseWheelUp:
			key = "k"
		}
		if key == "" {
			return m, nil
		}
		// Lists inside overlays move with the arrow keys; j/k would be typed as text.
		if m.picker != nil || m.questPicker != nil || m.palette != nil || m.form != nil {
			key = map[string]string{"j": "down", "k": "up"}[key]
		}
		if m.inputMode != inputNone || m.mover != nil || m.confirm != nil {
			return m, nil
		}
		return m.Update(keyPress(key))
	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft {
			return m, nil
		}
		key, ok := m.zones.at(msg.X, msg.Y)
		if !ok {
			return m, nil
		}
		return m.click(key)
	}
	return m, nil
}

// click performs the action behind a zone key such as "tab:2" or "task:7".
func (m model) click(zone string) (tea.Model, tea.Cmd) {
	kind, arg, _ := strings.Cut(zone, ":")
	id, _ := strconv.ParseInt(arg, 10, 64)
	modal := m.palette != nil || m.picker != nil || m.questPicker != nil || m.mover != nil ||
		m.confirm != nil || m.helpOpen || m.form != nil || m.inputMode != inputNone
	switch kind {
	case "key":
		return m.Update(keyPress(arg))
	case "confirm":
		m.answerConfirm(arg)
		return m, nil
	case "pick":
		if m.picker != nil {
			m.picker.index = int(id)
			return m.Update(keyPress("enter"))
		}
	case "qpick":
		if m.questPicker != nil {
			m.questPicker.index = int(id)
			return m.Update(keyPress("enter"))
		}
	case "pal":
		if m.palette != nil {
			m.palette.index = int(id)
			return m.Update(keyPress("enter"))
		}
	case "mvday":
		if m.mover != nil {
			day, err := time.ParseInLocation(service.DayLayout, arg, m.day.Location())
			if err == nil {
				if !m.mover.inbox && day.Format(service.DayLayout) == m.mover.target.Format(service.DayLayout) {
					return m.Update(keyPress("enter"))
				}
				m.mover.target, m.mover.inbox = day, false
			}
		}
	case "mvinbox":
		if m.mover != nil && m.mover.block == nil {
			if m.mover.inbox {
				return m.Update(keyPress("enter"))
			}
			m.mover.inbox = true
		}
	case "field":
		if m.form != nil && int(id) < len(m.form.fields) {
			m.form.index = int(id)
			m.form.cursor = len([]rune(m.form.fields[id].value))
		}
	}
	if modal {
		return m, nil
	}
	oldTab, oldDay := m.tab, m.day.Format(service.DayLayout)
	switch kind {
	case "tab":
		return m.Update(keyPress(strconv.Itoa(int(id) + 1)))
	case "badge":
		m.tab = tabFocus
	case "task":
		m.clickTask(id)
	case "done":
		if task, ok := m.taskByID(id); ok {
			m.toggleDone(task)
		}
	case "ptask":
		// arg is "<date|inbox>/<id>".
		column, idText, _ := strings.Cut(arg, "/")
		taskID, _ := strconv.ParseInt(idText, 10, 64)
		m.clickPlanTask(column, taskID)
	case "day":
		if day, err := time.ParseInLocation(service.DayLayout, arg, m.day.Location()); err == nil {
			m.day, m.planInbox, m.selection = day, false, 0
		}
	case "inboxcol":
		m.planInbox, m.selection = true, 0
	case "cal":
		date, minuteText, _ := strings.Cut(arg, "/")
		minute, _ := strconv.Atoi(minuteText)
		m.clickCalendar(date, minute)
	case "plantask":
		if task, ok := m.taskByID(id); ok {
			m.applyPicker("block", task)
		}
	case "yday":
		if day, err := time.ParseInLocation(service.DayLayout, arg, m.day.Location()); err == nil {
			m.openDay(day)
		}
	case "long":
		m.jumpToLongEntry(int(id))
	case "qrow":
		if int(id) < len(m.quests) {
			if m.selection == int(id) {
				m.questDetails, m.reportOffset = true, 0
			}
			m.selection = int(id)
		}
	}
	if oldTab != m.tab || oldDay != m.day.Format(service.DayLayout) {
		m.calendarOverlap, m.reportOffset = 0, 0
		m.refresh()
	}
	return m, nil
}

// clickTask selects a task in the current list; a second click opens it.
func (m *model) clickTask(id int64) {
	if m.tab == tabFocus && !m.hasFocus {
		// The empty Focus view lists the day's tasks: a second click starts one.
		for i, task := range m.focusCandidates() {
			if task.ID == id {
				if m.selection == i {
					m.startFocus()
					return
				}
				m.selection = i
				return
			}
		}
		return
	}
	for i, task := range m.visibleTasks() {
		if task.ID == id {
			if m.selection == i {
				m.beginEdit()
				return
			}
			m.selection = i
			return
		}
	}
}

func (m *model) clickPlanTask(column string, id int64) {
	switched := false
	if column == "inbox" {
		switched = !m.planInbox
		m.planInbox = true
	} else if day, err := time.ParseInLocation(service.DayLayout, column, m.day.Location()); err == nil {
		switched = m.planInbox || day.Format(service.DayLayout) != m.day.Format(service.DayLayout)
		m.planInbox, m.day = false, day
	}
	if !switched {
		m.clickTask(id)
		return
	}
	// The first click in another column only selects, even if the task is first.
	m.refresh()
	for i, task := range m.visibleTasks() {
		if task.ID == id {
			m.selection = i
		}
	}
}

// clickCalendar moves the cursor; clicking the cursor cell again edits its block or plans one.
func (m *model) clickCalendar(date string, minute int) {
	day, err := time.ParseInLocation(service.DayLayout, date, m.day.Location())
	if err != nil {
		return
	}
	same := date == m.day.Format(service.DayLayout) && minute == m.calendarMin
	m.day, m.calendarMin = day, minute
	if !same {
		m.calendarOverlap = 0
		return
	}
	if !m.editCalendarSelection() {
		m.openPicker("block")
	}
}

// taskZone is the zone key for a task row in a column of the plan.
func taskZone(column string, task domain.Task) string {
	return fmt.Sprintf("ptask:%s/%d", column, task.ID)
}
