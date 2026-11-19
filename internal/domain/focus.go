package domain

import "time"

type FocusSession struct {
	ID           int64
	TaskID       int64
	StartedAt    time.Time
	RunningSince time.Time
	Worked       time.Duration
}

func (s FocusSession) Paused() bool {
	return s.RunningSince.IsZero()
}

func (s FocusSession) Elapsed(now time.Time) time.Duration {
	if s.Paused() {
		return s.Worked
	}
	return s.Worked + max(0, now.Sub(s.RunningSince))
}

type FocusAction string

const (
	FocusPause    FocusAction = "pause"
	FocusResume   FocusAction = "resume"
	FocusStop     FocusAction = "stop"
	FocusComplete FocusAction = "complete"
)
