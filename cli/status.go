package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/Nexusrex18/cresto/internal/checkpoint"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check the health and connectivity of Cresto services",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		fmt.Println("Cresto System Status:")
		fmt.Println("---------------------")

		// 1. Check Database
		fmt.Print("Metadata Store:  ")
		if dbStore != nil {
			fmt.Println("✓ Connected")
		} else {
			fmt.Println("✗ Disconnected")
		}

		// 2. Check D-Bus Helper
		fmt.Print("CRIU Helper:     ")
		client, err := checkpoint.NewHelperClient()
		if err != nil {
			fmt.Printf("✗ Failed to connect to System Bus (%v)\n", err)
			return nil
		}
		
		// Ensure we close the connection when the command finishes
		if c, ok := client.(interface{ Close() }); ok {
			defer c.Close()
		}

		// Ping the helper (using PID 1 just to test IPC communication)
		eligible, reason, err := client.ValidateProcess(ctx, 1)
		if err != nil {
			fmt.Printf("✗ Unreachable (%v)\n", err)
			fmt.Println("  (Hint: Is 'sudo ./cresto-helper' running?)")
			return nil
		}

		fmt.Println("✓ Connected & Responsive")
		fmt.Printf("  -> Helper replied: eligible=%v, reason='%s'\n", eligible, reason)

		return nil
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}