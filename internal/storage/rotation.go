package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// DailyBackup keeps the most recent seven distinct startup dates.
func (d *DB) DailyBackup(path string, now time.Time) error {
	dir := path + ".backups"
	if info, e := os.Lstat(dir); e == nil && !info.IsDir() {
		return fmt.Errorf("invalid backup directory %s", dir)
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	name := filepath.Join(dir, now.Format("mission-2006-01-02.db"))
	if info, e := os.Lstat(name); errors.Is(e, os.ErrNotExist) {
		if err := d.Backup(name); err != nil {
			return err
		}
	} else if e != nil {
		return e
	} else if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("invalid daily backup %s", name)
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		return e
	}
	count := 0
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		if _, e := time.Parse("mission-2006-01-02.db", f.Name()); e != nil || !f.Type().IsRegular() {
			continue
		}
		count++
		if count > 7 {
			if e := os.Remove(filepath.Join(dir, f.Name())); e != nil && !errors.Is(e, os.ErrNotExist) {
				return e
			}
		}
	}
	return nil
}
