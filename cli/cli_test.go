package cli

import (
	"testing"
	"time"

	"github.com/Nexusrex18/cresto/internal/types"
)

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		bytes    int64
		expected string
	}{
		{500, "500 B"},
		{1024, "1.0 KB"},
		{1048576, "1.0 MB"},
		{1073741824, "1.0 GB"},
		{2560000, "2.4 MB"},
	}

	for _, c := range cases {
		got := formatBytes(c.bytes)
		if got != c.expected {
			t.Errorf("formatBytes(%d) = %q, expected %q", c.bytes, got, c.expected)
		}
	}
}

func TestFormatAgo(t *testing.T) {
	cases := []struct {
		duration time.Duration
		expected string
	}{
		{10 * time.Second, "just now"},
		{1 * time.Minute, "1 minute ago"},
		{5 * time.Minute, "5 minutes ago"},
		{1 * time.Hour, "1 hour ago"},
		{3 * time.Hour, "3 hours ago"},
		{24 * time.Hour, "1 day ago"},
		{48 * time.Hour, "2 days ago"},
	}

	for _, c := range cases {
		got := formatAgo(c.duration)
		if got != c.expected {
			t.Errorf("formatAgo(%v) = %q, expected %q", c.duration, got, c.expected)
		}
	}
}

func TestCommandRegistration(t *testing.T) {
	cmds := rootCmd.Commands()
	expectedCmds := map[string]bool{
		"save":    false,
		"restore": false,
		"status":  false,
		"list":    false,
		"inspect": false,
		"clean":   false,
		"logs":    false,
		"edit":    false,
	}

	for _, c := range cmds {
		if _, ok := expectedCmds[c.Name()]; ok {
			expectedCmds[c.Name()] = true
		}
	}

	for name, found := range expectedCmds {
		if !found {
			t.Errorf("expected subcommand %q to be registered on rootCmd", name)
		}
	}
}

func TestTagFilteringLogic(t *testing.T) {
	workspaces := []*types.Workspace{
		{Name: "ws1", Tags: []string{"backend", "api"}},
		{Name: "ws2", Tags: []string{"frontend", "ui"}},
		{Name: "ws3", Tags: []string{"#backend", "#db"}},
	}

	matchTag := func(ws *types.Workspace, target string) bool {
		for _, tag := range ws.Tags {
			cleaned := tag
			if len(cleaned) > 0 && cleaned[0] == '#' {
				cleaned = cleaned[1:]
			}
			if cleaned == target {
				return true
			}
		}
		return false
	}

	var backendWs []string
	for _, ws := range workspaces {
		if matchTag(ws, "backend") {
			backendWs = append(backendWs, ws.Name)
		}
	}

	if len(backendWs) != 2 || backendWs[0] != "ws1" || backendWs[1] != "ws3" {
		t.Errorf("expected ws1 and ws3 to match 'backend', got %v", backendWs)
	}
}
