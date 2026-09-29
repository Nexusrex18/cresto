package classifier

import (
	"context"
	"testing"

	"github.com/Nexusrex18/cresto/internal/types"
)

func TestClassifierRules(t *testing.T) {
	tests := []struct {
		name     string
		proc     types.RawProcess
		expected types.RestoreMode
		plugin   string
	}{
		{
			name: "Brave Browser",
			proc: types.RawProcess{
				Exe:     "/usr/lib/brave-bin/brave",
				Cmdline: []string{"/usr/lib/brave-bin/brave", "--type=renderer"},
			},
			expected: types.RestoreModeRelaunchNative,
			plugin:   "brave",
		},
		{
			name: "VS Code",
			proc: types.RawProcess{
				Exe:     "/usr/share/code/code",
				Cmdline: []string{"/usr/share/code/code", "--type=zygote"},
			},
			expected: types.RestoreModeRelaunchNative,
			plugin:   "vscode",
		},
		{
			name: "Process with GPU FD",
			proc: types.RawProcess{
				Exe: "/usr/bin/python3",
				FDs: []types.FDEntry{
					{DevPath: "/dev/dri/card0", IsDevice: true},
				},
			},
			expected: types.RestoreModeManual,
			plugin:   "",
		},
		{
			name: "Generic Daemon",
			proc: types.RawProcess{
				Exe:     "/usr/bin/my-custom-daemon",
				Cmdline: []string{"my-custom-daemon", "--serve"},
			},
			expected: types.RestoreModeCRIU, // Falls through to CRIU eligible
			plugin:   "",
		},
	}

	engine := NewEngine().(*engine) // Access internal struct for testing

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// We wrap the single proc in a slice to test the Classify loop
			entries, err := engine.Classify(context.Background(), []types.RawProcess{tt.proc})

			if err != nil {
				t.Fatalf("classification failed: %v", err)
			}

			if len(entries) != 1 {
				t.Fatalf("expected 1 entry, got %d", len(entries))
			}

			if entries[0].RestoreMode != tt.expected {
				t.Errorf("expected mode %q, got %q", tt.expected, entries[0].RestoreMode)
			}

			if entries[0].RelaunchPlugin != tt.plugin {
				t.Errorf("expected plugin %q, got %q", tt.plugin, entries[0].RelaunchPlugin)
			}
		})
	}
}

func TestClassifyWithExclusions(t *testing.T) {
	engine := NewEngine()
	procs := []types.RawProcess{
		{
			PID:     5555,
			Exe:     "/usr/bin/nvim",
			Cmdline: []string{"nvim", "main.go"},
			Comm:    "nvim",
		},
		{
			PID:     6666,
			Exe:     "/usr/bin/unknown-app",
			Cmdline: []string{"unknown-app"},
			Comm:    "unknown-app",
			FDs: []types.FDEntry{
				{Target: "/dev/pts/1"}, // Interactive TTY
			},
		},
	}

	excludePIDs := map[int]bool{
		5555: true, // nvim is running in a tmux pane
	}

	entries, err := engine.ClassifyWithExclusions(context.Background(), procs, excludePIDs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	// 5555 should be RestoreModeTmux
	var nvimEntry, unknownEntry *types.AppEntry
	for i := range entries {
		if entries[i].PID == 5555 {
			nvimEntry = &entries[i]
		}
		if entries[i].PID == 6666 {
			unknownEntry = &entries[i]
		}
	}

	if nvimEntry == nil || nvimEntry.RestoreMode != types.RestoreModeTmux {
		t.Errorf("expected nvim in tmux pane to be RestoreModeTmux, got %+v", nvimEntry)
	}

	if unknownEntry == nil || unknownEntry.RestoreMode != types.RestoreModeRelaunch {
		t.Errorf("expected unknown app with TTY to fall back to RestoreModeRelaunch, got %+v", unknownEntry)
	}
}
