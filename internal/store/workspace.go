package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/google/uuid"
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
			relaunch_plugin, relaunch_args, notes, window_meta, health_check_cmd, 
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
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

		var windowMetaStr sql.NullString
		if app.WindowMeta != nil {
			if b, err := json.Marshal(app.WindowMeta); err == nil {
				windowMetaStr = sql.NullString{String: string(b), Valid: true}
			}
		}

		if app.EnvHints == nil {
			envJSON = []byte("{}")
		}

		_, err = stmt.ExecContext(ctx,
			app.ID, ws.ID, app.DisplayName, app.ExePath, string(argvJSON), app.Cwd, string(envJSON),
			app.PID, string(treeJSON), app.DesktopFileID, app.RestoreMode, app.Fidelity,
			app.Confidence, app.StartupOrder, string(dependsJSON), app.CheckpointPath,
			app.RelaunchPlugin, string(relaunchArgsJSON), app.Notes, windowMetaStr, app.HealthCheckCmd,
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
	_ = json.Unmarshal([]byte(tagsJSON), &ws.Tags)
	ws.CreatedAt = time.Unix(createdAtUnix, 0).UTC()
	ws.UpdatedAt = time.Unix(updatedAtUnix, 0).UTC()

	// Fetch apps
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, display_name, exe_path, argv, cwd, pid, process_tree, desktop_file_id, 
		       restore_mode, fidelity, confidence, startup_order, depends_on, 
		       checkpoint_path, checkpoint_fail_reason, relaunch_plugin, relaunch_args, notes, window_meta, health_check_cmd
		FROM app_entries WHERE workspace_id = ?
	`, ws.ID)
	if err != nil {
		return nil, fmt.Errorf("query apps: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var app types.AppEntry
		var argvJSON, treeJSON, dependsJSON, relaunchArgsJSON string
		var windowMetaStr sql.NullString
		if err := rows.Scan(
			&app.ID, &app.DisplayName, &app.ExePath, &argvJSON, &app.Cwd, &app.PID, &treeJSON, &app.DesktopFileID,
			&app.RestoreMode, &app.Fidelity, &app.Confidence, &app.StartupOrder, &dependsJSON,
			&app.CheckpointPath, &app.CheckpointFailReason, &app.RelaunchPlugin, &relaunchArgsJSON, &app.Notes, &windowMetaStr, &app.HealthCheckCmd,
		); err != nil {
			return nil, err
		}
		app.WorkspaceID = ws.ID
		_ = json.Unmarshal([]byte(argvJSON), &app.Argv)
		_ = json.Unmarshal([]byte(treeJSON), &app.ProcessTree)
		_ = json.Unmarshal([]byte(dependsJSON), &app.DependsOn)
		_ = json.Unmarshal([]byte(relaunchArgsJSON), &app.RelaunchArgs)
		if windowMetaStr.Valid && windowMetaStr.String != "" {
			var wm types.WindowMeta
			if err := json.Unmarshal([]byte(windowMetaStr.String), &wm); err == nil {
				app.WindowMeta = &wm
			}
		}
		ws.Apps = append(ws.Apps, app)
	}

	return &ws, nil
}

// GetWorkspaceByID retrieves a workspace and its apps by ID.
func (s *SQLiteStore) GetWorkspaceByID(ctx context.Context, id string) (*types.Workspace, error) {
	var ws types.Workspace
	var tagsJSON string
	var createdAtUnix, updatedAtUnix int64

	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, description, tags, created_at, updated_at, schema_ver 
		FROM workspaces WHERE id = ?
	`, id).Scan(&ws.ID, &ws.Name, &ws.Description, &tagsJSON, &createdAtUnix, &updatedAtUnix, &ws.SchemaVer)
	
	if err != nil {
		return nil, fmt.Errorf("query workspace: %w", err)
	}

	_ = json.Unmarshal([]byte(tagsJSON), &ws.Tags)
	ws.CreatedAt = time.Unix(createdAtUnix, 0).UTC()
	ws.UpdatedAt = time.Unix(updatedAtUnix, 0).UTC()

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, display_name, exe_path, argv, cwd, pid, process_tree, desktop_file_id, 
		       restore_mode, fidelity, confidence, startup_order, depends_on, 
		       checkpoint_path, checkpoint_fail_reason, relaunch_plugin, relaunch_args, notes, window_meta, health_check_cmd
		FROM app_entries WHERE workspace_id = ?
	`, ws.ID)
	if err != nil {
		return nil, fmt.Errorf("query apps: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var app types.AppEntry
		var argvJSON, treeJSON, dependsJSON, relaunchArgsJSON string
		var windowMetaStr sql.NullString
		if err := rows.Scan(
			&app.ID, &app.DisplayName, &app.ExePath, &argvJSON, &app.Cwd, &app.PID, &treeJSON, &app.DesktopFileID,
			&app.RestoreMode, &app.Fidelity, &app.Confidence, &app.StartupOrder, &dependsJSON,
			&app.CheckpointPath, &app.CheckpointFailReason, &app.RelaunchPlugin, &relaunchArgsJSON, &app.Notes, &windowMetaStr, &app.HealthCheckCmd,
		); err != nil {
			return nil, err
		}
		app.WorkspaceID = ws.ID
		_ = json.Unmarshal([]byte(argvJSON), &app.Argv)
		_ = json.Unmarshal([]byte(treeJSON), &app.ProcessTree)
		_ = json.Unmarshal([]byte(dependsJSON), &app.DependsOn)
		_ = json.Unmarshal([]byte(relaunchArgsJSON), &app.RelaunchArgs)
		if windowMetaStr.Valid && windowMetaStr.String != "" {
			var wm types.WindowMeta
			if err := json.Unmarshal([]byte(windowMetaStr.String), &wm); err == nil {
				app.WindowMeta = &wm
			}
		}
		ws.Apps = append(ws.Apps, app)
	}

	return &ws, nil
}

func (s *SQLiteStore) GetWorkspaces(ctx context.Context) ([]*types.Workspace, error) {
	query := `
		SELECT id, name, description, tags, created_at, updated_at, schema_ver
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
		var tagsJSON string
		var createdAtUnix, updatedAtUnix int64

		if err := rows.Scan(&ws.ID, &ws.Name, &ws.Description, &tagsJSON, &createdAtUnix, &updatedAtUnix, &ws.SchemaVer); err != nil {
			return nil, fmt.Errorf("scan workspace row: %w", err)
		}

		_ = json.Unmarshal([]byte(tagsJSON), &ws.Tags)
		ws.CreatedAt = time.Unix(createdAtUnix, 0).UTC()
		ws.UpdatedAt = time.Unix(updatedAtUnix, 0).UTC()

		workspaces = append(workspaces, ws)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workspaces: %w", err)
	}

	return workspaces, nil
}

