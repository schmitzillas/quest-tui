package tui

import (
	"charm.land/lipgloss/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
)

type editField struct {
	label string
	value string
}

type editForm struct {
	task     domain.Task
	quest    domain.Quest
	fields   []editField
	index    int
	cursor   int
	kind     string
	blockID  int64
	note     string // explanation shown under the title
	complete bool   // stop form: also mark the task done
}

func (m *model) beginEdit() {
	switch {
	case m.tab == tabQuests && m.selection < len(m.quests):
		q := m.quests[m.selection]
		m.form = &editForm{quest: q, fields: []editField{
			{"Name", q.Name}, {T("Description"), q.Description}, {T("Color"), q.Color},
			{"Icon", q.Icon}, {T("Time budget (0 clears)"), strconv.Itoa(q.BudgetMin)},
		}}
	default:
		t, ok := m.selected()
		if !ok {
			return
		}
		var tag string
		if t.QuestID != nil {
			tag = strconv.FormatInt(*t.QuestID, 10)
		}
		m.form = &editForm{task: t, fields: []editField{
			{T("Title"), t.Title}, {T("Notes"), t.Notes}, {T("Date (empty for inbox)"), t.Day},
			{T("Start (HH:MM)"), t.StartAt}, {T("Estimate (minutes)"), strconv.Itoa(t.EstimateMin)},
			{T("Quest (ID or name)"), tag},
		}}
	}
	m.form.cursor = len([]rune(m.form.fields[0].value))
	m.message = ""
}

func singleLine(input string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case r < ' ' || r == 127:
			return -1
		default:
			return r
		}
	}, input)
}

func (f *editForm) insert(input string) {
	field := &f.fields[f.index]
	old := []rune(field.value)
	field.value = string(old[:f.cursor]) + input + string(old[f.cursor:])
	f.cursor += len([]rune(input))
}

// questField is the index of the quest field in the task form.
const questField = 5

func (f editForm) isTaskForm() bool { return f.kind == "" && f.quest.ID == 0 }

func (m *model) updateForm(msg tea.KeyPressMsg) {
	f := m.form
	if msg.String() == "#" && f.isTaskForm() && f.index == questField {
		// # in the quest field opens the list instead of typing an ID.
		m.openQuestPicker(f.task, true)
		return
	}
	field := &f.fields[f.index]
	runes := []rune(field.value)
	switch msg.String() {
	case "esc":
		m.form = nil
		m.message = ""
	case "enter":
		m.message = ""
		if err := m.saveForm(); err != nil {
			m.message = errText(err)
		} else {
			m.form = nil
			if m.message == "" {
				m.message = T("Saved · u undo")
			}
			m.refresh()
		}
	case "ctrl+x":
		if f.kind == "stop" {
			m.form = nil
			m.ask(T("Discard the timer without booking any time?"), func(m *model) {
				if err := m.db.DiscardFocus(m.active.ID); err != nil {
					m.message = errText(err)
					return
				}
				m.message = T("Timer discarded · nothing booked")
			})
		}
	case "tab", "down":
		f.index = (f.index + 1) % len(f.fields)
		f.cursor = len([]rune(f.fields[f.index].value))
	case "shift+tab", "up":
		f.index = (f.index + len(f.fields) - 1) % len(f.fields)
		f.cursor = len([]rune(f.fields[f.index].value))
	case "left":
		f.cursor = max(0, f.cursor-1)
	case "right":
		f.cursor = min(len(runes), f.cursor+1)
	case "home":
		f.cursor = 0
	case "end":
		f.cursor = len(runes)
	case "ctrl+u":
		field.value, f.cursor = "", 0
	case "backspace":
		if f.cursor > 0 {
			field.value = string(runes[:f.cursor-1]) + string(runes[f.cursor:])
			f.cursor--
		}
	case "delete":
		if f.cursor < len(runes) {
			field.value = string(runes[:f.cursor]) + string(runes[f.cursor+1:])
		}
	default:
		f.insert(singleLine(msg.Key().Text))
	}
}

