package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/Nexusrex18/cresto/internal/types"
)

func makeTestApps() []types.AppEntry {
	return []types.AppEntry{
		{ID: "a1", DisplayName: "brave", RestoreMode: types.RestoreModeRelaunchNative, Fidelity: types.FidelityBestEffort, ProcessTree: []int{1000, 1001}},
		{ID: "a2", DisplayName: "nvim", RestoreMode: types.RestoreModeCRIU, Fidelity: types.FidelityExact, ProcessTree: []int{2000}},
		{ID: "a3", DisplayName: "tmux: dev", RestoreMode: types.RestoreModeTmux, Fidelity: types.FidelityNearExact, ProcessTree: []int{3000}},
	}
}

func TestSelectorModel_InitialState(t *testing.T) {
	m := NewAppSelector(makeTestApps())
	if len(m.items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(m.items))
	}
	for i, item := range m.items {
		if !item.Selected {
			t.Errorf("item %d should be pre-selected", i)
		}
	}
	if m.cursor != 0 {
		t.Errorf("cursor should start at 0, got %d", m.cursor)
	}
}

func TestSelectorModel_ToggleSpace(t *testing.T) {
	m := NewAppSelector(makeTestApps())
	// Toggle first item off
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = updated.(*SelectorModel)
	if m.items[0].Selected {
		t.Error("item 0 should be deselected after space")
	}
	// Toggle back on
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = updated.(*SelectorModel)
	if !m.items[0].Selected {
		t.Error("item 0 should be re-selected after second space")
	}
}

func TestSelectorModel_Navigation(t *testing.T) {
	m := NewAppSelector(makeTestApps())
	// Down
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(*SelectorModel)
	if m.cursor != 1 {
		t.Errorf("cursor should be 1, got %d", m.cursor)
	}
	// Down again
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(*SelectorModel)
	if m.cursor != 2 {
		t.Errorf("cursor should be 2, got %d", m.cursor)
	}
	// Down at bottom — should not overflow
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(*SelectorModel)
	if m.cursor != 2 {
		t.Errorf("cursor should stay at 2, got %d", m.cursor)
	}
	// Up
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(*SelectorModel)
	if m.cursor != 1 {
		t.Errorf("cursor should be 1, got %d", m.cursor)
	}
}

func TestSelectorModel_SelectAll_DeselectAll(t *testing.T) {
	m := NewAppSelector(makeTestApps())
	// Deselect all with 'n'
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated.(*SelectorModel)
	for i, item := range m.items {
		if item.Selected {
			t.Errorf("item %d should be deselected after 'n'", i)
		}
	}
	// Select all with 'a'
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = updated.(*SelectorModel)
	for i, item := range m.items {
		if !item.Selected {
			t.Errorf("item %d should be selected after 'a'", i)
		}
	}
}

func TestSelectorModel_Cancel(t *testing.T) {
	m := NewAppSelector(makeTestApps())
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(*SelectorModel)
	if !m.Canceled() {
		t.Error("expected canceled=true after Esc")
	}
}

func TestSelectorModel_ConfirmEnter(t *testing.T) {
	m := NewAppSelector(makeTestApps())
	// Deselect first item
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = updated.(*SelectorModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(*SelectorModel)
	if m.Canceled() {
		t.Error("should not be canceled on Enter")
	}
	selected := m.Selected()
	if len(selected) != 2 {
		t.Errorf("expected 2 selected, got %d", len(selected))
	}
}

func TestSelectorModel_ViewContainsApps(t *testing.T) {
	m := NewAppSelector(makeTestApps())
	view := m.View()
	if !strings.Contains(view, "brave") {
		t.Error("view should contain 'brave'")
	}
	if !strings.Contains(view, "nvim") {
		t.Error("view should contain 'nvim'")
	}
	if !strings.Contains(view, "tmux: dev") {
		t.Error("view should contain 'tmux: dev'")
	}
	if !strings.Contains(view, "Select Applications") {
		t.Error("view should contain title")
	}
}

func TestSelectorModel_EmptyList(t *testing.T) {
	m := NewAppSelector([]types.AppEntry{})
	view := m.View()
	if !strings.Contains(view, "No eligible applications found") {
		t.Errorf("expected empty message, got: %s", view)
	}
}