// UpdateApp allows overriding restore mode, notes, or both for an app in a workspace.
// appIdentifier can be the UUID or DisplayName.
func (s *SQLiteStore) UpdateApp(ctx context.Context, workspaceID string, appIdentifier string, mode *types.RestoreMode, note *string) error {
	var appID string
	err := s.db.QueryRowContext(ctx, `
		SELECT id FROM app_entries
		WHERE workspace_id = ? AND (
			id = ? OR 
			display_name = ? OR 
			display_name = ('tmux: ' || ?) OR 
			LOWER(display_name) = LOWER(?)
		)
		LIMIT 1
	`, workspaceID, appIdentifier, appIdentifier, appIdentifier, appIdentifier).Scan(&appID)
	if err != nil {
		return fmt.Errorf("app %q not found in workspace: %w", appIdentifier, err)
	}

	now := time.Now().UTC().Unix()
	if mode != nil && note != nil {
		_, err = s.db.ExecContext(ctx, `
			UPDATE app_entries 
			SET restore_mode = ?, fidelity = 'manual', notes = ?, updated_at = ? 
			WHERE id = ?
		`, string(*mode), *note, now, appID)
	} else if mode != nil {
		_, err = s.db.ExecContext(ctx, `
			UPDATE app_entries 
			SET restore_mode = ?, fidelity = 'manual', updated_at = ? 
			WHERE id = ?
		`, string(*mode), now, appID)
	} else if note != nil {
		_, err = s.db.ExecContext(ctx, `
			UPDATE app_entries 
			SET notes = ?, updated_at = ? 
			WHERE id = ?
		`, *note, now, appID)
	}
	return err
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

// UpdateTmuxPaneAutoRerun updates the AutoRerun flag on a specific pane.
func (s *SQLiteStore) UpdateTmuxPaneAutoRerun(ctx context.Context, appID string, windowIdx int, paneIdx int, autoRerun bool) error {
	session, err := s.GetTmuxSessionByAppID(ctx, appID)
	if err != nil {
		return err
	}

	if windowIdx < 0 || windowIdx >= len(session.Windows) {
		return fmt.Errorf("window index %d out of range (0..%d)", windowIdx, len(session.Windows)-1)
	}
	if paneIdx < 0 || paneIdx >= len(session.Windows[windowIdx].Panes) {
		return fmt.Errorf("pane index %d out of range (0..%d)", paneIdx, len(session.Windows[windowIdx].Panes)-1)
	}

	session.Windows[windowIdx].Panes[paneIdx].AutoRerun = autoRerun
	return s.UpdateTmuxSession(ctx, session)
}

// UpdateTmuxSession updates the session_name, windows, and captured_at in tmux_sessions.
func (s *SQLiteStore) UpdateTmuxSession(ctx context.Context, session *types.TmuxSessionData) error {
	windowsJSON, err := json.Marshal(session.Windows)
	if err != nil {
		return fmt.Errorf("marshal tmux windows: %w", err)
	}

	query := `
		UPDATE tmux_sessions
		SET session_name = ?, windows = ?, captured_at = ?
		WHERE app_entry_id = ?
	`
	_, err = s.db.ExecContext(ctx, query,
		session.SessionName,
		string(windowsJSON),
		session.CapturedAt.Unix(),
		session.AppEntryID,
	)
	if err != nil {
		return fmt.Errorf("update tmux session: %w", err)
	}
	return nil
}

// GetCheckpointArtifactsSummary returns summary stats for all valid checkpoint artifacts.
func (s *SQLiteStore) GetCheckpointArtifactsSummary(ctx context.Context, currentKernel string) (total int, totalBytes int64, staleCount int, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT size_bytes, kernel_version FROM checkpoint_artifacts WHERE valid = 1`)
	if err != nil {
		return 0, 0, 0, err
	}
	defer rows.Close()

	for rows.Next() {
		var size sql.NullInt64
		var kv string
		if err := rows.Scan(&size, &kv); err != nil {
			return 0, 0, 0, err
		}
		total++
		if size.Valid {
			totalBytes += size.Int64
		}
		if currentKernel != "" && kv != currentKernel {
			staleCount++
		}
	}
	return total, totalBytes, staleCount, rows.Err()
}

// ListCheckpointArtifacts retrieves all checkpoint artifacts.
func (s *SQLiteStore) ListCheckpointArtifacts(ctx context.Context) ([]*types.CheckpointArtifact, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, app_entry_id, images_dir, kernel_version, glibc_version, created_at, size_bytes, valid
		FROM checkpoint_artifacts
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var artifacts []*types.CheckpointArtifact
	for rows.Next() {
		var a types.CheckpointArtifact
		var createdAtUnix int64
		var validInt int
		var size sql.NullInt64
		if err := rows.Scan(&a.ID, &a.AppEntryID, &a.ImagesDir, &a.KernelVersion, &a.GlibcVersion, &createdAtUnix, &size, &validInt); err != nil {
			return nil, err
		}
		a.CreatedAt = time.Unix(createdAtUnix, 0).UTC()
		a.Valid = validInt == 1
		if size.Valid {
			a.SizeBytes = size.Int64
		}
		artifacts = append(artifacts, &a)
	}
	return artifacts, rows.Err()
}

// DeleteCheckpointArtifact removes a checkpoint artifact row from the database.
func (s *SQLiteStore) DeleteCheckpointArtifact(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM checkpoint_artifacts WHERE id = ?`, id)
	return err
}

