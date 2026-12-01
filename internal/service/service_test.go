package service

import (
	"testing"
	"time"
)

func TestQuickAddDatesAndMetadata(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 0, 0, 0, time.FixedZone("CET", 3600))
	task, tag, err := parseQuickAdd("Healthscore auswerten morgen 09:00 90m #CS", "", now)
	if err != nil || task.Title != "Healthscore auswerten" || task.Day != "2027-01-01" ||
		task.StartAt != "09:00" || task.EstimateMin != 90 || tag != "#CS" {
		t.Fatalf("task = %+v, tag = %q, error = %v", task, tag, err)
	}
	for _, line := range []string{"Draft heute morgen", "Draft tomorrow 25:10", "Draft 2026-02-30", "Draft 09:00", "Draft #A #B"} {
		if _, _, err := parseQuickAdd(line, "", now); err == nil {
			t.Errorf("accepted %q", line)
		}
	}
	task, _, err = parseQuickAdd("Notes about tomorrow --", "", now)
	if err != nil || task.Title != "Notes about tomorrow" || task.Day != "" {
		t.Fatalf("literal inbox title: task = %+v, error = %v", task, err)
	}
}

func TestParseInstantDST(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"2026-03-29 02:30", "2026-10-25 02:30"} {
		if _, err := ParseInstant(value, berlin); err == nil {
			t.Errorf("accepted ambiguous or missing wall time %q", value)
		}
	}
	first, err := ParseInstant("2026-10-25T02:30:00+02:00", berlin)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ParseInstant("2026-10-25T02:30:00+01:00", berlin)
	if err != nil || second.Sub(first) != time.Hour {
		t.Fatalf("offset disambiguation = %s, %v", second.Sub(first), err)
	}
}

func TestParseEndTime(t *testing.T) {
	loc := time.UTC
	start := time.Date(2026, 11, 30, 9, 12, 0, 0, loc)
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, loc)
	for input, want := range map[string]time.Time{
		"17:30":            time.Date(2026, 11, 30, 17, 30, 0, 0, loc),
		"07:45":            time.Date(2026, 12, 1, 7, 45, 0, 0, loc), // before the start time: next day
		"2026-11-30 12:00": time.Date(2026, 11, 30, 12, 0, 0, 0, loc),
		"jetzt":            now,
		"23:00":            time.Date(2026, 11, 30, 23, 0, 0, 0, loc),
	} {
		got, err := ParseEndTime(input, start, now, loc)
		if err != nil || !got.Equal(want) {
			t.Errorf("%q: got %v %v, want %v", input, got, err, want)
		}
	}
	if got, _ := ParseEndTime("09:00", start, time.Date(2026, 11, 30, 10, 0, 0, 0, loc), loc); !got.Equal(time.Date(2026, 11, 30, 10, 0, 0, 0, loc)) {
		t.Errorf("an end after now is capped at now: %v", got)
	}
	if _, err := ParseEndTime("2026-11-29 10:00", start, now, loc); err == nil {
		t.Error("an end before the start must fail")
	}
	if _, err := ParseEndTime("kaffee", start, now, loc); err == nil {
		t.Error("garbage must fail")
	}
}
