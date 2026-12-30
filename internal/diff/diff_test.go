package diff

import (
	"context"
	"testing"

	"github.com/Nexusrex18/cresto/internal/types"
)

type mockScanner struct {
	procs []types.RawProcess
}

func (m *mockScanner) Scan(ctx context.Context) ([]types.RawProcess, error) {
	return m.procs, nil
}

type mockClassifier struct {
	apps []types.AppEntry
}

func (m *mockClassifier) Classify(ctx context.Context, procs []types.RawProcess) ([]types.AppEntry, error) {
	return m.apps, nil
}

type mockTmuxScanner struct {
	sessions []types.TmuxSessionData
}

func (m *mockTmuxScanner) SaveSessions(ctx context.Context) ([]types.TmuxSessionData, error) {
	return m.sessions, nil
}

func TestCompareWorkspace_TmuxMatching(t *testing.T) {
	saved := &types.Workspace{
		Name: "test-ws",
		Apps: []types.AppEntry{
			{
				DisplayName: "tmux: 4",
				ExePath:     "/usr/bin/tmux",
				RestoreMode: types.RestoreModeTmux,
			},
			{
				DisplayName: "tmux: 6",
				ExePath:     "/usr/bin/tmux",
				RestoreMode: types.RestoreModeTmux,
			},
			{
				DisplayName: "brave",
				ExePath:     "/usr/bin/brave",
				RestoreMode: types.RestoreModeRelaunchNative,
			},
		},
	}

	scanner := &mockScanner{}
	classifier := &mockClassifier{
		apps: []types.AppEntry{
			{
				DisplayName: "tmux: server",
				ExePath:     "/usr/bin/tmux",
				RestoreMode: types.RestoreModeTmux,
			},
			{
				DisplayName: "brave",
				ExePath:     "/usr/bin/brave",
				RestoreMode: types.RestoreModeRelaunchNative,
			},
			{
				DisplayName: "nvim",
				ExePath:     "/usr/bin/nvim",
				RestoreMode: types.RestoreModeRelaunch,
			},
		},
	}

	// Live tmux has session 4 and a new session 'work', but session 6 was closed
	tmuxScanner := &mockTmuxScanner{
		sessions: []types.TmuxSessionData{
			{SessionName: "4"},
			{SessionName: "work"},
		},
	}

	diff, err := CompareWorkspace(context.Background(), saved, scanner, classifier, tmuxScanner)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Unchanged should be: tmux: 4 and brave
	if len(diff.Unchanged) != 2 {
		t.Errorf("expected 2 unchanged apps, got %d", len(diff.Unchanged))
	}
	hasTmux4 := false
	hasBrave := false
	for _, a := range diff.Unchanged {
		if a.DisplayName == "tmux: 4" {
			hasTmux4 = true
		}
		if a.DisplayName == "brave" {
			hasBrave = true
		}
	}
	if !hasTmux4 || !hasBrave {
		t.Errorf("expected tmux: 4 and brave in unchanged, got: %+v", diff.Unchanged)
	}

	// Missing should be: tmux: 6
	if len(diff.Missing) != 1 || diff.Missing[0].DisplayName != "tmux: 6" {
		t.Errorf("expected tmux: 6 in missing, got: %+v", diff.Missing)
	}

	// New should be: tmux: work and nvim
	if len(diff.New) != 2 {
		t.Errorf("expected 2 new apps, got %d", len(diff.New))
	}
	hasTmuxWork := false
	hasNvim := false
	for _, a := range diff.New {
		if a.DisplayName == "tmux: work" {
			hasTmuxWork = true
		}
		if a.DisplayName == "nvim" {
			hasNvim = true
		}
	}
	if !hasTmuxWork || !hasNvim {
		t.Errorf("expected tmux: work and nvim in new, got: %+v", diff.New)
	}
}
