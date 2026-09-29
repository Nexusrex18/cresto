package checkpoint

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/google/uuid"
)

type mockHelperClient struct {
	validateEligible bool
	validateReason   string
	checkpointOk     bool
	checkpointLog    string
	checkpointKernel string
	restoreOk        bool
	restoreLog       string
}

func (m *mockHelperClient) ValidateProcess(ctx context.Context, pid int) (bool, string, error) {
	return m.validateEligible, m.validateReason, nil
}

func (m *mockHelperClient) CheckpointTree(ctx context.Context, pid int, imagesDir, workspaceID string) (bool, string, string, error) {
	return m.checkpointOk, m.checkpointLog, m.checkpointKernel, nil
}

func (m *mockHelperClient) RestoreTree(ctx context.Context, imagesDir, workspaceID string) (bool, string, error) {
	return m.restoreOk, m.restoreLog, nil
}

func (m *mockHelperClient) GetVersion(ctx context.Context) (string, error) {
	return "v0.3.1", nil
}

type mockArtifactStore struct {
	artifacts map[string]*types.CheckpointArtifact
}

func (s *mockArtifactStore) SaveCheckpointArtifact(ctx context.Context, artifact *types.CheckpointArtifact) error {
	s.artifacts[artifact.AppEntryID] = artifact
	return nil
}

func (s *mockArtifactStore) GetCheckpointArtifact(ctx context.Context, appEntryID string) (*types.CheckpointArtifact, error) {
	artifact, ok := s.artifacts[appEntryID]
	if !ok {
		return nil, errors.New("artifact not found")
	}
	return artifact, nil
}

func TestManagerCheckpointAndKernelGuard(t *testing.T) {
	client := &mockHelperClient{
		validateEligible: true,
		checkpointOk:     true,
		checkpointKernel: "custom-old-kernel",
		restoreOk:        true,
	}

	store := &mockArtifactStore{
		artifacts: make(map[string]*types.CheckpointArtifact),
	}

	manager := NewManagerWithStore(client, "/tmp/cresto-test", store)

	appID := uuid.NewString()
	ws := &types.Workspace{
		ID:   "ws-1",
		Name: "test-ws",
		Apps: []types.AppEntry{
			{
				ID:          appID,
				DisplayName: "my-service",
				PID:         12345,
				RestoreMode: types.RestoreModeCRIU,
			},
		},
	}

	ctx := context.Background()

	// 1. Checkpoint
	if err := manager.CheckpointWorkspace(ctx, ws); err != nil {
		t.Fatalf("CheckpointWorkspace failed: %v", err)
	}

	artifact, ok := store.artifacts[appID]
	if !ok {
		t.Fatalf("expected artifact to be saved in store")
	}
	if artifact.KernelVersion != "custom-old-kernel" {
		t.Errorf("expected kernel version 'custom-old-kernel', got %s", artifact.KernelVersion)
	}

	// 2. RestoreApp with kernel mismatch
	// Current running kernel will not be "custom-old-kernel", so RestoreApp should return ErrKernelChanged!
	err := manager.RestoreApp(ctx, ws.Apps[0], ws.ID)
	if !errors.Is(err, ErrKernelChanged) {
		t.Fatalf("expected ErrKernelChanged on kernel mismatch, got: %v", err)
	}

	// 3. Update artifact to matching kernel and test restore succeeds
	out, err := exec.Command("uname", "-r").Output()
	if err == nil {
		artifact.KernelVersion = strings.TrimSpace(string(out))
	} else {
		artifact.KernelVersion = ""
	}
	err = manager.RestoreApp(ctx, ws.Apps[0], ws.ID)
	if err != nil {
		t.Fatalf("expected restore to succeed when kernel guard passes, got: %v", err)
	}
}
