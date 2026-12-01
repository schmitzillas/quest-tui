package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func questModel(t *testing.T) model {
	t.Helper()
	m := layoutModel(t, 120, 35)
	if _, err := m.db.AddQuest("Buch schreiben"); err != nil {
		t.Fatal(err)
	}
	m.refresh()
	return m
}

func paste(m model, text string) model {
	next, _ := m.Update(tea.PasteMsg{Content: text})
	return next.(model)
}

func TestHashOpensQuestPickerAndAssigns(t *testing.T) {
	m := questModel(t)
	// Second task has no quest.
	m = press(t, m, "j")
	task, _ := m.selected()
	if task.QuestID != nil {
		t.Fatal("test expects a task without quest")
	}
	m = press(t, m, "#")
	if m.questPicker == nil || !strings.Contains(ansi.Strip(m.View().Content), "No quest") {
		t.Fatal("# should open the quest list")
	}
	m = press(t, m, "b", "u", "enter")
	got, _ := m.db.Task(task.ID)
	if got.QuestID == nil || *got.QuestID != 2 {
		t.Fatalf("task should belong to Buch schreiben: %+v (%q)", got, m.message)
	}
	m = press(t, m, "#", "enter") // first entry: no quest
	if got, _ := m.db.Task(task.ID); got.QuestID != nil {
		t.Fatalf("No quest should clear the quest: %+v", got)
	}
	m = press(t, m, "u")
	if got, _ := m.db.Task(task.ID); got.QuestID == nil || *got.QuestID != 2 {
		t.Fatalf("undo should restore the quest: %+v", got)
	}
}

func TestQuestFieldInFormUsesPicker(t *testing.T) {
	m := questModel(t)
	m = press(t, m, "e")
	for i := 0; i < questField; i++ {
		next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		m = next.(model)
	}
	if !strings.Contains(ansi.Strip(m.form.view(m)), "● Website") {
		t.Fatalf("form should show the quest name:\n%s", ansi.Strip(m.form.view(m)))
	}
	m = press(t, m, "#")
	if m.questPicker == nil || !m.questPicker.forForm {
		t.Fatal("# in the quest field should open the list")
	}
	m = press(t, m, "b", "u", "c", "h", "enter")
	if m.form == nil || m.form.fields[questField].value != "2" {
		t.Fatalf("form field should hold the chosen ID: %+v", m.form)
	}
	m = press(t, m, "enter")
	if got, _ := m.db.Task(1); got.QuestID == nil || *got.QuestID != 2 {
		t.Fatalf("saving the form should assign the quest: %+v", got)
	}
}

func TestQuickAddCompletesQuestTags(t *testing.T) {
	m := questModel(t)
	m = press(t, m, "n")
	m = paste(m, "Kapitel planen #bu")
	if line := ansi.Strip(m.suggestionLine()); !strings.Contains(line, "Buch schreiben #2") || !strings.Contains(line, "Tab") {
		t.Fatalf("suggestions missing: %q", line)
	}
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = next.(model)
	if m.input != "Kapitel planen #2" {
		t.Fatalf("Tab should insert the quest ID: %q", m.input)
	}
	m = press(t, m, "enter")
	// Without Tab: a unique partial name is resolved on save.
	m = press(t, m, "n")
	m = paste(m, "Landing copy #web")
	m = press(t, m, "enter")
	tasks, _ := m.db.Tasks("2026-12-01")
	found := map[string]int64{}
	for _, task := range tasks {
		if task.QuestID != nil {
			found[task.Title] = *task.QuestID
		}
	}
	if found["Kapitel planen"] != 2 || found["Landing copy"] != 1 {
		t.Fatalf("quest tags not resolved: %v (%q)", found, m.message)
	}
}
