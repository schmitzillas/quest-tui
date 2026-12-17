# Mission

Mission uses the `quest` command and preserves the existing Quest TUI data paths.

Local, keyboard-first goal planning and time tracking, inspired by Quest. Personal clean-room implementation, not affiliated with Quest.

## Planning and shortcuts

Open the command palette with Ctrl+K. Search for tasks, quests or commands. On an empty first launch, Enter opens an editable sample and Esc skips it.

| Keys | Action |
| --- | --- |
| Ctrl+P | Preview the selected day. Enter applies the proposal, Esc cancels. The preview names tasks it could not place and why. |
| Ctrl+R | Also consider overdue unfinished tasks, excluding past recurring occurrences. |
| M (Alt+M), B (Ctrl+B) | Mark tasks in Home or Plan (▪ next to the task), then open batch actions: `m` moves them with the usual move dialog, `#` assigns a quest with the quest picker, `x` deletes them after confirmation and `c` clears the marks. |
| Z (Ctrl+Z) | Enter Zen mode for the active focus or start the selected task. Space pauses or resumes. Esc leaves the timer running. |
| Ctrl+Y | Filter open tasks by week, short duration, positive priority or blockers. Press `s` then 6–9 to save the current title search. Press 6–9 to recall it. |
| Ctrl+G | Open the weekly review: weekly totals, quest time and estimates against actual time. |

Home shows how much of the day is planned against eight hours less imported appointments, and lists the inbox below the day's tasks. Blocked tasks show ⊘ and what they wait for. Planning fills 09:00–17:00 local time, prioritizing higher priority and then older dates. It skips past minutes, scheduled blocks, imported events and blocked tasks. An unknown duration uses 30 minutes. Tasks that do not fit remain pending. Batch moves clear start times and leave independent calendar blocks intact. Batch changes and auto-planning are transactional. Moves, quest changes and applied plans can be undone with `u`; batch deletion cannot.

Imported appointments appear as ░ Busy in the timeline and calendar.

### Local integrations

```sh
quest plan 2027-01-15 --roll          # preview
quest plan 2027-01-15 --roll --apply  # recalculate and apply
quest depends 2 1                    # task 2 waits for task 1
quest blocked
quest unblock 2 1                    # remove before deleting either task
quest template save writing 1
quest template use writing tomorrow
quest git-link 1 HEAD                # append a local commit hash to task notes
quest busy meetings.csv
quest sync personal tasks.csv
```

Git links use the current repository. Book time on the linked task using focus or log. The task determines the quest. Calendar import replaces the previous busy list. Use headerless CSV with RFC 3339 start and end, e.g. `2027-01-15T10:00:00+01:00,2027-01-15T11:00:00+01:00`. An empty file clears the list.

Task sync is a one-way import. Use headerless CSV with stable external key, title, optional date, minutes and completion flag, e.g. `ext-1,Write draft,2027-01-15,45,false`. Repeat with the same source name to merge. Missing rows are retained. Conflicting edits cancel the whole import. No background network access is needed.

### Automatic snapshots

On startup with an existing database, Mission saves a daily snapshot under `<database>.backups/` and keeps seven dates. Reserve that folder for Mission. A backup failure prints a warning and allows startup. Set `MISSION_BACKUP=off` to opt out. Use `quest --db NEW_DATABASE restore SNAPSHOT` to recover.

## Download

