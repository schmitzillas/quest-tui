package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/schmitzillas/quest-tui/internal/service"
	"github.com/schmitzillas/quest-tui/internal/storage"
)

func TestReviewGoalFromKeyboard(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "review.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now()
	m := model{db: db, svc: service.Service{DB: db}, day: now, now: now, width: 80, height: 20}
	if err := m.load(); err != nil {
		t.Fatal(err)
	}
	for _, msg := range []tea.Msg{
		tea.KeyPressMsg{Code: '6', Text: "6"},
		tea.KeyPressMsg{Code: 'g', Text: "g"},
		tea.PasteMsg{Content: "8h"},
		tea.KeyPressMsg{Code: tea.KeyEnter},
	} {
		next, _ := m.Update(msg)
		m = next.(model)
	}
	if m.weeklyReview.GoalSeconds != 8*3600 || !strings.Contains(m.View().Content, "8h") {
		t.Fatalf("goal did not update: %+v", m.weeklyReview)
	}
	previous, _ := m.Update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	if got := previous.(model).weeklyReview.Start; !got.Equal(m.weeklyReview.Start.AddDate(0, 0, -7)) {
		t.Fatalf("previous week starts %s", got)
	}
}
