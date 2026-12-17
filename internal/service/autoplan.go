package service

import (
	"encoding/json"
	"fmt"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"sort"
	"time"
)

type Busy struct{ Start, End time.Time }
type Proposal struct {
	Revision    string
	Tasks       []domain.Task
	Waiting     []int64
	FreeMinutes int
}

func length(t domain.Task) int {
	if t.EstimateMin == 0 {
		return 30
	}
	return min(t.EstimateMin, 1440)
}
func (s Service) BusyTimes() ([]Busy, error) {
	value, e := s.DB.Setting("busy")
	if e != nil || value == "" {
		return nil, e
	}
	var b []Busy
	e = json.Unmarshal([]byte(value), &b)
	return b, e
}

// Plan schedules unfinished, unblocked work around fixed appointments.
func (s Service) Plan(day, now time.Time, roll bool) (Proposal, error) {
	var p Proposal
	key := day.Format(DayLayout)
	if key < now.In(day.Location()).Format(DayLayout) {
		return p, fmt.Errorf("choose today or a future date")
	}
	if e := s.DB.ExpandRecurrences(day); e != nil {
		return p, e
	}
	rev, e := s.DB.Revision()
	if e != nil {
		return p, e
	}
	p.Revision = rev
	tasks, e := s.DB.Tasks("")
	if e != nil {
		return p, e
	}
	blocked, e := s.DB.Blocked()
	if e != nil {
		return p, e
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, day.Location())
	end := start.Add(8 * time.Hour)
	busy, e := s.BusyTimes()
	if e != nil {
		return p, e
	}
	blocks, e := s.DB.PlannedBlocks(start.Add(-9*time.Hour), end.Add(7*time.Hour))
	if e != nil {
		return p, e
	}
	fixed := map[int64]bool{}
	for _, b := range blocks {
		busy = append(busy, Busy{b.Start, b.End})
		fixed[b.TaskID] = true
	}
	var queue []domain.Task
	for _, t := range tasks {
		if t.Day == "" || t.Day > key || fixed[t.ID] {
			continue
		}
		if t.Day == key && t.StartAt != "" {
			a, e := time.ParseInLocation("2006-01-02 15:04", key+" "+t.StartAt, day.Location())
			if e != nil {
				return p, e
			}
			busy = append(busy, Busy{a, a.Add(time.Duration(length(t)) * time.Minute)})
			continue
		}
		if t.Done || t.Day < key && (!roll || t.Recurring) {
			continue
		}
		if len(blocked[t.ID]) > 0 {
			p.Waiting = append(p.Waiting, t.ID)
			continue
		}
		queue = append(queue, t)
	}
	sort.SliceStable(queue, func(i, j int) bool {
		if queue[i].Priority != queue[j].Priority {
			return queue[i].Priority > queue[j].Priority
		}
		return queue[i].Day < queue[j].Day
	})
	var occupied [480]bool
	for _, b := range append(busy, Busy{start, now}) {
		if !b.End.After(start) || !b.Start.Before(end) {
			continue
		}
		lo := max(0, int(b.Start.Sub(start)/time.Minute))
		hi := min(480, int((b.End.Sub(start)-1)/time.Minute)+1)
		for i := lo; i < hi; i++ {
			occupied[i] = true
		}
	}
	for _, t := range queue {
		n, run := length(t), 0
		for i, taken := range occupied {
			if taken {
				run = 0
				continue
			}
			run++
			if run == n {
				for j := i + 1 - n; j <= i; j++ {
					occupied[j] = true
				}
				t.Day = key
				t.StartAt = start.Add(time.Duration(i+1-n) * time.Minute).Format("15:04")
				p.Tasks = append(p.Tasks, t)
				break
			}
		}
		if run < n {
			p.Waiting = append(p.Waiting, t.ID)
		}
	}
	for _, taken := range occupied {
		if !taken {
			p.FreeMinutes++
		}
	}
	return p, nil
}
