package relaunch

import (
	"strings"
	"testing"

	"github.com/Nexusrex18/cresto/internal/types"
)

func TestRelaunchPlugins(t *testing.T) {
	registry := NewDefaultRegistry()

	t.Run("VSCode", func(t *testing.T) {
		app := &types.AppEntry{
			DisplayName: "code",
			ExePath:     "/usr/bin/code",
			Argv:        []string{"code", "--folder-uri=/home/user/project"},
			Cwd:         "/home/user",
		}
		plugin := registry.Find(app.ExePath, app.Argv)
		if plugin.PluginID() != "vscode" {
			t.Fatalf("expected plugin 'vscode', got %q", plugin.PluginID())
		}
		cmd, err := plugin.BuildCommand(app)
		if err != nil {
			t.Fatalf("BuildCommand error: %v", err)
		}
		joined := strings.Join(cmd.Args, " ")
		if !strings.Contains(joined, "--reuse-window /home/user/project") {
			t.Errorf("unexpected cmd args: %s", joined)
		}
	})

	t.Run("Brave", func(t *testing.T) {
		app := &types.AppEntry{
			DisplayName: "brave",
			ExePath:     "/usr/bin/brave",
			Argv:        []string{"brave", "--user-data-dir=/tmp/profile"},
		}
		plugin := registry.Find(app.ExePath, app.Argv)
		if plugin.PluginID() != "browser" {
			t.Fatalf("expected plugin 'browser', got %q", plugin.PluginID())
		}
		cmd, err := plugin.BuildCommand(app)
		if err != nil {
			t.Fatalf("BuildCommand error: %v", err)
		}
		joined := strings.Join(cmd.Args, " ")
		if !strings.Contains(joined, "--restore-last-session") || !strings.Contains(joined, "--user-data-dir=/tmp/profile") {
			t.Errorf("unexpected cmd args: %s", joined)
		}
	})

	t.Run("Firefox (no args)", func(t *testing.T) {
		app := &types.AppEntry{
			DisplayName: "firefox",
			ExePath:     "/usr/bin/firefox",
			Argv:        []string{"firefox"},
		}
		plugin := registry.Find(app.ExePath, app.Argv)
		if plugin.PluginID() != "browser" {
			t.Fatalf("expected plugin 'browser', got %q", plugin.PluginID())
		}
		cmd, err := plugin.BuildCommand(app)
		if err != nil {
			t.Fatalf("BuildCommand error: %v", err)
		}
		if len(cmd.Args) != 1 || cmd.Args[0] != "/usr/bin/firefox" {
			t.Errorf("expected firefox with no extra args, got: %v", cmd.Args)
		}
	})

	t.Run("Electron", func(t *testing.T) {
		app := &types.AppEntry{
			DisplayName: "slack",
			ExePath:     "/usr/lib/slack/slack",
			Argv:        []string{"slack", "/usr/lib/slack/app.asar"},
			Cwd:         "/home/user",
		}
		plugin := registry.Find(app.ExePath, app.Argv)
		if plugin.PluginID() != "generic_electron" {
			t.Fatalf("expected plugin 'generic_electron', got %q", plugin.PluginID())
		}
	})

	t.Run("Generic fallback", func(t *testing.T) {
		app := &types.AppEntry{
			DisplayName: "custom-tool",
			ExePath:     "/usr/bin/custom-tool",
			Argv:        []string{"custom-tool", "--flag", "val"},
			Cwd:         "/tmp",
		}
		plugin := registry.Find(app.ExePath, app.Argv)
		if plugin.PluginID() != "generic" {
			t.Fatalf("expected plugin 'generic', got %q", plugin.PluginID())
		}
		cmd, err := plugin.BuildCommand(app)
		if err != nil {
			t.Fatalf("BuildCommand error: %v", err)
		}
		joined := strings.Join(cmd.Args, " ")
		if !strings.Contains(joined, "--flag val") {
			t.Errorf("unexpected cmd args: %s", joined)
		}
	})
}
