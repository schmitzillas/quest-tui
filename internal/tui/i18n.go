package tui

import (
	"os"
	"regexp"
	"strings"
	"time"
)

// language is "en" or "de". The TUI runs one program, so package state is enough.
var language = "en"

// setLanguage chooses the UI language: QUEST_LANG, then the stored setting, then the locale.
func setLanguage(stored string) {
	for _, candidate := range []string{os.Getenv("QUEST_LANG"), stored, os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG")} {
		candidate = strings.ToLower(candidate)
		switch {
		case candidate == "":
			continue
		case strings.HasPrefix(candidate, "de"):
			language = "de"
		default:
			language = "en"
		}
		return
	}
	language = "en"
}

// T translates an English UI string; unknown strings stay English.
func T(s string) string {
	if language == "de" {
		if translated, ok := german[s]; ok {
			return translated
		}
	}
	return s
}

// errText translates known error messages from the lower layers.
func errText(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if language == "de" {
		for english, translated := range germanErrors {
			if strings.Contains(msg, english) {
				return translated
			}
		}
	}
	return msg
}

var (
	weekdayNames = strings.NewReplacer(
		"Monday", "Montag", "Tuesday", "Dienstag", "Wednesday", "Mittwoch", "Thursday", "Donnerstag",
		"Friday", "Freitag", "Saturday", "Samstag", "Sunday", "Sonntag",
		"January", "Januar", "February", "Februar", "March", "März", "May", "Mai", "June", "Juni",
		"July", "Juli", "October", "Oktober", "December", "Dezember")
	shortNames  = regexp.MustCompile(`\b(Mon|Tue|Wed|Thu|Fri|Sat|Sun|Mar|May|Oct|Dec)\b`)
	shortGerman = map[string]string{
		"Mon": "Mo", "Tue": "Di", "Wed": "Mi", "Thu": "Do", "Fri": "Fr", "Sat": "Sa", "Sun": "So",
		"Mar": "Mär", "May": "Mai", "Oct": "Okt", "Dec": "Dez",
	}
)

// localDate formats t with an English layout and translates names and order for German.
func localDate(t time.Time, layout string) string {
	if language != "de" {
		return t.Format(layout)
	}
	if german, ok := germanLayouts[layout]; ok {
		layout = german
	}
	out := t.Format(layout)
	full := weekdayNames.Replace(out)
	if full != out {
		return full
	}
	return shortNames.ReplaceAllStringFunc(out, func(name string) string { return shortGerman[name] })
}

var germanLayouts = map[string]string{
	"Monday, January 02": "Monday, 02. January",
	"Monday, 02 January": "Monday, 02. January",
	"Mon 02 Jan":         "Mon 02. Jan",
	"02 Jan":             "02. Jan",
}

var germanErrors = map[string]string{
	"task title cannot be empty":                        "Der Titel darf nicht leer sein",
	"day must be YYYY-MM-DD":                            "Datum bitte als JJJJ-MM-TT",
	"choose a date before setting a start time":         "Erst ein Datum wählen, dann eine Startzeit",
	"time must be HH:MM":                                "Uhrzeit bitte als HH:MM",
	"estimate cannot be negative":                       "Die Schätzung darf nicht negativ sein",
	"choose a task and an interval of up to seven days": "Aufgabe und Zeitraum bis sieben Tage wählen",
	"end must be after start":                           "Das Ende muss nach dem Start liegen",
	"enter whole minutes or a duration such as":         "Ganze Minuten oder eine Dauer wie 20h oder 1h30m eingeben",
	"task has tracked time or an active focus session":  "Die Aufgabe hat erfasste Zeit oder einen laufenden Fokus",
	"weekly goal must be between":                       "Das Wochenziel muss zwischen 1 Minute und 168 Stunden liegen",
	"invalid local time":                                "Ungültige Zeit (JJJJ-MM-TT HH:MM)",
	"ambiguous local time":                              "Mehrdeutige Zeit wegen Zeitumstellung (mit Offset angeben)",
	"specify only one date":                             "Bitte nur ein Datum angeben",
	"no rows in result set":                             "Nicht gefunden",
	"invalid date":                                      "Ungültiges Datum",
	"quest name cannot be empty":                        "Der Missionsname darf nicht leer sein",
}

