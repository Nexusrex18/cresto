package classifier

import (
	"path/filepath"
	"strings"

	"github.com/Nexusrex18/cresto/internal/types"
)

type ClassifierRule struct {
	Priority int
	Name     string
	Match    func(proc *types.RawProcess) bool
	Mode     types.RestoreMode
	Fidelity types.Fidelity
	Plugin   string
	Reason   string
}

// DefaultRules contains the 10 priority-ordered rules defined in the system design.
var DefaultRules = []ClassifierRule{
	{1, "gpu_device_fd", matchGPUDeviceFD, types.RestoreModeManual, types.FidelityManual, "", "GPU context open — not checkpointable"},
	{2, "io_uring", matchIOUring, types.RestoreModeRelaunch, types.FidelityBestEffort, "generic", "io_uring in use — CRIU unsafe"},
	{3, "Audio Buffer Stutter", matchDesktopInfra, types.RestoreModeManual, types.FidelityManual, "", "Core desktop/audio daemon — do not freeze"},
	{4, "netlink_socket", matchNetlinkSocket, types.RestoreModeManual, types.FidelityManual, "", "AF_NETLINK socket — not portable"},
	{5, "brave_browser", matchBrave, types.RestoreModeRelaunchNative, types.FidelityBestEffort, "brave", "Brave: relaunch + native session restore"},
	{6, "vscode", matchVSCode, types.RestoreModeRelaunchNative, types.FidelityBestEffort, "vscode", "VS Code: relaunch + workspace recovery"},
	{7, "electron", matchElectron, types.RestoreModeRelaunchNative, types.FidelityBestEffort, "generic_electron", "Electron app: relaunch + native recovery assumed"},
	{8, "tmux_server", matchTmuxServer, types.RestoreModeTmux, types.FidelityNearExact, "tmux", "tmux server: reattach or reconstruct"},
	{9, "tmux_child", matchTmuxChild, types.RestoreModeTmux, types.FidelityNearExact, "tmux", "tmux pane process: captured in session layout"},
	{10, "dev_tools", matchDevTools, types.RestoreModeCRIU, types.FidelityExact, "", "Developer toolchain — explicit CRIU whitelist"},
	{11, "default", matchAll, types.RestoreModeManual, types.FidelityManual, "generic", "default: generic argv relaunch"},
}

func matchGPUDeviceFD(proc *types.RawProcess) bool {
	for _, fd := range proc.FDs {
		if strings.HasPrefix(fd.DevPath, "/dev/dri/") ||
			strings.HasPrefix(fd.DevPath, "/dev/nvidia") ||
			strings.HasPrefix(fd.DevPath, "/dev/kfd") {
			return true
		}
	}
	return false
}

func matchIOUring(proc *types.RawProcess) bool {
	for _, fd := range proc.FDs {
		if _, ok := fd.FDInfo["sq_ring_mask"]; ok {
			return true
		}
	}
	return false
}

func matchDesktopInfra(proc *types.RawProcess) bool {
	base := filepath.Base(proc.Exe)
	infraDaemons := []string{
		"pipewire", "pipewire-pulse", "wireplumber", "pulseaudio", 
		"dbus-broker", "dbus-daemon", "systemd", "speech-dispatch",
		"cresto", "cresto-helper", "sudo", "su",
	}

	for _, name := range infraDaemons {
		if base == name {
			return true
		}
	}

	if strings.HasPrefix(base, "sd_") {
		return true
	}
	
	return false
}

func matchNetlinkSocket(proc *types.RawProcess) bool {
	return false
}

func matchBrave(proc *types.RawProcess) bool {
	base := filepath.Base(proc.Exe)
	return base == "brave" || base == "brave-browser" || base == "chromium" || base == "chrome" || base == "firefox"
}

func matchVSCode(proc *types.RawProcess) bool {
	base := filepath.Base(proc.Exe)
	return base == "code" || base == "code-oss" || base == "codium"
}

func matchElectron(proc *types.RawProcess) bool {
	base := filepath.Base(proc.Exe)
	if base == "electron" {
		return true
	}
	for _, arg := range proc.Cmdline {
		if strings.HasSuffix(arg, "app.asar"){
			return true
		}
	}
	return false
}

func matchTmuxServer(proc *types.RawProcess) bool {
	return filepath.Base(proc.Exe) == "tmux" && len(proc.Cmdline) > 0 && !strings.Contains(strings.Join(proc.Cmdline, " "), "-C")
}

func matchTmuxChild(proc *types.RawProcess) bool {
	return false
}

//This was the previos implementation i was working with to take every process apart from manual and native as criu but this didnt work cuz some process tries to stick to os very strictly.
// func matchCRIUEligible(proc *types.RawProcess) bool {
// 	return true
// }

func matchDevTools(proc *types.RawProcess) bool {
	base := filepath.Base(proc.Exe)

	if strings.HasPrefix(base, "python") || strings.HasPrefix(base, "node") {
		return true
	}

	devApps := []string{
		"docker-compose", "go", "nvim", "kubectl", "k9s", "minikube",
	}

	for _, app := range devApps {
		if base == app {
			return true
		}

	}
	return false
}

func matchAll(proc *types.RawProcess) bool {
	return true
}