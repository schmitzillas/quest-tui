package main

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMachineOutputAndCompleteExports(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "test.db")
	invoke := func(args ...string) string {
		t.Helper()
		return captureOutput(t, append([]string{"--db", db}, args...)...)
	}
	var created map[string]int
	if err := json.Unmarshal([]byte(invoke("--json", "add", "Write, edit and review")), &created); err != nil || created["id"] != 1 {
		t.Fatalf("add output = %+v, error = %v", created, err)
	}
	invoke("log", "1", "15m")
	invoke("focus", "1")
	invoke("focus", "pause")
	var focus struct {
		TaskID int  `json:"task_id"`
		Paused bool `json:"paused"`
	}
	if err := json.Unmarshal([]byte(invoke("--json", "focus", "status")), &focus); err != nil || focus.TaskID != 1 || !focus.Paused {
		t.Fatalf("focus output = %+v, error = %v", focus, err)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal([]byte(invoke("export", "json")), &data); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"tasks", "quests", "time_entries", "focus_sessions", "focus_segments", "time_blocks", "settings", "recurrence_rules", "recurrence_occurrences"} {
		if len(data[table]) == 0 {
			t.Errorf("missing %s from export", table)
		}
	}
	var entries []struct{ Seconds int }
	if err := json.Unmarshal(data["time_entries"], &entries); err != nil || len(entries) != 1 || entries[0].Seconds != 900 {
		t.Fatalf("invalid entries = %+v, error = %v", entries, err)
	}
	rawCSV := invoke("export", "csv")
	rows, err := csv.NewReader(strings.NewReader(rawCSV)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows[1:] {
		if row[0] == "tasks" {
			for i, column := range rows[0] {
				if column == "title" && row[i] == "Write, edit and review" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("CSV omitted the task title")
	}
	backup := filepath.Join(dir, "backup.db")
	invoke("backup", backup)
	restored := filepath.Join(dir, "restored.db")
	captureOutput(t, "--db", restored, "restore", backup)
	if got := captureOutput(t, "--db", restored, "export", "json"); got != invoke("export", "json") {
		t.Fatal("CLI restore changed exported state")
	}
}

func captureOutput(t *testing.T, args ...string) string {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stdout-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	old := os.Stdout
	os.Stdout = file
	defer func() { os.Stdout = old }()
	if err := run(args); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	data, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
