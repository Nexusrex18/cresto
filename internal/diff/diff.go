package diff

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/Nexusrex18/cresto/internal/types"
)

type AppDiff struct {
	Missing   []types.AppEntry // In DB, but no longer running
	New       []types.AppEntry // Running now, but not in DB
	Unchanged []types.AppEntry // In DB and currently running
}

type ProcessScanner interface {
	Scan(ctx context.Context) ([]types.RawProcess, error)
}

type AppClassifier interface {
	Classify(ctx context.Context, procs []types.RawProcess) ([]types.AppEntry, error)
}

type TmuxScanner interface {
	SaveSessions(ctx context.Context) ([]types.TmuxSessionData, error)
}

func CompareWorkspace(
	ctx context.Context,
	saved *types.Workspace,
	scanner ProcessScanner,
	engine AppClassifier,
	tmuxAdapter TmuxScanner,
) (*AppDiff, error) {
	// 1. Get live process state
	procs, err := scanner.Scan(ctx)
	if err != nil {
		return nil, err
	}
	liveApps, err := engine.Classify(ctx, procs)
	if err != nil {
		return nil, err
	}

	// 2. Resolve live tmux sessions if tmux adapter is provided
	if tmuxAdapter != nil {
		tmuxSessions, err := tmuxAdapter.SaveSessions(ctx)
		if err == nil && len(tmuxSessions) > 0 {
			tmuxExe, _ := exec.LookPath("tmux")
			if tmuxExe == "" {
				tmuxExe = "/usr/bin/tmux"
			}

			// Filter out generic tmux server/child process entries
			var filtered []types.AppEntry
			for _, e := range liveApps {
				if e.RestoreMode != types.RestoreModeTmux {
					filtered = append(filtered, e)
				}
			}
			liveApps = filtered

			// Add each distinct live tmux session
			for _, s := range tmuxSessions {
				liveApps = append(liveApps, types.AppEntry{
					DisplayName: fmt.Sprintf("tmux: %s", s.SessionName),
					ExePath:     tmuxExe,
					RestoreMode: types.RestoreModeTmux,
					Fidelity:    types.FidelityNearExact,
				})
			}
		}
	}

	// 3. Match saved apps against live apps
	diff := &AppDiff{}
	matchedLive := make([]bool, len(liveApps))

	for _, savedApp := range saved.Apps {
		matchIdx := -1

		// First pass: match exact DisplayName (and ExePath if not empty)
		for i, liveApp := range liveApps {
			if matchedLive[i] {
				continue
			}
			if liveApp.DisplayName == savedApp.DisplayName {
				if savedApp.RestoreMode == types.RestoreModeTmux || liveApp.ExePath == savedApp.ExePath || savedApp.ExePath == "" {
					matchIdx = i
					break
				}
			}
		}

		// Second pass: fallback match on ExePath for non-tmux apps
		if matchIdx == -1 && savedApp.RestoreMode != types.RestoreModeTmux && savedApp.ExePath != "" {
			for i, liveApp := range liveApps {
				if matchedLive[i] {
					continue
				}
				if liveApp.RestoreMode != types.RestoreModeTmux && liveApp.ExePath == savedApp.ExePath {
					matchIdx = i
					break
				}
			}
		}

		if matchIdx != -1 {
			matchedLive[matchIdx] = true
			diff.Unchanged = append(diff.Unchanged, savedApp)
		} else {
			diff.Missing = append(diff.Missing, savedApp)
		}
	}

	// 4. Any unmatched live apps are considered New
	for i, liveApp := range liveApps {
		if !matchedLive[i] {
			diff.New = append(diff.New, liveApp)
		}
	}

	return diff, nil
}
