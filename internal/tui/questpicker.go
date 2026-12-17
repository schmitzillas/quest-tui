package tui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/schmitzillas/quest-tui/internal/domain"
)

// questPickerState assigns a quest by choosing it from a list instead of typing an ID.
type questPickerState struct {
	task     domain.Task
	query    string
	index    int
	forForm  bool // fill the edit form's quest field instead of saving directly
	progress map[int64]int64
	batch    *toolPanel // set when assigning the marked tasks together
}

// openQuestPicker starts the picker for task; forForm writes the choice into the open edit form.
func (m *model) openQuestPicker(task domain.Task, forForm bool) {
	progress := map[int64]int64{}
	if all, err := m.svc.QuestProgress(m.day); err == nil {
		for _, q := range all {
			progress[q.ID] = q.TotalSeconds
		}
	}
	m.questPicker = &questPickerState{task: task, forForm: forForm, progress: progress}
	m.message = ""
}

// pickableQuests lists active quests matching the query; index 0 is always "no quest".
func (m model) pickableQuests() []domain.Quest {
	query := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(m.questPicker.query, "#")))
	out := []domain.Quest{{}}
	for _, q := range m.quests {
		if q.ArchivedAt != "" || q.Status == "completed" {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(q.Name), query) || strconv.FormatInt(q.ID, 10) == query {
			out = append(out, q)
		}
	}
	return out
}

func (m model) updateQuestPicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := m.questPicker
	switch msg.String() {
	case "esc":
		m.questPicker = nil
	case "enter":
		quests := m.pickableQuests()
		if p.index < len(quests) {
			m.questPicker = nil
			m.applyQuest(p, quests[p.index])
		}
	case "up", "ctrl+p", "ctrl+k":
		p.index = max(0, p.index-1)
	case "down", "ctrl+n", "ctrl+j", "tab":
		p.index = min(p.index+1, len(m.pickableQuests())-1)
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
			// Jump past "no quest" to the best match while filtering.
			p.index = min(1, len(m.pickableQuests())-1)
		}
	}
	return m, nil
}

func (m *model) applyQuest(p *questPickerState, quest domain.Quest) {
	if p.forForm {
		if m.form != nil {
			field := &m.form.fields[questField]
			field.value = ""
			if quest.ID != 0 {
				field.value = strconv.FormatInt(quest.ID, 10)
			}
			m.form.index, m.form.cursor = questField, utf8.RuneCountInString(field.value)
		}
		return
	}
	if p.batch != nil {
		for i := range p.batch.tasks {
			p.batch.tasks[i].QuestID = nil
			if quest.ID != 0 {
				id := quest.ID
				p.batch.tasks[i].QuestID = &id
			}
		}
		m.applyBatch(p.batch, "assign")
		return
	}
	before := p.task
	after := before
	after.QuestID = nil
	if quest.ID != 0 {
		id := quest.ID
		after.QuestID = &id
	}
	if err := m.db.UpdateTask(after); err != nil {
		m.message = errText(err)
		return
	}
	m.pushUndo(T("quest of ")+singleLine(before.Title), func() error { return m.db.UpdateTask(before) })
	if quest.ID == 0 {
		m.message = fmt.Sprintf(T("%s has no quest · u undo"), singleLine(before.Title))
	} else {
		m.message = fmt.Sprintf(T("%s → %s · u undo"), singleLine(before.Title), singleLine(quest.Name))
	}
	m.refresh()
}