Ready-made builds for Windows, macOS and Linux are on the [releases page](https://github.com/schmitzillas/quest-tui/releases). Each release lists which file to pick and the first-run steps (the binaries are not code-signed). Check downloads against `SHA256SUMS`.

- **Windows**: `install.cmd` in the zip installs Mission for your user and adds a Start menu entry that opens Mission in its own window with its own taskbar button, a Windows Terminal profile with the Mission icon, plus `quest` on the `PATH`. `install.cmd -Uninstall` removes it.
- **macOS**: the archive contains `Mission.app`, a launcher with the Mission icon for Launchpad, Spotlight and the Dock that opens Mission in Terminal (or the terminal named in `~/.config/mission/terminal`).
- **Linux**: `make install-desktop` adds a launcher with the icon (see below).

Icons are generated from `assets/mission.svg` with `scripts/icons.sh`, including the Windows resources (`cmd/quest/rsrc_windows_*.syso`, made with go-winres) that give `quest.exe` its icon in Explorer.

Maintainers publish a release by pushing a version tag: `git tag v0.1.0 && git push origin v0.1.0`. GitHub Actions runs the tests on Linux and Windows, builds the archives (macOS ones are cross-compiled and not tested on a Mac) with `scripts/dist.sh` and creates the release. `make dist VERSION=v0.1.0` builds the same archives locally.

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

### App launcher and icon (Linux)

```sh
make install-desktop   # installs ~/.local/bin/quest, the Mission icon and a launcher
```

The launcher opens your default terminal (`xdg-terminal-exec`) with the app ID `org.omarchy.mission`, so app launchers, window switchers and taskbars show the Mission icon (`assets/mission.svg`) instead of the terminal's, and the window is titled "Mission". On Omarchy, find it with Super+Space. `make uninstall-desktop` removes it.

### Windows: own window, icon and taskbar button

On Windows 11, a console program opens in Windows Terminal by default, so the taskbar shows the Terminal icon and groups Mission with every other terminal window. The Start menu entry from `install.cmd` avoids that: it opens Mission in its own console window (`conhost.exe`) with the Mission icon and its own taskbar identity. To pin it, right-click Mission in the Start menu and choose "Pin to taskbar".

Without the installer, `quest.exe shortcut` creates the same Start menu entry for the `quest.exe` it runs from. The icon is `mission.ico` next to `quest.exe`, otherwise `%AppData%\quest-tui\mission.ico`, otherwise the icon embedded in `quest.exe`. `quest.exe shortcut --icon FILE.ico` copies another icon to `%AppData%\quest-tui\mission.ico`.

Only one Mission window can be open at a time. Starting Mission again brings the open window to the front. CLI commands are not affected. Starting `quest.exe` or `quest tui` in Windows Terminal, including the Mission profile, opens a dedicated console with the Mission icon. A visible classic console uses the icon in place. Set `$env:MISSION_IN_PLACE = "1"` in PowerShell to stay in a shared terminal instead. In that mode the taskbar retains the terminal host’s icon.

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

### Language

The TUI speaks English and German. It follows `QUEST_LANG`, then the stored setting, then your locale (`LANG`). Set it permanently with `quest lang de` (or `en`, `auto`), or toggle it from the command palette (`:` → Language). Dates use German day and month names in German mode, and quests are called „Missionen“.

### Colors

- **neon** (default on dark terminals): the truecolor teal/orange look.
- **terminal**: only the 16 ANSI colors and no background fills, so your terminal theme (for example an Omarchy theme) decides the colors and light backgrounds work.
- **mono**: no colors at all. Bold, reverse video and distinct glyphs (█ quest, ▒ other, ┊ plan, · empty) carry the meaning.

`NO_COLOR` with any non-empty value always selects mono. Otherwise `QUEST_THEME`, then the stored setting decide. In automatic mode the app asks the terminal for its background color and switches from neon to terminal colors on a light background. Set it with `quest theme auto|neon|terminal|mono` or cycle it from the command palette (`:` → Colors).

### Weekly review

Review (`6`) is a dashboard: tiles for Quest Work against the weekly goal, planned versus actual time, the Quest Work share and the change against the previous week; a column chart per weekday (worked time stacked as quest and other, planned time beside it); hours per quest in quest colors; a four-week trend; and the tasks whose actual time differs most from their estimate. `h/l` browses weeks, `j/k` scrolls on small terminals, `g` sets the goal.

Press `y` in Review for the **year**: twelve small months where every day shows two tiny bars, orange for quest work and teal for other work (scaled to the busiest day; `·` means no work). `h/l` moves by day, `j/k` by week, `[/]` by year. `Enter` or a click opens that day in the calendar's day view, ready to check or correct its entries. A summary shows the year's totals, days with work and the busiest day.

### TUI keys

Every key means the same in every view. `?` lists the keys of the current view first, then the global ones.

- **Everywhere**: `1`–`6` or `Tab` switch views, `/` or `Ctrl+K` search, `:` commands, `t` today, `i` inbox, `f` focus on the selected task, `F` switch focus, `s` stop focus, `u` undo the last change, `N` new quest, `Esc` back, `q` quit.
- **Lists (Home, Inbox, Plan)**: `j/k` select, `h/l` day, `[/]` week, `n` new, `e` or `Enter` edit, `Space` done/reopen, `m` move with a day picker, `J/K` reorder, `r` repeat, `a` log minutes, `x` delete.
- **Mouse**: click tabs, the focus timer and any key hint in the status bar. Click a task to select it and click again to open it; click its circle to complete it. In Plan, click a day or the inbox heading. In Calendar, click a cell to move the cursor; click it again to edit its block or plan one there. Click a task in the sidebar to plan it at the cursor. Pickers, the command palette, the day picker, form fields and `y/N` prompts are clickable, and the wheel scrolls. Turn the mouse off from the command palette (`:` → Mouse) to select text in the terminal; holding Shift while selecting usually works too.
- **Deleting** asks `y/N`. `u` undoes deletes (task with its blocks and recurrence), completion, moves, edits, reorders, block changes and quest status, up to 30 steps back. Logged time and recurrence changes are not undoable.

A running focus timer is shown in the top bar of every view. Status messages disappear after a few seconds. The timeline and calendar open on working hours (07:00–20:00). Long blocks are labelled once and continue as a bar. Work booked during a planned block does not count as a conflict, only overlapping planned blocks do. Quests that keep the default color get distinct colors from the neon theme (orange, teal, amber and more). Set your own with `quest quest edit 1 --color "#4FA3FF"`.

The edit form supports Tab and Shift+Tab, arrow keys, Home/End, Ctrl+U, paste, Enter to save and Esc to cancel. Task fields include title, notes, date, start time, estimated minutes and quest. Clear the date to send a task back to the inbox.

**Choosing quests**: press `#` on a task (Home, Inbox, Plan, Calendar) to pick its quest from a list with colors, icons and budget use; the first entry removes the quest, `u` undoes. In the edit form, `#` in the quest field opens the same list. While typing a new task, `#web` shows matching quests below the prompt; `Tab` inserts the ID, and a unique partial name is resolved on save even without `Tab`.

Quick Add reads metadata at the end of the title. It accepts dates such as `today`, `heute`, `tomorrow`, `morgen`, `übermorgen` and `YYYY-MM-DD`, plus a start time, an estimate such as `45m` and a quest ID or one-word quest name such as `#1` or `#CS`. Add `--` after the title to keep trailing words literal, for example `Notes about tomorrow --`. Use a numeric ID for multi-word quest names in Quick Add. The edit form and CLI editing accept complete quest names.

CLI `quest add "Task"` saves to the inbox by default. Supply `--date tomorrow` as the final option or a date in the Quick Add text to schedule it. In Home and Plan, TUI capture defaults to the selected day. In Inbox, it defaults to unscheduled.

### Plan and Calendar

- **Plan (`2`)**: `h/l` selects a day, `[/]` moves by week, `j/k` selects a task, `J/K` changes its order, `m` moves it, and `r` configures recurrence. `i` moves the selection into the inbox column; `m` there moves the task onto the selected day and `l` or `i` returns to the days. From 130 columns the inbox column is always visible.
- **Calendar (`3`)**: `h/l` selects a day, `j/k` selects a row, and `[/]` moves by week. `z` switches between 30, 60 and 15 minutes per row. `n` opens a task list (unplanned tasks of the day first, then planned ones, the inbox and other days). Type to filter, `Enter` plans a block at the cursor with the task's estimate, or one row without an estimate. An inbox task planned this way moves to that day. `J/K` moves the selected block by one row, `+/-` changes its length and `H/L` moves it by a day. `m` moves it to another day with the day picker, `e` edits it in a form, `o` cycles planned blocks in the same row, `Space` completes its task, `x` removes it after `y`, and `a` picks a task and books actual work. `d` toggles a day view with full titles, times and quests. In day view (from 80 columns) and in week view from 140 columns, a sidebar lists the day's tasks that are not yet planned.
- **Moving tasks**: `m` opens a day picker in the status bar, starting at tomorrow (or the selected day from the Plan inbox). `h/l` and `[/]` change the day, `t` today, `T` tomorrow, `w` next Monday, `i` inbox, `Enter` confirms. `a` on Home asks for minutes, e.g. `45` or `1h30m`.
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

### Correcting booked time

Forgot to stop a timer? Three ways to fix it:

- **While stopping**: when a running timer has gone for more than 4 hours or since an earlier day, `s` (or `Space` in Focus) asks when you really stopped. Enter a time such as `17:30` (on the day it started), a full date and time, or `now` to book everything. `Ctrl+X` discards the timer without booking anything.
- **In the calendar**: worked time (`◆`) is selectable like planned blocks; `o` cycles through all entries in a row. `e` corrects start and end, `J/K`, `H/L` and `+/-` move and resize, `x` deletes after `y`, and `u` undoes. A second click on a cell opens the entry.
- **From the review**: entries longer than 8 hours are listed at the top; `c` or a click opens them in the calendar.

```sh
./quest log list 2026-11-30                 # booked work with entry IDs
./quest log edit 12 "2026-11-30 09:00" "2026-11-30 17:30"
./quest log delete 12
./quest focus stop --at 17:30                # or: complete --at, discard
```

Deleting all booked time of a task makes the task deletable again.

### Review and quest progress

Review (`6`) shows Quest Work, the weekly goal, daily and four-week trends, planned versus actual time and per-task estimates. Use `h/l` to browse weeks, `j/k` to scroll and `g` to edit the goal. The initial goal is 20 hours. In Quests (`5`), `v` or `Enter` opens task and time details, `e` edits the optional budget and icon, `Space` completes or reopens a quest and `x` archives or restores it. Both can be undone with `u`.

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

See the [implementation plan](docs/IMPLEMENTATION_PLAN.md). Configurable keymaps and an audit log of time corrections are follow-ups.