func (m *model) saveForm() error {
	f := m.form
	switch f.kind {
	case "block":
		var before domain.TimeBlock
		for _, item := range m.calendarItems {
			if f.blockID != 0 && item.ID == f.blockID && !item.Actual {
				before = item.TimeBlock
			}
		}
		id, err := m.svc.SaveBlock(f.blockID, f.fields[0].value, f.fields[1].value, f.fields[2].value, m.day.Location())
		if err == nil {
			m.undoBlock(T("edit block"), before, id)
		}
		return err
	case "worked":
		start, end, err := service.ParseInterval(f.fields[0].value, f.fields[1].value, m.day.Location())
		if err != nil {
			return err
		}
		restore, err := m.db.UpdateWorkEntry(f.blockID, start, end)
		if err != nil {
			return err
		}
		m.pushUndo(T("correct worked time"), restore)
		return nil
	case "stop":
		loc := m.day.Location()
		at, err := service.ParseEndTime(f.fields[0].value, m.active.StartedAt, time.Now(), loc)
		if err != nil {
			return err
		}
		seconds, err := m.db.StopFocusAt(m.active.ID, at, f.complete)
		if err != nil {
			return err
		}
		m.message = T("Tracked ") + domain.HumanDuration(seconds) + T(" · correct it in the calendar if needed")
		m.now = time.Now()
		return nil
	case "actual":
		id, err := strconv.ParseInt(strings.TrimSpace(f.fields[0].value), 10, 64)
		if err != nil || id <= 0 {
			return errors.New(T("enter a valid task ID"))
		}
		start, end, err := service.ParseInterval(f.fields[1].value, f.fields[2].value, m.day.Location())
		if err != nil {
			return err
		}
		return m.db.LogInterval(id, start, end)
	}
	if f.quest.ID != 0 {
		q := f.quest
		q.Name, q.Description, q.Color, q.Icon = f.fields[0].value, f.fields[1].value, f.fields[2].value, f.fields[3].value
		minutes, err := service.ParseMinutes(f.fields[4].value)
		if err != nil {
			return err
		}
		if minutes > domain.MaxBudgetMinutes {
			return errors.New(T("quest budget is too large"))
		}
		q.BudgetMin = int(minutes)
		if err := m.db.UpdateQuest(q); err != nil {
			return err
		}
		before := f.quest
		m.pushUndo(T("edit ")+singleLine(before.Name), func() error { return m.db.UpdateQuest(before) })
		return nil
	}
	t := f.task
	t.Title, t.Notes, t.StartAt = f.fields[0].value, f.fields[1].value, strings.TrimSpace(f.fields[3].value)
	day, err := service.ParseDay(f.fields[2].value, time.Now())
	if err != nil {
		return err
	}
	t.Day = day
	if day == "" {
		t.StartAt = ""
	}
	t.EstimateMin, err = strconv.Atoi(strings.TrimSpace(f.fields[4].value))
	if err != nil {
		return errors.New(T("estimate must be a whole number of minutes"))
	}
	t.QuestID, err = m.svc.ResolveQuest(f.fields[5].value)
	if err != nil {
		return err
	}
	if err := m.db.UpdateTask(t); err != nil {
		return err
	}
	before := f.task
	m.pushUndo(T("edit ")+singleLine(before.Title), func() error { return m.db.UpdateTask(before) })
	return nil
}

func (f editForm) view(m model) string {
	title := T("EDIT TASK")
	switch {
	case f.kind == "block":
		title = T("PLANNED TIME BLOCK")
	case f.kind == "actual":
		title = T("LOG WORK")
	case f.kind == "worked":
		title = T("CORRECT WORKED TIME") + "  " + dim(singleLine(f.task.Title))
	case f.kind == "stop":
		title = T("STOP FORGOTTEN TIMER") + "  " + dim(singleLine(f.task.Title))
	case f.quest.ID != 0:
		title = T("EDIT QUEST")
	}
	lines := []string{accent(title), ""}
	if f.note != "" {
		for _, line := range strings.Split(f.note, "\n") {
			lines = append(lines, dim(line))
		}
		lines = append(lines, "")
	}
	for i, field := range f.fields {
		value := singleLine(field.value)
		extra := ""
		if f.isTaskForm() && i == questField {
			extra = m.questLabel(field.value)
			if i == f.index {
				extra += "  " + cyan("#") + dim(" "+T("choose from list"))
			}
		}
		if i == f.index {
			runes := []rune(value)
			cursor := min(f.cursor, len(runes))
			lines = append(lines, m.mark(fmt.Sprintf("field:%d", i), accent("› "+field.label)+"  "+string(runes[:cursor])+"▏"+string(runes[cursor:])+extra))
		} else {
			lines = append(lines, m.mark(fmt.Sprintf("field:%d", i), "  "+dim(field.label)+"  "+value+extra))
		}
	}
	return strings.Join(lines, "\n")
}

// questLabel shows which quest a typed ID or name refers to.
func (m model) questLabel(value string) string {
	value = strings.TrimPrefix(strings.TrimSpace(value), "#")
	if value == "" {
		return ""
	}
	for _, q := range m.quests {
		if strconv.FormatInt(q.ID, 10) == value || strings.EqualFold(q.Name, value) {
			return "  " + lipgloss.NewStyle().Foreground(questColor(q.ID, q.Color)).Render("● "+singleLine(q.Name))
		}
	}
	return "  " + warn("?")
}
