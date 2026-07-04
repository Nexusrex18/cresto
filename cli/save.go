// cli/save.go
package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Nexusrex18/cresto/internal/checkpoint"
	"github.com/Nexusrex18/cresto/internal/classifier"
	"github.com/Nexusrex18/cresto/internal/discovery"
	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/Nexusrex18/cresto/internal/tmux"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

var saveCmd = &cobra.Command{
	Use:   "save [name]",
	Short: "Save the current workspace state",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		workspaceName := args[0]
		ctx := context.Background()

		slog.Info("starting workspace save", "workspace", workspaceName)
		fmt.Printf("Scanning processes for workspace: %s...\n", workspaceName)

		// 1. Process Discovery
		// In a real run, this is /proc. For testing, it could be a fixture path.
		scanner := discovery.NewScannerWithProcRoot("/proc")
		procs, err := scanner.Scan(ctx)
		if err != nil {
			return fmt.Errorf("failed to scan processes: %w", err)
		}

		// 2. Classification
		engine := classifier.NewEngine()
		entries, err := engine.Classify(ctx, procs)
		if err != nil {
			return fmt.Errorf("failed to classify processes: %w", err)
		}

		fmt.Printf("Running tree-wide pre-flight checks...\n")
		for i, entry := range entries {
			if entry.RestoreMode != types.RestoreModeCRIU {
				continue
			}

			gpuFound := false

			for _, treePID := range entry.ProcessTree {
				hasMaps, err := scanner.HasGPUMaps(ctx, treePID)
				if err == nil && hasMaps {
					gpuFound = true
					break
				}

				fds, err := scanner.FDTable(ctx, treePID)
				if err != nil {
					continue
				}

				for _, fd := range fds {
					if strings.HasPrefix(fd.DevPath, "/dev/dri/") ||
						strings.HasPrefix(fd.DevPath, "/dev/kfd") ||
						strings.HasPrefix(fd.DevPath, "/dev/nvidia") {
						gpuFound = true
						break
					}
				}
				if gpuFound {
					break
				}
			}

			if gpuFound {
				entries[i].RestoreMode = types.RestoreModeManual
				entries[i].Fidelity = types.FidelityManual
				entries[i].Notes = "Downgraded: A child process holds an open GPU descriptor"
			}
		}

		workspaceID := uuid.NewString()
		now := time.Now().UTC()

		for i := range entries {
			entries[i].ID = uuid.NewString()
			entries[i].WorkspaceID = workspaceID
			entries[i].CreatedAt = now
			entries[i].UpdatedAt = now
		}

		ws := &types.Workspace{
			ID:          workspaceID,
			Name:        workspaceName,
			Description: "Saved via CLI",
			Tags:        []string{},
			Apps:        entries,
			CreatedAt:   now,
			UpdatedAt:   now,
			SchemaVer:   1,
		}

		// 4. Persistence
		if err := dbStore.SaveWorkspace(ctx, ws); err != nil {
			slog.Error("failed to persist workspace", "err", err)
			return fmt.Errorf("failed to save to database: %w", err)
		}

		fmt.Println("\n📦 Scanning for active tmux sessions...")
		tmuxAdapter := tmux.NewAdapter()

		tmuxSessions, err := tmuxAdapter.SaveSessions(ctx)
		if err != nil {
			fmt.Printf("⚠️ Failed to capture tmux state: %v\n", err)
		} else if len(tmuxSessions) > 0 {
			var tmuxAppID string
			for _, entry := range entries {
				// Check for your specific tmux string or types.RestoreMode constant
				if entry.RestoreMode == "tmux" { 
					tmuxAppID = entry.ID
					break
				}
			}

			if tmuxAppID != "" {
				for _, sessionData := range tmuxSessions {
					sessionData.AppEntryID = tmuxAppID 
					
					err := dbStore.SaveTmuxSession(ctx, &sessionData) 
					if err != nil {
						fmt.Printf("✗ Database error saving tmux session '%s': %v\n", sessionData.SessionName, err)
					} else {
						fmt.Printf("✓ Captured tmux session '%s' (%d windows)\n", sessionData.SessionName, len(sessionData.Windows))
					}
				}
			} else {
				fmt.Println("⚠️ tmux session running, but no tmux app entry was classified by the scanner.")
			}
		} else {
			fmt.Println("ℹ️ No active tmux sessions found.")
		}

		// 5. User Review Output
		fmt.Printf("\nSaved %d applications to workspace '%s':\n\n", len(entries), workspaceName)

		// 3. User Review (TUI fallback using text/tabwriter for now)
		// fmt.Printf("\nDiscovered %d eligible applications:\n\n", len(entries))

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "APP\tPID\tTREE SIZE\tMODE\tFIDELITY")
		fmt.Fprintln(w, "---\t---\t---------\t----\t--------")

		for _, e := range entries {
			// Skip printing generic background daemons for UI clarity if they clutter,
			// but for this stub we print everything.
			if e.RestoreMode == types.RestoreModeCRIU && len(e.ProcessTree) == 1 && e.PID < 10000 {
				continue
			}

			fmt.Fprintf(w, "%s\t%d\t%d procs\t[%s]\t%s\n",
				e.DisplayName,
				e.PID,
				len(e.ProcessTree),
				e.RestoreMode,
				e.Fidelity,
			)
		}
		w.Flush()

		client, err := checkpoint.NewHelperClient()
		if err != nil {
			slog.Warn("Failed to connect to helper daemon. Checkpoints skipped.", "err", err)
		} else {
			defer client.(interface{ Close() }).Close()

			dataDir := filepath.Join(os.Getenv("HOME"), ".local", "share", "cresto")
			manager := checkpoint.NewManager(client, dataDir)

			fmt.Printf("\nExecuting CRIU Checkpoints...\n")
			err = manager.CheckpointWorkspace(ctx, ws)
			if err != nil {
				fmt.Printf("✗ Checkpoint orchestration encountered an error: %v\n", err)
			} else {
				fmt.Printf("✓ CRIU Checkpoints complete. Images saved to %s/checkpoints/%s\n", dataDir, ws.ID)
			}
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(saveCmd)
}
