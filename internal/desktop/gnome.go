package desktop

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"

	"github.com/Nexusrex18/cresto/internal/types"
)

type GNOMEAdapter struct{}

func NewGNOMEAdapter() *GNOMEAdapter {
	return &GNOMEAdapter{}
}

func (g *GNOMEAdapter) Name() string {
	return "gnome"
}

func (g *GNOMEAdapter) IsAvailable() bool {
	desktop := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))
	session := strings.ToLower(os.Getenv("DESKTOP_SESSION"))
	return strings.Contains(desktop, "gnome") || strings.Contains(session, "gnome")
}

// hasShellExtension checks if the WHM/Cresto GNOME Shell extension is installed and enabled.
func (g *GNOMEAdapter) hasShellExtension(ctx context.Context) bool {
	// Check via gnome-extensions CLI
	out, err := exec.CommandContext(ctx, "gnome-extensions", "info", "whm@cresto.dev").CombinedOutput()
	if err == nil && strings.Contains(string(out), "STATE: ENABLED") {
		return true
	}
	out, err = exec.CommandContext(ctx, "gnome-extensions", "info", "cresto@cresto.dev").CombinedOutput()
	if err == nil && strings.Contains(string(out), "STATE: ENABLED") {
		return true
	}
	return false
}

func (g *GNOMEAdapter) CaptureWindow(ctx context.Context, pid int) (*types.WindowMeta, error) {
	if !g.IsAvailable() || pid <= 0 {
		return nil, nil
	}

	if !g.hasShellExtension(ctx) {
		return nil, nil
	}

	// Query extension via D-Bus for window metadata
	out, err := exec.CommandContext(ctx, "gdbus", "call", "--session",
		"--dest", "org.gnome.Shell",
		"--object-path", "/org/gnome/Shell/Extensions/Cresto",
		"--method", "org.gnome.Shell.Extensions.Cresto.GetWindowWorkspace",
		fmt.Sprintf("%d", pid),
	).Output()
	if err != nil {
		return nil, err
	}

	var wsIndex int
	_, err = fmt.Sscanf(string(out), "(%d,)", &wsIndex)
	if err != nil {
		return nil, nil
	}

	return &types.WindowMeta{
		WorkspaceIndex: wsIndex,
	}, nil
}

func (g *GNOMEAdapter) PlaceWindow(ctx context.Context, meta *types.WindowMeta, pid int) (types.PlacementResult, error) {
	if !g.IsAvailable() {
		return types.PlacementUnsupported, nil
	}
	if meta == nil || meta.WorkspaceIndex <= 0 {
		return types.PlacementSkipped, nil
	}

	// Rule: Never report PlacementPlaced if the extension is not active.
	if !g.hasShellExtension(ctx) {
		// Fallback: Attempt xdg-activation-token raise only — report PlacementAttempted
		_ = exec.CommandContext(ctx, "gdbus", "call", "--session",
			"--dest", "org.freedesktop.portal.Desktop",
			"--object-path", "/org/freedesktop/portal/desktop",
			"--method", "org.freedesktop.portal.Activation.RequestToken",
			"{}",
		).Run()

		slog.Info("GNOME Shell extension not detected; window placement attempted via token raise", "pid", pid)
		return types.PlacementAttempted, nil
	}

	// Extension is active: use extension Meta.Window API for workspace placement
	_, err := exec.CommandContext(ctx, "gdbus", "call", "--session",
		"--dest", "org.gnome.Shell",
		"--object-path", "/org/gnome/Shell/Extensions/Cresto",
		"--method", "org.gnome.Shell.Extensions.Cresto.MoveWindowToWorkspace",
		fmt.Sprintf("%d", pid),
		fmt.Sprintf("%d", meta.WorkspaceIndex),
	).CombinedOutput()
	if err != nil {
		slog.Warn("GNOME extension placement failed", "pid", pid, "err", err)
		return types.PlacementAttempted, nil
	}

	return types.PlacementPlaced, nil
}
