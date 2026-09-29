// internal/store/sqlite.go
package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/Nexusrex18/cresto/internal/types"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// SQLiteStore handles all metadata persistence.
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore initializes the database connection and applies migrations.
func NewSQLiteStore(dsn string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}

	store := &SQLiteStore{db: db}

	if err := store.migrate(); err != nil {
		return nil, fmt.Errorf("apply migrations: %w", err)
	}

	return store, nil
}

func (s *SQLiteStore) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *SQLiteStore) migrate() error {
	// Create schema_version table if it doesn't exist on fresh DB
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_version (
			version INTEGER NOT NULL,
			applied_at INTEGER NOT NULL
		);
	`)
	if err != nil {
		return fmt.Errorf("ensure schema_version table: %w", err)
	}

	// Read current version
	var current int
	err = s.db.QueryRow("SELECT version FROM schema_version ORDER BY version DESC LIMIT 1").Scan(&current)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("query schema_version: %w", err)
	}

	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}

	for _, entry := range entries {
		ver := parseMigrationVersion(entry.Name()) // e.g., "001_initial.sql" -> 1
		if ver <= current {
			continue
		}

		sqlBytes, err := migrations.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}

		if _, err := s.db.Exec(string(sqlBytes)); err != nil {
			return fmt.Errorf("apply migration %s: %w", entry.Name(), err)
		}
		slog.Info("applied migration", "file", entry.Name(), "version", ver)
	}
	return nil
}

func parseMigrationVersion(filename string) int {
	parts := strings.SplitN(filename, "_", 2)
	if len(parts) == 0 {
		return 0
	}
	ver, _ := strconv.Atoi(parts[0])
	return ver
}

func (s *SQLiteStore) SaveTmuxSession(ctx context.Context, session *types.TmuxSessionData) error {
	windowsJSON, err := json.Marshal(session.Windows)
	if err != nil {
		return fmt.Errorf("marshal tmux windows: %w", err)
	}

	query := `
		INSERT INTO tmux_sessions (id, app_entry_id, session_name, windows, captured_at)
		VALUES (?, ?, ?, ?, ?)
	`

	_, err = s.db.ExecContext(ctx, query,
		session.ID,
		session.AppEntryID,
		session.SessionName,
		string(windowsJSON),
		session.CapturedAt.Unix(),
	)
	if err != nil {
		return fmt.Errorf("insert tmux session: %w", err)
	}

	return nil
}

func (s *SQLiteStore) GetTmuxSessionByAppID(ctx context.Context, appID string) (*types.TmuxSessionData, error) {
	query := `
		SELECT id, session_name, windows, captured_at
		FROM tmux_sessions
		WHERE app_entry_id = ?
	`
	
	var data types.TmuxSessionData
	var windowsJSON string
	var capturedAtUnix int64

	err := s.db.QueryRowContext(ctx, query, appID).Scan(
		&data.ID,
		&data.SessionName,
		&windowsJSON,
		&capturedAtUnix,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("no tmux session found for app_entry %s", appID)
		}
		return nil, fmt.Errorf("query tmux session: %w", err)
	}

	data.AppEntryID = appID
	data.CapturedAt = time.Unix(capturedAtUnix, 0).UTC()

	if err := json.Unmarshal([]byte(windowsJSON), &data.Windows); err != nil {
		return nil, fmt.Errorf("unmarshal tmux windows: %w", err)
	}

	return &data, nil
}
