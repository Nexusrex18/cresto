package classifier

import (
	"testing"

	"github.com/Nexusrex18/cresto/internal/types"
)

func TestRunPreflightChecks(t *testing.T) {
	tests := []struct {
		name         string
		proc         types.RawProcess
		wantEligible bool
		wantDown     types.RestoreMode
		wantReason   string
	}{
		{
			name: "Clean process eligible for CRIU",
			proc: types.RawProcess{
				PID: 1234,
				Exe: "/usr/bin/python3",
				FDs: []types.FDEntry{
					{Target: "/tmp/server.log"},
					{Target: "socket:[45678]"},
				},
			},
			wantEligible: true,
		},
		{
			name: "GPU fd in Target",
			proc: types.RawProcess{
				PID: 1235,
				Exe: "/usr/bin/game",
				FDs: []types.FDEntry{
					{Target: "/dev/dri/card0"},
				},
			},
			wantEligible: false,
			wantDown:     types.RestoreModeManual,
		},
		{
			name: "GPU fd in DevPath",
			proc: types.RawProcess{
				PID: 1236,
				Exe: "/usr/bin/ml-runner",
				FDs: []types.FDEntry{
					{DevPath: "/dev/kfd"},
				},
			},
			wantEligible: false,
			wantDown:     types.RestoreModeManual,
		},
		{
			name: "io_uring fd in use",
			proc: types.RawProcess{
				PID: 1237,
				Exe: "/usr/bin/async-worker",
				FDs: []types.FDEntry{
					{
						Target: "anon_inode:[io_uring]",
						FDInfo: map[string]string{"sq_ring_mask": "0x1f"},
					},
				},
			},
			wantEligible: false,
			wantDown:     types.RestoreModeRelaunch,
		},
		{
			name: "Netlink socket open",
			proc: types.RawProcess{
				PID: 1238,
				Exe: "/usr/bin/net-daemon",
				FDs: []types.FDEntry{
					{Target: "socket:[netlink]"},
				},
			},
			wantEligible: false,
			wantDown:     types.RestoreModeManual,
		},
		{
			name: "Shared memory fd",
			proc: types.RawProcess{
				PID: 1239,
				Exe: "/usr/bin/shm-app",
				FDs: []types.FDEntry{
					{Target: "/dev/shm/app-buffer"},
				},
			},
			wantEligible: false,
			wantDown:     types.RestoreModeManual,
		},
		{
			name: "Interactive TTY fd",
			proc: types.RawProcess{
				PID: 1240,
				Exe: "/usr/bin/nvim",
				FDs: []types.FDEntry{
					{Target: "/dev/pts/3"},
				},
			},
			wantEligible: false,
			wantDown:     types.RestoreModeRelaunch,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := RunPreflightChecks(&tt.proc)
			if result.Eligible != tt.wantEligible {
				t.Fatalf("expected eligible=%v, got %v (failReason=%s)", tt.wantEligible, result.Eligible, result.FailReason)
			}
			if !tt.wantEligible && result.Downgrade != tt.wantDown {
				t.Errorf("expected downgrade=%v, got %v", tt.wantDown, result.Downgrade)
			}
		})
	}
}
