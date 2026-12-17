package main

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/schmitzillas/quest-tui/internal/domain"
	"github.com/schmitzillas/quest-tui/internal/service"
	"github.com/schmitzillas/quest-tui/internal/storage"
	"github.com/schmitzillas/quest-tui/internal/tui"
)

// version is set at build time with -ldflags "-X main.version=v1.2.3".
var version = "dev"
var errWindowLaunched = errors.New("Mission launched in a separate console")
var errAlreadyRunning = errors.New("quest is already running")

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "quest:", err)
		os.Exit(1)
	}
}
func run(args []string) error {
	fs := flag.NewFlagSet("quest", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	jsonOutput := fs.Bool("json", false, "emit JSON for command results")
	dbPath := fs.String("db", "", "SQLite database file (defaults to platform data directory)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			usage()
			return nil
		}
		return err
	}
	rest := fs.Args()
	if len(rest) > 0 && (rest[0] == "help" || rest[0] == "--help" || rest[0] == "-h") {
		usage()
		return nil
	}
	if len(rest) > 0 && (rest[0] == "version" || rest[0] == "--version") {
		if *jsonOutput {
			return (&commandOutput{json: true}).encode(map[string]string{"version": buildVersion()})
		}
		fmt.Println("quest", buildVersion())
		return nil
	}
	explicitDB := *dbPath
	if len(rest) > 0 && rest[0] == "shortcut" {
		return shortcutCommand(rest[1:], explicitDB)
	}
	if *dbPath == "" {
		var err error
		*dbPath, err = storage.DefaultPath()
		if err != nil {
			return err
		}
	}
	out := &commandOutput{json: *jsonOutput}
	if len(rest) > 0 && rest[0] == "restore" {
		if len(rest) != 2 {
			return fmt.Errorf("usage: quest --db NEW_DATABASE restore BACKUP")
		}
		if err := storage.Restore(rest[1], *dbPath); err != nil {
			return err
		}
		return out.saved("Restored", *dbPath)
	}
	if out.json && (len(rest) == 0 || rest[0] == "tui") {
		return fmt.Errorf("--json requires a CLI command")
	}
	if len(rest) == 0 || rest[0] == "tui" {
		release, err := prepareAppWindow(args)
		defer release()
		if errors.Is(err, errAlreadyRunning) || errors.Is(err, errWindowLaunched) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	info, _ := os.Stat(*dbPath)
	db, err := storage.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	if info != nil && info.Size() > 0 && os.Getenv("MISSION_BACKUP") != "off" {
		if e := db.DailyBackup(*dbPath, time.Now()); e != nil {
			fmt.Fprintln(os.Stderr, "Mission backup:", e)
		}
	}
	if len(rest) == 0 {
		return tui.Run(db)
	}
	err = command(service.Service{DB: db}, out, *dbPath, rest)
	if err == nil && out.json && !out.written {
		return out.encode(map[string]bool{"ok": true})
	}
	return err
}

func command(svc service.Service, out *commandOutput, dbPath string, rest []string) error {
	db := svc.DB
	cmd := rest[0]
	p := rest[1:]
	switch cmd {
	case "plan", "depends", "unblock", "blocked", "template", "busy", "sync", "git-link":
		return toolsCommand(svc, out, cmd, p)
	case "tui":
		return tui.Run(db)
	case "today", "tasks":
		day := time.Now().Format("2006-01-02")
		if len(p) > 0 {
			day = p[0]
		}
		if !domain.ValidDay(day) {
			return fmt.Errorf("invalid date %q (use YYYY-MM-DD)", day)
		}
		date, err := time.ParseInLocation(service.DayLayout, day, time.Local)
		if err != nil {
			return err
		}
		return out.tasks(svc.Tasks(day, date))
	case "inbox":
		return out.tasks(db.Inbox())
	case "task":
		if len(p) == 0 {
			return fmt.Errorf("usage: quest task list | edit ID | done ID | undone ID | move ID DATE | delete ID")
		}
		switch p[0] {
		case "list":
			return out.tasks(svc.Tasks("", time.Now()))
		case "repeat", "order":
			if len(p) != 3 {
				return fmt.Errorf("usage: quest task repeat ID RULE | order ID up|down")
			}
			id, err := strconv.ParseInt(p[1], 10, 64)
			if err != nil {
				return err
			}
			if p[0] == "repeat" {
				return svc.SetRecurrence(id, p[2])
			}
			switch p[2] {
			case "up":
				return db.ReorderTask(id, -1, false)
			case "down":
				return db.ReorderTask(id, 1, false)
			default:
				return fmt.Errorf("order direction must be up or down")
			}
		case "edit":
			return editTask(svc, p[1:])
		case "done", "undone", "move", "delete":
			return action(svc, out, p[0], p[1:])
		default:
			return fmt.Errorf("unknown task subcommand %q", p[0])
		}
	case "add":
		if len(p) == 0 {
			return fmt.Errorf("usage: quest add TITLE [today|tomorrow|HH:MM|30m|#questID]")
		}
		var day string
		if len(p) >= 2 && p[len(p)-2] == "--date" {
			var err error
			day, err = service.ParseDay(p[len(p)-1], time.Now())
			if err != nil {
				return err
			}
			p = p[:len(p)-2]
		}
		id, err := svc.QuickAdd(strings.Join(p, " "), day)
		return out.created("Created task", id, err)
	case "block":
		return blockCommand(svc, out, p)
	case "done", "undone", "move", "delete", "focus", "log":
		return action(svc, out, cmd, p)
	case "quest":
		if len(p) == 0 {
			return fmt.Errorf("usage: quest quest add NAME | list | complete ID")
		}
		switch p[0] {
		case "add":
			if len(p) < 2 {
				return fmt.Errorf("quest name required")
			}
			id, err := db.AddQuest(strings.Join(p[1:], " "))
			return out.created("Created quest", id, err)
		case "list", "progress":
			return questProgress(svc, out, p[1:])
		case "edit":
			return editQuest(db, p[1:])
		case "complete", "reopen", "archive", "restore":
			if len(p) != 2 {
				return fmt.Errorf("quest ID required")
			}
			id, err := strconv.ParseInt(p[1], 10, 64)
			if err != nil {
				return err
			}
			switch p[0] {
			case "complete":
				return db.CompleteQuest(id)
			case "reopen":
				return db.ReopenQuest(id)
			default:
				return db.ArchiveQuest(id, p[0] == "archive")
			}
		default:
			return fmt.Errorf("unknown quest subcommand %q", p[0])
		}
	case "review":
		return reviewCommand(svc, out, p)
	case "export":
		return exportCommand(db, out, p)
	case "backup":
		return backupCommand(db, out, dbPath, p)
	case "theme":
		if len(p) == 0 {
			value, err := db.Setting("theme")
			if err != nil {
				return err
			}
			if value == "" {
				value = "auto"
			}
			if out.json {
				return out.encode(map[string]string{"theme": value})
			}
			fmt.Println(value)
			return nil
		}
		switch p[0] {
		case "auto", "neon", "terminal", "mono":
			value := p[0]
			if value == "auto" {
				value = ""
			}
			if err := db.SetSetting("theme", value); err != nil {
				return err
			}
			if out.json {
				return out.encode(map[string]bool{"ok": true})
			}
			fmt.Println("Theme", p[0])
			return nil
		default:
			return fmt.Errorf("usage: quest theme [auto|neon|terminal|mono]")
		}
	case "lang":
		if len(p) == 0 {
			lang, err := db.Setting("language")
			if err != nil {
				return err
			}
			if lang == "" {
				lang = "auto"
			}
			if out.json {
				return out.encode(map[string]string{"language": lang})
			}
			fmt.Println(lang)
			return nil
		}
		switch p[0] {
		case "de", "en", "auto":
			value := p[0]
			if value == "auto" {
				value = ""
			}
			if err := db.SetSetting("language", value); err != nil {
				return err
			}
			if out.json {
				return out.encode(map[string]bool{"ok": true})
			}
			fmt.Println("Language", p[0])
			return nil
		default:
			return fmt.Errorf("usage: quest lang [de|en|auto]")
		}
	default:
		return fmt.Errorf("unknown command %q (see quest help)", cmd)
	}
}
func blockCommand(svc service.Service, out *commandOutput, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: quest block list [DATE] | add TASK START END | edit ID TASK START END | delete ID")
	}
	switch args[0] {
	case "list":
		now := time.Now()
		if len(args) == 2 {
			day, err := service.ParseDay(args[1], now)
			if err != nil {
				return err
			}
			now, err = time.ParseInLocation(service.DayLayout, day, time.Local)
			if err != nil {
				return err
			}
		} else if len(args) != 1 {
			return fmt.Errorf("usage: quest block list [DATE]")
		}
		week := domain.WeekStart(now)
		items, err := svc.DB.CalendarItems(week, week.AddDate(0, 0, 7))
		if err != nil {
			return err
		}
		if out.json {
			return out.encode(nonNil(items))
		}
		for _, item := range items {
			kind := "planned"
			if item.Actual {
				kind = "actual"
			}
			fmt.Printf("%s #%d · task #%d · %s → %s · %s\n", kind, item.ID, item.TaskID,
				item.Start.Local().Format(time.RFC3339), item.End.Local().Format(time.RFC3339), item.Title)
		}
		return nil
	case "add", "edit":
		var id int64
		if args[0] == "edit" {
			if len(args) != 5 {
				return fmt.Errorf("usage: quest block edit ID TASK START END")
			}
			var err error
			id, err = strconv.ParseInt(args[1], 10, 64)
			if err != nil || id <= 0 {
				return fmt.Errorf("invalid block ID")
			}
			args = args[1:]
		}
		if len(args) != 4 {
			return fmt.Errorf("usage: quest block add TASK START END")
		}
		id, err := svc.SaveBlock(id, args[1], args[2], args[3], time.Local)
		return out.created("Saved block", id, err)
	case "delete":
		if len(args) != 2 {
			return fmt.Errorf("usage: quest block delete ID")
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return err
		}
		return svc.DB.DeleteBlock(id)
	default:
		return fmt.Errorf("unknown block subcommand %q", args[0])
	}
}

