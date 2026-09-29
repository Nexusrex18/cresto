// cli/list.go
package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/spf13/cobra"
)

var listTagFilter string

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

		if listTagFilter != "" {
			var filtered []*types.Workspace
			target := strings.ToLower(strings.TrimPrefix(listTagFilter, "#"))
			for _, ws := range workspaces {
				match := false
				for _, t := range ws.Tags {
					cleanTag := strings.ToLower(strings.TrimPrefix(t, "#"))
					if cleanTag == target {
						match = true
						break
					}
				}
				if match {
					filtered = append(filtered, ws)
				}
			}
			workspaces = filtered
			if len(workspaces) == 0 {
				fmt.Printf("No saved workspaces found with tag %q.\n", listTagFilter)
				return nil
			}
		}

		fmt.Printf("\nSaved Workspaces:\n\n")

		// Use tabwriter for perfectly aligned columns
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "NAME\tID\tCREATED\tTAGS")
		fmt.Fprintln(w, "----\t--\t-------\t----")

		for _, ws := range workspaces {
			timeStr := ws.CreatedAt.Format("Jan 02 15:04:05")
			
			shortID := ws.ID
			if len(shortID) > 8 {
				shortID = shortID[:8]
			}

			var formattedTags []string
			for _, t := range ws.Tags {
				if !strings.HasPrefix(t, "#") {
					formattedTags = append(formattedTags, "#"+t)
				} else {
					formattedTags = append(formattedTags, t)
				}
			}
			tagsStr := "-"
			if len(formattedTags) > 0 {
				tagsStr = strings.Join(formattedTags, " ")
			}

			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", ws.Name, shortID, timeStr, tagsStr)
		}

		w.Flush()
		fmt.Println()
		return nil
	},
}

func init() {
	listCmd.Flags().StringVar(&listTagFilter, "tag", "", "Filter workspaces by tag")
	rootCmd.AddCommand(listCmd)
}