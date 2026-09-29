package checkpoint

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/google/uuid"
)

var ErrKernelChanged = errors.New("kernel version changed since checkpoint")

type ArtifactStore interface {
	SaveCheckpointArtifact(ctx context.Context, artifact *types.CheckpointArtifact) error
	GetCheckpointArtifact(ctx context.Context, appEntryID string) (*types.CheckpointArtifact, error)
}

type Manager struct {
	client  HelperClient
	dataDir string
	store   ArtifactStore
}

func NewManager(client HelperClient, dataDir string) *Manager {
	return &Manager{
		client:  client,
		dataDir: dataDir,
	}
}

func NewManagerWithStore(client HelperClient, dataDir string, store ArtifactStore) *Manager {
	return &Manager{
		client:  client,
		dataDir: dataDir,
		store:   store,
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

		success, logPath, kernelVer, err := m.client.CheckpointTree(ctx, app.PID, imagesDir, ws.ID)
		if err != nil || !success {
			slog.Error("CRIU dump failed", "app", app.DisplayName, "log", logPath, "err", err)
			continue
		}

		if m.store != nil {
			artifact := &types.CheckpointArtifact{
				ID:            uuid.NewString(),
				AppEntryID:    app.ID,
				ImagesDir:     imagesDir,
				KernelVersion: kernelVer,
				CreatedAt:     time.Now().UTC(),
				Valid:         true,
			}
			if err := m.store.SaveCheckpointArtifact(ctx, artifact); err != nil {
				slog.Warn("failed to save checkpoint artifact metadata", "app", app.DisplayName, "err", err)
			}
		}

		slog.Info("CRIU dump successful", "app", app.DisplayName, "images_dir", imagesDir, "kernel", kernelVer)
	}

	return nil
}

func (m *Manager) RestoreApp(ctx context.Context, app types.AppEntry, wsID string) error {
	if m.store != nil {
		artifact, err := m.store.GetCheckpointArtifact(ctx, app.ID)
		if err == nil && artifact != nil && artifact.KernelVersion != "" {
			out, err := exec.Command("uname", "-r").Output()
			if err == nil {
				currentVer := strings.TrimSpace(string(out))
				if artifact.KernelVersion != currentVer {
					slog.Warn("kernel version changed since checkpoint — downgrading CRIU app to relaunch",
						"app", app.DisplayName,
						"saved_kernel", artifact.KernelVersion,
						"current_kernel", currentVer,
					)
					return ErrKernelChanged
				}
			}
		}
	}

	imagesDir := filepath.Join(m.dataDir, "checkpoints", wsID, app.ID)

	slog.Info("Initiating CRIU restore", "app", app.DisplayName, "dir", imagesDir)

	success, logPath, err := m.client.RestoreTree(ctx, imagesDir, wsID)
	if err != nil || !success {
		return fmt.Errorf("restore failed (check log: %s): %w", logPath, err)
	}

	slog.Info("CRIU restore successful!", "app", app.DisplayName)
	return nil
}
