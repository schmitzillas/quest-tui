package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
	"github.com/schmitzillas/quest-tui/internal/storage"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func toolsCommand(s service.Service, out *commandOutput, cmd string, a []string) error {
	db := s.DB
	usage := fmt.Errorf("invalid %s arguments, see quest help", cmd)
	switch cmd {
	case "depends", "unblock":
		if len(a) != 2 {
			return usage
		}
		id, e := strconv.ParseInt(a[0], 10, 64)
		if e != nil {
			return e
		}
		need, e := strconv.ParseInt(a[1], 10, 64)
		if e != nil {
			return e
		}
		return db.Dependency(id, need, cmd == "unblock")
	case "blocked":
		if len(a) != 0 {
			return usage
		}
		b, e := db.Blocked()
		if e != nil {
			return e
		}
		if out.json {
			return out.encode(b)
		}
		for id, needs := range b {
			fmt.Printf("#%d ← %v\n", id, needs)
		}
		return nil
	case "plan":
		if len(a) < 1 {
			return usage
		}
		day, e := time.ParseInLocation(service.DayLayout, a[0], time.Local)
		if e != nil {
			return e
		}
		var roll, apply bool
		for _, flag := range a[1:] {
			switch flag {
			case "--roll":
				roll = true
			case "--apply":
				apply = true
			default:
				return usage
			}
		}
		plan, e := s.Plan(day, time.Now(), roll)
		if e != nil {
			return e
		}
		if apply {
			if e = db.Batch(plan.Revision, plan.Tasks, "plan"); e != nil {
				return e
			}
		}
		if out.json {
			return out.encode(plan)
		}
		for _, t := range plan.Tasks {
			fmt.Printf("%s #%d %q\n", t.StartAt, t.ID, t.Title)
		}
		fmt.Printf("Free: %d min · Waiting: %v · Applied: %v\n", plan.FreeMinutes, plan.Waiting, apply)
		return nil
	case "template":
		if len(a) != 3 || a[1] == "" {
			return usage
		}
		key := "template:" + a[1]
		switch a[0] {
		case "save":
			id, e := strconv.ParseInt(a[2], 10, 64)
			if e != nil {
				return e
			}
			t, e := db.Task(id)
			if e != nil {
				return e
			}
			data, e := json.Marshal(domain.Task{Title: t.Title, Notes: t.Notes, EstimateMin: t.EstimateMin, Priority: t.Priority, QuestID: t.QuestID, StartAt: t.StartAt})
			if e != nil {
				return e
			}
			return db.SetSetting(key, string(data))
		case "use":
			data, e := db.Setting(key)
			if e != nil {
				return e
			}
			if data == "" {
				return fmt.Errorf("unknown template")
			}
			var t domain.Task
			if e = json.Unmarshal([]byte(data), &t); e != nil {
				return e
			}
			t.Day, e = service.ParseDay(a[2], time.Now())
			if e != nil {
				return e
			}
			id, e := db.AddTask(t)
			return out.created("Task", id, e)
		}
	case "git-link":
		if len(a) < 1 || len(a) > 2 {
			return usage
		}
		id, e := strconv.ParseInt(a[0], 10, 64)
		if e != nil {
			return e
		}
		ref := "HEAD"
		if len(a) == 2 {
			ref = a[1]
		}
		b, e := exec.Command("git", "rev-parse", "--verify", "--end-of-options", ref+"^{commit}").Output()
		if e != nil {
			return fmt.Errorf("cannot resolve local Git commit: %w", e)
		}
		hash := strings.TrimSpace(string(b))
		if !regexp.MustCompile("^[0-9a-f]{40,64}$").MatchString(hash) {
			return fmt.Errorf("invalid commit")
		}
		line := "git:" + hash
		result, e := db.Conn.Exec("UPDATE tasks SET notes=CASE WHEN instr(notes,?)>0 THEN notes ELSE trim(notes || char(10) || ?,char(10)) END WHERE id=?", line, line, id)
		if e != nil {
			return e
		}
		if n, e := result.RowsAffected(); e != nil || n != 1 {
			return fmt.Errorf("task not found")
		}
		if out.json {
			return out.encode(map[string]string{"commit": hash})
		}
		fmt.Println(line)
		return nil
	case "busy", "sync":
		if cmd == "busy" && len(a) != 1 || cmd == "sync" && len(a) != 2 {
			return usage
		}
		f, e := os.Open(a[len(a)-1])
		if e != nil {
			return e
		}
		defer f.Close()
		r := csv.NewReader(f)
		r.FieldsPerRecord = 2
		if cmd == "sync" {
			r.FieldsPerRecord = 5
		}
		records, e := r.ReadAll()
		if e != nil {
			return e
		}
		var busy []service.Busy
		var tasks []storage.ExternalTask
		for i, row := range records {
			if cmd == "busy" {
				start, e := time.Parse(time.RFC3339, row[0])
				if e != nil {
					return e
				}
				end, e := time.Parse(time.RFC3339, row[1])
				if e != nil || !end.After(start) {
					return fmt.Errorf("invalid interval on row %d", i+1)
				}
				busy = append(busy, service.Busy{Start: start, End: end})
			} else {
				minutes, e := strconv.Atoi(row[3])
				if e != nil {
					return e
				}
				done, e := strconv.ParseBool(row[4])
				if e != nil {
					return e
				}
				tasks = append(tasks, storage.ExternalTask{Key: row[0], Title: row[1], Day: row[2], Minutes: minutes, Done: done})
			}
		}
		if cmd == "sync" {
			return db.SyncTasks(a[0], tasks)
		}
		data, e := json.Marshal(busy)
		if e != nil {
			return e
		}
		return db.SetSetting("busy", string(data))
	}
	return usage
}
