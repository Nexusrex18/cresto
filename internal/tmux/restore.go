package tmux

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/Nexusrex18/cresto/internal/types"
)

type TmuxRestoreOutcome struct {
	Kind           string 
	Session        string
	WindowsCreated int
	PanesCreated   int
	Error          string
}

func (a *tmuxAdapter) RestoreSession(ctx context.Context, data *types.TmuxSessionData) (*TmuxRestoreOutcome, error) {

	checkCmd := exec.CommandContext(ctx, "tmux", "has-session", "-t", data.SessionName)
	if checkCmd.Run() == nil {
		return &TmuxRestoreOutcome{
			Kind:    "reattached",
			Session: data.SessionName,
		}, nil
	}

	outcome := &TmuxRestoreOutcome{
		Kind:    "reconstructed",
		Session: data.SessionName,
	}

	for wIdx, window := range data.Windows {
		baseCwd := ""
		if len(window.Panes) > 0 {
			baseCwd = window.Panes[0].Cwd
		} 

		if wIdx == 0 {
			cmd := exec.CommandContext(ctx, "tmux", "new-session", "-d", "-s", data.SessionName, "-n", window.Name, "-c", baseCwd)
			if err := cmd.Run(); err != nil {
				return nil, fmt.Errorf("failed to create tmux session %s: %w", data.SessionName, err)
			}
		} else {
			cmd := exec.CommandContext(ctx, "tmux", "new-window", "-t", data.SessionName, "-n", window.Name, "-c", baseCwd)
			if err := cmd.Run(); err != nil {
				continue // Skip failing windows, try to restore the rest
			}
		}

		outcome.WindowsCreated++

		winTarget := fmt.Sprintf("%s:%d", data.SessionName, wIdx)

		for pIdx, pane := range window.Panes {
			if pIdx > 0 {
				cmd := exec.CommandContext(ctx, "tmux", "split-window", "-t", winTarget, "-c", pane.Cwd)
				_ = cmd.Run()
			}
			outcome.PanesCreated++
		}

		if window.Layout != "" {
			layoutCmd := exec.CommandContext(ctx, "tmux", "select-layout", "-t", winTarget, window.Layout)
			_ = layoutCmd.Run()
		}	
	}

	return outcome, nil
}