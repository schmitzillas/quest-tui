# Quest TUI — implementation plan

## Goals and success criteria

Personal, offline-first Quest-style TUI with a first-class CLI, a shared domain/service layer, and SQLite storage. Target platforms Linux and macOS, Windows as secondary. The six core views are Home, Plan, Calendar, Focus, Quests, Review. Keyboard-first and accessible on 80–120 column terminals.

## Phase 1 — repository audit and stabilization

| Component | Existing implementation | Remaining work |
|---|---|---|
| Domain and service | Task validation, civil dates, Monday-based weeks, duration display, Quick Add using English date tokens | Task editing and inbox, unambiguous German and English date parsing |
| SQLite | Tasks, quests, manual time, focus rows and a single-active-focus constraint | Dedicated focus sessions, recurrence generation, time blocks, durable reporting across task changes |
| CLI | Task and quest commands, focus start/stop/status, manual logging, review, partial JSON export | Task edit/list workflow, inbox, structured output, complete export and backup |
| TUI | Six views, task capture and completion, date navigation, basic review and timer | Task and quest editing, responsive planning, calendar blocks, palette and short-terminal navigation |

- [x] Matched the module's Go version to both pinned Charm releases (Go 1.26).
- [x] Introduced transactional schema versioning using `PRAGMA user_version`. Existing version-zero tables and records are retained.
- [x] Moved SQLite reads out of Focus and Review rendering and surfaced load errors.
- [x] Added SQLite persistence and migration tests and a CLI smoke test using temporary databases.
- [x] Verified the pinned module graph after the dependencies were downloaded in the local terminal. All packages pass tests and vet. Builds inside the restricted workspace use `-buildvcs=false` because its Git metadata is inaccessible.

Acceptance: clean full build and tests, CLI data persists across processes, and the TUI reads the same database. Phase 2 starts after this gate passes.

## Phase 2 — Home, tasks and quests

- [x] Capture unscheduled tasks in the CLI and TUI inbox and move them onto the calendar date.
- [x] Edit task title, notes, quest, date, time and estimate using the same repository validation.
- [x] Resolve German and English Quick Add dates, and reject conflicting dates and ambiguous quest names.
- [x] Edit quest name, description and color, and complete quests separately from their tasks.
- [x] Show stored work time on Home, with keyboard scrolling for Home, Inbox and Quests.
- [x] Confirm TUI deletions by typing the selected task ID.
- [x] Verify editing and scheduling with temporary-database CLI and TUI tests.

Task ordering, weekly navigation and time blocks continue in Phase 3. Quest budgets, historical progress and detailed reporting continue in Phase 5.

## Phase 3 — Plan, Calendar and recurrence

- [x] Navigate responsive weekly columns, select tasks per day, reorder tasks and move them between days.
- [x] Store independent task-linked blocks and render overlapping planned and actual intervals on a half-hour grid.
- [x] Create, edit, move and remove blocks from the calendar. Book actual time for a specified interval.
- [x] Parse local times and explicit offsets, rejecting missing or ambiguous wall times. Display intervals spanning midnight on both days.
- [x] Expand daily, weekday, weekly and monthly recurrences transactionally with persistent occurrence keys.
- [x] Verify reorder, recurrence idempotency after reopening, separate planned and actual intervals, DST validation and TUI block editing.

Review totals split booked intervals across local day and week boundaries.

## Phase 4 — Focus and time tracking

- [x] Persist focus sessions and worked segments, preserving earlier running timers during migration.
- [x] Start, pause, resume, stop, switch tasks and finish tasks from the CLI and keyboard.
- [x] Book only worked segments in one transaction, with at most one active session and at most one booking per segment.
- [x] Protect tracked time and active sessions from task deletion.
- [x] Display the current task, quest, elapsed time and pause state in a dedicated Focus view.
- [x] Test paused restart recovery, rollback on a failed switch, simultaneous stop, legacy migration and CLI/TUI lifecycles.

Running time includes elapsed wall time while the app is closed. Explicit pauses survive restarts. Booked time can be corrected and deleted from the calendar, the review and the CLI (with undo in the TUI); a persistent audit trail of corrections remains a follow-up.

## Phase 5 — Quest progress and weekly review

- [x] Add optional quest icons and budgets, completion timestamps, and archive, restore and reopen actions.
- [x] Store a configurable weekly Quest Work goal with a 20-hour default.
- [x] Share weekly calculations across CLI and TUI, with daily, per-quest and four-week comparisons.
- [x] Split work and blocks at local day boundaries, preserve booked quest attribution, and calculate planned versus actual time and task estimate deltas.
- [x] Show total and weekly quest hours, previous-week comparison and linked tasks.
- [x] Verify persisted goals and quest details, DST, crossing week boundaries, and attribution after a task is reassigned.

Existing booked entries get their initial quest attribution from the task at migration time. Exports, backup and restore continue in Phase 6.

## Phase 6 — CLI automation, data safety and usability

- [x] Add structured CLI results for read commands and mutations.
- [x] Export all saved application tables as JSON and CSV.
- [x] Back up a live SQLite database and validate recovery to an unused database path.
- [x] Add fuzzy search over tasks, quests, views and commands via `/` and `Ctrl+K`, plus command mode via `:`.
- [x] Add scrollable keyboard help and keep the interface within the measured terminal size.
- [x] Test export and restore round trips, paused sessions in snapshots, overwrite protection, keyboard navigation and narrow terminals.

Follow-ups from the original scaffold include configurable keymaps and themes, sample data, time corrections with an audit trail, and automated release packaging.

## Important design rules

1. Keep business logic independent of Bubble Tea and presentation.
2. Use repository transactions and migration versions for schema changes.
3. Store instants in UTC, local dates as user-visible civil dates.
4. Derive statistics from time entries, not mutable task estimates.
5. Preserve privacy: local-first, no telemetry, no remote account.
6. No unofficial Quest API or screen scraping required.

## Quick manual smoke test

```sh
export QUEST_DB="$(mktemp -d)/quest.db"
go mod tidy
go test ./...
go build -o quest ./cmd/quest
./quest quest add "Personal project"
./quest add "Draft outline today 09:00 30m #1"
./quest today
./quest focus start 1
./quest focus status
./quest focus stop
./quest log 1 15
./quest review
./quest --json task list
./quest export csv
./quest backup "$QUEST_DB.snapshot"
./quest --db "$QUEST_DB.recovered" restore "$QUEST_DB.snapshot"
./quest
```

Current scope: verified foundation, Home, Inbox, task and quest management, Plan, Calendar, persistent Focus weekly review, global search, complete exports and SQLite recovery.