func editQuest(db *storage.DB, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: quest quest edit ID [--name NAME] [--description TEXT] [--color HEX]")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return err
	}
	quests, err := db.Quests()
	if err != nil {
		return err
	}
	for _, quest := range quests {
		if quest.ID != id {
			continue
		}
		fs := flag.NewFlagSet("quest edit", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.StringVar(&quest.Name, "name", quest.Name, "quest name")
		fs.StringVar(&quest.Description, "description", quest.Description, "quest description")
		fs.StringVar(&quest.Color, "color", quest.Color, "quest color")
		fs.StringVar(&quest.Icon, "icon", quest.Icon, "quest icon")
		budget := fs.String("budget", strconv.Itoa(quest.BudgetMin), "time budget (e.g. 20h)")

		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return fmt.Errorf("unexpected edit argument %q", fs.Arg(0))
		}
		minutes, err := service.ParseMinutes(*budget)
		if err != nil {
			return err
		}
		if minutes > domain.MaxBudgetMinutes {
			return fmt.Errorf("quest budget is too large")
		}
		quest.BudgetMin = int(minutes)
		return db.UpdateQuest(quest)
	}
	return fmt.Errorf("quest %d does not exist", id)
}

func editTask(svc service.Service, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: quest task edit ID [--title TITLE] [--notes NOTES] [--date DATE] [--time HH:MM] [--minutes N] [--quest ID]")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return err
	}
	task, err := svc.DB.Task(id)
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("task edit", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&task.Title, "title", task.Title, "task title")
	fs.StringVar(&task.Notes, "notes", task.Notes, "task notes")
	date := fs.String("date", task.Day, "planned day")
	fs.StringVar(&task.StartAt, "time", task.StartAt, "planned start time")
	fs.IntVar(&task.EstimateMin, "minutes", task.EstimateMin, "estimated minutes")
	var quest string
	if task.QuestID != nil {
		quest = strconv.FormatInt(*task.QuestID, 10)
	}
	fs.StringVar(&quest, "quest", quest, "quest ID, name, or empty to unlink")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected edit argument %q", fs.Arg(0))
	}
	task.Day, err = service.ParseDay(*date, time.Now())
	if err != nil {
		return err
	}
	if task.Day == "" {
		task.StartAt = ""
	}
	task.QuestID, err = svc.ResolveQuest(quest)
	if err != nil {
		return err
	}
	return svc.DB.UpdateTask(task)
}

