package cli

import (
	"context"
	"fmt"

	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/spf13/cobra"
)

var editMode string
var editNote string

var editCmd = &cobra.Command{
	Use:   "edit [workspace-name] app [app-id]",
	Short: "Override the restore mode for a specific application",
	Args:  cobra.ExactArgs(3), // expects: edit <ws> app <id>
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[1] != "app" {
			return fmt.Errorf("invalid syntax. Use: cresto edit <workspace> app <app-id>")
		}

		appID := args[2]
		ctx := context.Background()

		if editMode == "" {
			return fmt.Errorf("must specify --mode to override")
		}

		mode := types.RestoreMode(editMode)
		note := "User override"
		if editNote != "" {
			note = editNote
		}

		err := dbStore.UpdateAppMode(ctx, appID, mode, note)
		if err != nil {
			return fmt.Errorf("failed to update app override: %w", err)
		}

		fmt.Printf("✓ Overrode restore mode for app %s to [%s]\n", appID, mode)
		return nil
	},
}

func init() {
	editCmd.Flags().StringVar(&editMode, "mode", "", "Override restore mode (criu, relaunch, tmux, manual)")
	editCmd.Flags().StringVar(&editNote, "note", "", "Optional note for the override")
	rootCmd.AddCommand(editCmd)
}
