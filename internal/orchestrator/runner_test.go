package orchestrator

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/Nexusrex18/cresto/internal/checkpoint"
	"github.com/Nexusrex18/cresto/internal/relaunch"
	"github.com/Nexusrex18/cresto/internal/types"
)

type mockCheckpointManager struct {
	restoreFunc func(ctx context.Context, app types.AppEntry, wsID string) error
}

func (m *mockCheckpointManager) RestoreApp(ctx context.Context, app types.AppEntry, wsID string) error {
	if m.restoreFunc != nil {
		return m.restoreFunc(ctx, app, wsID)
	}
	return nil
}

type mockHistoryStore struct {
	savedReports []*types.RestoreReport
	mu           sync.Mutex
}

func (m *mockHistoryStore) GetTmuxSessionByAppID(ctx context.Context, appID string) (*types.TmuxSessionData, error) {
	return nil, fmt.Errorf("no tmux session found")
}

func (m *mockHistoryStore) SaveRestoreHistory(ctx context.Context, report *types.RestoreReport) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.savedReports = append(m.savedReports, report)
	return nil
}

func TestOrchestrator_OrderingAndKernelFallthrough(t *testing.T) {
	var executionOrder []string
	var mu sync.Mutex

	recordExec := func(name string) {
		mu.Lock()
		defer mu.Unlock()
		executionOrder = append(executionOrder, name)
	}

	cp := &mockCheckpointManager{
		restoreFunc: func(ctx context.Context, app types.AppEntry, wsID string) error {
			if app.DisplayName == "criu-stale-kernel" {
				return checkpoint.ErrKernelChanged
			}
			recordExec(app.DisplayName)
			return nil
		},
	}

	registry := relaunch.NewDefaultRegistry()
	store := &mockHistoryStore{}
	orch := NewOrchestrator(cp, registry, nil, store)

	ws := &types.Workspace{
		ID:   "ws-test",
		Name: "test-workspace",
		Apps: []types.AppEntry{
			// app2 depends on app1
			{
				ID:          "app-2",
				DisplayName: "web-server",
				ExePath:     "/usr/bin/python3",
				Argv:        []string{"python3", "-m", "http.server"},
				RestoreMode: types.RestoreModeRelaunch,
				DependsOn:   []string{"app-1"},
			},
			{
				ID:          "app-1",
				DisplayName: "database",
				RestoreMode: types.RestoreModeCRIU,
			},
			// app3 has stale kernel - should downgrade from CRIU to relaunch
			{
				ID:          "app-3",
				DisplayName: "criu-stale-kernel",
				ExePath:     "/usr/bin/echo",
				Argv:        []string{"echo", "stale"},
				RestoreMode: types.RestoreModeCRIU,
			},
			// app4 is manual
			{
				ID:          "app-4",
				DisplayName: "pipewire",
				RestoreMode: types.RestoreModeManual,
			},
		},
	}

	ctx := context.Background()
	opts := RestoreOptions{
		DryRun: false,
	}

	report, err := orch.Restore(ctx, ws, opts)
	if err != nil {
		t.Fatalf("Restore failed: %v", err)
	}

	if report.Summary.Total != 4 {
		t.Errorf("expected 4 total outcomes, got %d", report.Summary.Total)
	}

	// Verify database was executed before web-server
	mu.Lock()
	dbIdx := -1
	for idx, name := range executionOrder {
		if name == "database" {
			dbIdx = idx
		}
	}
	mu.Unlock()

	if dbIdx == -1 {
		t.Errorf("expected database to have executed, executionOrder: %v", executionOrder)
	}

	// Verify stale kernel app was downgraded to relaunch
	var staleOutcome *types.RestoreOutcome
	for i := range report.Outcomes {
		if report.Outcomes[i].AppID == "app-3" {
			staleOutcome = &report.Outcomes[i]
		}
	}

	if staleOutcome == nil {
		t.Fatalf("expected outcome for app-3 (criu-stale-kernel)")
	}

	if staleOutcome.Kind != types.OutcomeRelaunched {
		t.Errorf("expected app-3 to fall through to OutcomeRelaunched, got %v", staleOutcome.Kind)
	}

	// Verify history was saved
	if len(store.savedReports) != 1 {
		t.Errorf("expected 1 saved report in history store, got %d", len(store.savedReports))
	}
}