// GetLastRestoreHistory returns the most recent non-dry-run restore report and workspace name.
func (s *SQLiteStore) GetLastRestoreHistory(ctx context.Context) (*types.RestoreReport, string, error) {
	query := `
		SELECT r.report, COALESCE(w.name, '')
		FROM restore_history r
		LEFT JOIN workspaces w ON r.workspace_id = w.id
		WHERE r.dry_run = 0
		ORDER BY r.restored_at DESC
		LIMIT 1
	`
	var reportJSON string
	var wsName string
	err := s.db.QueryRowContext(ctx, query).Scan(&reportJSON, &wsName)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, "", nil
		}
		return nil, "", err
	}
	var report types.RestoreReport
	if err := json.Unmarshal([]byte(reportJSON), &report); err != nil {
		return nil, wsName, err
	}
	return &report, wsName, nil
}

// SaveCheckpointArtifact stores or replaces a checkpoint artifact record.
func (s *SQLiteStore) SaveCheckpointArtifact(ctx context.Context, artifact *types.CheckpointArtifact) error {
	query := `
		INSERT INTO checkpoint_artifacts (id, app_entry_id, images_dir, kernel_version, glibc_version, created_at, size_bytes, valid)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			images_dir=excluded.images_dir,
			kernel_version=excluded.kernel_version,
			glibc_version=excluded.glibc_version,
			created_at=excluded.created_at,
			size_bytes=excluded.size_bytes,
			valid=excluded.valid
	`
	_, err := s.db.ExecContext(ctx, query,
		artifact.ID,
		artifact.AppEntryID,
		artifact.ImagesDir,
		artifact.KernelVersion,
		artifact.GlibcVersion,
		artifact.CreatedAt.Unix(),
		artifact.SizeBytes,
		artifact.Valid,
	)
	if err != nil {
		return fmt.Errorf("save checkpoint artifact: %w", err)
	}
	return nil
}

