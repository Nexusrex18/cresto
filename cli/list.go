// cli/list.go
package cli

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all saved workspaces",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		workspaces, err := dbStore.GetWorkspaces(ctx)
		if err != nil {
			return fmt.Errorf("failed to fetch workspaces: %w", err)
		}

		if len(workspaces) == 0 {
			fmt.Println("No saved workspaces found. Use 'cresto save <name>' to create one.")
			return nil
		}

		fmt.Printf("\nSaved Workspaces:\n\n")

		// Use tabwriter for perfectly aligned columns
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "NAME\tID\tCREATED")
		fmt.Fprintln(w, "----\t--\t-------")

		for _, ws := range workspaces {
			// Format the time to look clean (e.g., "2 hours ago" or standard format)
			timeStr := ws.CreatedAt.Format("Jan 02 15:04:05")
			
			// Truncate the UUID to make the table cleaner
			shortID := ws.ID
			if len(shortID) > 8 {
				shortID = shortID[:8]
			}

			fmt.Fprintf(w, "%s\t%s\t%s\n", ws.Name, shortID, timeStr)
		}

		w.Flush()
		fmt.Println()
		return nil
	},
}

func init() {
	rootCmd.AddCommand(listCmd)
}