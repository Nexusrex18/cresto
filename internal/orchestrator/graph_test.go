package orchestrator

import (
	"testing"

	"github.com/Nexusrex18/cresto/internal/types"
)

func TestTopologicalSort(t *testing.T) {
	t.Run("Empty apps", func(t *testing.T) {
		stages, err := TopologicalSort(nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(stages) != 0 {
			t.Errorf("expected 0 stages, got %d", len(stages))
		}
	})

	t.Run("Linear dependency A -> B -> C", func(t *testing.T) {
		apps := []types.AppEntry{
			{ID: "c", DisplayName: "server", DependsOn: []string{"b"}, StartupOrder: 0},
			{ID: "a", DisplayName: "database", DependsOn: nil, StartupOrder: 0},
			{ID: "b", DisplayName: "redis", DependsOn: []string{"a"}, StartupOrder: 0},
		}

		stages, err := TopologicalSort(apps)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(stages) != 3 {
			t.Fatalf("expected 3 stages, got %d", len(stages))
		}
		if len(stages[0]) != 1 || stages[0][0].ID != "a" {
			t.Errorf("stage 0 should be 'a' (database), got %v", stages[0])
		}
		if len(stages[1]) != 1 || stages[1][0].ID != "b" {
			t.Errorf("stage 1 should be 'b' (redis), got %v", stages[1])
		}
		if len(stages[2]) != 1 || stages[2][0].ID != "c" {
			t.Errorf("stage 2 should be 'c' (server), got %v", stages[2])
		}
	})

	t.Run("Diamond dependency with concurrency", func(t *testing.T) {
		// A is DB
		// B and C depend on A
		// D depends on B and C
		apps := []types.AppEntry{
			{ID: "d", DisplayName: "frontend", DependsOn: []string{"b", "c"}},
			{ID: "b", DisplayName: "api-1", DependsOn: []string{"database"}}, // by name
			{ID: "c", DisplayName: "api-2", DependsOn: []string{"database"}},
			{ID: "a", DisplayName: "database"},
		}

		stages, err := TopologicalSort(apps)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(stages) != 3 {
			t.Fatalf("expected 3 stages, got %d", len(stages))
		}
		if len(stages[0]) != 1 || stages[0][0].ID != "a" {
			t.Errorf("stage 0 should be 'a', got %v", stages[0])
		}
		if len(stages[1]) != 2 {
			t.Errorf("stage 1 should have 2 concurrent apps, got %d", len(stages[1]))
		}
		if len(stages[2]) != 1 || stages[2][0].ID != "d" {
			t.Errorf("stage 2 should be 'd', got %v", stages[2])
		}
	})

	t.Run("Cycle detection", func(t *testing.T) {
		apps := []types.AppEntry{
			{ID: "a", DisplayName: "service-a", DependsOn: []string{"service-b"}},
			{ID: "b", DisplayName: "service-b", DependsOn: []string{"service-a"}},
		}

		_, err := TopologicalSort(apps)
		if err == nil {
			t.Fatalf("expected cycle error, got nil")
		}
	})

	t.Run("Tie breaking by StartupOrder", func(t *testing.T) {
		apps := []types.AppEntry{
			{ID: "app-late", DisplayName: "late", StartupOrder: 10},
			{ID: "app-early", DisplayName: "early", StartupOrder: 1},
			{ID: "app-mid", DisplayName: "mid", StartupOrder: 5},
		}

		stages, err := TopologicalSort(apps)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(stages) != 1 {
			t.Fatalf("expected 1 stage with 3 apps, got %d", len(stages))
		}
		stage := stages[0]
		if stage[0].ID != "app-early" || stage[1].ID != "app-mid" || stage[2].ID != "app-late" {
			t.Errorf("expected sorted by StartupOrder [early, mid, late], got [%s, %s, %s]",
				stage[0].DisplayName, stage[1].DisplayName, stage[2].DisplayName)
		}
	})
}