var german = map[string]string{
	// Planning tools, Focus picker and Quests columns
	"    … %d more": "    … %d weitere", "%d marked · B batch actions": "%d markiert · B Mehrfachaktionen", "%d open": "%d offen",
	"%d tasks": "%d Aufgaben", "%d tasks changed · u undo": "%d Aufgaben geändert · u rückgängig", "%d tasks deleted": "%d Aufgaben gelöscht",
	"%s free after planning": "danach %s frei", "15 minutes or less": "15 Minuten oder weniger",
	"Delete %d tasks? This cannot be undone.":      "%d Aufgaben löschen? Das lässt sich nicht rückgängig machen.",
	"Includes unfinished tasks from earlier days.": "Mit unerledigten Aufgaben früherer Tage.", "Marks cleared": "Markierungen entfernt",
	"No active focus session.": "Kein laufender Fokus.", "No tasks": "Keine Aufgaben", "No tasks marked": "Keine Aufgaben markiert",
	"Not planned": "Nicht eingeplant", "Nothing open today. Plan a task on Home or Plan, then press f.": "Heute ist nichts offen. Aufgabe auf Start oder Plan anlegen, dann f drücken.",
	"Open · next": "Offen · nächste", "Proposal": "Vorschlag", "Save the current search „%s“": "Aktuelle Suche „%s“ speichern",
	"Saved searches": "Gespeicherte Suchen", "Start with": "Beginnen mit", "This week": "Diese Woche",
	"Total": "Gesamt", "apply": "übernehmen", "archived": "archiviert", "auto-plan day": "Tag automatisch planen",
	"back, timer keeps running": "zurück, Timer läuft weiter", "batch actions on marked tasks": "Mehrfachaktionen für markierte Aufgaben",
	"clear marks": "Markierungen löschen", "does not fit into 09:00–17:00": "passt nicht in 09:00–17:00", "mark for batch actions": "für Mehrfachaktionen markieren",
	"nothing open": "nichts offen", "planned %s of %s free": "verplant %s von %s frei", "reschedule overdue tasks": "überfällige Aufgaben neu planen",
	"sample task": "Beispielaufgabe", "saved filters": "gespeicherte Filter", "search": "Suche", "skip": "überspringen", "slot": "Platz",
	"start focus": "Fokus starten", "waits for ": "wartet auf ", "weekly review": "Wochenrückblick", "zen focus": "Zen-Modus",
	"Apply": "Übernehmen", "Quests": "Missionen", "Save search": "Suche speichern", "%d marked: batch actions": "%d markiert: Mehrfachaktionen", "„%s“ in slot 6–9": "„%s“ auf Platz 6–9",
	"Busy":          "Belegt",
	"Auto-plan day": "Tag automatisch planen", "Batch actions": "Mehrfachaktionen", "Mark task": "Aufgabe markieren", "Reschedule overdue tasks": "Überfällige Aufgaben neu planen", "Saved filters": "Gespeicherte Filter", "Weekly trends": "Wochentrends", "Welcome": "Willkommen", "Zen focus": "Zen-Modus",
	"Plan your first day": "Plane deinen ersten Tag", "Enter to edit a sample task": "Enter zum Bearbeiten einer Beispielaufgabe", "Plan my week": "Meine Woche planen", "Mark tasks first": "Zuerst Aufgaben markieren", "High priority": "Hohe Priorität", "Blocked": "Blockiert", "Save current search": "Aktuelle Suche speichern", "free": "frei", "Waiting": "Wartend", "Nothing to schedule": "Keine Aufgaben einzuplanen", "Week     Planned / Actual     Difference": "Woche    Plan / Ist     Differenz", "Estimate / Actual": "Schätzung / Ist", "No undo": "Nicht rückgängig zu machen",
	// Views
	"HOME": "START", "PLAN": "PLAN", "CALENDAR": "KALENDER", "FOCUS": "FOKUS", "QUESTS": "MISSIONEN", "REVIEW": "RÜCKBLICK",
	"View": "Ansicht", "Command": "Befehl", "Task": "Aufgabe", "Quest": "Mission",

	// Status messages
	"Saved": "Gespeichert", "Saved · u undo": "Gespeichert · u rückgängig", "Added · u undo": "Hinzugefügt · u rückgängig",
	"Cancelled": "Abgebrochen", "Deleted · u undo": "Gelöscht · u rückgängig", "Block deleted · u undo": "Block gelöscht · u rückgängig",
	"Nothing to undo": "Nichts rückgängig zu machen", "Undone: ": "Rückgängig: ", "Undo failed: ": "Rückgängig fehlgeschlagen: ",
	"Moved to ": "Verschoben auf ", " · u undo": " · u rückgängig", "%s %s · u undo": "%s %s · u rückgängig",
	"%s  %s–%s · u undo": "%s  %s–%s · u rückgängig", "Tracked ": "Erfasst: ",
	"No active focus session": "Kein laufender Fokus", "No planned block here": "Hier ist kein geplanter Block",
	"No planned block here · n plans one":                               "Hier ist kein Block · n plant einen",
	"A block needs at least a few minutes":                              "Ein Block braucht mindestens ein paar Minuten",
	"Zoom: %d minutes per row":                                          "Zoom: %d Minuten pro Zeile",
	"Planned %s  %s–%s · J/K move · +/- length":                         "Geplant: %s  %s–%s · J/K verschieben · +/- Länge",
	"This block comes from the task's start time · e on Home clears it": "Dieser Block stammt aus der Startzeit der Aufgabe · mit e auf Start entfernen",
	"Minutes worked on %s, e.g. 45 or 1h30m":                            "Gearbeitete Zeit an %s, z. B. 45 oder 1h30m",
	"Enter whole minutes or a duration such as 20h":                     "Ganze Minuten oder eine Dauer wie 20h",
	"daily / weekdays / weekly / monthly / off":                         "daily / weekdays / weekly / monthly / off (täglich / werktags / wöchentlich / monatlich / aus)",
	"enter a valid task ID":                                             "Bitte eine gültige Aufgaben-ID eingeben", "enter more than zero minutes": "Bitte mehr als null Minuten eingeben",
	"estimate must be a whole number of minutes": "Die Schätzung muss eine ganze Minutenzahl sein",
	"quest budget is too large":                  "Das Missionsbudget ist zu groß",
	"Delete task %q?":                            "Aufgabe %q löschen?", "Delete block %q %s?": "Block %q %s löschen?",
	" yes · any other key cancels": " ja · jede andere Taste bricht ab",
	"Done":                         "Erledigt", "Reopened": "Wieder geöffnet", "Completed": "Abgeschlossen", "Archived": "Archiviert", "Restored": "Wiederhergestellt",
	"done": "erledigt", "reopened": "wieder geöffnet", "delete ": "löschen: ", "move ": "verschieben: ", "edit ": "bearbeiten: ",
	"delete block": "Block löschen", "move block": "Block verschieben", "resize block": "Blocklänge ändern", "edit block": "Block bearbeiten",
	"plan block": "Block planen", "reorder": "Reihenfolge", "new task": "neue Aufgabe",
	"complete": "abschließen", "reopen": "wieder öffnen", "archive": "archivieren", "restore": "wiederherstellen",

	// Prompts and forms
	"NEW TASK": "NEUER TASK", "NEW QUEST": "NEUE MISSION", "FILTER": "FILTER", "WEEKLY GOAL": "WOCHENZIEL", "REPEAT": "WIEDERHOLEN", "LOG": "ZEIT",
	"   Enter save · Esc cancel": "   Enter speichern · Esc abbrechen",
	"EDIT TASK":                  "TASK BEARBEITEN", "EDIT QUEST": "MISSION BEARBEITEN", "PLANNED TIME BLOCK": "GEPLANTER BLOCK", "LOG WORK": "ARBEIT NACHTRAGEN",
	"Title": "Titel", "Notes": "Notizen", "Date (empty for inbox)": "Datum (leer = Inbox)", "Start (HH:MM)": "Start (HH:MM)",
	"Estimate (minutes)": "Schätzung (Minuten)", "Quest (ID or name)": "Mission (ID oder Name)", "Name": "Name",
	"Description": "Beschreibung", "Color": "Farbe", "Icon": "Symbol", "Time budget (0 clears)": "Zeitbudget (0 entfernt)",
	"Task ID": "Aufgaben-ID", "Start": "Start", "End": "Ende",

	// Key hints
	"next field": "nächstes Feld", "clear": "leeren", "save": "speichern", "cancel": "abbrechen", "help": "Hilfe", "more": "mehr",
	"select": "auswählen", "open": "öffnen", "close": "schließen", "scroll": "blättern", "filter": "filtern", "choose": "übernehmen",
	"type": "tippen", "day": "Tag", "week": "Woche", "today": "heute", "tomorrow": "morgen", "next week": "nächste Woche",
	"inbox": "Inbox", "move": "verschieben", "switch view": "Ansicht wechseln", "search tasks, quests, commands": "Aufgaben, Missionen, Befehle suchen",
	"command palette": "Befehlspalette", "jump to today / now": "zu heute / jetzt springen", "focus on selected task": "Fokus auf ausgewählte Aufgabe",
	"switch focus to selected task": "Fokus auf ausgewählte Aufgabe wechseln", "stop focus and save time": "Fokus stoppen und Zeit speichern",
	"undo last change": "letzte Änderung rückgängig", "new quest": "neue Mission", "back / cancel": "zurück / abbrechen", "quit": "beenden",
	"new": "neu", "edit": "bearbeiten", "focus": "Fokus", "log time": "Zeit nachtragen", "repeat": "wiederholen", "delete": "löschen",
	"undo": "rückgängig", "inbox column": "Inbox-Spalte", "back to days": "zurück zu den Tagen", "day view": "Tagesansicht",
	"week view": "Wochenansicht", "length": "Länge", "block ±day": "Block ±Tag", "zoom": "Zoom", "edit block ": "Block bearbeiten",
	"move block to day": "Block auf Tag verschieben", "task done": "Aufgabe erledigt", "log work": "Arbeit nachtragen",
	"next overlapping block": "nächster überlappender Block", "time": "Zeit", "pause/resume": "Pause/weiter",
	"save and complete": "speichern und abschließen", "save and stop": "speichern und stoppen", "home, timer keeps running": "Start, Timer läuft weiter",
	"back": "zurück", "details": "Details", "complete/reopen": "abschließen/öffnen", "archive/restore": "archivieren/zurückholen",
	"weekly goal": "Wochenziel", "this week": "diese Woche", " keys": " – Tasten", "Everywhere": "Überall",
	"KEYBOARD SHORTCUTS": "TASTENKÜRZEL",

	// Home
	"Inbox": "Inbox", "No unscheduled tasks. Press n to add one.": "Keine Aufgaben ohne Datum. Mit n anlegen.",
	"Today ": "Heute ", "  ·  Week ": "  ·  Woche ", "Quest work": "Missionsarbeit", "Other": "Sonstiges",
	"  Tasks %d–%d of %d": "  Aufgaben %d–%d von %d", "  No quest work. Press n to add.": "  Keine Missionsarbeit. Mit n anlegen.",
	"  No other tasks.": "  Keine weiteren Aufgaben.", "Timeline": "Zeitleiste", "  Nothing scheduled.": "  Nichts geplant.", "now ": "jetzt ",

	// Plan, calendar, picker, mover
	"INBOX %d": "INBOX %d", "  ·  Inbox %d ": "  ·  Inbox %d ", " planned   ": " geplant   ", " worked   ": " gearbeitet   ",
	" conflict   ": " Konflikt   ", " now": " jetzt", "   ·   %d min per row": "   ·   %d Min. pro Zeile", "Day view · ": "Tagesansicht · ",
	"! conflict": "! Konflikt", " · o next block": " · o nächster Block", " · free · n plans a block here": " · frei · n plant hier einen Block",
	"Not yet planned": "Noch nicht eingeplant", "+%d more": "+%d weitere", "Everything is planned ✓": "Alles eingeplant ✓",
	"  %d open": "  %d offen", " plans at ": " plant um ",
	"PLAN A BLOCK": "BLOCK PLANEN", "LOG WORKED TIME": "ARBEIT NACHTRAGEN", "Already planned": "Schon eingeplant", "Other days": "Andere Tage",
	"No open tasks match. Esc closes, n on Home adds one.": "Keine passenden offenen Aufgaben. Esc schließt, n auf Start legt eine an.",
	" (no estimate)": " (ohne Schätzung)", "MOVE": "VERSCHIEBEN", " (today)": " (heute)", " (tomorrow)": " (morgen)",

	// Focus
	"No active focus session.\n\nSelect a task on Home or Plan and press f.": "Kein laufender Fokus.\n\nAufgabe auf Start oder Plan wählen und f drücken.",
	"Running": "Läuft", "Paused": "Pausiert", "Task #%d": "Aufgabe #%d",

	// Quests and review
	"No quests. Press n to add one.": "Keine Missionen. Mit n anlegen.", " archived": " archiviert",
	"  #%d · %s week · %s total": "  #%d · %s Woche · %s gesamt", "Total ": "Gesamt ", "Week of %s  %s (%s vs previous)": "Woche ab %s  %s (%s ggü. Vorwoche)",
	"Previous week  ": "Vorwoche  ", "Budget  %s / %s (%d%%)": "Budget  %s / %s (%d%%)", "Completed ": "Abgeschlossen ", "Archived ": "Archiviert ",
	"WEEKLY REVIEW": "WOCHENRÜCKBLICK", "of %s goal": "von %s Ziel", "Planned → actual": "Geplant → Ist",
	"Quest share": "Missionsanteil", "vs previous week": "ggü. Vorwoche", "Previous week ": "Vorwoche ",
	"Daily work": "Arbeit pro Tag", "quest": "Mission", "other": "Sonstiges", "planned": "geplant",
	"Hours by quest": "Zeit pro Mission", "No quest work this week.": "Diese Woche noch keine Missionsarbeit.",
	"Four weeks": "Vier Wochen", "actual / planned · ▏ marks the plan": "Ist / geplant · ▏ markiert den Plan",
	"Estimate vs actual": "Schätzung vs. Ist", "No tasks with time this week.": "Diese Woche keine Aufgaben mit Zeit.",
	"Est.": "Schätz.", "Actual": "Ist",
	"No time tracked or planned this week. f starts a focus timer, a logs time.": "Diese Woche nichts erfasst oder geplant. f startet einen Fokus, a trägt Zeit nach.",
	"choose quest": "Mission wählen", "choose from list": "aus Liste wählen", "CHOOSE QUEST": "MISSION WÄHLEN",
	"No quest": "Keine Mission", "counts as other work": "zählt als Sonstiges", "current": "aktuell",
	"No matching active quest. N creates one.": "Keine passende aktive Mission. N legt eine an.", "insert": "übernehmen",
	"quest of ": "Mission von ", "%s has no quest · u undo": "%s hat keine Mission mehr · u rückgängig",
	"%s → %s · u undo": "%s → %s · u rückgängig",
	"yes":              "ja", "no": "nein", " · any other key cancels": " · andere Taste bricht ab",
	"Mouse on / off": "Maus an / aus", "Mouse on": "Maus an",
	"Mouse off · terminal text selection works again": "Maus aus · Text im Terminal markieren geht wieder",
	"Colors: neon / terminal / none":                  "Farben: Neon / Terminal / keine", "Colors: ": "Farben: ",
	"neon": "Neon", "terminal": "Terminal", "mono": "keine", "NO_COLOR is set · colors stay off": "NO_COLOR ist gesetzt · Farben bleiben aus",
	"next entry in this row": "nächster Eintrag in der Zeile", "correct worked time": "gearbeitete Zeit korrigiert",
	"delete worked time": "gearbeitete Zeit gelöscht", "Worked time deleted · u undo": "Gearbeitete Zeit gelöscht · u rückgängig",
	"Delete worked time %q %s (%s)?":                  "Gearbeitete Zeit %q %s (%s) löschen?",
	"Worked time: e corrects it, J/K and H/L move it": "Gearbeitete Zeit: e korrigiert, J/K und H/L verschieben",
	"Worked time: e corrects it, x deletes it":        "Gearbeitete Zeit: e korrigiert, x löscht",
	"! very long": "! sehr lang", "e correct · x delete": "e korrigieren · x löschen",
	"CORRECT WORKED TIME": "GEARBEITETE ZEIT KORRIGIEREN", "STOP FORGOTTEN TIMER": "VERGESSENEN TIMER STOPPEN",
	"Booked %s · correct start or end, x in the calendar deletes it": "Gebucht: %s · Start oder Ende korrigieren, x im Kalender löscht",
	"Worked until": "Gearbeitet bis", "The timer has been running since %s (%s).": "Der Timer läuft seit %s (%s).",
	"When did you really stop? Enter a time such as 17:30, or now to book everything.": "Bis wann hast du wirklich gearbeitet? Uhrzeit wie 17:30 eingeben, oder jetzt, um alles zu buchen.",
	"book until this time": "bis dahin buchen", "discard timer": "Timer verwerfen", "keep running": "weiterlaufen lassen",
	"Discard the timer without booking any time?": "Timer verwerfen, ohne Zeit zu buchen?", "Timer discarded · nothing booked": "Timer verworfen · nichts gebucht",
	" · correct it in the calendar if needed":   " · bei Bedarf im Kalender korrigieren",
	"The focus timer has been running since %s": "Der Fokus-Timer läuft seit %s", "s stops it and asks for the real end": "s stoppt ihn und fragt nach dem echten Ende",
	"%d entries longer than %s · check them in the calendar": "%d Einträge länger als %s · im Kalender prüfen", "click": "Klick",
	"1 entry longer than %s · check it in the calendar": "1 Eintrag länger als %s · im Kalender prüfen",
	"check long entries": "lange Einträge prüfen", "No long entries this week": "Keine langen Einträge diese Woche",
	"YEAR %d": "JAHR %d", "no work": "keine Arbeit", "Quest work %s  ·  Other %s  ·  %d days with work": "Missionsarbeit %s  ·  Sonstiges %s  ·  %d Tage mit Arbeit",
	"  ·  best day %s (%s)": "  ·  stärkster Tag %s (%s)", "no work booked": "keine Arbeit gebucht", " (quest %s, other %s)": " (Mission %s, Sonstiges %s)",
	"Enter or click opens the day": "Enter oder Klick öffnet den Tag", "open day": "Tag öffnen", "year": "Jahr", "week review": "Wochenrückblick",
	"active": "aktiv", "completed": "abgeschlossen",
	"Linked tasks · estimate / actual": "Verknüpfte Aufgaben · Schätzung / Ist", "Review error: ": "Fehler im Rückblick: ",

	// Palette
	"Search tasks, quests and commands": "Aufgaben, Missionen und Befehle suchen", "Commands": "Befehle", "No matches": "Keine Treffer",
	"New task": "Neue Aufgabe", "New quest": "Neue Mission", "Open inbox": "Inbox öffnen", "Go to today": "Zu heute",
	"Edit selection": "Auswahl bearbeiten", "Start or open focus": "Fokus starten oder öffnen", "Stop focus session": "Fokus stoppen",
	"Undo last change": "Letzte Änderung rückgängig", "Filter tasks in this view": "Aufgaben in dieser Ansicht filtern", "Keyboard shortcuts": "Tastenkürzel",
	"Language: English / Deutsch": "Sprache: Deutsch / English",
}
