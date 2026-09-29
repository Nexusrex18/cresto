package relaunch

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Nexusrex18/cresto/internal/types"
)

type VSCodePlugin struct{}

func (v *VSCodePlugin) PluginID() string { return "vscode" }

func (v *VSCodePlugin) Matches(exe string, argv []string) bool {
	base := filepath.Base(exe)
	return base == "code" || base == "code-oss" || base == "codium"
}

func (v *VSCodePlugin) BuildCommand(entry *types.AppEntry) (*exec.Cmd, error) {
	workspacePath := entry.Cwd
	for _, arg := range entry.Argv {
		if strings.HasPrefix(arg, "--folder-uri=") {
			workspacePath = strings.TrimPrefix(arg, "--folder-uri=")
		}
	}
	cmd := exec.Command(entry.ExePath, "--reuse-window", workspacePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, nil
}

func (v *VSCodePlugin) RecoveryExpectation() string {
	return "VS Code will reopen with saved workspace — files and extensions restored by VS Code"
}

func (v *VSCodePlugin) Fidelity() types.Fidelity { return types.FidelityBestEffort }
