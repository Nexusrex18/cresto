// cli/save.go
package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Nexusrex18/cresto/internal/checkpoint"
	"github.com/Nexusrex18/cresto/internal/classifier"
	"github.com/Nexusrex18/cresto/internal/desktop"
	"github.com/Nexusrex18/cresto/internal/discovery"
	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/Nexusrex18/cresto/internal/tmux"
	"github.com/Nexusrex18/cresto/tui"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

var (
	saveTags        []string
	saveInteractive bool
	saveOnlyApps    []string
	saveExcludeApps []string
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

		// 2. Query tmux pane PIDs BEFORE classification
		// Any process running inside a tmux pane belongs to tmux restore, not CRIU
		tmuxAdapter := tmux.NewAdapter()
		tmuxPanePIDs, err := tmuxAdapter.GetPanePIDs(ctx)
		if err != nil {
			slog.Warn("could not get tmux pane PIDs — tmux processes may be misclassified", "err", err)
			tmuxPanePIDs = map[int]bool{}
		}

		// 3. Classification with exclusions
		engine := classifier.NewEngine()
		entries, err := engine.ClassifyWithExclusions(ctx, procs, tmuxPanePIDs)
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

		desktopAdapter := desktop.DetectAdapter()
		if desktopAdapter.IsAvailable() {
			for i := range entries {
				meta, err := desktopAdapter.CaptureWindow(ctx, entries[i].PID)
				if err == nil && meta != nil {
					entries[i].WindowMeta = meta
				} else {
					for _, childPID := range entries[i].ProcessTree {
						childMeta, childErr := desktopAdapter.CaptureWindow(ctx, childPID)
						if childErr == nil && childMeta != nil {
							entries[i].WindowMeta = childMeta
							break
						}
					}
				}
			}
		}

		for i := range entries {
			entries[i].ID = uuid.NewString()
			entries[i].WorkspaceID = workspaceID
			entries[i].CreatedAt = now
			entries[i].UpdatedAt = now
		}

		tags := saveTags
		if tags == nil {
			tags = []string{}
		}

		ws := &types.Workspace{
			ID:          workspaceID,
			Name:        workspaceName,
			Description: "Saved via CLI",
			Tags:        tags,
			Apps:        entries,
			CreatedAt:   now,
			UpdatedAt:   now,
			SchemaVer:   1,
		}

		fmt.Println("\n📦 Scanning for active tmux sessions...")
		tmuxSessions, err := tmuxAdapter.SaveSessions(ctx)
		if err != nil {
			fmt.Printf("⚠️ Failed to capture tmux state: %v\n", err)
		} else if len(tmuxSessions) > 0 {
			tmuxExe, _ := exec.LookPath("tmux")
			if tmuxExe == "" {
				tmuxExe = "/usr/bin/tmux"
			}

			// If classifier found a generic tmux entry, remove it so we can insert per-session entries
			var filteredEntries []types.AppEntry
			for _, e := range entries {
				if e.RestoreMode != types.RestoreModeTmux {
					filteredEntries = append(filteredEntries, e)
				}
			}
			entries = filteredEntries

			for i := range tmuxSessions {
				sessionAppID := uuid.NewString()
				tmuxSessions[i].AppEntryID = sessionAppID

				entries = append(entries, types.AppEntry{
					ID:          sessionAppID,
					WorkspaceID: workspaceID,
					DisplayName: fmt.Sprintf("tmux: %s", tmuxSessions[i].SessionName),
					ExePath:     tmuxExe,
					RestoreMode: types.RestoreModeTmux,
					Fidelity:    types.FidelityNearExact,
					Confidence:  1.0,
					CreatedAt:   now,
					UpdatedAt:   now,
				})
			}
		} else {
			fmt.Println("ℹ️ No active tmux sessions found.")
		}

		// ── Selective Save ──────────────────────────────────────────────
		selectionActive := saveInteractive || len(saveOnlyApps) > 0 || len(saveExcludeApps) > 0

		if selectionActive {
			if saveInteractive {
				// Build list of user-facing apps for the interactive selector
				var eligible []types.AppEntry
				for _, e := range entries {
					if isUserFacingApp(e) {
						eligible = append(eligible, e)
					}
				}

				// Pre-filter the interactive list if --app or --exclude was specified
				if len(saveOnlyApps) > 0 || len(saveExcludeApps) > 0 {
					eligible = filterEntries(eligible, saveOnlyApps, saveExcludeApps)
				}

				if len(eligible) == 0 {
					return fmt.Errorf("no eligible applications matched the pre-filter to select from")
				}

				selected, err := tui.RunAppSelector(eligible)
				if err != nil {
					return fmt.Errorf("interactive selection failed: %w", err)
				}
				if selected == nil {
					fmt.Println("Save cancelled.")
					return nil
				}

				entries = selected
			} else {
				// Non-interactive flag-based filtering
				entries = filterEntries(entries, saveOnlyApps, saveExcludeApps)
			}

			if len(entries) == 0 {
				return fmt.Errorf("no applications matched the selection; workspace save aborted")
			}

			// Filter tmux sessions to only those whose app entry was selected
			selectedIDs := make(map[string]bool, len(entries))
			for _, e := range entries {
				selectedIDs[e.ID] = true
			}
			var filteredTmux []types.TmuxSessionData
			for _, s := range tmuxSessions {
				if selectedIDs[s.AppEntryID] {
					filteredTmux = append(filteredTmux, s)
				}
			}
			tmuxSessions = filteredTmux

			fmt.Printf("Selected %d of the discovered applications.\n", len(entries))
		}

		ws.Apps = entries

		// 4. Persistence
		if err := dbStore.SaveWorkspace(ctx, ws); err != nil {
			slog.Error("failed to persist workspace", "err", err)
			return fmt.Errorf("failed to save to database: %w", err)
		}

		if len(tmuxSessions) > 0 {
			for _, sessionData := range tmuxSessions {
				err := dbStore.SaveTmuxSession(ctx, &sessionData)
				if err != nil {
					fmt.Printf("✗ Database error saving tmux session '%s': %v\n", sessionData.SessionName, err)
				} else {
					fmt.Printf("✓ Captured tmux session '%s' (%d windows)\n", sessionData.SessionName, len(sessionData.Windows))
				}
			}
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
			manager := checkpoint.NewManagerWithStore(client, dataDir, dbStore)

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

// cleanPatterns trims and lowercases patterns, filtering out empty entries.
func cleanPatterns(patterns []string) []string {
	var cleaned []string
	for _, p := range patterns {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			cleaned = append(cleaned, p)
		}
	}
	return cleaned
}

// filterEntries applies --app and --exclude patterns to the entry list.
// Matching is case-insensitive substring on DisplayName or ExePath basename.
func filterEntries(entries []types.AppEntry, include, exclude []string) []types.AppEntry {
	include = cleanPatterns(include)
	exclude = cleanPatterns(exclude)

	matchesAny := func(entry types.AppEntry, patterns []string) bool {
		name := strings.ToLower(entry.DisplayName)
		base := strings.ToLower(filepath.Base(entry.ExePath))
		for _, p := range patterns {
			if strings.Contains(name, p) || strings.Contains(base, p) {
				return true
			}
		}
		return false
	}

	var result []types.AppEntry
	for _, e := range entries {
		// If --app is specified, entry must match at least one --app pattern
		if len(include) > 0 && !matchesAny(e, include) {
			continue
		}
		// If --exclude is specified, entry must NOT match any --exclude pattern
		if len(exclude) > 0 && matchesAny(e, exclude) {
			continue
		}
		result = append(result, e)
	}
	return result
}

// isUserFacingApp returns false for system infrastructure daemons that should
// not be shown in the interactive selector.
func isUserFacingApp(e types.AppEntry) bool {
	return e.RestoreMode != types.RestoreModeManual
}

func init() {
	saveCmd.Flags().StringSliceVar(&saveTags, "tag", nil, "Tags to attach to workspace (can be specified multiple times)")
	saveCmd.Flags().BoolVarP(&saveInteractive, "interactive", "i", false, "Interactively select which applications to save")
	saveCmd.Flags().StringSliceVar(&saveOnlyApps, "app", nil, "Only save applications matching these names (can be repeated)")
	saveCmd.Flags().StringSliceVar(&saveExcludeApps, "exclude", nil, "Exclude applications matching these names (can be repeated)")
	rootCmd.AddCommand(saveCmd)
}
