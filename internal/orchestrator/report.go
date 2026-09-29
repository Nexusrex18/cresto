package orchestrator

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Nexusrex18/cresto/internal/relaunch"
	"github.com/Nexusrex18/cresto/internal/types"
)

type CheckpointArtifactReader interface {
	GetCheckpointArtifact(ctx context.Context, appEntryID string) (*types.CheckpointArtifact, error)
}

func formatWorkspaceTarget(meta *types.WindowMeta) string {
	if meta == nil {
		return ""
	}
	if meta.WorkspaceIndex > 0 {
		return fmt.Sprintf("%d", meta.WorkspaceIndex)
	}
	return meta.WorkspaceName
}

func PrintDryRunPlan(ws *types.Workspace, registry *relaunch.Registry, store CheckpointArtifactReader, targetApp string) {
	fmt.Printf("Restore plan for workspace %q (%d apps)\n", ws.Name, len(ws.Apps))
	fmt.Println(strings.Repeat("─", 70))

	out, _ := exec.Command("uname", "-r").Output()
	currentKernel := strings.TrimSpace(string(out))

	for _, app := range ws.Apps {
		if targetApp != "" && !strings.Contains(strings.ToLower(app.DisplayName), strings.ToLower(targetApp)) {
			continue
		}

		wsTarget := ""
		if app.WindowMeta != nil && (app.WindowMeta.WorkspaceIndex > 0 || app.WindowMeta.WorkspaceName != "") {
			wsTarget = fmt.Sprintf(" [target ws: %s]", formatWorkspaceTarget(app.WindowMeta))
		}

		switch app.RestoreMode {
		case types.RestoreModeCRIU:
			artifact, err := store.GetCheckpointArtifact(context.Background(), app.ID)
			if err != nil {
				fmt.Printf("  ✗ %-20s [CRIU]          ERROR: no checkpoint image\n", app.DisplayName)
				continue
			}
			age := time.Since(artifact.CreatedAt)
			if artifact.KernelVersion != currentKernel {
				fmt.Printf("  ⚠ %-20s [CRIU→RELAUNCH]  kernel changed (%s → %s)%s\n",
					app.DisplayName, artifact.KernelVersion, currentKernel, wsTarget)
			} else {
				fmt.Printf("  ✓ %-20s [CRIU]          exact restore   age: %s%s\n",
					app.DisplayName, age.Round(time.Minute), wsTarget)
			}

		case types.RestoreModeRelaunch, types.RestoreModeRelaunchNative:
			plugin := registry.Find(app.ExePath, app.Argv)
			if _, err := os.Stat(app.ExePath); err != nil {
				fmt.Printf("  ✗ %-20s [RELAUNCH]      ERROR: exe not found: %s\n",
					app.DisplayName, app.ExePath)
				continue
			}
			fmt.Printf("  ↻ %-20s [RELAUNCH]      best-effort     plugin: %s%s\n",
				app.DisplayName, plugin.PluginID(), wsTarget)
			if app.Notes != "" {
				fmt.Printf("    ⚠ note: %s\n", app.Notes)
			}

		case types.RestoreModeTmux:
			fmt.Printf("  ✓ %-20s [TMUX]          near-exact\n", app.DisplayName)

		case types.RestoreModeManual:
			reason := app.CheckpointFailReason
			if reason == "" {
				reason = "skipped by classification rules"
			}
			fmt.Printf("  ○ %-20s [MANUAL]        skipped: %s\n",
				app.DisplayName, reason)
		}
	}
	fmt.Println(strings.Repeat("─", 70))
	fmt.Println("Dry run complete — no system state was modified.")
}

func PrintRestoreReport(report *types.RestoreReport, appsByID map[string]types.AppEntry) {
	fmt.Println()
	fmt.Printf("Summary: %d exact · %d tmux · %d relaunched · %d failed · %d manual\n",
		report.Summary.Exact, report.Summary.Tmux, report.Summary.Relaunched, report.Summary.Failed, report.Summary.Manual)
}

func PrintOutcomeLine(app types.AppEntry, outcome types.RestoreOutcome) {
	switch outcome.Kind {
	case types.OutcomeRestoredExact:
		wsInfo := ""
		if app.WindowMeta != nil && (app.WindowMeta.WorkspaceIndex > 0 || app.WindowMeta.WorkspaceName != "") {
			target := formatWorkspaceTarget(app.WindowMeta)
			switch outcome.PlacementResult {
			case types.PlacementPlaced:
				wsInfo = fmt.Sprintf(" [ws: %s ✓]", target)
			case types.PlacementAttempted:
				wsInfo = fmt.Sprintf(" [ws: %s (attempted)]", target)
			case types.PlacementUnsupported:
				wsInfo = fmt.Sprintf(" [ws: %s (unsupported)]", target)
			}
		}
		fmt.Printf("  ✓ %-20s [CRIU]          exact restore%s\n", app.DisplayName, wsInfo)

	case types.OutcomeRelaunched:
		extra := ""
		if outcome.PID > 0 {
			extra = fmt.Sprintf("pid=%d", outcome.PID)
		}
		if app.WindowMeta != nil && (app.WindowMeta.WorkspaceIndex > 0 || app.WindowMeta.WorkspaceName != "") {
			target := formatWorkspaceTarget(app.WindowMeta)
			switch outcome.PlacementResult {
			case types.PlacementPlaced:
				extra += fmt.Sprintf(" [ws: %s ✓]", target)
			case types.PlacementAttempted:
				extra += fmt.Sprintf(" [ws: %s (attempted)]", target)
			case types.PlacementUnsupported:
				extra += fmt.Sprintf(" [ws: %s (unsupported)]", target)
			}
		}
		if app.Cwd != "" {
			extra += "   " + app.Cwd
		}
		note := "best-effort"
		if outcome.Note != "" && strings.Contains(outcome.Note, "downgraded") {
			note = "best-effort (kernel changed)"
		}
		fmt.Printf("  ↻ %-20s [RELAUNCH]      %-17s %s\n", app.DisplayName, note, extra)
		if app.Notes != "" {
			fmt.Printf("    ⚠ note: %s\n", app.Notes)
		}

	case types.OutcomeTmuxReattached:
		extra := fmt.Sprintf("session=%s", outcome.Session)
		if outcome.Note != "" {
			extra += fmt.Sprintf(" (%s)", outcome.Note)
		}
		fmt.Printf("  ✓ %-20s [TMUX]          reattached        %s\n", app.DisplayName, extra)

	case types.OutcomeTmuxReconstructed:
		fmt.Printf("  ✓ %-20s [TMUX]          reconstructed     session=%s\n", app.DisplayName, outcome.Session)

	case types.OutcomeManualRequired:
		note := outcome.Note
		if note == "" {
			note = "GPU/audio daemon"
		}
		fmt.Printf("  ○ %-20s [MANUAL]        skipped           %s\n", app.DisplayName, note)

	case types.OutcomeFailed:
		modeStr := strings.ToUpper(string(app.RestoreMode))
		if modeStr == "" {
			modeStr = "ERROR"
		}
		fmt.Printf("  ✗ %-20s [%-10s]    FAILED: %s\n", app.DisplayName, modeStr, outcome.Error)

	case types.OutcomeSkipped:
		fmt.Printf("  ○ %-20s [SKIPPED]\n", app.DisplayName)
	}
}
