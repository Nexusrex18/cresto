package classifier

import (
	"fmt"
	"strings"

	"github.com/Nexusrex18/cresto/internal/types"
)

type PreflightResult struct {
	Eligible   bool
	Checks     []PreflightCheck
	FailReason string
	Downgrade  types.RestoreMode
}

type PreflightCheck struct {
	Name   string
	Passed bool
	Detail string
}

// RunPreflightChecks runs all unprivileged pre-flight checks on a process.
// Returns eligible=true only if all checks pass.
// The caller is responsible for running the CRIU dry-run (criu check --tree)
// as the final gate — that happens in the checkpoint manager via helper IPC.
func RunPreflightChecks(proc *types.RawProcess) *PreflightResult {
	result := &PreflightResult{Eligible: true}

	// Check 1: GPU device file descriptors
	for _, fd := range proc.FDs {
		path := getFDPath(fd)
		if isGPUDevice(path) {
			result.fail(
				fmt.Sprintf("GPU device fd open: %s", path),
				types.RestoreModeManual,
				"gpu_fd",
			)
			return result
		}
	}
	result.Checks = append(result.Checks, PreflightCheck{"gpu_fd", true, "no GPU device fds"})

	// Check 2: io_uring usage (sq_ring_mask in fdinfo)
	for _, fd := range proc.FDs {
		if _, ok := fd.FDInfo["sq_ring_mask"]; ok {
			result.fail("io_uring fd in use", types.RestoreModeRelaunch, "io_uring")
			return result
		}
	}
	result.Checks = append(result.Checks, PreflightCheck{"io_uring", true, "no io_uring fds"})

	// Check 3: AF_NETLINK sockets (non-portable across restore)
	for _, fd := range proc.FDs {
		path := getFDPath(fd)
		if strings.Contains(path, "netlink") {
			result.fail("AF_NETLINK socket open", types.RestoreModeManual, "netlink")
			return result
		}
	}
	result.Checks = append(result.Checks, PreflightCheck{"netlink", true, "no netlink sockets"})

	// Check 4: Shared /dev/shm memory with external PIDs
	for _, fd := range proc.FDs {
		path := getFDPath(fd)
		if strings.HasPrefix(path, "/dev/shm") {
			result.fail("shared memory fd open", types.RestoreModeManual, "shm")
			return result
		}
	}
	result.Checks = append(result.Checks, PreflightCheck{"shm", true, "no shared memory fds"})

	// Check 5: Interactive TTY
	for _, fd := range proc.FDs {
		path := getFDPath(fd)
		if strings.HasPrefix(path, "/dev/pts/") {
			result.fail("interactive TTY fd open — CRIU TTY restore unsafe",
				types.RestoreModeRelaunch, "tty")
			return result
		}
	}
	result.Checks = append(result.Checks, PreflightCheck{"tty", true, "no interactive TTY fds"})

	return result
}

func (r *PreflightResult) fail(reason string, downgrade types.RestoreMode, checkName string) {
	r.Eligible = false
	r.FailReason = reason
	r.Downgrade = downgrade
	r.Checks = append(r.Checks, PreflightCheck{checkName, false, reason})
}

func getFDPath(fd types.FDEntry) string {
	if fd.Target != "" {
		return fd.Target
	}
	return fd.DevPath
}

func isGPUDevice(path string) bool {
	prefixes := []string{"/dev/dri/", "/dev/kfd", "/dev/nvidia", "/dev/amdgpu"}
	for _, p := range prefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}