func focusCommand(db *storage.DB, out *commandOutput, args []string) error {
	usageError := fmt.Errorf("usage: quest focus [start] ID | switch ID | pause | resume | stop [--at TIME] | complete [--at TIME] | discard | status")
	if len(args) == 3 && (args[0] == "stop" || args[0] == "complete") && args[1] == "--at" {
		session, err := db.ActiveFocus()
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("no active focus session")
		}
		if err != nil {
			return err
		}
		at, err := service.ParseEndTime(args[2], session.StartedAt, time.Now(), time.Local)
		if err != nil {
			return err
		}
		seconds, err := db.StopFocusAt(session.ID, at, args[0] == "complete")
		if err != nil {
			return err
		}
		if out.json {
			return out.encode(map[string]int64{"seconds": seconds})
		}
		fmt.Println("Tracked", domain.HumanDuration(seconds), "until", at.Local().Format(service.ClockLayout))
		return nil
	}
	if len(args) == 1 && args[0] == "discard" {
		err := db.DiscardFocus(0)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("no active focus session")
		}
		return err
	}
	if len(args) == 0 || len(args) > 2 {
		return usageError
	}
	if args[0] == "start" {
		if len(args) != 2 {
			return usageError
		}
		return startFocus(db, args[1])
	}
	if args[0] == "switch" {
		if len(args) != 2 {
			return usageError
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || id <= 0 {
			return fmt.Errorf("invalid task ID %q", args[1])
		}
		err = db.SwitchFocus(id, 0)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("no active focus session")
		}
		return err
	}
	if len(args) != 1 {
		return usageError
	}
	switch args[0] {
	case "pause", "resume", "stop", "complete":
		action := domain.FocusAction(args[0])
		seconds, err := db.ChangeFocus(action, 0)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("no active focus session")
		}
		if err == nil && (action == domain.FocusStop || action == domain.FocusComplete) {
			if out.json {
				return out.encode(map[string]int64{"seconds": seconds})
			}
			fmt.Println("Tracked", domain.HumanDuration(seconds))
		}
		return err
	case "status":
		session, err := db.ActiveFocus()
		if errors.Is(err, sql.ErrNoRows) {
			if out.json {
				return out.encode(nil)
			}
			fmt.Println("No active focus session")
			return nil
		}
		if err != nil {
			return err
		}
		elapsed := session.Elapsed(time.Now())
		if out.json {
			return out.encode(struct {
				ID             int64     `json:"id"`
				TaskID         int64     `json:"task_id"`
				StartedAt      time.Time `json:"started_at"`
				Paused         bool      `json:"paused"`
				ElapsedSeconds int64     `json:"elapsed_seconds"`
			}{session.ID, session.TaskID, session.StartedAt, session.Paused(), int64(elapsed / time.Second)})
		}
		state := "Running"
		if session.Paused() {
			state = "Paused"
		}
		fmt.Printf("%s task #%d since %s · worked %s\n", state, session.TaskID,
			session.StartedAt.Local().Format(time.RFC3339), elapsed.Truncate(time.Second))
		return nil
	default:
		if _, err := strconv.ParseInt(args[0], 10, 64); err != nil {
			return usageError
		}
		return startFocus(db, args[0])
	}
}

