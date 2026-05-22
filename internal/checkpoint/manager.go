package checkpoint

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/Nexusrex18/cresto/internal/types"
)

type Manager struct {
	client  HelperClient
	dataDir string
}

func NewManager(client HelperClient, dataDir string) *Manager {
	return &Manager{
		client:  client,
		dataDir: dataDir,
	}
}

func (m *Manager) CheckpointWorkspace(ctx context.Context, ws *types.Workspace) error {
	baseCheckpointDir := filepath.Join(m.dataDir, "checkpoints", ws.ID)

	for _, app := range ws.Apps {
		if app.RestoreMode != types.RestoreModeCRIU {
			continue
		}

		slog.Info("Initiating checkpoint", "app", app.DisplayName, "pid", app.PID)

		imagesDir := filepath.Join(baseCheckpointDir, app.ID)

		eligible, reason, err := m.client.ValidateProcess(ctx, app.PID)
		if err != nil || !eligible {
			slog.Warn("Process failed CRIU pre-flight", "app", app.DisplayName, "reason", reason, "err", err)
			continue
		}

		success, logPath, err := m.client.CheckpointTree(ctx, app.PID, imagesDir, ws.ID)
		if err != nil || !success {
			slog.Error("CRIU dump failed", "app", app.DisplayName, "log", logPath, "err", err)
			continue
		}

		slog.Info("CRIU dump successful", "app", app.DisplayName, "images_dir", imagesDir)
	}

	return nil
}

func (m *Manager) RestoreApp(ctx context.Context, app types.AppEntry, wsID string) error {
	imagesDir := filepath.Join(m.dataDir, "checkpoints", wsID, app.ID)

	slog.Info("Initiating CRIU restore", "app", app.DisplayName, "dir", imagesDir)

	success, logPath, err := m.client.RestoreTree(ctx, imagesDir, wsID)
	if err != nil || !success {
		return fmt.Errorf("restore failed (check log: %s): %w", logPath, err)
	}

	slog.Info("CRIU restore successful!", "app", app.DisplayName)
	return nil
}
