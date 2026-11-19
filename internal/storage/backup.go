package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func (d *DB) Backup(destination string) error {
	return publishSnapshot(destination, func(staged string) error {
		return vacuumSnapshot(d.Conn, staged)
	})
}

// Restore publishes a validated copy at a previously unused database path.
func Restore(source, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("backup must be a non-empty SQLite file")
	}
	uri, err := sqliteURI(source)
	if err != nil {
		return err
	}
	conn, err := sql.Open("sqlite", uri+"?mode=ro&_pragma=busy_timeout(5000)&_pragma=trusted_schema(0)")
	if err != nil {
		return err
	}
	defer conn.Close()
	return publishSnapshot(destination, func(staged string) error {
		if err := vacuumSnapshot(conn, staged); err != nil {
			return fmt.Errorf("read backup: %w", err)
		}
		return validateSnapshot(staged)
	})
}

func vacuumSnapshot(conn *sql.DB, destination string) error {
	_, err := conn.Exec(`VACUUM main INTO ?`, destination)
	return err
}

func publishSnapshot(destination string, write func(string) error) error {
	if destination == "" || destination == ":memory:" {
		return fmt.Errorf("choose a destination file")
	}
	path, err := filepath.Abs(destination)
	if err != nil {
		return err
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); err == nil {
			return fmt.Errorf("destination already exists: %s", path+suffix)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), ".quest-snapshot-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	staged := filepath.Join(dir, "snapshot.db")
	if err := write(staged); err != nil {
		return err
	}
	if err := os.Chmod(staged, 0600); err != nil {
		return err
	}
	file, err := os.OpenFile(staged, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	err = file.Sync()
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}

	// Link publishes in one step and fails if another process created the destination.
	if err := os.Link(staged, path); err != nil {
		return fmt.Errorf("publish snapshot: %w", err)
	}
	return nil
}

func validateSnapshot(path string) error {
	uri, err := sqliteURI(path)
	if err != nil {
		return err
	}
	conn, err := sql.Open("sqlite", uri+"?mode=rw&_pragma=foreign_keys(1)&_pragma=trusted_schema(0)&_txlock=immediate")
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	var version int
	if err := conn.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > len(migrations) {
		return fmt.Errorf("unsupported backup schema version %d", version)
	}
	// Require the original application tables before migrations can create anything.
	for _, table := range []string{"quests", "tasks", "time_entries", "recurrence_rules", "settings"} {
		var count int
		if err := conn.QueryRow(`SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
			return err
		}
		if count != 1 {
			return fmt.Errorf("backup is missing Quest table %q", table)
		}
	}
	if _, err := conn.Exec(`PRAGMA journal_mode=DELETE`); err != nil {
		return err
	}
	if err := migrate(conn); err != nil {
		return fmt.Errorf("migrate backup: %w", err)
	}
	if err := verifyExportSchema(conn); err != nil {
		return fmt.Errorf("invalid Quest backup: %w", err)
	}
	var result string
	if err := conn.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("backup failed integrity check: %s", result)
	}
	rows, err := conn.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return fmt.Errorf("backup contains invalid foreign keys")
	}
	return rows.Err()
}
