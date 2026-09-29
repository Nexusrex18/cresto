package classifier

import (
	"context"
	"path/filepath"

	"github.com/Nexusrex18/cresto/internal/types"
)

// WorkspaceClassifier groups raw processes into app entries and assigns restore modes.
type WorkspaceClassifier interface {
	// Classify takes a list of raw processes and groups them into logical applications
	Classify(ctx context.Context, procs []types.RawProcess) ([]types.AppEntry, error)

	// ClassifyWithExclusions takes a list of raw processes and groups them, forcing any process in excludePIDs to RestoreModeTmux
	ClassifyWithExclusions(ctx context.Context, procs []types.RawProcess, excludePIDs map[int]bool) ([]types.AppEntry, error)

	// ApplyOverride changes the restore mode for a single entry manually
	ApplyOverride(ctx context.Context, entryID string, mode types.RestoreMode, reason string) error
}

type engine struct {
	rules []ClassifierRule
}

func NewEngine() WorkspaceClassifier {
	return &engine{
		rules: DefaultRules,
	}
}

func (e *engine) Classify(ctx context.Context, procs []types.RawProcess) ([]types.AppEntry, error) {
	return e.ClassifyWithExclusions(ctx, procs, nil)
}

func (e *engine) ClassifyWithExclusions(ctx context.Context, procs []types.RawProcess, excludePIDs map[int]bool) ([]types.AppEntry, error) {
	var entries []types.AppEntry

	procMap := make(map[int]types.RawProcess)
	childrenMap := make(map[int][]int)

	for _, p := range procs {
		procMap[p.PID] = p
		childrenMap[p.PPID] = append(childrenMap[p.PPID], p.PID)
	}

	visited := make(map[int]bool)

	var getTree func(pid int) []int
	getTree = func(pid int) []int {
		tree := []int{pid}
		visited[pid] = true
		for _, child := range childrenMap[pid] {
			if !visited[child] && (excludePIDs == nil || !excludePIDs[child]) {
				tree = append(tree, getTree(child)...)
			}
		}
		return tree
	}

	var roots []int
	for pid, p := range procMap {
		if p.PPID == 0 || p.PPID == pid {
			roots = append(roots, pid)
		} else if _, hasParent := procMap[p.PPID]; !hasParent {
			roots = append(roots, pid)
		}
	}

	var traverse func(pid int)
	traverse = func(pid int) {
		if visited[pid] {
			return
		}
		p := procMap[pid]

		// If process is in the exclusion set (e.g. running inside a tmux pane), route to Tmux mode
		if excludePIDs != nil && excludePIDs[pid] {
			displayName := p.Comm
			if displayName == "" {
				displayName = filepath.Base(p.Exe)
			}
			entries = append(entries, types.AppEntry{
				DisplayName:    displayName,
				ExePath:        p.Exe,
				Argv:           p.Cmdline,
				Cwd:            p.Cwd,
				PID:            p.PID,
				ProcessTree:    []int{p.PID},
				RestoreMode:    types.RestoreModeTmux,
				Fidelity:       types.FidelityNearExact,
				Confidence:     1.0,
				RelaunchPlugin: "tmux",
				Notes:          "process running inside tmux pane",
			})
			visited[pid] = true
			for _, child := range childrenMap[pid] {
				traverse(child)
			}
			return
		}

		matched := false
		swallow := false

		for _, rule := range e.rules {
			if rule.Match(&p) {
				if rule.Plugin != "" && rule.Mode != types.RestoreModeTmux {
					swallow = true
				}

				var tree []int
				if swallow {
					tree = getTree(pid)
				} else {
					tree = []int{pid}
					visited[pid] = true
				}

				displayName := p.Comm
				if displayName == "" {
					displayName = filepath.Base(p.Exe)
				}

				entries = append(entries, types.AppEntry{
					DisplayName:    displayName,
					ExePath:        p.Exe,
					Argv:           p.Cmdline,
					Cwd:            p.Cwd,
					PID:            p.PID,
					ProcessTree:    tree,
					RestoreMode:    rule.Mode,
					Fidelity:       rule.Fidelity,
					Confidence:     0.9,
					RelaunchPlugin: rule.Plugin,
					Notes:          "Matched rule: " + rule.Name,
				})
				matched = true
				break
			}
		}

		// If no rule explicitly captured it as a root app, keep traversing its children
		if !matched || !swallow {
			visited[pid] = true
			for _, child := range childrenMap[pid] {
				traverse(child)
			}
		}
	}

	for _, root := range roots {
		traverse(root)
	}

	return groupByRootProcess(entries, procs), nil
}

func groupByRootProcess(entries []types.AppEntry, procs []types.RawProcess) []types.AppEntry {
	ppidMap := make(map[int]int, len(procs))
	for _, p := range procs {
		ppidMap[p.PID] = p.PPID
	}

	// Build set of tmux server PIDs — their subtrees must not be merged upward
	tmuxServerPIDs := make(map[int]bool)
	for _, e := range entries {
		if e.RestoreMode == types.RestoreModeTmux && isTmuxServer(e) {
			tmuxServerPIDs[e.PID] = true
		}
	}

	entrySet := asSet(entries)
	rootMap := make(map[int]*types.AppEntry)

	for i := range entries {
		entry := &entries[i]

		// tmux entries are never merged — each is its own root
		if entry.RestoreMode == types.RestoreModeTmux {
			rootMap[entry.PID] = entry
			continue
		}

		// Walk up the ppid chain to find the root AppEntry.
		// Stop if we hit a tmux server — do not cross that boundary.
		root := findRoot(entry.PID, ppidMap, entrySet, tmuxServerPIDs)
		if existing, ok := rootMap[root]; ok {
			if len(entry.ProcessTree) > 0 {
				existing.ProcessTree = append(existing.ProcessTree, entry.ProcessTree...)
			} else {
				existing.ProcessTree = append(existing.ProcessTree, entry.PID)
			}
		} else {
			rootMap[root] = entry
		}
	}

	result := make([]types.AppEntry, 0, len(rootMap))
	for i := range entries {
		if entry, ok := rootMap[entries[i].PID]; ok {
			entry.ProcessTree = dedupeInts(entry.ProcessTree)
			result = append(result, *entry)
			delete(rootMap, entries[i].PID)
		}
	}
	return result
}

func findRoot(pid int, ppidMap map[int]int, entrySet map[int]bool, stopAt map[int]bool) int {
	current := pid
	for {
		ppid, ok := ppidMap[current]
		if !ok || ppid == current || ppid <= 1 {
			return current
		}
		if stopAt[ppid] {
			// Parent is a tmux server — do not cross this boundary
			return current
		}
		if entrySet[ppid] {
			current = ppid
		} else {
			return current
		}
	}
}

func isTmuxServer(e types.AppEntry) bool {
	base := filepath.Base(e.ExePath)
	return base == "tmux"
}

func asSet(entries []types.AppEntry) map[int]bool {
	set := make(map[int]bool, len(entries))
	for _, e := range entries {
		set[e.PID] = true
	}
	return set
}

func dedupeInts(items []int) []int {
	seen := make(map[int]bool, len(items))
	var res []int
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			res = append(res, item)
		}
	}
	return res
}

func (e *engine) ApplyOverride(ctx context.Context, entryID string, mode types.RestoreMode, reason string) error {
	return nil
}