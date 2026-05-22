package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/Nexusrex18/cresto/internal/checkpoint"
)

var targetApp string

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

		fmt.Printf("Preparing to restore workspace '%s'...\n", wsName)

		// 2. Connect to the Privileged Helper
		client, err := checkpoint.NewHelperClient()
		if err != nil {
			return fmt.Errorf("failed to connect to CRIU helper daemon: %w", err)
		}
		defer client.(interface{ Close() }).Close()

		dataDir := filepath.Join(os.Getenv("HOME"), ".local", "share", "cresto")
		manager := checkpoint.NewManager(client, dataDir)

		// 3. Find and restore the target app
		found := false
		for _, app := range ws.Apps {
			if targetApp != "" && !strings.Contains(strings.ToLower(app.DisplayName), strings.ToLower(targetApp)) {
				continue
			}

			if app.RestoreMode != "criu" {
				fmt.Printf("⏭️  Skipping %s (Mode: [%s])\n", app.DisplayName, app.RestoreMode)
				continue
			}

			found = true
			fmt.Printf("⏳ Restoring %s [CRIU]...\n", app.DisplayName)

			err := manager.RestoreApp(ctx, app, ws.ID)
			if err != nil {
				fmt.Printf("✗ Failed to restore %s: %v\n", app.DisplayName, err)
			} else {
				fmt.Printf("✓ Successfully restored %s!\n", app.DisplayName)
			}
		}

		if !found && targetApp != "" {
			fmt.Printf("✗ No CRIU app matching '%s' was found in this workspace.\n", targetApp)
		}

		return nil
	},
}

func init() {
	restoreCmd.Flags().StringVar(&targetApp, "app", "", "Only restore a specific application by name")
	rootCmd.AddCommand(restoreCmd)
}
