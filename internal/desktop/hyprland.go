package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Nexusrex18/cresto/internal/types"
)

type HyprlandAdapter struct{}

func NewHyprlandAdapter() *HyprlandAdapter {
	return &HyprlandAdapter{}
}

func (h *HyprlandAdapter) Name() string {
	return "hyprland"
}

func (h *HyprlandAdapter) IsAvailable() bool {
	return os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != ""
}

type hyprWorkspace struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type hyprClient struct {
	Address   string        `json:"address"`
	PID       int           `json:"pid"`
	Class     string        `json:"class"`
	Title     string        `json:"title"`
	Monitor   any           `json:"monitor"`
	Workspace hyprWorkspace `json:"workspace"`
}

func (h *HyprlandAdapter) queryClients(ctx context.Context) ([]hyprClient, error) {
	out, err := exec.CommandContext(ctx, "hyprctl", "-j", "clients").Output()
	if err != nil {
		return nil, fmt.Errorf("hyprctl clients: %w", err)
	}

	var clients []hyprClient
	if err := json.Unmarshal(out, &clients); err != nil {
		return nil, fmt.Errorf("unmarshal hyprctl clients: %w", err)
	}
	return clients, nil
}

func isDescendantOrSelf(targetPID, ancestorPID int) bool {
	if targetPID <= 0 || ancestorPID <= 0 {
		return false
	}
	if targetPID == ancestorPID {
		return true
	}
	curr := targetPID
	for curr > 1 {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", curr))
		if err != nil {
			return false
		}
		fields := strings.Fields(string(data))
		if len(fields) < 5 {
			return false
		}
		var ppid int
		fmt.Sscanf(fields[3], "%d", &ppid)
		if ppid == ancestorPID {
			return true
		}
		if ppid <= 1 || ppid == curr {
			return false
		}
		curr = ppid
	}
	return false
}

func (h *HyprlandAdapter) CaptureWindow(ctx context.Context, pid int) (*types.WindowMeta, error) {
	if !h.IsAvailable() || pid <= 0 {
		return nil, nil
	}

	clients, err := h.queryClients(ctx)
	if err != nil {
		return nil, err
	}

	for _, c := range clients {
		if c.PID == pid {
			return &types.WindowMeta{
				WorkspaceIndex: c.Workspace.ID,
				WorkspaceName:  c.Workspace.Name,
				Monitor:        fmt.Sprintf("%v", c.Monitor),
				TitleHint:      c.Title,
				AppClass:       c.Class,
				Address:        c.Address,
			}, nil
		}
	}

	for _, c := range clients {
		if isDescendantOrSelf(c.PID, pid) {
			return &types.WindowMeta{
				WorkspaceIndex: c.Workspace.ID,
				WorkspaceName:  c.Workspace.Name,
				Monitor:        fmt.Sprintf("%v", c.Monitor),
				TitleHint:      c.Title,
				AppClass:       c.Class,
				Address:        c.Address,
			}, nil
		}
	}

	return nil, nil
}

func (h *HyprlandAdapter) PlaceWindow(ctx context.Context, meta *types.WindowMeta, pid int) (types.PlacementResult, error) {
	if !h.IsAvailable() {
		return types.PlacementUnsupported, nil
	}
	if meta == nil || (meta.WorkspaceIndex == 0 && meta.WorkspaceName == "") {
		return types.PlacementSkipped, nil
	}

	targetWorkspace := meta.WorkspaceIndex
	wsArg := fmt.Sprintf("%d", targetWorkspace)
	if targetWorkspace <= 0 && meta.WorkspaceName != "" {
		wsArg = meta.WorkspaceName
	}

	// Poll until window appears for up to 5 seconds
	deadline := time.Now().Add(5 * time.Second)
	var matchedClient *hyprClient

	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return types.PlacementAttempted, ctx.Err()
		default:
		}

		clients, err := h.queryClients(ctx)
		if err == nil {
			for i, c := range clients {
				if pid > 0 {
					if isDescendantOrSelf(c.PID, pid) {
						matchedClient = &clients[i]
						break
					}
				} else if meta.Address != "" && c.Address == meta.Address {
					matchedClient = &clients[i]
					break
				} else if meta.AppClass != "" && strings.EqualFold(c.Class, meta.AppClass) {
					matchedClient = &clients[i]
					break
				}
			}
		}

		if matchedClient != nil {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}

	targetSelector := fmt.Sprintf("pid:%d", pid)
	if matchedClient != nil && matchedClient.Address != "" {
		targetSelector = fmt.Sprintf("address:%s", matchedClient.Address)
	}

	// Try standard dispatch first: movetoworkspacesilent <workspace>,<selector>
	stdArg := fmt.Sprintf("%s,%s", wsArg, targetSelector)
	out, err := exec.CommandContext(ctx, "hyprctl", "dispatch", "movetoworkspacesilent", stdArg).CombinedOutput()
	outStr := string(out)

	// If standard dispatch resulted in Lua note / error (Hyprland 0.56+), use Lua dispatch syntax
	if strings.Contains(outStr, "hl.dispatch") || strings.Contains(outStr, "error:") {
		luaDsp := fmt.Sprintf("hl.dsp.window.move({ workspace = %s, follow = false, window = '%s' })", wsArg, targetSelector)
		luaOut, luaErr := exec.CommandContext(ctx, "hyprctl", "dispatch", luaDsp).CombinedOutput()
		if luaErr != nil {
			slog.Warn("hyprland lua window placement failed", "err", luaErr, "output", string(luaOut))
			return types.PlacementAttempted, nil
		}
	} else if err != nil {
		slog.Warn("hyprland window placement dispatch failed", "err", err, "output", outStr)
		return types.PlacementAttempted, nil
	}

	// Confirm placement
	confirmClients, err := h.queryClients(ctx)
	if err == nil {
		for _, c := range confirmClients {
			if matchedClient != nil && c.Address == matchedClient.Address {
				if c.Workspace.ID == targetWorkspace || c.Workspace.Name == wsArg {
					return types.PlacementPlaced, nil
				}
			} else if pid > 0 && isDescendantOrSelf(c.PID, pid) {
				if c.Workspace.ID == targetWorkspace || c.Workspace.Name == wsArg {
					return types.PlacementPlaced, nil
				}
			}
		}
	}

	return types.PlacementAttempted, nil
}
