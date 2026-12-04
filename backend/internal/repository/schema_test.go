package repository

import (
	"path/filepath"
	"testing"
)

func TestLegacyColumnsRemovedFromSchema(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "schema.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	removed := map[string][]string{
		"agent":        {"token_hash", "capabilities_json"},
		"agent_binary": {"notes"},
		"nacos_env":    {"last_test_at", "last_test_ok", "last_test_message"},
	}
	for table, columns := range removed {
		existing, err := tableColumns(store, table)
		if err != nil {
			t.Fatalf("inspect %s: %v", table, err)
		}
		for _, column := range columns {
			if existing[column] {
				t.Fatalf("legacy column %s.%s still exists", table, column)
			}
		}
	}
}

func tableColumns(store *Store, table string) (map[string]bool, error) {
	rows, err := store.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := make(map[string]bool)
	for rows.Next() {
		var columnID, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&columnID, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}
