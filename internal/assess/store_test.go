package assess

import (
	"os"
	"path/filepath"
	"testing"

	"spinui/internal/paths"
	"spinui/internal/store"
)

func TestInitSchemaMigratesLegacyTelemetry(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", dir)

	if err := store.Open(); err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Simulate legacy schema from an earlier build.
	_, err := store.DB.Exec(`DROP TABLE IF EXISTS telemetry_events`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.DB.Exec(`CREATE TABLE telemetry_events (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id  TEXT NOT NULL,
		assess_id   TEXT NOT NULL,
		timestamp   TEXT NOT NULL DEFAULT '',
		event_type  TEXT NOT NULL DEFAULT '',
		step_number INTEGER DEFAULT NULL,
		payload     TEXT DEFAULT ''
	)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.DB.Exec(`CREATE INDEX idx_telemetry_assess ON telemetry_events(assess_id)`)
	if err != nil {
		t.Fatal(err)
	}

	if err := InitSchema(store.DB); err != nil {
		t.Fatal(err)
	}

	hasRunID, err := tableHasColumn(store.DB, "telemetry_events", "run_id")
	if err != nil {
		t.Fatal(err)
	}
	if !hasRunID {
		t.Fatal("expected run_id column after migration")
	}

	dbPath, _ := paths.DBPath()
	if filepath.Base(filepath.Dir(dbPath)) == "" {
		t.Log("db path", dbPath)
	}
}

func TestInitSchemaRepairsWorkspaceDB(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("..", "..", "generated"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Skip("generated workspace not present")
	}
	t.Setenv("SPINUI_DATA_DIR", dir)

	if err := store.Open(); err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := InitSchema(store.DB); err != nil {
		t.Fatal(err)
	}

	hasRunID, err := tableHasColumn(store.DB, "telemetry_events", "run_id")
	if err != nil {
		t.Fatal(err)
	}
	if !hasRunID {
		t.Fatal("expected run_id column on workspace db after migration")
	}
}
