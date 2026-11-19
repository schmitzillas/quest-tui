package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/schmitzillas/quest-tui/internal/storage"
)

type commandOutput struct {
	json    bool
	written bool
}

func (out *commandOutput) encode(value any) error {
	out.written = true
	return json.NewEncoder(os.Stdout).Encode(value)
}

func (out *commandOutput) created(label string, id int64, err error) error {
	if err != nil {
		return err
	}
	if out.json {
		return out.encode(map[string]int64{"id": id})
	}
	fmt.Printf("%s #%d\n", label, id)
	return nil
}

func (out *commandOutput) saved(label, path string) error {
	if out.json {
		return out.encode(map[string]string{"path": path})
	}
	fmt.Printf("%s %s\n", label, path)
	return nil
}

func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

func backupCommand(db *storage.DB, out *commandOutput, dbPath string, args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("usage: quest backup [FILE]")
	}
	path := filepath.Join(filepath.Dir(dbPath), "quest-backup-"+time.Now().UTC().Format("20060102T150405.000000000Z")+".sqlite3")
	if len(args) == 1 {
		path = args[0]
	}
	if err := db.Backup(path); err != nil {
		return err
	}
	return out.saved("Backup saved to", path)
}

func exportCommand(db *storage.DB, out *commandOutput, args []string) error {
	format := "json"
	if len(args) == 1 {
		format = args[0]
	}
	if len(args) > 1 || (format != "json" && format != "csv") {
		return fmt.Errorf("usage: quest export [json|csv]")
	}
	if out.json && format == "csv" {
		return fmt.Errorf("--json cannot be combined with CSV export")
	}
	version, tables, err := db.Export()
	if err != nil {
		return err
	}
	if format == "csv" {
		return writeCSV(os.Stdout, tables)
	}
	result := map[string]any{"schema_version": version}
	for _, table := range tables {
		records := make([]map[string]any, 0, len(table.Rows))
		for _, values := range table.Rows {
			record := make(map[string]any, len(values))
			for i, value := range values {
				record[table.Columns[i]] = value
			}
			records = append(records, record)
		}
		result[table.Name] = records
	}
	return out.encode(result)
}

func writeCSV(output io.Writer, tables []storage.ExportTable) error {
	headers := []string{"table"}
	positions := make(map[string]int)
	for _, table := range tables {
		for _, name := range table.Columns {
			if _, ok := positions[name]; !ok {
				positions[name] = len(headers)
				headers = append(headers, name)
			}
		}
	}
	writer := csv.NewWriter(output)
	if err := writer.Write(headers); err != nil {
		return err
	}
	for _, table := range tables {
		for _, row := range table.Rows {
			record := make([]string, len(headers))
			record[0] = table.Name
			for i, value := range row {
				if value != nil {
					record[positions[table.Columns[i]]] = fmt.Sprint(value)
				}
			}
			if err := writer.Write(record); err != nil {
				return err
			}
		}
	}
	writer.Flush()
	return writer.Error()
}
