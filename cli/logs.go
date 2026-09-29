package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/Nexusrex18/cresto/internal/store"
	"github.com/spf13/cobra"
)

var (
	logsWorkspace string
	logsLevel     string
	logsComponent string
	logsLimit     int
)

var logsCmd = &cobra.Command{
	Use:   "logs",
	Short: "View structured system and restore logs",
	Long: `Query recorded logs from SQLite.

Examples:
  cresto logs
  cresto logs --level error
  cresto logs --workspace dev-api
  cresto logs --component orchestrator --limit 20`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		filter := store.LogFilter{
			Level:     logsLevel,
			Component: logsComponent,
			Workspace: logsWorkspace,
			Limit:     logsLimit,
		}

		entries, err := dbStore.GetLogs(ctx, filter)
		if err != nil {
			return fmt.Errorf("failed to fetch logs: %w", err)
		}

		if len(entries) == 0 {
			fmt.Println("No log entries found matching criteria.")
			return nil
		}

		// Print in chronological order (query returns newest first, reverse for terminal stream reading)
		for i := len(entries) - 1; i >= 0; i-- {
			e := entries[i]
			timeStr := e.Timestamp.Format("2006-01-02 15:04:05")
			levelUpper := strings.ToUpper(e.Level)

			extra := ""
			if e.Context != "" && e.Context != "{}" {
				extra = " " + e.Context
			}

			fmt.Printf("[%s] [%-5s] [%-12s] %s%s\n",
				timeStr,
				levelUpper,
				e.Component,
				e.Message,
				extra,
			)
		}

		return nil
	},
}

func init() {
	logsCmd.Flags().StringVar(&logsWorkspace, "workspace", "", "Filter logs mentioning a specific workspace")
	logsCmd.Flags().StringVar(&logsLevel, "level", "", "Filter logs by level (debug, info, warn, error)")
	logsCmd.Flags().StringVar(&logsComponent, "component", "", "Filter logs by component")
	logsCmd.Flags().IntVar(&logsLimit, "limit", 100, "Maximum number of log entries to retrieve")
	rootCmd.AddCommand(logsCmd)
}
