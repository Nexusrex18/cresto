package cli

import (
	"testing"

	"github.com/Nexusrex18/cresto/internal/types"
)

func TestFilterEntries(t *testing.T) {
	entries := []types.AppEntry{
		{DisplayName: "brave", ExePath: "/usr/bin/brave-browser", RestoreMode: types.RestoreModeRelaunchNative},
		{DisplayName: "nvim", ExePath: "/usr/bin/nvim", RestoreMode: types.RestoreModeCRIU},
		{DisplayName: "tmux: dev", ExePath: "/usr/bin/tmux", RestoreMode: types.RestoreModeTmux},
		{DisplayName: "discord", ExePath: "/usr/bin/Discord", RestoreMode: types.RestoreModeRelaunch},
	}

	t.Run("include only exact match", func(t *testing.T) {
		result := filterEntries(entries, []string{"brave", "nvim"}, nil)
		if len(result) != 2 {
			t.Fatalf("expected 2, got %d", len(result))
		}
		if result[0].DisplayName != "brave" || result[1].DisplayName != "nvim" {
			t.Errorf("unexpected results: %+v", result)
		}
	})

	t.Run("include with substring match", func(t *testing.T) {
		result := filterEntries(entries, []string{"tmux"}, nil)
		if len(result) != 1 || result[0].DisplayName != "tmux: dev" {
			t.Fatalf("expected tmux: dev, got %+v", result)
		}
	})

	t.Run("exclude only", func(t *testing.T) {
		result := filterEntries(entries, nil, []string{"discord"})
		if len(result) != 3 {
			t.Fatalf("expected 3, got %d", len(result))
		}
		for _, e := range result {
			if e.DisplayName == "discord" {
				t.Errorf("discord should have been excluded")
			}
		}
	})

	t.Run("include + exclude combined", func(t *testing.T) {
		result := filterEntries(entries, []string{"brave", "discord"}, []string{"discord"})
		if len(result) != 1 || result[0].DisplayName != "brave" {
			t.Fatalf("expected only brave, got %+v", result)
		}
	})

	t.Run("no match returns empty", func(t *testing.T) {
		result := filterEntries(entries, []string{"nonexistent"}, nil)
		if len(result) != 0 {
			t.Errorf("expected 0, got %d", len(result))
		}
	})

	t.Run("case insensitive", func(t *testing.T) {
		result := filterEntries(entries, []string{"BRAVE"}, nil)
		if len(result) != 1 || result[0].DisplayName != "brave" {
			t.Errorf("expected 1 match on uppercase, got %d", len(result))
		}
	})

	t.Run("matches exe basename", func(t *testing.T) {
		result := filterEntries(entries, []string{"brave-browser"}, nil)
		if len(result) != 1 || result[0].DisplayName != "brave" {
			t.Errorf("expected 1 match on exe basename, got %d", len(result))
		}
	})

	t.Run("empty pattern ignored", func(t *testing.T) {
		result := filterEntries(entries, []string{"  "}, nil)
		if len(result) != 4 {
			t.Errorf("expected all 4 when pattern is whitespace, got %d", len(result))
		}
	})
}

func TestIsUserFacingApp(t *testing.T) {
	appCRIU := types.AppEntry{DisplayName: "nvim", RestoreMode: types.RestoreModeCRIU}
	appRelaunch := types.AppEntry{DisplayName: "code", RestoreMode: types.RestoreModeRelaunch}
	appTmux := types.AppEntry{DisplayName: "tmux: work", RestoreMode: types.RestoreModeTmux}
	appManual := types.AppEntry{DisplayName: "pipewire", RestoreMode: types.RestoreModeManual}

	if !isUserFacingApp(appCRIU) {
		t.Errorf("CRIU app should be user-facing")
	}
	if !isUserFacingApp(appRelaunch) {
		t.Errorf("Relaunch app should be user-facing")
	}
	if !isUserFacingApp(appTmux) {
		t.Errorf("Tmux app should be user-facing")
	}
	if isUserFacingApp(appManual) {
		t.Errorf("Manual/infra daemon should NOT be user-facing")
	}
}
