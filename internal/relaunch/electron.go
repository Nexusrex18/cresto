package relaunch

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Nexusrex18/cresto/internal/types"
)

type ElectronPlugin struct{}

func (e *ElectronPlugin) PluginID() string { return "generic_electron" }

func (e *ElectronPlugin) Matches(exe string, argv []string) bool {
	base := filepath.Base(exe)
	if base == "electron" {
		return true
	}
	for _, arg := range argv {
		if strings.HasSuffix(arg, "app.asar") {
			return true
		}
	}
	return false
}

func (e *ElectronPlugin) BuildCommand(entry *types.AppEntry) (*exec.Cmd, error) {
	if len(entry.Argv) == 0 {
		return nil, fmt.Errorf("app %s has no saved argv", entry.DisplayName)
	}
	cmd := exec.Command(entry.ExePath, entry.Argv[1:]...)
	cmd.Dir = entry.Cwd
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, nil
}

func (e *ElectronPlugin) RecoveryExpectation() string {
	return "Electron application relaunched with original arguments"
}

func (e *ElectronPlugin) Fidelity() types.Fidelity { return types.FidelityBestEffort }
