package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var (
	cleanStale     bool
	cleanOlderThan int
	cleanWorkspace string
)

var cleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Prune stale or old CRIU checkpoint images from disk",
	Long: `Prune checkpoint images and database metadata.

Examples:
  cresto clean --stale
  cresto clean --older-than 7
  cresto clean --workspace dev-api`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		if !cleanStale && cleanOlderThan <= 0 && cleanWorkspace == "" {
			return fmt.Errorf("must specify at least one filter: --stale, --older-than <days>, or --workspace <name>")
		}

		artifacts, err := dbStore.ListCheckpointArtifacts(ctx)
		if err != nil {
			return fmt.Errorf("failed to query checkpoint artifacts: %w", err)
		}

		if len(artifacts) == 0 {
			fmt.Println("No checkpoint artifacts found.")
			return nil
		}

		out, _ := exec.Command("uname", "-r").Output()
		currentKernel := strings.TrimSpace(string(out))

		wsAppIDs := map[string]bool{}
		if cleanWorkspace != "" {
			ws, err := dbStore.GetWorkspaceByName(ctx, cleanWorkspace)
			if err != nil {
				return fmt.Errorf("workspace %q not found: %w", cleanWorkspace, err)
			}
			for _, app := range ws.Apps {
				wsAppIDs[app.ID] = true
			}
		}

		var cleanedCount int
		var freedBytes int64

		now := time.Now().UTC()

		for _, a := range artifacts {
			match := true

			if cleanStale && a.KernelVersion == currentKernel {
				match = false
			}

			if cleanOlderThan > 0 {
				cutoff := now.Add(-time.Duration(cleanOlderThan) * 24 * time.Hour)
				if !a.CreatedAt.Before(cutoff) {
					match = false
				}
			}

			if cleanWorkspace != "" && !wsAppIDs[a.AppEntryID] {
				match = false
			}

			if !match {
				continue
			}

			// Remove dir from disk
			if a.ImagesDir != "" {
				_ = os.RemoveAll(a.ImagesDir)
			}

			// Delete row from store
			if err := dbStore.DeleteCheckpointArtifact(ctx, a.ID); err != nil {
				fmt.Printf("⚠️ Failed to delete artifact %s from database: %v\n", a.ID, err)
				continue
			}

			cleanedCount++
			freedBytes += a.SizeBytes
		}

		if cleanedCount == 0 {
			fmt.Println("No matching checkpoint artifacts to clean.")
			return nil
		}

		fmt.Printf("✓ Cleaned %d checkpoint artifact(s), freed %s.\n", cleanedCount, formatBytes(freedBytes))
		return nil
	},
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func init() {
	cleanCmd.Flags().BoolVar(&cleanStale, "stale", false, "Delete checkpoints where kernel version does not match current uname -r")
	cleanCmd.Flags().IntVar(&cleanOlderThan, "older-than", 0, "Delete checkpoints older than N days")
	cleanCmd.Flags().StringVar(&cleanWorkspace, "workspace", "", "Delete checkpoints for a specific workspace")
	rootCmd.AddCommand(cleanCmd)
}
