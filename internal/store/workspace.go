package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Nexusrex18/cresto/internal/types"
)

func (s *SQLiteStore) SaveWorkspace(ctx context.Context, ws *types.Workspace) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC().Unix()
	tagsJSON, _ := json.Marshal(ws.Tags)

	_, err = tx.ExecContext(ctx, `
		INSERT INTO workspaces (id, name, description, tags, created_at, updated_at, schema_ver)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, ws.ID, ws.Name, ws.Description, string(tagsJSON), now, now, ws.SchemaVer)
	if err != nil {
		return fmt.Errorf("insert workspace: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO app_entries (
			id, workspace_id, display_name, exe_path, argv, cwd, env_hints, 
			pid, process_tree, desktop_file_id, restore_mode, fidelity, 
			confidence, startup_order, depends_on, checkpoint_path, 
			relaunch_plugin, relaunch_args, notes, health_check_cmd, 
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("prepare app_entry stmt: %w", err)
	}
	defer stmt.Close()

	for _, app := range ws.Apps {
		argvJSON, _ := json.Marshal(app.Argv)
		envJSON, _ := json.Marshal(app.EnvHints)
		treeJSON, _ := json.Marshal(app.ProcessTree)
		dependsJSON, _ := json.Marshal(app.DependsOn)
		relaunchArgsJSON, _ := json.Marshal(app.RelaunchArgs)

		if app.EnvHints != nil {
			envJSON = []byte("{}")
		}

		_, err = stmt.ExecContext(ctx,
			app.ID, ws.ID, app.DisplayName, app.ExePath, string(argvJSON), app.Cwd, string(envJSON),
			app.PID, string(treeJSON), app.DesktopFileID, app.RestoreMode, app.Fidelity,
			app.Confidence, app.StartupOrder, string(dependsJSON), app.CheckpointPath,
			app.RelaunchPlugin, string(relaunchArgsJSON), app.Notes, app.HealthCheckCmd,
			now, now,
		)
		if err != nil {
			return fmt.Errorf("insert app entry %s: %w", app.DisplayName, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// GetWorkspaceByName retrieves a workspace and its apps by name.
func (s *SQLiteStore) GetWorkspaceByName(ctx context.Context, name string) (*types.Workspace, error) {
	var ws types.Workspace
	var tagsJSON string
	var createdAtUnix, updatedAtUnix int64 // Use int64 for scanning SQLite INTEGERs

	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, description, tags, created_at, updated_at, schema_ver 
		FROM workspaces WHERE name = ?
	`, name).Scan(&ws.ID, &ws.Name, &ws.Description, &tagsJSON, &createdAtUnix, &updatedAtUnix, &ws.SchemaVer)
	
	if err != nil {
		return nil, fmt.Errorf("query workspace: %w", err)
	}

	// Unmarshal tags and convert timestamps back to time.Time
	json.Unmarshal([]byte(tagsJSON), &ws.Tags)
	ws.CreatedAt = time.Unix(createdAtUnix, 0).UTC()
	ws.UpdatedAt = time.Unix(updatedAtUnix, 0).UTC()

	// Fetch apps
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, display_name, exe_path, pid, restore_mode, fidelity, relaunch_plugin 
		FROM app_entries WHERE workspace_id = ?
	`, ws.ID)
	if err != nil {
		return nil, fmt.Errorf("query apps: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var app types.AppEntry
		if err := rows.Scan(&app.ID, &app.DisplayName, &app.ExePath, &app.PID, &app.RestoreMode, &app.Fidelity, &app.RelaunchPlugin); err != nil {
			return nil, err
		}
		ws.Apps = append(ws.Apps, app)
	}

	return &ws, nil
}

func (s *SQLiteStore) GetWorkspaces(ctx context.Context) ([]*types.Workspace, error) {
	query := `
		SELECT id, name, created_at
		FROM workspaces 
		ORDER BY created_at DESC
	`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query workspaces: %w", err)
	}
	defer rows.Close()

	var workspaces []*types.Workspace

	for rows.Next() {
		ws := &types.Workspace{}
		var createdAt string

		if err := rows.Scan(&ws.ID, &ws.Name, &createdAt); err != nil {
			return nil, fmt.Errorf("scan workspace row: %w", err)
		}

		// t, err := time.Parse(time.RFC3339, createdAt)
		t, err := time.Parse("2006-01-02 15:04:05", createdAt)
		if err != nil {
			t, _ = time.Parse(time.RFC3339, createdAt)
		}
		if err == nil {
			ws.CreatedAt = t
		}

		workspaces = append(workspaces, ws)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workspaces: %w", err)
	}

	return workspaces, nil
}

// UpdateAppMode allows a user to manually override the restore mode of a saved app.
func (s *SQLiteStore) UpdateAppMode(ctx context.Context, appID string, mode types.RestoreMode, note string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE app_entries 
		SET restore_mode = ?, fidelity = 'manual', notes = ?, updated_at = ? 
		WHERE id = ?
	`, mode, note, time.Now().UTC().Unix(), appID)
	return err
}
