// cli/root.go
package cli

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Nexusrex18/cresto/internal/store"
	"github.com/Nexusrex18/cresto/tui"
	"github.com/spf13/cobra"
)

var (
	dbStore *store.SQLiteStore
	debug   bool
)

var rootCmd = &cobra.Command{
	Use:     "cresto",
	Aliases: []string{"whm"},
	Short:   "Workspace Hibernation Manager",
	Long:    "A developer-focused desktop tool to save and restore complete working environments.",
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Initialize the SQLite Store and run migrations
		dataDir := filepath.Join(os.Getenv("HOME"), ".local", "share", "cresto")
		if err := os.MkdirAll(dataDir, 0o755); err != nil {
			return fmt.Errorf("create data dir: %w", err)
		}

		dbPath := filepath.Join(dataDir, "whm.db")
		var err error
		dbStore, err = store.NewSQLiteStore(dbPath)
		if err != nil {
			return fmt.Errorf("init database: %w", err)
		}

		// Initialize structured logging
		logLevel := slog.LevelInfo
		if debug {
			logLevel = slog.LevelDebug
		}

		// Use the SQLite handler we built
		sqliteHandler := store.NewSQLiteLogHandler(dbStore, logLevel)

		// In a real run, you'd likely multiplex this with lmittmann/tint to stderr.
		// For Phase 1, we set SQLite as the primary backend.
		logger := slog.New(sqliteHandler)
		slog.SetDefault(logger)

		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		return tui.RunBrowser(dbStore)
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().BoolVar(&debug, "debug", false, "Enable debug logging")
}

// Phase 1 Stub for `whm list`
// var listCmd = &cobra.Command{
// 	Use:   "list",
// 	Short: "List all saved workspaces",
// 	Run: func(cmd *cobra.Command, args []string) {
// 		slog.Info("executed list command", "component", "cli")
// 		fmt.Println("Not implemented: listing workspaces")
// 	},
// }