func startFocus(db *storage.DB, arg string) error {
	id, err := strconv.ParseInt(arg, 10, 64)
	if err != nil || id <= 0 {
		return fmt.Errorf("invalid task ID %q", arg)
	}
	return db.StartFocus(id)
}

func action(svc service.Service, out *commandOutput, cmd string, p []string) error {
	db := svc.DB
	if cmd == "focus" {
		return focusCommand(db, out, p)
	}
	if cmd == "log" && len(p) > 0 && (p[0] == "list" || p[0] == "edit" || p[0] == "delete") {
		return logCommand(db, out, p)
	}
	if len(p) == 0 {
		return fmt.Errorf("task id required")
	}
	id, err := strconv.ParseInt(p[0], 10, 64)
	if err != nil {
		return err
	}
	switch cmd {
	case "done":
		return db.SetDone(id, true)
	case "undone":
		return db.SetDone(id, false)
	case "delete":
		return db.DeleteTask(id)
	case "move":
		if len(p) < 2 {
			return fmt.Errorf("usage: quest move ID YYYY-MM-DD")
		}
		return svc.MoveTask(id, p[1])
	case "log":
		if len(p) < 2 {
			return fmt.Errorf("usage: quest log ID MINUTES")
		}
		if len(p) == 3 {
			from, to, err := service.ParseInterval(p[1], p[2], time.Local)
			if err != nil {
				return err
			}
			return db.LogInterval(id, from, to)
		}
		n, e := strconv.Atoi(strings.TrimSuffix(p[1], "m"))
		if e != nil {
			return e
		}
		return db.LogTime(id, n)
	}
	return nil
}
func (out *commandOutput) tasks(tasks []domain.Task, err error) error {
	if err != nil {
		return err
	}
	if out.json {
		return out.encode(nonNil(tasks))
	}
	for _, task := range tasks {
		printTask(task)
	}
	if len(tasks) == 0 {
		fmt.Println("No tasks")
	}
	return nil
}

