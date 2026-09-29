package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Nexusrex18/cresto/internal/store"
	"github.com/Nexusrex18/cresto/internal/types"
)

func TestMonitorModel_Lifecycle(t *testing.T) {
	ws := &types.Workspace{
		ID:   "ws-test-1",
		Name: "dev-test",
		Apps: []types.AppEntry{
			{
				ID:          "app-1",
				DisplayName: "web-server",
				RestoreMode: types.RestoreModeRelaunch,
				Fidelity:    types.FidelityBestEffort,
			},
			{
				ID:          "app-2",
				DisplayName: "database",
				RestoreMode: types.RestoreModeCRIU,
				Fidelity:    types.FidelityExact,
			},
		},
	}

	model := NewMonitorModel(ws, nil, true)
	if len(model.apps) != 2 {
		t.Fatalf("expected 2 apps in monitor, got %d", len(model.apps))
	}

	// Verify initial view contains workspace name and queued apps
	initialView := model.View()
	if !strings.Contains(initialView, "dev-test") {
		t.Errorf("expected initial view to contain workspace name 'dev-test'")
	}
	if !strings.Contains(initialView, "web-server") || !strings.Contains(initialView, "database") {
		t.Errorf("expected initial view to list both apps")
	}

	// Send appStartedMsg for app-1
	updated, _ := model.Update(appStartedMsg{appID: "app-1"})
	m := updated.(*MonitorModel)
	if m.apps[0].status != statusRunning {
		t.Errorf("expected app-1 status to be running, got %v", m.apps[0].status)
	}

	// Send appOutcomeMsg for app-1
	updated, _ = m.Update(appOutcomeMsg{
		appID: "app-1",
		outcome: types.RestoreOutcome{
			AppID:           "app-1",
			Kind:            types.OutcomeRelaunched,
			PID:             9999,
			PlacementResult: types.PlacementPlaced,
			Duration:        200 * time.Millisecond,
		},
	})
	m = updated.(*MonitorModel)
	if m.apps[0].status != statusDone {
		t.Errorf("expected app-1 status to be done, got %v", m.apps[0].status)
	}
	if m.completed != 1 {
		t.Errorf("expected completed count to be 1, got %d", m.completed)
	}

	// Verify rendered view displays outcome
	viewDone1 := m.View()
	if !strings.Contains(viewDone1, "[ws ✓]") {
		t.Errorf("expected view to contain [ws ✓] indicator, got:\n%s", viewDone1)
	}

	// Send restoreCompleteMsg
	report := &types.RestoreReport{
		WorkspaceID: ws.ID,
		Summary: types.RestoreSummary{
			Total:      2,
			Relaunched: 1,
			Exact:      1,
		},
	}
	updated, _ = m.Update(restoreCompleteMsg{report: report, err: nil})
	m = updated.(*MonitorModel)
	if !m.done {
		t.Errorf("expected monitor to be marked done")
	}

	finalView := m.View()
	if !strings.Contains(finalView, "Restore finished") {
		t.Errorf("expected final view to contain 'Restore finished', got:\n%s", finalView)
	}

	// Pressing Enter when done should return
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(*MonitorModel)
	if !m.quitting {
		t.Errorf("expected monitor quitting to be true after Enter")
	}
	_ = cmd
}

func TestBrowserModel_Navigation(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")
	db, err := store.NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("failed to init store: %v", err)
	}

	ctx := context.Background()
	_ = db.SaveWorkspace(ctx, &types.Workspace{
		ID:        "ws-1",
		Name:      "alpha",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Apps: []types.AppEntry{
			{
				ID:          "app-alpha",
				DisplayName: "editor",
				RestoreMode: types.RestoreModeRelaunch,
				Fidelity:    types.FidelityBestEffort,
			},
		},
	})
	_ = db.SaveWorkspace(ctx, &types.Workspace{
		ID:        "ws-2",
		Name:      "beta",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})

	browser, err := NewBrowserModel(db)
	if err != nil {
		t.Fatalf("failed to create browser model: %v", err)
	}

	if len(browser.workspaces) != 2 {
		t.Fatalf("expected 2 workspaces, got %d", len(browser.workspaces))
	}

	// Initial render
	view := browser.View()
	if !strings.Contains(view, "Cresto — Workspace Browser") {
		t.Errorf("expected title in browser view")
	}
	if !strings.Contains(view, "alpha") || !strings.Contains(view, "beta") {
		t.Errorf("expected workspaces alpha and beta in view")
	}

	// Down navigation
	updated, _ := browser.Update(tea.KeyMsg{Type: tea.KeyDown})
	b := updated.(*BrowserModel)
	if b.cursor != 1 {
		t.Errorf("expected cursor to be 1 after Down, got %d", b.cursor)
	}

	// Up navigation
	updated, _ = b.Update(tea.KeyMsg{Type: tea.KeyUp})
	b = updated.(*BrowserModel)
	if b.cursor != 0 {
		t.Errorf("expected cursor to be 0 after Up, got %d", b.cursor)
	}

	// Enter: Inspect view
	updated, _ = b.Update(tea.KeyMsg{Type: tea.KeyEnter})
	b = updated.(*BrowserModel)
	if b.view != viewInspect {
		t.Errorf("expected view to be viewInspect, got %v", b.view)
	}
	inspectView := b.View()
	if !strings.Contains(inspectView, "Inspect Workspace: alpha") {
		t.Errorf("expected inspect header, got:\n%s", inspectView)
	}

	// Esc returns to list
	updated, _ = b.Update(tea.KeyMsg{Type: tea.KeyEsc})
	b = updated.(*BrowserModel)
	if b.view != viewList {
		t.Errorf("expected view to return to viewList, got %v", b.view)
	}

	// 'd': Dry run view
	updated, _ = b.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	b = updated.(*BrowserModel)
	if b.view != viewDryRun {
		t.Errorf("expected view to be viewDryRun, got %v", b.view)
	}
	dryView := b.View()
	if !strings.Contains(dryView, "Dry-Run Restore Plan: alpha") {
		t.Errorf("expected dry run header, got:\n%s", dryView)
	}

	// Esc returns to list
	updated, _ = b.Update(tea.KeyMsg{Type: tea.KeyEsc})
	b = updated.(*BrowserModel)
	if b.view != viewList {
		t.Errorf("expected view to return to viewList, got %v", b.view)
	}

	// 'x': Delete confirmation view
	updated, _ = b.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	b = updated.(*BrowserModel)
	if b.view != viewDeleteConfirm {
		t.Errorf("expected view to be viewDeleteConfirm, got %v", b.view)
	}

	// 'n' cancels deletion
	updated, _ = b.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	b = updated.(*BrowserModel)
	if b.view != viewList {
		t.Errorf("expected view to return to viewList after cancel, got %v", b.view)
	}

	// Confirm delete with 'y'
	updated, _ = b.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	b = updated.(*BrowserModel)
	updated, _ = b.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	b = updated.(*BrowserModel)
	if b.view != viewList {
		t.Errorf("expected view to return to viewList after delete, got %v", b.view)
	}
	if len(b.workspaces) != 1 {
		t.Errorf("expected 1 workspace remaining after delete, got %d", len(b.workspaces))
	}
}
