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

// WorkEntry is one booked interval of work on a task.
type WorkEntry struct {
	ID      int64     `json:"id"`
	TaskID  int64     `json:"task_id"`
	Title   string    `json:"title"`
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Seconds int64     `json:"seconds"`
}

// LongFocus is how long a timer may run before stopping asks for the real end.
const LongFocus = 4 * time.Hour

// SuspiciousWork marks booked entries the review points out for checking.
const SuspiciousWork = 8 * time.Hour