// GetCheckpointArtifact retrieves the latest valid checkpoint artifact for an app entry.
func (s *SQLiteStore) GetCheckpointArtifact(ctx context.Context, appEntryID string) (*types.CheckpointArtifact, error) {
	query := `
		SELECT id, app_entry_id, images_dir, kernel_version, glibc_version, created_at, size_bytes, valid
		FROM checkpoint_artifacts
		WHERE app_entry_id = ?
		ORDER BY created_at DESC
		LIMIT 1
	`
	var artifact types.CheckpointArtifact
	var createdAtUnix int64

	err := s.db.QueryRowContext(ctx, query, appEntryID).Scan(
		&artifact.ID,
		&artifact.AppEntryID,
		&artifact.ImagesDir,
		&artifact.KernelVersion,
		&artifact.GlibcVersion,
		&createdAtUnix,
		&artifact.SizeBytes,
		&artifact.Valid,
	)
	if err != nil {
		return nil, fmt.Errorf("get checkpoint artifact for app %s: %w", appEntryID, err)
	}
	artifact.CreatedAt = time.Unix(createdAtUnix, 0).UTC()
	return &artifact, nil
}

// SaveRestoreHistory persists a full restore operation record.
func (s *SQLiteStore) SaveRestoreHistory(ctx context.Context, report *types.RestoreReport) error {
	reportJSON, err := json.Marshal(report)
	if err != nil {
		return fmt.Errorf("marshal restore report: %w", err)
	}

	dryRunInt := 0
	if report.DryRun {
		dryRunInt = 1
	}

	durationMs := report.CompletedAt.Sub(report.StartedAt).Milliseconds()
	if durationMs < 0 {
		durationMs = 0
	}

	query := `
		INSERT INTO restore_history (
			id, workspace_id, restored_at, dry_run, duration_ms, report,
			total, exact, relaunched, tmux, failed, manual
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = s.db.ExecContext(ctx, query,
		uuid.NewString(),
		report.WorkspaceID,
		report.StartedAt.Unix(),
		dryRunInt,
		durationMs,
		string(reportJSON),
		report.Summary.Total,
		report.Summary.Exact,
		report.Summary.Relaunched,
		report.Summary.Tmux,
		report.Summary.Failed,
		report.Summary.Manual,
	)
	if err != nil {
		return fmt.Errorf("insert restore history: %w", err)
	}
	return nil
}

// DeleteWorkspace deletes a workspace, its associated apps, and checkpoint artifacts from the store and disk.
func (s *SQLiteStore) DeleteWorkspace(ctx context.Context, id string) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT ca.images_dir FROM checkpoint_artifacts ca
		JOIN app_entries ae ON ca.app_entry_id = ae.id
		WHERE ae.workspace_id = ?
	`, id)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var imgDir string
			if err := rows.Scan(&imgDir); err == nil && imgDir != "" {
				_ = os.RemoveAll(imgDir)
			}
		}
	}

	_, err = s.db.ExecContext(ctx, `DELETE FROM workspaces WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete workspace: %w", err)
	}
	return nil
}
