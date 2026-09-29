package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"text/tabwriter"

	"github.com/Nexusrex18/cresto/internal/relaunch"
	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/spf13/cobra"
)

var inspectCmd = &cobra.Command{
	Use:   "inspect [workspace-name]",
	Short: "Inspect the details of a saved workspace",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wsName := args[0]
		ctx := context.Background()

		ws, err := dbStore.GetWorkspaceByName(ctx, wsName)
		if err != nil {
			return fmt.Errorf("workspace %q not found: %w", wsName, err)
		}

		out, _ := exec.Command("uname", "-r").Output()
		currentKernel := strings.TrimSpace(string(out))

		fmt.Printf("\nWorkspace: %s\n", ws.Name)
		fmt.Printf("ID:        %s\n", ws.ID)
		fmt.Printf("Created:   %s\n", ws.CreatedAt.Format("2006-01-02 15:04"))
		if len(ws.Tags) > 0 {
			var formattedTags []string
			for _, t := range ws.Tags {
				if !strings.HasPrefix(t, "#") {
					formattedTags = append(formattedTags, "#"+t)
				} else {
					formattedTags = append(formattedTags, t)
				}
			}
			fmt.Printf("Tags:      %s\n", strings.Join(formattedTags, " "))
		}

		fmt.Printf("\nApps (%d):\n", len(ws.Apps))

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "NAME\tMODE\tFIDELITY\tDETAILS")
		fmt.Fprintln(w, "----\t----\t--------\t-------")

		registry := relaunch.NewDefaultRegistry()

		for _, app := range ws.Apps {
			details := ""
			switch app.RestoreMode {
			case types.RestoreModeCRIU:
				artifact, err := dbStore.GetCheckpointArtifact(ctx, app.ID)
				if err != nil {
					details = "no checkpoint image"
				} else if artifact.KernelVersion == currentKernel {
					details = fmt.Sprintf("kernel: %s ✓", artifact.KernelVersion)
				} else {
					details = fmt.Sprintf("kernel: %s ⚠ (current: %s)", artifact.KernelVersion, currentKernel)
				}
			case types.RestoreModeTmux:
				tmuxSession, err := dbStore.GetTmuxSessionByAppID(ctx, app.ID)
				if err != nil {
					details = "tmux session"
				} else {
					paneCount := 0
					autoRerunCount := 0
					for _, win := range tmuxSession.Windows {
						paneCount += len(win.Panes)
						for _, p := range win.Panes {
							if p.AutoRerun {
								autoRerunCount++
							}
						}
					}
					details = fmt.Sprintf("%d windows, %d panes", len(tmuxSession.Windows), paneCount)
					if autoRerunCount > 0 {
						details += fmt.Sprintf(" (%d auto-rerun)", autoRerunCount)
					}
				}
			case types.RestoreModeRelaunch, types.RestoreModeRelaunchNative:
				plugin := registry.Find(app.ExePath, app.Argv)
				details = fmt.Sprintf("plugin: %s", plugin.PluginID())
			case types.RestoreModeManual:
				reason := app.CheckpointFailReason
				if reason == "" {
					reason = "manual intervention required"
				}
				details = fmt.Sprintf("skipped: %s", reason)
			}

			if app.Notes != "" {
				if details != "" {
					details += fmt.Sprintf(" | note: %s", app.Notes)
				} else {
					details = fmt.Sprintf("note: %s", app.Notes)
				}
			}

			if app.WindowMeta != nil && (app.WindowMeta.WorkspaceIndex > 0 || app.WindowMeta.WorkspaceName != "") {
				wsTarget := fmt.Sprintf("ws: %d", app.WindowMeta.WorkspaceIndex)
				if app.WindowMeta.WorkspaceIndex <= 0 && app.WindowMeta.WorkspaceName != "" {
					wsTarget = fmt.Sprintf("ws: %s", app.WindowMeta.WorkspaceName)
				}
				if app.WindowMeta.AppClass != "" {
					wsTarget += fmt.Sprintf(" (%s)", app.WindowMeta.AppClass)
				}
				if details != "" {
					details += fmt.Sprintf(" | %s", wsTarget)
				} else {
					details = wsTarget
				}
			}

			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
				app.DisplayName,
				strings.ToUpper(string(app.RestoreMode)),
				app.Fidelity,
				details,
			)
		}

		w.Flush()
		fmt.Println()
		return nil
	},
}

func init() {
	rootCmd.AddCommand(inspectCmd)
}
