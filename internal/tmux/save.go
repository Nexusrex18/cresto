package tmux

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/Nexusrex18/cresto/internal/types"
)

// GetPanePIDs returns a set of all PIDs currently running inside any tmux pane.
// These must be excluded from CRIU classification.
func (a *tmuxAdapter) GetPanePIDs(ctx context.Context) (map[int]bool, error) {
	if !a.ServerAlive(ctx) {
		return map[int]bool{}, nil
	}

	out, err := exec.CommandContext(ctx, "tmux", "list-panes", "-a", "-F", "#{pane_pid}").Output()
	if err != nil {
		return map[int]bool{}, nil
	}

	pids := map[int]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		pid, err := strconv.Atoi(line)
		if err == nil {
			pids[pid] = true
		}
	}
	return pids, nil
}

func (a *tmuxAdapter) SaveSessions(ctx context.Context) ([]types.TmuxSessionData, error) {
	if !a.ServerAlive(ctx) {
		return nil, nil
	}

	out, err := exec.CommandContext(ctx, "tmux", "list-sessions", "-F", "#{session_name}").Output()
	if err != nil {
		return nil, fmt.Errorf("tmux list-sessions failed: %w", err)
	}

	sessionNames := strings.Fields(strings.TrimSpace(string(out)))
	var result []types.TmuxSessionData

	for _, sessionName := range sessionNames {

		wOut, err := exec.CommandContext(ctx, "tmux", "list-windows", "-t", sessionName, "-F", "#{window_index}|#{window_name}|#{window_layout}").Output()
		if err != nil {
			continue
		}

		var windows []types.TmuxWindow
		for _, line := range strings.Split(strings.TrimSpace(string(wOut)), "\n") {
			parts := strings.SplitN(line, "|", 3)
			if len(parts) != 3 {
				continue
			}

			winID := fmt.Sprintf("%s:%s", sessionName, parts[0])

			panes, _ := a.capturePanes(ctx, winID)

			windows = append(windows, types.TmuxWindow{
				Name: 	parts[1],
				Layout: parts[2],
				Panes: 	panes,
			})
		}

		result = append(result, types.TmuxSessionData{
			ID: 			uuid.NewString(),
			SessionName:	sessionName,
			Windows: 		windows,
			CapturedAt: 	time.Now().UTC(),
		})
	}

	return result, nil
}
 

func (a *tmuxAdapter) capturePanes(ctx context.Context, targetWindow string) ([]types.TmuxPane, error) {
	out, err := exec.CommandContext(ctx, "tmux", "list-panes", "-t", targetWindow, "-F", "#{pane_index}|#{pane_current_path}|#{pane_current_command}").Output()
	if err != nil {
		return nil, err
	}

	var panes []types.TmuxPane
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.SplitN(line, "|", 3)
		if len(parts) != 3 {
			continue
		}

		index, _ := strconv.Atoi(parts[0])
		panes = append(panes, types.TmuxPane{
			Index: 			index,
			Cwd: 			parts[1],
			CurrentCommand: parts[2],
			AutoRerun: 		false,
		})
 	}

	return panes, nil
}
