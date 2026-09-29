package tmux

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/Nexusrex18/cresto/internal/types"
)

type TmuxRestoreOutcome struct {
	Kind           string 
	Session        string
	WindowsCreated int
	PanesCreated   int
	Error          string
}

func isDefaultShell(cmd string) bool {
	base := strings.ToLower(cmd)
	if idx := strings.LastIndex(base, "/"); idx != -1 {
		base = base[idx+1:]
	}
	switch base {
	case "bash", "zsh", "sh", "fish", "csh", "tcsh", "dash", "ksh":
		return true
	default:
		return false
	}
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
			paneTarget := fmt.Sprintf("%s:%d.%d", data.SessionName, wIdx, pIdx)
			if pIdx > 0 {
				cmd := exec.CommandContext(ctx, "tmux", "split-window", "-t", winTarget, "-c", pane.Cwd)
				_ = cmd.Run()
			}
			outcome.PanesCreated++

			// AutoRerun gate: only replay pane commands if explicitly enabled and not a standard shell
			if pane.AutoRerun && strings.TrimSpace(pane.CurrentCommand) != "" {
				cmdName := strings.TrimSpace(pane.CurrentCommand)
				if !isDefaultShell(cmdName) {
					runCmd := exec.CommandContext(ctx, "tmux", "send-keys", "-t", paneTarget, cmdName, "C-m")
					_ = runCmd.Run()
				}
			}
		}

		if window.Layout != "" {
			layoutCmd := exec.CommandContext(ctx, "tmux", "select-layout", "-t", winTarget, window.Layout)
			_ = layoutCmd.Run()
		}	
	}

	return outcome, nil
}