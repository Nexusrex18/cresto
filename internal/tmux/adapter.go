package tmux

import (
	"context"
	"os/exec"

	"github.com/Nexusrex18/cresto/internal/types"
)

type Adapter interface {
	ServerAlive(ctx context.Context) bool
	GetPanePIDs(ctx context.Context) (map[int]bool, error)
	SaveSessions(ctx context.Context) ([]types.TmuxSessionData, error)
	RestoreSession(ctx context.Context, data *types.TmuxSessionData) (*TmuxRestoreOutcome, error)
}

type tmuxAdapter struct{}

func NewAdapter() Adapter {
	return &tmuxAdapter{}
}

func (a *tmuxAdapter) ServerAlive(ctx context.Context) bool {
	cmd := exec.CommandContext(ctx, "tmux", "ls")
	return cmd.Run() == nil
}
