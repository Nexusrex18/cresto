package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/spf13/cobra"
)

var editMode string
var editNote string
var editPaneIndex int
var editWindowIndex int
var editAutoRerun bool

var editCmd = &cobra.Command{
	Use:   "edit [workspace-name] [app|pane] [app-identifier]",
	Short: "Override the restore mode, notes, or pane settings for an application",
	Long: `Edit application or pane settings in a saved workspace.

Examples:
  cresto edit dev-api app python-server --note "needs VPN active before restoring"
  cresto edit dev-api app python-server --mode manual
  cresto edit dev-api pane tmux --pane 1 --auto-rerun`,
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		wsName := args[0]
		targetType := args[1]
		appIdentifier := args[2]
		ctx := context.Background()

		ws, err := dbStore.GetWorkspaceByName(ctx, wsName)
		if err != nil {
			return fmt.Errorf("workspace %q not found: %w", wsName, err)
		}

		switch targetType {
		case "app":
			if editMode == "" && editNote == "" {
				return fmt.Errorf("must specify --mode, --note, or both")
			}

			var modePtr *types.RestoreMode
			if editMode != "" {
				m := types.RestoreMode(editMode)
				switch m {
				case types.RestoreModeCRIU, types.RestoreModeRelaunch, types.RestoreModeRelaunchNative, types.RestoreModeTmux, types.RestoreModeManual:
					modePtr = &m
				default:
					return fmt.Errorf("invalid mode %q (must be criu, relaunch, relaunch_native, tmux, manual)", editMode)
				}
			}

			var notePtr *string
			if cmd.Flags().Changed("note") {
				notePtr = &editNote
			}

			if err := dbStore.UpdateApp(ctx, ws.ID, appIdentifier, modePtr, notePtr); err != nil {
				return fmt.Errorf("failed to update app: %w", err)
			}

			if modePtr != nil && notePtr != nil {
				fmt.Printf("✓ Updated app %q: mode=[%s], note=%q\n", appIdentifier, *modePtr, *notePtr)
			} else if modePtr != nil {
				fmt.Printf("✓ Updated app %q: mode=[%s]\n", appIdentifier, *modePtr)
			} else {
				fmt.Printf("✓ Updated app %q: note=%q\n", appIdentifier, *notePtr)
			}
			return nil

		case "pane":
			// Find app entry ID
			var appID string
			for _, app := range ws.Apps {
				if app.ID == appIdentifier ||
					strings.EqualFold(app.DisplayName, appIdentifier) ||
					strings.EqualFold(app.DisplayName, "tmux: "+appIdentifier) ||
					(app.RestoreMode == types.RestoreModeTmux && strings.Contains(strings.ToLower(app.DisplayName), strings.ToLower(appIdentifier))) {
					appID = app.ID
					break
				}
			}
			if appID == "" {
				return fmt.Errorf("app %q not found in workspace %q", appIdentifier, wsName)
			}

			if err := dbStore.UpdateTmuxPaneAutoRerun(ctx, appID, editWindowIndex, editPaneIndex, editAutoRerun); err != nil {
				return fmt.Errorf("failed to update pane: %w", err)
			}
			fmt.Printf("✓ Updated tmux pane %d (window %d) for app %q: auto-rerun=%v\n",
				editPaneIndex, editWindowIndex, appIdentifier, editAutoRerun)
			return nil

		default:
			return fmt.Errorf("invalid target type %q (must be 'app' or 'pane')", targetType)
		}
	},
}

func init() {
	editCmd.Flags().StringVar(&editMode, "mode", "", "Override restore mode (criu, relaunch, relaunch_native, tmux, manual)")
	editCmd.Flags().StringVar(&editNote, "note", "", "Note or instruction for the application")
	editCmd.Flags().IntVar(&editPaneIndex, "pane", 0, "Pane index for tmux pane settings")
	editCmd.Flags().IntVar(&editWindowIndex, "window", 0, "Window index for tmux pane settings")
	editCmd.Flags().BoolVar(&editAutoRerun, "auto-rerun", false, "Enable or disable auto-rerun for tmux pane")
	rootCmd.AddCommand(editCmd)
}
