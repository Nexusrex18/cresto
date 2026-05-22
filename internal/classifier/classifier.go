package classifier

import (
	"context"

	"github.com/Nexusrex18/cresto/internal/types"
)

// WorkspaceClassifier groups raw processes into app entries and assigns restore modes.
type WorkspaceClassifier interface {
	// Classify takes a list of raw processes and groups them into logical applications
	Classify(ctx context.Context, procs []types.RawProcess) ([]types.AppEntry, error)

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
	var entries []types.AppEntry

	procMap := make(map[int]types.RawProcess)
	childrenMap := make(map[int][]int)

	for _, p := range procs {
		procMap[p.PID] = p
		childrenMap[p.PPID] = append(childrenMap[p.PPID], p.PID)
	}

	visited := make(map[int]bool)

	var getTree func(pid int) []int
	getTree = func(pid int)[]int {
		tree := []int{pid}
		visited[pid] = true
		for _, child := range childrenMap[pid] {
			if !visited[child] {
				tree = append(tree, getTree(child)...)
			}
		} 
		return tree
	}

	var roots []int
	for pid, p := range procMap {
		if _, hasParent := procMap[p.PPID]; !hasParent {
			roots = append(roots, pid)
		}
	}

	var traverse func(pid int)
	traverse = func(pid int) {
		if visited[pid] {
			return
		}
		p := procMap[pid]

		matched := false
		swallow := false

		for _, rule := range e.rules {
			if rule.Match(&p) {
				if rule.Plugin != "" || rule.Mode == types.RestoreModeTmux {
					swallow = true
				}

				var tree []int
				if swallow {
					tree = getTree(pid)
				} else {
					tree = []int{pid}
					visited[pid] = true
				}
				
				entries = append(entries, types.AppEntry{
					DisplayName:    p.Comm,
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

	return entries, nil
}

func (e *engine) ApplyOverride(ctx context.Context, entryID string, mode types.RestoreMode, reason string) error {

	return nil
}