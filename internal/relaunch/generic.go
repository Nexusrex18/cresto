package relaunch

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"syscall"

	"github.com/Nexusrex18/cresto/internal/types"
)

type GenericPlugin struct{}

func (g *GenericPlugin) PluginID() string { return "generic" }

func (g *GenericPlugin) Matches(exe string, argv []string) bool { return true }

func (g *GenericPlugin) BuildCommand(entry *types.AppEntry) (*exec.Cmd, error) {
	cwd := entry.Cwd
	if _, err := os.Stat(cwd); err != nil {
		slog.Warn("saved cwd no longer exists, falling back to $HOME",
			"app", entry.DisplayName, "cwd", cwd)
		cwd = os.Getenv("HOME")
	}
	if len(entry.Argv) == 0 {
		return nil, fmt.Errorf("app %s has no saved argv", entry.DisplayName)
	}
	cmd := exec.Command(entry.ExePath, entry.Argv[1:]...)
	cmd.Dir = cwd
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, nil
}

func (g *GenericPlugin) RecoveryExpectation() string {
	return "process relaunched with original arguments — no session recovery"
}

func (g *GenericPlugin) Fidelity() types.Fidelity { return types.FidelityBestEffort }
