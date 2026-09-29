package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/google/uuid"
)

func TestStoreMigrationsAndArtifacts(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_whm.db")

	dbStore, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create sqlite store: %v", err)
	}
	defer dbStore.Close()

	ctx := context.Background()

	// Verify schema_version is 2
	var version int
	err = dbStore.db.QueryRow("SELECT version FROM schema_version ORDER BY version DESC LIMIT 1").Scan(&version)
	if err != nil {
		t.Fatalf("query schema_version failed: %v", err)
	}
	if version != 2 {
		t.Errorf("expected schema version 2, got %d", version)
	}

	// Create workspace and app entry first to satisfy foreign keys
	wsID := uuid.NewString()
	appID := uuid.NewString()
	ws := &types.Workspace{
		ID:        wsID,
		Name:      "test-ws",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
		Apps: []types.AppEntry{
			{
				ID:          appID,
				WorkspaceID: wsID,
				DisplayName: "test-app",
				ExePath:     "/usr/bin/test-app",
				RestoreMode: types.RestoreModeCRIU,
				Fidelity:    types.FidelityExact,
				CreatedAt:   time.Now().UTC(),
				UpdatedAt:   time.Now().UTC(),
			},
		},
	}
	if err := dbStore.SaveWorkspace(ctx, ws); err != nil {
		t.Fatalf("failed to save workspace: %v", err)
	}

	// Test SaveCheckpointArtifact
	artifactID := uuid.NewString()
	now := time.Now().UTC().Truncate(time.Second)
	artifact := &types.CheckpointArtifact{
		ID:            artifactID,
		AppEntryID:    appID,
		ImagesDir:     "/tmp/images/app1",
		KernelVersion: "6.7.4-arch1-1",
		GlibcVersion:  "2.38",
		CreatedAt:     now,
		SizeBytes:     1024 * 1024,
		Valid:         true,
	}

	if err := dbStore.SaveCheckpointArtifact(ctx, artifact); err != nil {
		t.Fatalf("SaveCheckpointArtifact failed: %v", err)
	}

	// Test GetCheckpointArtifact
	retrieved, err := dbStore.GetCheckpointArtifact(ctx, appID)
	if err != nil {
		t.Fatalf("GetCheckpointArtifact failed: %v", err)
	}

	if retrieved.ID != artifact.ID {
		t.Errorf("expected ID %s, got %s", artifact.ID, retrieved.ID)
	}
	if retrieved.KernelVersion != "6.7.4-arch1-1" {
		t.Errorf("expected kernel version %s, got %s", "6.7.4-arch1-1", retrieved.KernelVersion)
	}
	if retrieved.ImagesDir != "/tmp/images/app1" {
		t.Errorf("expected images dir %s, got %s", "/tmp/images/app1", retrieved.ImagesDir)
	}

	// Test SaveRestoreHistory
	report := &types.RestoreReport{
		WorkspaceID: wsID,
		StartedAt:   time.Now().UTC(),
		CompletedAt: time.Now().UTC().Add(250 * time.Millisecond),
		DryRun:      false,
		Outcomes: []types.RestoreOutcome{
			{
				AppID: appID,
				Kind:  types.OutcomeRestoredExact,
			},
		},
		Summary: types.RestoreSummary{
			Total: 1,
			Exact: 1,
		},
	}
	if err := dbStore.SaveRestoreHistory(ctx, report); err != nil {
		t.Fatalf("SaveRestoreHistory failed: %v", err)
	}
}
