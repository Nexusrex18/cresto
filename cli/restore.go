package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Nexusrex18/cresto/internal/checkpoint"
	"github.com/Nexusrex18/cresto/internal/orchestrator"
	"github.com/Nexusrex18/cresto/internal/relaunch"
	"github.com/Nexusrex18/cresto/internal/tmux"
	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/spf13/cobra"
)

var (
	restoreOnlyApps    []string
	restoreExcludeApps []string
	dryRun             bool
)

var restoreCmd = &cobra.Command{
	Use:   "restore [workspace-name]",
	Short: "Restore a saved workspace",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wsName := args[0]
		ctx := context.Background()

		// 1. Load the workspace from SQLite
		ws, err := dbStore.GetWorkspaceByName(ctx, wsName)
		if err != nil {
			return fmt.Errorf("could not load workspace %q: %w", wsName, err)
		}

		// 2. Filter apps if --app or --exclude are specified
		if len(restoreOnlyApps) > 0 || len(restoreExcludeApps) > 0 {
			ws.Apps = filterEntries(ws.Apps, restoreOnlyApps, restoreExcludeApps)
			if len(ws.Apps) == 0 {
				return fmt.Errorf("no applications matched the selection; restore aborted")
			}
		}

		registry := relaunch.NewDefaultRegistry()

		// 3. Handle --dry-run
		if dryRun {
			orchestrator.PrintDryRunPlan(ws, registry, dbStore, "")
			return nil
		}

		// 4. Connect to Privileged Helper if CRIU apps are present
		hasCRIU := false
		for _, app := range ws.Apps {
			if app.RestoreMode == types.RestoreModeCRIU {
				hasCRIU = true
				break
			}
		}

		var cpManager *checkpoint.Manager
		if hasCRIU {
			client, err := checkpoint.NewHelperClient()
			if err != nil {
				return fmt.Errorf("failed to connect to CRIU helper daemon: %w", err)
			}
			defer client.(interface{ Close() }).Close()

			dataDir := filepath.Join(os.Getenv("HOME"), ".local", "share", "cresto")
			cpManager = checkpoint.NewManagerWithStore(client, dataDir, dbStore)
		}

		tmuxAdapter := tmux.NewAdapter()
		orch := orchestrator.NewOrchestrator(cpManager, registry, tmuxAdapter, dbStore)

		fmt.Printf("Restoring workspace %q (%d apps)\n", ws.Name, len(ws.Apps))
		fmt.Println(strings.Repeat("─", 70))

		opts := orchestrator.RestoreOptions{
			DryRun:      false,
			TimeoutSecs: 30,
			OnOutcome: func(app types.AppEntry, outcome types.RestoreOutcome) {
				orchestrator.PrintOutcomeLine(app, outcome)
			},
		}

		report, err := orch.Restore(ctx, ws, opts)
		if err != nil {
			return err
		}

		orchestrator.PrintRestoreReport(report, nil)
		return nil
	},
}

func init() {
	restoreCmd.Flags().StringSliceVar(&restoreOnlyApps, "app", nil, "Only restore applications matching these names (can be repeated)")
	restoreCmd.Flags().StringSliceVar(&restoreExcludeApps, "exclude", nil, "Exclude applications matching these names (can be repeated)")
	restoreCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview restore plan without executing any changes")
	rootCmd.AddCommand(restoreCmd)
}