func printTask(t domain.Task) {
	mark := " "
	if t.Done {
		mark = "x"
	}
	tag := ""
	if t.QuestName != "" {
		tag = " #" + t.QuestName
	}
	fmt.Printf("[%s] %d %-5s %s%s\n", mark, t.ID, t.StartAt, t.Title, tag)
}
func usage() {
	fmt.Print(`Quest TUI — local, keyboard-first productivity

  quest                         Open terminal app
  quest today [YYYY-MM-DD]      List tasks
  quest inbox                   List unscheduled tasks
  quest add "Task" [--date DATE]
  quest add "Task morgen 09:00 45m #1"
  quest task list               List all tasks
  quest task edit ID --title TITLE
  quest task order ID up|down
  quest task repeat ID daily|weekdays|weekly|monthly|off
  quest block list [DATE]       Show the selected week
  quest block add TASK START END
  quest block edit ID TASK START END
  quest block delete ID
  quest quest add "My project"  Create a quest
  quest quest list              List quests
  quest quest edit ID --name NAME
  quest quest complete ID       Complete quest
  quest done ID                 Finish task
  quest undone ID               Reopen task
  quest move ID YYYY-MM-DD      Move task
  quest delete ID               Delete task
  quest focus [start] ID        Start timer
  quest focus switch ID         Save the current timer and start another
  quest focus pause             Pause timer
  quest focus resume            Resume timer
  quest focus complete          Save time and finish task
  quest focus stop              Stop timer and log
  quest focus status            Show active timer
  quest log ID MINUTES          Log manual time
  quest log list [DATE]         List booked work of a day with entry IDs
  quest log edit ENTRY START END  Correct booked work
  quest log delete ENTRY        Delete booked work
  quest focus stop --at 17:30   Stop a forgotten timer at the real end
  quest focus discard           Drop the timer without booking time
  quest review [DATE]           Show weekly review
  quest review goal [20h]       Show or set the weekly Quest Work goal
  quest quest progress [ID]     Show total, weekly and task time
  quest version                 Show the version
  quest lang [de|en|auto]       Show or set the TUI language
  quest theme [auto|neon|terminal|mono]  Show or set the TUI colors
  quest export [json|csv]       Export all saved records
  quest plan DAY [--roll] [--apply]
  quest depends TASK REQUIRES | unblock TASK REQUIRES | blocked
  quest template save NAME ID | template use NAME DAY
  quest busy FILE.csv | sync SOURCE FILE.csv | git-link TASK [REF]
  quest backup [FILE]           Create a SQLite snapshot
  quest --db NEW restore FILE   Restore to an unused database path
  quest --json task list        Use JSON output for CLI commands
  quest --db /path/file.db ...  Override database path
  quest shortcut [--icon FILE]  Windows: Start menu entry with own window and icon
`)
}

