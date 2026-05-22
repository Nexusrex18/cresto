package diff

import (
	"context"

	"github.com/Nexusrex18/cresto/internal/classifier"
	"github.com/Nexusrex18/cresto/internal/discovery"
	"github.com/Nexusrex18/cresto/internal/types"
)

type AppDiff struct {
	Missing   []types.AppEntry // In DB, but no longer running
	New       []types.AppEntry // Running now, but not in DB
	Unchanged []types.AppEntry // In DB and currently running
}

func CompareWorkspace(ctx context.Context, saved *types.Workspace, scanner discovery.ProcessDiscovery, engine classifier.WorkspaceClassifier) (*AppDiff, error) {
	// 1. Get live state
	procs, err := scanner.Scan(ctx)
	if err != nil {
		return nil, err
	}
	liveApps, err := engine.Classify(ctx, procs)
	if err != nil {
		return nil, err
	}

	// 2. Build lookup maps keyed by ExePath
	savedMap := make(map[string][]types.AppEntry)
	for _, app := range saved.Apps {
		savedMap[app.ExePath] = append(savedMap[app.ExePath], app)
	}

	liveMap := make(map[string][]types.AppEntry)
	for _, app := range liveApps {
		liveMap[app.ExePath] = append(liveMap[app.ExePath], app)
	}

	// 3. Calculate Diff
	diff := &AppDiff{}

	for exe, savedList := range savedMap {
		liveList := liveMap[exe]
		diffCount := len(liveList) - len(savedList)

		if diffCount == 0 {
			diff.Unchanged = append(diff.Unchanged, savedList...)
		} else if diffCount > 0 {
			diff.Unchanged = append(diff.Unchanged, savedList...)
		} else { // diffCount < 0
			diff.Unchanged = append(diff.Unchanged, liveList...)
			diff.Missing = append(diff.Missing, savedList[len(liveList):]...)
		}
	}

	for exe, liveList := range liveMap {
		savedList := savedMap[exe]
		if len(liveList) > len(savedList) {
			diff.New = append(diff.New, liveList[len(savedList):]...)
		}
	}

	return diff, nil
}
