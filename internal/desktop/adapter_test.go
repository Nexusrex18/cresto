package desktop

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/Nexusrex18/cresto/internal/types"
)

func TestNoopAdapter(t *testing.T) {
	adapter := &NoopAdapter{}
	if adapter.Name() != "none" {
		t.Errorf("expected adapter name 'none', got %q", adapter.Name())
	}
	if adapter.IsAvailable() {
		t.Errorf("expected NoopAdapter.IsAvailable to be false")
	}

	ctx := context.Background()
	meta, err := adapter.CaptureWindow(ctx, 1234)
	if err != nil || meta != nil {
		t.Errorf("expected (nil, nil), got (%v, %v)", meta, err)
	}

	res, err := adapter.PlaceWindow(ctx, &types.WindowMeta{WorkspaceIndex: 1}, 1234)
	if err != nil || res != types.PlacementUnsupported {
		t.Errorf("expected (PlacementUnsupported, nil), got (%v, %v)", res, err)
	}
}

func TestHyprlandJSONParsing(t *testing.T) {
	sampleJSON := `[
		{
			"address": "0x55fddde25160",
			"mapped": true,
			"hidden": false,
			"at": [14, 65],
			"size": [1892, 1121],
			"workspace": {
				"id": 4,
				"name": "4"
			},
			"floating": false,
			"monitor": 0,
			"class": "com.mitchellh.ghostty",
			"title": "Terminal Window",
			"pid": 533350
		}
	]`

	var clients []hyprClient
	err := json.Unmarshal([]byte(sampleJSON), &clients)
	if err != nil {
		t.Fatalf("failed to unmarshal hyprctl clients JSON: %v", err)
	}

	if len(clients) != 1 {
		t.Fatalf("expected 1 client, got %d", len(clients))
	}

	c := clients[0]
	if c.PID != 533350 {
		t.Errorf("expected PID 533350, got %d", c.PID)
	}
	if c.Workspace.ID != 4 {
		t.Errorf("expected workspace ID 4, got %d", c.Workspace.ID)
	}
	if c.Class != "com.mitchellh.ghostty" {
		t.Errorf("expected class 'com.mitchellh.ghostty', got %q", c.Class)
	}
}

func TestGNOMEWithoutExtensionReportsAttempted(t *testing.T) {
	adapter := NewGNOMEAdapter()
	ctx := context.Background()

	// When extension is not active, PlaceWindow must NEVER return PlacementPlaced
	res, _ := adapter.PlaceWindow(ctx, &types.WindowMeta{WorkspaceIndex: 2}, 99999)
	if res == types.PlacementPlaced {
		t.Errorf("expected GNOME without extension to not report PlacementPlaced")
	}
}

func TestDetectAdapter(t *testing.T) {
	// If HYPRLAND_INSTANCE_SIGNATURE is set, DetectAdapter must return hyprland
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" {
		adapter := DetectAdapter()
		if adapter.Name() != "hyprland" {
			t.Errorf("expected DetectAdapter to return 'hyprland', got %q", adapter.Name())
		}
	}
}

func TestIsDescendantOrSelf(t *testing.T) {
	myPid := os.Getpid()
	if !isDescendantOrSelf(myPid, myPid) {
		t.Errorf("expected isDescendantOrSelf to be true for self PID")
	}
	if isDescendantOrSelf(-1, myPid) || isDescendantOrSelf(myPid, -1) {
		t.Errorf("expected isDescendantOrSelf to be false for negative PID")
	}
	// My parent PID
	ppid := os.Getppid()
	if ppid > 1 {
		if !isDescendantOrSelf(myPid, ppid) {
			t.Errorf("expected isDescendantOrSelf to be true for parent PID %d of %d", ppid, myPid)
		}
	}
}

func TestHyprlandEdgeCases(t *testing.T) {
	adapter := NewHyprlandAdapter()
	ctx := context.Background()

	meta, err := adapter.CaptureWindow(ctx, -1)
	if err != nil || meta != nil {
		t.Errorf("expected (nil, nil) for invalid PID, got (%v, %v)", meta, err)
	}

	res, err := adapter.PlaceWindow(ctx, nil, 1234)
	if err != nil || res != types.PlacementSkipped {
		t.Errorf("expected PlacementSkipped for nil meta, got (%v, %v)", res, err)
	}

	res, err = adapter.PlaceWindow(ctx, &types.WindowMeta{}, 1234)
	if err != nil || res != types.PlacementSkipped {
		t.Errorf("expected PlacementSkipped for empty meta, got (%v, %v)", res, err)
	}
}

