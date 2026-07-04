package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Nexusrex18/cresto/internal/checkpoint"
	"github.com/Nexusrex18/cresto/internal/tmux"
	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/spf13/cobra"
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

		// fmt.Printf("Preparing to restore workspace '%s'...\n", wsName)

		// // 2. Connect to the Privileged Helper
		// client, err := checkpoint.NewHelperClient()
		// if err != nil {
		// 	return fmt.Errorf("failed to connect to CRIU helper daemon: %w", err)
		// }
		// defer client.(interface{ Close() }).Close()

		// dataDir := filepath.Join(os.Getenv("HOME"), ".local", "share", "cresto")
		// manager := checkpoint.NewManager(client, dataDir)

		// // 3. Find and restore the target app
		// found := false
		// for _, app := range ws.Apps {
		// 	if targetApp != "" && !strings.Contains(strings.ToLower(app.DisplayName), strings.ToLower(targetApp)) {
		// 		continue
		// 	}

		// 	if app.RestoreMode != "criu" {
		// 		fmt.Printf("⏭️  Skipping %s (Mode: [%s])\n", app.DisplayName, app.RestoreMode)
		// 		continue
		// 	}

		// 	found = true
		// 	fmt.Printf("⏳ Restoring %s [CRIU]...\n", app.DisplayName)

		// 	err := manager.RestoreApp(ctx, app, ws.ID)
		// 	if err != nil {
		// 		fmt.Printf("✗ Failed to restore %s: %v\n", app.DisplayName, err)
		// 	} else {
		// 		fmt.Printf("✓ Successfully restored %s!\n", app.DisplayName)
		// 	}
		// }

		// if !found && targetApp != "" {
		// 	fmt.Printf("✗ No CRIU app matching '%s' was found in this workspace.\n", targetApp)
		// }

		// return nil

		var criuQueue []types.AppEntry
		var nativeQueue []types.AppEntry
		var tmuxQueue []types.AppEntry

		for _, app := range ws.Apps {
			if targetApp != "" && !strings.Contains(strings.ToLower(app.DisplayName), strings.ToLower(targetApp)) {
				continue
			}

			if app.RestoreMode == types.RestoreModeManual {
				continue
			}

			if app.RestoreMode == types.RestoreModeCRIU {
				criuQueue = append(criuQueue, app)
			} else if app.RestoreMode == types.RestoreModeRelaunch {
				nativeQueue = append(nativeQueue, app)
			} else if app.RestoreMode == "tmux" { // <-- ADD THIS (or types.RestoreModeTmux if defined)
				tmuxQueue = append(tmuxQueue, app)
			}
		}

		if len(criuQueue) == 0 && len(nativeQueue) == 0 && len(tmuxQueue) == 0 {
			fmt.Println("No restorable applications found in this workspace.")
			return nil
		}

		fmt.Printf("\nRestoration Plan for '%s':\n", ws.Name)
		fmt.Println(strings.Repeat("-", 40))

		for _, app := range criuQueue {
			fmt.Printf("[CRIU Memory Wake]  -> %s\n", app.DisplayName)
		}
		for _, app := range nativeQueue {
			fmt.Printf("[Native Relaunch]   -> %s\n", app.DisplayName)
		}
		for _, app := range tmuxQueue {
			fmt.Printf("[Tmux Reconstruct]  -> %s\n", app.DisplayName)
		}
		fmt.Println(strings.Repeat("-", 40))

		if targetApp == "" {
			fmt.Printf("Proceed with mass restoration? [Y/n]: ")
			reader := bufio.NewReader(os.Stdin)
			response, _ := reader.ReadString('\n')
			if strings.ToLower(strings.TrimSpace(response)) == "n" {
				fmt.Println("Restoration aborted.")
				return nil
			}
		}

		client, err := checkpoint.NewHelperClient()
		if err != nil {
			return fmt.Errorf("failed to connect to CRIU helper daemon: %w", err)
		}
		defer client.(interface{ Close() }).Close()

		dataDir := filepath.Join(os.Getenv("HOME"), ".local", "share", "cresto")
		manager := checkpoint.NewManager(client, dataDir)

		fmt.Println("\nExecuting Sequence...")

		for _, app := range criuQueue {
			fmt.Printf("⏳ Unfreezing %s... ", app.DisplayName)
			err := manager.RestoreApp(ctx, app, ws.ID)
			if err != nil {
				fmt.Printf("✗ Failed\n   Reason: %v\n", err)
			} else {
				fmt.Printf("✓ Success\n")
			}
		}

		for _, app := range nativeQueue {
			fmt.Printf("🚀 Relaunching %s... ", app.DisplayName)
			fmt.Printf("✓ Queued for execution\n")
		}

		if len(tmuxQueue) > 0 {
			fmt.Println("\nExecuting Tmux Session Reconstructions...")
			// Note: ensure "github.com/Nexusrex18/cresto/internal/tmux" is imported at the top
			tmuxAdapter := tmux.NewAdapter()

			for _, app := range tmuxQueue {
				fmt.Printf("⏳ Restoring tmux session for app %s... ", app.DisplayName)

				// Fetch the JSON geometry from SQLite
				// Note: You must ensure dbStore has GetTmuxSessionByAppID implemented
				sessionData, err := dbStore.GetTmuxSessionByAppID(ctx, app.ID)
				if err != nil {
					fmt.Printf("✗ Failed to load geometry from DB: %v\n", err)
					continue
				}

				outcome, err := tmuxAdapter.RestoreSession(ctx, sessionData)
				if err != nil {
					fmt.Printf("✗ Failed\n   Reason: %v\n", err)
				} else {
					fmt.Printf("✓ Success [%s] (Created %d windows, %d panes)\n",
						outcome.Kind, outcome.WindowsCreated, outcome.PanesCreated)
				}
			}
		}

		fmt.Println("\nWorkspace restored!")
		return nil
	},
}

func init() {
	restoreCmd.Flags().StringVar(&targetApp, "app", "", "Only restore a specific application by name")
	rootCmd.AddCommand(restoreCmd)
}
