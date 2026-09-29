package classifier

import (
	"context"
	"testing"

	"github.com/Nexusrex18/cresto/internal/types"
)

func TestGroupByRootProcess_VSCodeAndTmuxBoundary(t *testing.T) {
	engine := NewEngine()

	// 1. VS Code with 3 helper child processes
	// 2. Tmux server with a child shell
	procs := []types.RawProcess{
		// VS Code Main
		{
			PID:     1000,
			PPID:    1,
			Exe:     "/usr/share/code/code",
			Cmdline: []string{"code"},
			Comm:    "code",
		},
		// VS Code Child 1
		{
			PID:     1001,
			PPID:    1000,
			Exe:     "/usr/share/code/code",
			Cmdline: []string{"code", "--type=zygote"},
			Comm:    "code",
		},
		// VS Code Child 2
		{
			PID:     1002,
			PPID:    1000,
			Exe:     "/usr/share/code/code",
			Cmdline: []string{"code", "--type=gpu-process"},
			Comm:    "code",
		},
		// VS Code Child 3 (child of child 1)
		{
			PID:     1003,
			PPID:    1001,
			Exe:     "/usr/share/code/code",
			Cmdline: []string{"code", "--type=renderer"},
			Comm:    "code",
		},
		// Tmux Server
		{
			PID:     2000,
			PPID:    1,
			Exe:     "/usr/bin/tmux",
			Cmdline: []string{"tmux", "new-session", "-d"},
			Comm:    "tmux",
		},
		// Child running under tmux
		{
			PID:     2001,
			PPID:    2000,
			Exe:     "/usr/bin/zsh",
			Cmdline: []string{"zsh"},
			Comm:    "zsh",
			FDs: []types.FDEntry{
				{Target: "/dev/pts/2"},
			},
		},
	}

	excludePIDs := map[int]bool{
		2001: true, // Captured inside tmux pane
	}

	entries, err := engine.ClassifyWithExclusions(context.Background(), procs, excludePIDs)
	if err != nil {
		t.Fatalf("unexpected classification error: %v", err)
	}

	// We expect:
	// 1. Exactly ONE entry for VS Code (root PID 1000) containing 1000, 1001, 1002, 1003 in ProcessTree
	// 2. One entry for tmux server (PID 2000)
	// 3. One entry for the tmux pane child (PID 2001) - NOT merged into tmux server
	var codeEntry *types.AppEntry
	var tmuxServerEntry *types.AppEntry
	var tmuxChildEntry *types.AppEntry

	for i := range entries {
		switch entries[i].PID {
		case 1000:
			codeEntry = &entries[i]
		case 2000:
			tmuxServerEntry = &entries[i]
		case 2001:
			tmuxChildEntry = &entries[i]
		}
	}

	if codeEntry == nil {
		t.Fatalf("expected code root entry with PID 1000, found none in %d entries", len(entries))
	}

	if len(codeEntry.ProcessTree) != 4 {
		t.Errorf("expected VS Code ProcessTree to contain 4 PIDs, got %v", codeEntry.ProcessTree)
	}

	if tmuxServerEntry == nil {
		t.Fatalf("expected tmux server entry with PID 2000")
	}

	if tmuxChildEntry == nil {
		t.Fatalf("expected tmux child entry with PID 2001")
	}

	// Verify child 2001 is NOT inside tmuxServerEntry.ProcessTree
	for _, p := range tmuxServerEntry.ProcessTree {
		if p == 2001 {
			t.Errorf("security violation: tmux child PID 2001 was merged into tmux server process tree!")
		}
	}
}
