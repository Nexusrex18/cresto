package discovery

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Nexusrex18/cresto/internal/types"
	"github.com/prometheus/procfs"
	// "golang.org/x/sys/unix"
)

// ProcessDiscovery is the contract for discovering running processes.
type ProcessDiscovery interface {
	Scan(ctx context.Context) ([]types.RawProcess, error)
	Tree(ctx context.Context, pid int) ([]types.RawProcess, error)
	FDTable(ctx context.Context, pid int) ([]types.FDEntry, error)
	HasGPUMaps(ctc context.Context, pid int) (bool, error)
}

type procScanner struct {
	procRoot string
}

func NewScannerWithProcRoot(root string) ProcessDiscovery {
	return &procScanner{
		procRoot: root,
	}
}

func (s *procScanner) Scan(ctx context.Context) ([]types.RawProcess, error) {
	fs, err := procfs.NewFS(s.procRoot)
	if err != nil {
		return nil, fmt.Errorf("initialize procfs at %s: %w", s.procRoot, err)
	}

	procs, err := fs.AllProcs()
	if err != nil {
		return nil, fmt.Errorf("list all procs: %w", err)
	}

	var rawProcs []types.RawProcess
	myUID := os.Getuid()

	// selfSID, err := unix.Getsid(0)
	// if err != nil {
	// 	log.Fatalf("Failed to get Session ID: %v", err)
	// }

	selfPGRP := syscall.Getpgrp()

	for _, p := range procs {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		status, err := p.NewStatus()
		if err != nil || status.UIDs[0] != uint64(myUID) {
			continue
		}

		stat, err := p.Stat()
		if err != nil {
			continue
		}

		if stat.PGRP == selfPGRP {
			continue
		}

		if stat.Comm == "systemd" || stat.Comm == "gdm-wayland-ses" || stat.Comm == "gnome-session-b" || stat.Comm == "gnome-shell" || stat.Comm == "zsh" || stat.Comm == "bash" || stat.Comm == "tmux" || stat.Comm == "tmux: server" {
			continue
		}

		exe, _ := p.Executable()
		cmdline, _ := p.CmdLine()
		cwd, _ := p.Cwd()
		environ, _ := getEnvironAsMap(p)

		fdCount := 0
		if fds, err := p.FileDescriptorTargets(); err == nil {
			fdCount = len(fds)
		}

		rawProcs = append(rawProcs, types.RawProcess{
			PID:     p.PID,
			PPID:    stat.PPID,
			Exe:     exe,
			Cmdline: cmdline,
			Cwd:     cwd,
			Environ: environ,
			Comm:    stat.Comm,
			Threads: stat.NumThreads,
			FDCount: fdCount,
		})

	}

	return rawProcs, nil
}

func (s *procScanner) Tree(ctx context.Context, rootPID int) ([]types.RawProcess, error) {
	allProcs, err := s.Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to scan procs for tree: %w", err)
	}

	childrenMap := make(map[int][]types.RawProcess)
	var rootProc *types.RawProcess

	for _, p := range allProcs {
		if p.PID == rootPID {
			pCopy := p // copy to avoid pointer loop issues
			rootProc = &pCopy
		}
		childrenMap[p.PPID] = append(childrenMap[p.PPID], p)
	}

	if rootProc == nil {
		return nil, fmt.Errorf("root pid %d not found or not owned by user", rootPID)
	}

	var tree []types.RawProcess
	queue := []types.RawProcess{*rootProc}

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		tree = append(tree, curr)

		if kids, ok := childrenMap[curr.PID]; ok {
			queue = append(queue, kids...)
		}
	}

	return tree, nil
}

func (s *procScanner) FDTable(ctx context.Context, pid int) ([]types.FDEntry, error) {
	fs, err := procfs.NewFS(s.procRoot)
	if err != nil {
		return nil, fmt.Errorf("initialize procfs: %w", err)
	}

	p, err := fs.Proc(pid)
	if err != nil {
		return nil, fmt.Errorf("read proc %d: %w", pid, err)
	}

	targets, err := p.FileDescriptorTargets()
	if err != nil {
		return nil, fmt.Errorf("read fd targets for %d: %w", pid, err)
	}

	var entries []types.FDEntry
	for fdNum, target := range targets {
		// fdNum, err := strconv.Atoi(fdStr)
		// if err != nil {
		// 	continue // skip malformed fds
		// }

		isDev := strings.HasPrefix(target, "/dev/")

		entries = append(entries, types.FDEntry{
			FD:       fdNum,
			Target:   target,
			IsDevice: isDev,
			DevPath:  target, // usually the same as target for device files
			FDInfo:   s.readFDInfoRaw(pid, fdNum),
		})
	}

	return entries, nil
}

func (s *procScanner) HasGPUMaps(ctx context.Context, pid int) (bool, error) {
	fs, err := procfs.NewFS(s.procRoot)
	if err != nil {
		return false, fmt.Errorf("initialize procfs: %w", err)
	}

	p, err := fs.Proc(pid)
	if err != nil {
		return false, fmt.Errorf("read proc %d: %w", pid, err)
	}

	maps, err := p.ProcMaps()
	if err != nil {
		return false, fmt.Errorf("read maps for %d: %w", pid, err)
	}

	for _, m := range maps {
		if strings.Contains(m.Pathname, "amdgpu") ||
			strings.Contains(m.Pathname, "kfd") ||
			strings.Contains(m.Pathname, "drm") {
			return true, nil
		}
	}

	return false, nil
}

func getEnvironAsMap(p procfs.Proc) (map[string]string, error) {
	envList, err := p.Environ()
	if err != nil {
		return nil, err
	}

	envMap := make(map[string]string, len(envList))
	for _, env := range envList {
		for i := 0; i < len(env); i++ {
			if env[i] == '=' {
				envMap[env[:i]] = env[i+1:]
				break
			}
		}
	}

	return envMap, nil
}

// readFDInfoRaw reads /proc/{pid}/fdinfo/{fd} manually to capture all custom fields like sq_ring_mask.
func (s *procScanner) readFDInfoRaw(pid, fd int) map[string]string {
	path := filepath.Join(s.procRoot, strconv.Itoa(pid), "fdinfo", strconv.Itoa(fd))
	data, err := os.ReadFile(path)
	if err != nil {
		return nil // process might have closed the fd or died, safe to ignore
	}

	info := make(map[string]string)
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			val := strings.TrimSpace(parts[1])
			info[key] = val
		}
	}
	return info
}
