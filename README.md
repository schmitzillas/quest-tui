# Quest TUI

Local, keyboard-first goal planning and time tracking, inspired by Quest. Personal clean-room implementation, not affiliated with Quest.

## Requirements

- Go 1.26+ (required by the pinned Bubble Tea and Lip Gloss releases)
- Internet connection **once** to download Go module dependencies
- Terminal with UTF-8 support

## Installation

```sh
go mod tidy
go build -o quest ./cmd/quest
./quest
```

`go run ./cmd/quest` also works. Data is stored under `$XDG_DATA_HOME` (default `~/.local/share`) on Linux, `~/Library/Application Support` on macOS, and `%AppData%` on Windows. The file is `quest-tui/quest.db` in each location. Override the path with `QUEST_DB=/path/quest.db` or `quest --db /path/quest.db`.

### Windows: own window, icon and taskbar button

On Windows 11, a console program opens in Windows Terminal by default, so the taskbar shows the Terminal icon and groups Quest with every other terminal window. To give Quest its own window:

```powershell
quest.exe shortcut --icon C:\Path\To\quest.ico
```

This creates `Quest` in the Start menu. It starts Quest in its own console window (`conhost.exe`) with your icon and its own taskbar identity. To pin it, right-click the Start entry and choose "Pin to taskbar". Remove any older, self-made Quest shortcut. The icon is copied to `%AppData%\quest-tui\quest.ico`. A `quest.ico` next to `quest.exe` also works. Without an icon, the shortcut uses the icon of `quest.exe`.

Only one Quest window can be open at a time. Starting Quest again brings the open window to the front. CLI commands are not affected. Quest started inside Windows Terminal keeps the Terminal icon.

## Quick start

```sh
./quest quest add "My business"
./quest quest list
./quest add "Write intro tomorrow 09:00 45m #1"
./quest today
./quest add "Capture an unscheduled task"
./quest inbox
./quest task edit 2 --quest 1 --minutes 60
./quest task move 2 tomorrow
./quest focus start 1
./quest focus pause
./quest focus status
./quest focus resume
./quest focus stop
./quest review
./quest backup
```

### TUI keys

`1`–`6` views, `j/k` selection, `h/l` previous/next day, `i` inbox, `n` quick add (new quest in Quests), `e` or `Enter` edit, `Space` complete/reopen task or complete quest, `p` plan, `m` move, `f` start focus, `s` stop focus, `a` log minutes, `x` delete with confirmation, `/` or `Ctrl+K` global search, `:` command palette, `?` help, `q` quit.

The edit form supports Tab and Shift+Tab, arrow keys, Home/End, Ctrl+U, paste, Enter to save and Esc to cancel. Task fields include title, notes, date, start time, estimated minutes and quest. Clear the date to send a task back to the inbox.

Quick Add reads metadata at the end of the title. It accepts dates such as `today`, `heute`, `tomorrow`, `morgen`, `übermorgen` and `YYYY-MM-DD`, plus a start time, an estimate such as `45m` and a quest ID or one-word quest name such as `#1` or `#CS`. Add `--` after the title to keep trailing words literal, for example `Notes about tomorrow --`. Use a numeric ID for multi-word quest names in Quick Add. The edit form and CLI editing accept complete quest names.

CLI `quest add "Task"` saves to the inbox by default. Supply `--date tomorrow` as the final option or a date in the Quick Add text to schedule it. In Home and Plan, TUI capture defaults to the selected day. In Inbox, it defaults to unscheduled.

### Plan and Calendar

- **Plan (`2`)**: `h/l` selects a day, `[/]` moves by week, `j/k` selects a task, `J/K` changes its order, `m` moves it, and `r` configures recurrence. `i` opens the inbox.
- **Calendar (`3`)**: `h/l` selects a day, `j/k` selects a half-hour slot, and `[/]` moves by week. `n` creates a block for a task ID. `e` edits it, `m` opens its start time for changes, `o` cycles planned blocks in the same slot, `x` removes a block with confirmation, and `a` books actual work for an explicit time interval.
- Calendar intervals accept local `YYYY-MM-DD HH:MM` or RFC3339 with a UTC offset. Use the latter for repeated wall-clock times at the end of daylight saving time. A calendar block and the task's list date are independent.
- Recurrence accepts `daily`, `weekdays`, `weekly`, `monthly` and `off`. Monthly rules keep their original day and use the month's last day when necessary. Instances materialize through the displayed week or requested CLI date. Turning recurrence off preserves existing instances.

