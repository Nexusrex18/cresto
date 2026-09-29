package cli

import (
	"github.com/Nexusrex18/cresto/tui"
	"github.com/spf13/cobra"
)

var browseCmd = &cobra.Command{
	Use:     "browse",
	Aliases: []string{"tui", "ui"},
	Short:   "Launch the interactive terminal UI to browse and manage workspaces",
	RunE: func(cmd *cobra.Command, args []string) error {
		return tui.RunBrowser(dbStore)
	},
}

func init() {
	rootCmd.AddCommand(browseCmd)
}