// logCommand lists, corrects and deletes booked work entries.
func logCommand(db *storage.DB, out *commandOutput, args []string) error {
	switch args[0] {
	case "list":
		day := time.Now()
		if len(args) > 1 {
			parsed, err := service.ParseDay(args[1], time.Now())
			if err != nil || parsed == "" {
				return fmt.Errorf("usage: quest log list [YYYY-MM-DD|today]")
			}
			day, _ = time.ParseInLocation(service.DayLayout, parsed, time.Local)
		}
		y, mo, d := day.Date()
		from := time.Date(y, mo, d, 0, 0, 0, 0, time.Local)
		entries, err := db.WorkEntries(from, from.AddDate(0, 0, 1))
		if err != nil {
			return err
		}
		if out.json {
			return out.encode(nonNil(entries))
		}
		if len(entries) == 0 {
			fmt.Println("No booked work on", from.Format(service.DayLayout))
		}
		for _, e := range entries {
			fmt.Printf("%5d  %s – %s  %8s  #%d %s\n", e.ID, e.Start.Local().Format(service.ClockLayout),
				e.End.Local().Format(service.ClockLayout), domain.HumanDuration(e.Seconds), e.TaskID, e.Title)
		}
		return nil
	case "edit":
		if len(args) != 4 {
			return fmt.Errorf("usage: quest log edit ENTRY START END")
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid entry ID %q", args[1])
		}
		start, end, err := service.ParseInterval(args[2], args[3], time.Local)
		if err != nil {
			return err
		}
		if _, err := db.UpdateWorkEntry(id, start, end); err != nil {
			return err
		}
		return nil
	case "delete":
		if len(args) != 2 {
			return fmt.Errorf("usage: quest log delete ENTRY")
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid entry ID %q", args[1])
		}
		if _, err := db.DeleteWorkEntry(id); err != nil {
			return err
		}
		return nil
	}
	return fmt.Errorf("usage: quest log list [DATE] | edit ENTRY START END | delete ENTRY")
}

// buildVersion prefers the release version set with -ldflags. Otherwise it uses what
// the Go toolchain recorded: the module version for `go install …@ref` (for example
// v0.1.1-0.20261201183520-4bd299f93b2f) or the Git commit of a local build.
func buildVersion() string {
	if version != "dev" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var revision, modified string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			if setting.Value == "true" {
				modified = ", modified"
			}
		}
	}
	if revision == "" {
		return version
	}
	return fmt.Sprintf("dev (%s%s)", revision[:min(7, len(revision))], modified)
}

func shortcutCommand(args []string, explicitDB string) error {
	fs := flag.NewFlagSet("shortcut", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	icon := fs.String("icon", "", "path to an .ico file")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("usage: quest shortcut [--icon FILE.ico]")
	}
	var extra []string
	if explicitDB != "" {
		abs, err := filepath.Abs(explicitDB)
		if err != nil {
			return err
		}
		extra = []string{"--db", abs}
	}
	lnk, err := createShortcut(*icon, extra)
	if err != nil {
		return err
	}
	fmt.Println("Created", lnk)
	return nil
}
