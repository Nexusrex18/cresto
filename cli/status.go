package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Nexusrex18/cresto/internal/build"
	"github.com/Nexusrex18/cresto/internal/checkpoint"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check the health, versions, and statistics of Cresto services",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		fmt.Println("\nSystem:")

		// 1. D-Bus Helper daemon
		helperStatus := "stopped   (not running)"
		client, err := checkpoint.NewHelperClient()
		if err == nil {
			if c, ok := client.(interface{ Close() }); ok {
				defer c.Close()
			}
			daemonVer, vErr := client.GetVersion(ctx)
			if vErr == nil {
				if daemonVer == build.Version {
					helperStatus = fmt.Sprintf("running   %s  [version match ✓]", daemonVer)
				} else {
					helperStatus = fmt.Sprintf("running   %s  [mismatch: cli is %s]", daemonVer, build.Version)
				}
			} else {
				helperStatus = "running   [unknown version]"
			}
		}
		fmt.Printf("  ● cresto-helper daemon    %s\n", helperStatus)

		// 2. SQLite Database
		homeDir := os.Getenv("HOME")
		dbPath := filepath.Join(homeDir, ".local", "share", "cresto", "whm.db")
		displayDbPath := "~/.local/share/cresto/whm.db"
		dbStatus := "disconnected"
		if dbStore != nil {
			fi, statErr := os.Stat(dbPath)
			if statErr == nil {
				dbStatus = fmt.Sprintf("ok        %s  (%s)", displayDbPath, formatBytes(fi.Size()))
			} else {
				dbStatus = fmt.Sprintf("ok        %s", displayDbPath)
			}
		}
		fmt.Printf("  ● SQLite database         %s\n", dbStatus)

		// 3. CRIU Binary
		criuStatus := "not found"
		if criuPath, err := exec.LookPath("criu"); err == nil {
			verOut, verErr := exec.Command("criu", "--version").Output()
			verStr := ""
			if verErr == nil {
				fields := strings.Fields(string(verOut))
				for i, f := range fields {
					if strings.EqualFold(f, "version:") && i+1 < len(fields) {
						verStr = "v" + fields[i+1]
						break
					}
				}
			}
			if verStr != "" {
				criuStatus = fmt.Sprintf("found     %-7s %s", verStr, criuPath)
			} else {
				criuStatus = fmt.Sprintf("found     %s", criuPath)
			}
		}
		fmt.Printf("  ● CRIU binary             %s\n", criuStatus)

		// 4. tmux Binary
		tmuxStatus := "not found"
		if tmuxPath, err := exec.LookPath("tmux"); err == nil {
			verOut, verErr := exec.Command("tmux", "-V").Output()
			verStr := ""
			if verErr == nil {
				fields := strings.Fields(strings.TrimSpace(string(verOut)))
				if len(fields) >= 2 {
					verStr = "v" + fields[1]
				}
			}
			if verStr != "" {
				tmuxStatus = fmt.Sprintf("found     %-7s %s", verStr, tmuxPath)
			} else {
				tmuxStatus = fmt.Sprintf("found     %s", tmuxPath)
			}
		}
		fmt.Printf("  ● tmux                    %s\n", tmuxStatus)

		// Checkpoints Section
		fmt.Println("\nCheckpoints:")
		out, _ := exec.Command("uname", "-r").Output()
		currentKernel := strings.TrimSpace(string(out))

		totalArtifacts, totalBytes, staleCount, err := dbStore.GetCheckpointArtifactsSummary(ctx, currentKernel)
		if err != nil {
			fmt.Printf("  ● Error querying checkpoint stats: %v\n", err)
		} else {
			fmt.Printf("  ● Total image dirs         %d\n", totalArtifacts)
			fmt.Printf("  ● Total size               %s\n", formatBytes(totalBytes))
			if staleCount > 0 {
				fmt.Printf("  ● Stale (kernel changed)   %d  ← run: cresto clean --stale\n", staleCount)
			} else {
				fmt.Printf("  ● Stale (kernel changed)   0\n")
			}
		}

		// Workspaces Section
		fmt.Println("\nWorkspaces:")
		workspaces, err := dbStore.GetWorkspaces(ctx)
		if err != nil {
			fmt.Printf("  ● Error querying workspaces: %v\n", err)
		} else {
			fmt.Printf("  ● Saved workspaces         %d\n", len(workspaces))
		}

		lastReport, lastWsName, err := dbStore.GetLastRestoreHistory(ctx)
		if err == nil && lastReport != nil {
			ago := formatAgo(time.Since(lastReport.CompletedAt))
			name := lastWsName
			if name == "" {
				name = lastReport.WorkspaceID
				if len(name) > 8 {
					name = name[:8]
				}
			}
			fmt.Printf("  ● Last restore             %-9s %s   (%d exact, %d tmux, %d relaunched)\n",
				name, ago, lastReport.Summary.Exact, lastReport.Summary.Tmux, lastReport.Summary.Relaunched)
		} else {
			fmt.Printf("  ● Last restore             none\n")
		}

		fmt.Println()
		return nil
	},
}

func formatAgo(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		m := int(d.Minutes())
		if m == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", m)
	}
	if d < 24*time.Hour {
		h := int(d.Hours())
		if h == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", h)
	}
	days := int(d.Hours() / 24)
	if days == 1 {
		return "1 day ago"
	}
	return fmt.Sprintf("%d days ago", days)
}

func init() {
	rootCmd.AddCommand(statusCmd)
}