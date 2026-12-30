package relaunch

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Nexusrex18/cresto/internal/types"
)

type BrowserPlugin struct{}

func (b *BrowserPlugin) PluginID() string { return "browser" }

func (b *BrowserPlugin) Matches(exe string, argv []string) bool {
	base := filepath.Base(exe)
	browsers := []string{
		"brave", "brave-browser", "brave-browser-stable",
		"chromium", "chromium-browser",
		"google-chrome", "google-chrome-stable",
		"firefox", "firefox-developer-edition",
	}
	for _, browser := range browsers {
		if base == browser {
			return true
		}
	}
	return false
}

func (b *BrowserPlugin) BuildCommand(entry *types.AppEntry) (*exec.Cmd, error) {
	base := filepath.Base(entry.ExePath)

	// Firefox: launch with no arguments.
	// Firefox's default behavior on launch is to show "Restore Previous Session?"
	// dialog if it was not cleanly closed. Passing --new-window suppresses this,
	// which is the opposite of what we want.
	if base == "firefox" || strings.HasPrefix(base, "firefox") {
		cmd := exec.Command(entry.ExePath)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		return cmd, nil
	}

	// Chromium-based browsers: --restore-last-session triggers tab recovery.
	args := []string{"--restore-last-session"}
	if len(entry.Argv) > 1 {
		for _, arg := range entry.Argv[1:] {
			if strings.HasPrefix(arg, "--user-data-dir=") ||
				strings.HasPrefix(arg, "--profile-directory=") {
				args = append(args, arg)
			}
		}
	}
	cmd := exec.Command(entry.ExePath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, nil
}

func (b *BrowserPlugin) RecoveryExpectation() string {
	return "browser relaunched — tabs restored by browser's native session recovery"
}

func (b *BrowserPlugin) Fidelity() types.Fidelity { return types.FidelityBestEffort }
