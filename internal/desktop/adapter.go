package desktop

import (
	"context"

	"github.com/Nexusrex18/cresto/internal/types"
)

type DesktopAdapter interface {
	Name() string
	IsAvailable() bool
	CaptureWindow(ctx context.Context, pid int) (*types.WindowMeta, error)
	PlaceWindow(ctx context.Context, meta *types.WindowMeta, pid int) (types.PlacementResult, error)
}

// DetectAdapter returns the best available DesktopAdapter for the current desktop environment.
func DetectAdapter() DesktopAdapter {
	hyprland := NewHyprlandAdapter()
	if hyprland.IsAvailable() {
		return hyprland
	}

	gnome := NewGNOMEAdapter()
	if gnome.IsAvailable() {
		return gnome
	}

	return &NoopAdapter{}
}

// NoopAdapter is used when no supported Wayland compositor / desktop environment is detected.
type NoopAdapter struct{}

func (n *NoopAdapter) Name() string       { return "none" }
func (n *NoopAdapter) IsAvailable() bool { return false }
func (n *NoopAdapter) CaptureWindow(ctx context.Context, pid int) (*types.WindowMeta, error) {
	return nil, nil
}
func (n *NoopAdapter) PlaceWindow(ctx context.Context, meta *types.WindowMeta, pid int) (types.PlacementResult, error) {
	return types.PlacementUnsupported, nil
}
