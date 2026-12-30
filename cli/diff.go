package cli

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/Nexusrex18/cresto/internal/classifier"
	"github.com/Nexusrex18/cresto/internal/diff"
	"github.com/Nexusrex18/cresto/internal/discovery"
	"github.com/Nexusrex18/cresto/internal/tmux"
	"github.com/spf13/cobra"
)

var diffCmd = &cobra.Command{
	Use:   "diff [workspace-name]",
	Short: "Show what has changed since the workspace was saved",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wsName := args[0]
		ctx := context.Background()

		saved, err := dbStore.GetWorkspaceByName(ctx, wsName)
		if err != nil {
			return fmt.Errorf("could not load workspace %q: %w", wsName, err)
		}

		fmt.Printf("Comparing live system against saved workspace '%s'...\n\n", wsName)

		scanner := discovery.NewScannerWithProcRoot("/proc")
		engine := classifier.NewEngine()
		tmuxAdapter := tmux.NewAdapter()

		delta, err := diff.CompareWorkspace(ctx, saved, scanner, engine, tmuxAdapter)
		if err != nil {
			return err
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "STATUS\tAPP\tMODE\tDETAILS")
		fmt.Fprintln(w, "------\t---\t----\t-------")

		for _, a := range delta.Missing {
			fmt.Fprintf(w, "[-]\t%s\t[%s]\t(No longer running)\n", a.DisplayName, a.RestoreMode)
		}
		for _, a := range delta.New {
			// Skip basic background noise for clarity
			if a.PID < 10000 && len(a.ProcessTree) == 1 {
				continue
			}
			fmt.Fprintf(w, "[+]\t%s\t[%s]\t(New process found)\n", a.DisplayName, a.RestoreMode)
		}
		for _, a := range delta.Unchanged {
			fmt.Fprintf(w, "[=]\t%s\t[%s]\t(Unchanged)\n", a.DisplayName, a.RestoreMode)
		}

		w.Flush()
		return nil
	},
}

func init() {
	rootCmd.AddCommand(diffCmd)
}
