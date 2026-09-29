package tmux

import (
	"context"
	"testing"
	"time"

	"github.com/Nexusrex18/cresto/internal/types"
)

func TestIsDefaultShell(t *testing.T) {
	shells := []string{
		"bash",
		"/bin/bash",
		"/usr/bin/bash",
		"zsh",
		"/usr/bin/zsh",
		"sh",
		"/bin/sh",
		"fish",
		"csh",
		"tcsh",
		"dash",
		"ksh",
	}

	for _, s := range shells {
		if !isDefaultShell(s) {
			t.Errorf("expected %q to be recognized as default shell, got false", s)
		}
	}

	nonShells := []string{
		"nvim",
		"/usr/bin/nvim",
		"vim",
		"node",
		"python3",
		"npm",
		"htop",
		"cargo",
		"git",
	}

	for _, ns := range nonShells {
		if isDefaultShell(ns) {
			t.Errorf("expected %q to not be recognized as default shell, got true", ns)
		}
	}
}

func TestTmuxPaneAutoRerunDefault(t *testing.T) {
	pane := types.TmuxPane{
		Index:          0,
		Cwd:            "/home/user/project",
		CurrentCommand: "nvim",
	}

	if pane.AutoRerun {
		t.Errorf("expected TmuxPane.AutoRerun to default to false, got true")
	}
}

func TestTmuxRestoreOutcomeStructures(t *testing.T) {
	session := types.TmuxSessionData{
		ID:          "test-id",
		SessionName: "test-session",
		CapturedAt:  time.Now().UTC(),
		Windows: []types.TmuxWindow{
			{
				Name:   "code",
				Layout: "main-vertical",
				Panes: []types.TmuxPane{
					{
						Index:          0,
						Cwd:            "/home/user/project",
						CurrentCommand: "nvim",
						AutoRerun:      false,
					},
					{
						Index:          1,
						Cwd:            "/home/user/project",
						CurrentCommand: "npm run dev",
						AutoRerun:      true,
					},
				},
			},
		},
	}

	if len(session.Windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(session.Windows))
	}
	if len(session.Windows[0].Panes) != 2 {
		t.Fatalf("expected 2 panes, got %d", len(session.Windows[0].Panes))
	}
	if session.Windows[0].Panes[0].AutoRerun != false {
		t.Errorf("pane 0 AutoRerun should be false")
	}
	if session.Windows[0].Panes[1].AutoRerun != true {
		t.Errorf("pane 1 AutoRerun should be true")
	}
}

func TestServerAliveWhenNoTmux(t *testing.T) {
	// Adapter creation should succeed regardless of tmux status
	adapter := NewAdapter()
	if adapter == nil {
		t.Fatal("expected NewAdapter to return non-nil adapter")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// ServerAlive returns a boolean (will be false if tmux server isn't running)
	_ = adapter.ServerAlive(ctx)
}