func (m model) questPickerView() string {
	p := m.questPicker
	title := singleLine(p.task.Title)
	if p.forForm && m.form != nil {
		title = singleLine(m.form.fields[0].value)
	}
	lines := []string{accent(T("CHOOSE QUEST")) + dim("  "+title), text("› " + p.query + "▏"), ""}
	quests := m.pickableQuests()
	current := int64(0)
	if p.task.QuestID != nil {
		current = *p.task.QuestID
	}
	count := max(1, m.bodyHeight()-len(lines))
	first := max(0, min(p.index-count+1, len(quests)-count))
	for i := first; i < min(len(quests), first+count); i++ {
		q := quests[i]
		cursor := "  "
		if i == p.index {
			cursor = accent("› ")
		}
		if q.ID == 0 {
			label := dim("○ ") + text(T("No quest"))
			if i == p.index {
				label = dim("○ ") + accent(T("No quest"))
			}
			lines = append(lines, m.mark(fmt.Sprintf("qpick:%d", i), cursor+label+dim("  "+T("counts as other work"))))
			continue
		}
		c := questColor(q.ID, q.Color)
		icon := "●"
		if q.Icon != "" {
			icon = singleLine(q.Icon)
		}
		name := text(singleLine(q.Name))
		if i == p.index {
			name = accent(singleLine(q.Name))
		}
		detail := fmt.Sprintf("  #%d", q.ID)
		if spent, ok := p.progress[q.ID]; ok {
			if q.BudgetMin > 0 {
				detail += fmt.Sprintf(" · %s / %s", domain.HumanDuration(spent), domain.HumanDuration(int64(q.BudgetMin)*60))
			} else if spent > 0 {
				detail += " · " + domain.HumanDuration(spent)
			}
		}
		if q.ID == current {
			detail += " · " + T("current")
		}
		line := cursor + lipgloss.NewStyle().Foreground(c).Render(icon) + " " + name + dim(detail)
		if q.BudgetMin > 0 {
			line += "  " + budgetBar(p.progress[q.ID], int64(q.BudgetMin)*60, 10, c)
		}
		lines = append(lines, m.mark(fmt.Sprintf("qpick:%d", i), ansi.Truncate(line, m.width, "…")))
	}
	if len(quests) == 1 && p.query != "" {
		lines = append(lines, "", dim(T("No matching active quest. N creates one.")))
	}
	return strings.Join(lines, "\n")
}

func budgetBar(spent, budget int64, width int, c interface{ RGBA() (r, g, b, a uint32) }) string {
	filled := min(width, int(float64(spent)/float64(max(1, budget))*float64(width)))
	out := bar(filled, width, c)
	if spent > budget {
		out += warn(" !")
	}
	return out
}

// questSuggestions returns active quests matching the "#…" word being typed at the end of input.
func (m model) questSuggestions(input string) (string, []domain.Quest) {
	if input == "" || strings.HasSuffix(input, " ") {
		return "", nil
	}
	words := strings.Fields(input)
	last := words[len(words)-1]
	if !strings.HasPrefix(last, "#") {
		return "", nil
	}
	query := strings.ToLower(strings.TrimPrefix(last, "#"))
	var out []domain.Quest
	for _, q := range m.quests {
		if q.ArchivedAt != "" || q.Status == "completed" {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(q.Name), query) || strconv.FormatInt(q.ID, 10) == query {
			out = append(out, q)
		}
	}
	return last, out
}

// completeQuestTag replaces a trailing "#abc" with "#ID" of the first suggestion.
func (m *model) completeQuestTag() {
	word, quests := m.questSuggestions(m.input)
	if len(quests) == 0 {
		return
	}
	m.input = strings.TrimSuffix(m.input, word) + "#" + strconv.FormatInt(quests[0].ID, 10)
}

// resolveQuestTags turns a unique partial "#name" in quick-add text into "#ID".
func (m model) resolveQuestTags(raw string) string {
	words := strings.Fields(raw)
	for i := len(words) - 1; i >= 0; i-- {
		word := words[i]
		if word == "--" {
			break
		}
		if !strings.HasPrefix(word, "#") || len(word) < 2 {
			continue
		}
		if _, err := m.svc.ResolveQuest(word); err == nil {
			return raw
		}
		query := strings.ToLower(word[1:])
		var match *domain.Quest
		for _, q := range m.quests {
			if q.ArchivedAt == "" && q.Status != "completed" && strings.Contains(strings.ToLower(q.Name), query) {
				if match != nil {
					return raw // ambiguous: keep the text and let the parser report it
				}
				match = &q
			}
		}
		if match != nil {
			words[i] = "#" + strconv.FormatInt(match.ID, 10)
			return strings.Join(words, " ")
		}
		return raw
	}
	return raw
}

// suggestionLine shows quest completions under the quick-add prompt.
func (m model) suggestionLine() string {
	if m.inputMode != inputTask {
		return ""
	}
	_, quests := m.questSuggestions(m.input)
	if len(quests) == 0 {
		return ""
	}
	parts := []string{}
	for i, q := range quests {
		if i == 4 {
			parts = append(parts, dim(fmt.Sprintf(T("+%d more"), len(quests)-4)))
			break
		}
		label := lipgloss.NewStyle().Foreground(questColor(q.ID, q.Color)).Render("● ") + text(singleLine(q.Name)) + dim(fmt.Sprintf(" #%d", q.ID))
		if i == 0 {
			label = lipgloss.NewStyle().Foreground(questColor(q.ID, q.Color)).Render("● ") + accent(singleLine(q.Name)) + dim(fmt.Sprintf(" #%d", q.ID))
		}
		parts = append(parts, label)
	}
	return "  " + strings.Join(parts, "   ") + "   " + cyan("Tab") + dim(" "+T("insert"))
}