```sh
./quest task order 1 up
./quest task repeat 1 weekdays
./quest block add 1 "2026-11-18 09:00" "2026-11-18 10:00"
./quest block list 2026-11-18
./quest log 1 "2026-11-18 09:10" "2026-11-18 09:55"
```

### Focus

Select a task and press `f` to open Focus. Press `p` to pause or resume, `s` to save and stop, or `Space` to save and complete the task in one operation. `Esc` returns to Home and keeps the session active. To switch tasks, select a different task and press `F`. The current session is booked as the new one starts.

```sh
./quest focus 1
./quest focus pause
./quest focus status
./quest focus resume
./quest focus switch 2
./quest focus complete
```

A running session keeps counting while the app is closed. A paused session stays paused across restarts. Stopping saves each worked interval to the calendar and review. Tasks with an active session or tracked work are protected from deletion.

### Review and quest progress

Review (`6`) shows Quest Work, the weekly goal, daily and four-week trends, planned versus actual time and per-task estimates. Use `h/l` to browse weeks, `j/k` to scroll and `g` to edit the goal. The initial goal is 20 hours. In Quests (`5`), `v` opens task and time details, `e` edits the optional budget and icon, `Space` completes or reopens a quest and `z` archives or restores it.

```sh
./quest review
./quest review 2026-11-16
./quest review goal 12h30m
./quest quest edit 1 --budget 60h --icon "★"
./quest quest progress 1
```

Work is split at local midnight, including weeks with a daylight saving transition. An entry keeps its quest assignment when its task is moved to another quest after booking. Existing entries were attributed using their task's quest at migration time. Weekly planned time sums explicit blocks, plus dated estimates for tasks with zero blocks. Task rows compare the task's estimate to the actual time within the displayed week. Quest details show lifetime task time.

### Search and shortcuts

Open global search with `/` or `Ctrl+K`. Type part of a task title, quest name, view or command. Use the arrow keys to select a result, `Enter` to open it and `Esc` to close the palette. A task result selects the task on its planned day or in the inbox. A quest result opens its progress details. Use `:` to search only views and commands, and `?` for the full shortcut list.

## Architecture

- `internal/domain` business entities and validation
- `internal/storage` SQLite schema and persistence, shared by both UIs
- `internal/service` business-level quick entry parser
- `internal/tui` Bubble Tea v2 presentation and keyboard interaction
- `cmd/quest` CLI parser and executable entry point

## Implemented in the scaffold

- CLI: quests, tasks, completion, moving, deletion, persistent focus sessions, manual time tracking, review, structured output, export and SQLite backup/restore
- TUI: six navigable screens, daily tasks, week plan, calendar, persistent focus timer, quest list, weekly review, task capture and the global command palette
- Persistence: SQLite WAL, foreign keys and transactional schema versioning

## CLI automation and exports

Use `--json` before the command for machine-readable results. Successful mutations without a result return `{"ok":true}`. Errors go to stderr with a nonzero exit code.

```sh
./quest --json task list
./quest --json focus status
./quest --json review 2026-11-16
./quest export json > quest-data.json
./quest export csv > quest-data.csv
```

Both exports include tasks, quests, time blocks, work entries, recurrence rules and instances, focus sessions and segments, and settings. JSON groups records by table and includes the schema version. CSV uses a `table` column to identify each row. Use SQLite snapshots for restoring the application.

## Backup and restore

`quest backup` saves a timestamped SQLite snapshot beside the active database. You can also specify a destination. SQLite includes committed data from the WAL even while Quest is open.

```sh
./quest backup ./quest-snapshot.sqlite3
./quest --db ./quest-recovered.db restore ./quest-snapshot.sqlite3
./quest --db ./quest-recovered.db today
```

Restore validates and, when needed, migrates a copy before publishing it. It requires an unused destination path, so the existing database remains intact. Point `QUEST_DB` or `--db` at the recovered database to use it. Snapshot publication uses a filesystem that supports hard links. Quest runs locally without a server, account or telemetry.

## Roadmap

See the [implementation plan](docs/IMPLEMENTATION_PLAN.md). Corrections to already booked work, configurable keymaps and themes, and packaged releases are follow-ups.
