package orchestrator

import (
	"fmt"
	"sort"

	"github.com/Nexusrex18/cresto/internal/types"
)

// TopologicalSort returns stages of apps that can run concurrently.
// Apps in the same stage have no unresolved dependencies on each other.
// Stage N must complete before stage N+1 begins.
// Apps within each stage are sorted by StartupOrder ascending.
// Returns an error if a dependency cycle is detected.
func TopologicalSort(apps []types.AppEntry) ([][]types.AppEntry, error) {
	if len(apps) == 0 {
		return nil, nil
	}

	appByID := make(map[string]types.AppEntry, len(apps))
	appByName := make(map[string]string, len(apps)) // name -> ID mapping for human-friendly depends_on
	inDegree := make(map[string]int, len(apps))
	dependents := make(map[string][]string, len(apps))

	for _, app := range apps {
		appByID[app.ID] = app
		appByName[app.DisplayName] = app.ID
		inDegree[app.ID] = 0
	}

	for _, app := range apps {
		for _, dep := range app.DependsOn {
			// Resolve dependency by ID or DisplayName
			depID := dep
			if _, ok := appByID[depID]; !ok {
				if id, found := appByName[dep]; found {
					depID = id
				} else {
					// Dependency is not in this workspace, skip
					continue
				}
			}

			if depID == app.ID {
				return nil, fmt.Errorf("app %q has self-dependency", app.DisplayName)
			}

			inDegree[app.ID]++
			dependents[depID] = append(dependents[depID], app.ID)
		}
	}

	// Find all nodes with 0 in-degree for stage 0
	var currentStage []types.AppEntry
	for _, app := range apps {
		if inDegree[app.ID] == 0 {
			currentStage = append(currentStage, app)
		}
	}

	sortByStartupOrder(currentStage)

	var stages [][]types.AppEntry
	visitedCount := 0

	for len(currentStage) > 0 {
		stages = append(stages, currentStage)
		visitedCount += len(currentStage)

		var nextStage []types.AppEntry
		for _, app := range currentStage {
			for _, depAppID := range dependents[app.ID] {
				inDegree[depAppID]--
				if inDegree[depAppID] == 0 {
					nextStage = append(nextStage, appByID[depAppID])
				}
			}
		}

		sortByStartupOrder(nextStage)
		currentStage = nextStage
	}

	if visitedCount < len(apps) {
		return nil, fmt.Errorf("dependency cycle detected among applications in workspace")
	}

	return stages, nil
}

func sortByStartupOrder(stage []types.AppEntry) {
	sort.SliceStable(stage, func(i, j int) bool {
		return stage[i].StartupOrder < stage[j].StartupOrder
	})
}
