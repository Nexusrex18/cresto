package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Nexusrex18/cresto/internal/checkpoint"
	"github.com/Nexusrex18/cresto/internal/orchestrator"
	"github.com/Nexusrex18/cresto/internal/relaunch"
	"github.com/Nexusrex18/cresto/internal/store"
	"github.com/Nexusrex18/cresto/internal/tmux"
	"github.com/Nexusrex18/cresto/internal/types"
)

type browserView int

const (
	viewList browserView = iota
	viewInspect
	viewDryRun
	viewDeleteConfirm
	viewMonitor
)

type BrowserModel struct {
	store       *store.SQLiteStore
	workspaces  []*types.Workspace
	cursor      int
	view        browserView
	monitor     *MonitorModel
	message     string
	width       int
	height      int
	quitting    bool
	currentKern string
}

func NewBrowserModel(s *store.SQLiteStore) (*BrowserModel, error) {
	ctx := context.Background()
	workspaces, err := s.GetWorkspaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("load workspaces: %w", err)
	}

	out, _ := exec.Command("uname", "-r").Output()
	kern := strings.TrimSpace(string(out))

	return &BrowserModel{
		store:       s,
		workspaces:  workspaces,
		cursor:      0,
		view:        viewList,
		currentKern: kern,
		width:       80,
		height:      24,
	}, nil
}

func (m *BrowserModel) Init() tea.Cmd {
	return nil
}

func (m *BrowserModel) selectedWorkspace() *types.Workspace {
	if len(m.workspaces) == 0 || m.cursor < 0 || m.cursor >= len(m.workspaces) {
		return nil
	}
	return m.workspaces[m.cursor]
}

func (m *BrowserModel) reloadWorkspaces() {
	ws, err := m.store.GetWorkspaces(context.Background())
	if err == nil {
		m.workspaces = ws
		if m.cursor >= len(m.workspaces) {
			m.cursor = len(m.workspaces) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
	}
}

func (m *BrowserModel) createOrchestrator(ws *types.Workspace) *orchestrator.Orchestrator {
	hasCRIU := false
	for _, app := range ws.Apps {
		if app.RestoreMode == types.RestoreModeCRIU {
			hasCRIU = true
			break
		}
	}

	var cpManager *checkpoint.Manager
	if hasCRIU {
		client, err := checkpoint.NewHelperClient()
		if err == nil {
			dataDir := filepath.Join(os.Getenv("HOME"), ".local", "share", "cresto")
			cpManager = checkpoint.NewManagerWithStore(client, dataDir, m.store)
		}
	}

	registry := relaunch.NewDefaultRegistry()
	tmuxAdapter := tmux.NewAdapter()
	return orchestrator.NewOrchestrator(cpManager, registry, tmuxAdapter, m.store)
}

func (m *BrowserModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.monitor != nil {
			_, _ = m.monitor.Update(msg)
		}
		return m, nil
	}

	switch m.view {
	case viewMonitor:
		if m.monitor != nil {
			newModel, cmd := m.monitor.Update(msg)
			m.monitor = newModel.(*MonitorModel)
			if m.monitor.quitting {
				m.view = viewList
				m.monitor = nil
				m.message = "Restore completed"
			}
			return m, cmd
		}
		m.view = viewList
		return m, nil

	case viewList:
		return m.updateList(msg)

	case viewInspect:
		return m.updateInspect(msg)

	case viewDryRun:
		return m.updateDryRun(msg)

	case viewDeleteConfirm:
		return m.updateDeleteConfirm(msg)
	}

	return m, nil
}

func (m *BrowserModel) updateList(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			m.quitting = true
			return m, tea.Quit

		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}

		case "down", "j":
			if m.cursor < len(m.workspaces)-1 {
				m.cursor++
			}

		case "enter":
			if ws := m.selectedWorkspace(); ws != nil {
				// Load apps for workspace
				fullWS, err := m.store.GetWorkspaceByID(context.Background(), ws.ID)
				if err == nil {
					m.workspaces[m.cursor] = fullWS
				}
				m.view = viewInspect
				m.message = ""
			}

		case "r":
			if ws := m.selectedWorkspace(); ws != nil {
				fullWS, err := m.store.GetWorkspaceByID(context.Background(), ws.ID)
				if err == nil {
					m.workspaces[m.cursor] = fullWS
					ws = fullWS
				}
				orch := m.createOrchestrator(ws)
				m.monitor = NewMonitorModel(ws, orch, true)
				m.view = viewMonitor
				return m, m.monitor.Init()
			}

		case "d":
			if ws := m.selectedWorkspace(); ws != nil {
				fullWS, err := m.store.GetWorkspaceByID(context.Background(), ws.ID)
				if err == nil {
					m.workspaces[m.cursor] = fullWS
				}
				m.view = viewDryRun
				m.message = ""
			}

		case "x":
			if ws := m.selectedWorkspace(); ws != nil {
				m.view = viewDeleteConfirm
				m.message = ""
			}
		}
	}
	return m, nil
}

func (m *BrowserModel) updateInspect(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "backspace", "enter", "q":
			m.view = viewList
		case "r":
			if ws := m.selectedWorkspace(); ws != nil {
				orch := m.createOrchestrator(ws)
				m.monitor = NewMonitorModel(ws, orch, true)
				m.view = viewMonitor
				return m, m.monitor.Init()
			}
		case "d":
			m.view = viewDryRun
		}
	}
	return m, nil
}

func (m *BrowserModel) updateDryRun(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "backspace", "q":
			m.view = viewList
		case "r":
			if ws := m.selectedWorkspace(); ws != nil {
				orch := m.createOrchestrator(ws)
				m.monitor = NewMonitorModel(ws, orch, true)
				m.view = viewMonitor
				return m, m.monitor.Init()
			}
		}
	}
	return m, nil
}

func (m *BrowserModel) updateDeleteConfirm(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch strings.ToLower(msg.String()) {
		case "y":
			if ws := m.selectedWorkspace(); ws != nil {
				err := m.store.DeleteWorkspace(context.Background(), ws.ID)
				if err != nil {
					m.message = fmt.Sprintf("Error deleting workspace: %v", err)
				} else {
					m.message = fmt.Sprintf("Deleted workspace %q", ws.Name)
					m.reloadWorkspaces()
				}
			}
			m.view = viewList
		case "n", "esc", "q":
			m.view = viewList
			m.message = "Deletion canceled"
		}
	}
	return m, nil
}

func (m *BrowserModel) View() string {
	if m.quitting {
		return ""
	}

	switch m.view {
	case viewMonitor:
		if m.monitor != nil {
			return m.monitor.View()
		}
	case viewInspect:
		return m.renderInspectView()
	case viewDryRun:
		return m.renderDryRunView()
	case viewDeleteConfirm:
		return m.renderDeleteConfirmView()
	}

	return m.renderListView()
}

func (m *BrowserModel) renderListView() string {
	var b strings.Builder

	b.WriteString("\n")
	b.WriteString(titleStyle.Render("  🪐 Cresto — Workspace Browser"))
	b.WriteString("\n")
	b.WriteString(borderStyle.Render("  " + strings.Repeat("━", 70)))
	b.WriteString("\n")

	if len(m.workspaces) == 0 {
		b.WriteString(grayStyle.Render("  No saved workspaces found. Save one with: cresto save <name>\n\n"))
		b.WriteString(grayStyle.Render("  [q] Quit\n"))
		return b.String()
	}

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("250"))
	b.WriteString(fmt.Sprintf("    %-22s %-12s %-18s %s\n",
		headerStyle.Render("WORKSPACE"),
		headerStyle.Render("ID"),
		headerStyle.Render("SAVED"),
		headerStyle.Render("TAGS"),
	))
	b.WriteString("  " + borderStyle.Render(strings.Repeat("─", 70)) + "\n")

	selectedStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("51")).
		Background(lipgloss.Color("236"))

	for i, ws := range m.workspaces {
		tagsStr := "-"
		if len(ws.Tags) > 0 {
			var formatted []string
			for _, t := range ws.Tags {
				if !strings.HasPrefix(t, "#") {
					formatted = append(formatted, "#"+t)
				} else {
					formatted = append(formatted, t)
				}
			}
			tagsStr = strings.Join(formatted, " ")
		}

		timeStr := ws.CreatedAt.Format("Jan 02 15:04")
		idPrefix := ws.ID
		if len(idPrefix) > 8 {
			idPrefix = idPrefix[:8]
		}

		line := fmt.Sprintf("%-22s %-12s %-18s %s", ws.Name, idPrefix, timeStr, tagsStr)

		if i == m.cursor {
			b.WriteString(fmt.Sprintf("  %s %s\n",
				cyanStyle.Render("▸"),
				selectedStyle.Render(fmt.Sprintf(" %-67s", line)),
			))
		} else {
			b.WriteString(fmt.Sprintf("    %-68s\n", line))
		}
	}

	b.WriteString("\n")
	if m.message != "" {
		b.WriteString(fmt.Sprintf("  ℹ %s\n\n", yellowStyle.Render(m.message)))
	}

	b.WriteString(borderStyle.Render("  " + strings.Repeat("─", 70)) + "\n")
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	b.WriteString("  " + helpStyle.Render("↑/↓ / k/j: Navigate · Enter: Inspect · r: Restore · d: Dry Run · x: Delete · q: Quit") + "\n")

	return b.String()
}

func (m *BrowserModel) renderInspectView() string {
	ws := m.selectedWorkspace()
	if ws == nil {
		return "Workspace not found"
	}

	var b strings.Builder
	b.WriteString("\n")
	idPrefix := ws.ID
	if len(idPrefix) > 8 {
		idPrefix = idPrefix[:8]
	}
	b.WriteString(titleStyle.Render(fmt.Sprintf("  Inspect Workspace: %s (%s)", ws.Name, idPrefix)))
	b.WriteString("\n")
	b.WriteString(borderStyle.Render("  " + strings.Repeat("━", 70)))
	b.WriteString("\n")

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("250"))
	b.WriteString(fmt.Sprintf("    %-20s %-16s %-14s %s\n",
		headerStyle.Render("APP"),
		headerStyle.Render("MODE"),
		headerStyle.Render("FIDELITY"),
		headerStyle.Render("DETAILS"),
	))
	b.WriteString("  " + borderStyle.Render(strings.Repeat("─", 70)) + "\n")

	for _, app := range ws.Apps {
		details := ""
		if app.WindowMeta != nil && (app.WindowMeta.WorkspaceIndex > 0 || app.WindowMeta.WorkspaceName != "") {
			details = fmt.Sprintf("ws: %d", app.WindowMeta.WorkspaceIndex)
			if app.WindowMeta.AppClass != "" {
				details += fmt.Sprintf(" (%s)", app.WindowMeta.AppClass)
			}
		}
		if app.Notes != "" {
			if details != "" {
				details += " | " + app.Notes
			} else {
				details = app.Notes
			}
		}

		b.WriteString(fmt.Sprintf("    %-20s %-16s %-14s %s\n",
			app.DisplayName,
			strings.ToUpper(string(app.RestoreMode)),
			app.Fidelity,
			grayStyle.Render(details),
		))
	}

	b.WriteString("\n")
	b.WriteString(borderStyle.Render("  " + strings.Repeat("─", 70)) + "\n")
	b.WriteString(grayStyle.Render("  Esc / Backspace / Enter: Return · r: Restore · d: Dry Run\n"))
	return b.String()
}

func (m *BrowserModel) renderDryRunView() string {
	ws := m.selectedWorkspace()
	if ws == nil {
		return "Workspace not found"
	}

	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(titleStyle.Render(fmt.Sprintf("  Dry-Run Restore Plan: %s (%d apps)", ws.Name, len(ws.Apps))))
	b.WriteString("\n")
	b.WriteString(borderStyle.Render("  " + strings.Repeat("━", 70)))
	b.WriteString("\n")

	for _, app := range ws.Apps {
		wsTarget := ""
		if app.WindowMeta != nil && app.WindowMeta.WorkspaceIndex > 0 {
			wsTarget = fmt.Sprintf(" [target ws: %d]", app.WindowMeta.WorkspaceIndex)
		}

		switch app.RestoreMode {
		case types.RestoreModeCRIU:
			artifact, err := m.store.GetCheckpointArtifact(context.Background(), app.ID)
			if err != nil {
				b.WriteString(fmt.Sprintf("  %s %-20s [CRIU]          ERROR: no checkpoint image\n",
					redStyle.Render("✗"), app.DisplayName))
			} else if artifact.KernelVersion != m.currentKern {
				b.WriteString(fmt.Sprintf("  %s %-20s [CRIU→RELAUNCH]  kernel changed (%s → %s)%s\n",
					yellowStyle.Render("⚠"), app.DisplayName, artifact.KernelVersion, m.currentKern, wsTarget))
			} else {
				b.WriteString(fmt.Sprintf("  %s %-20s [CRIU]          exact restore%s\n",
					greenStyle.Render("✓"), app.DisplayName, wsTarget))
			}

		case types.RestoreModeRelaunch, types.RestoreModeRelaunchNative:
			b.WriteString(fmt.Sprintf("  %s %-20s [RELAUNCH]      best-effort%s\n",
				yellowStyle.Render("↻"), app.DisplayName, wsTarget))

		case types.RestoreModeTmux:
			b.WriteString(fmt.Sprintf("  %s %-20s [TMUX]          near-exact\n",
				greenStyle.Render("✓"), app.DisplayName))

		case types.RestoreModeManual:
			b.WriteString(fmt.Sprintf("  %s %-20s [MANUAL]        skipped: %s\n",
				grayStyle.Render("○"), app.DisplayName, app.CheckpointFailReason))
		}
	}

	b.WriteString("\n")
	b.WriteString(borderStyle.Render("  " + strings.Repeat("─", 70)) + "\n")
	b.WriteString(grayStyle.Render("  Esc / Backspace / q: Return · r: Execute Restore\n"))
	return b.String()
}

func (m *BrowserModel) renderDeleteConfirmView() string {
	ws := m.selectedWorkspace()
	if ws == nil {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(redStyle.Render("  ⚠ Confirm Workspace Deletion"))
	b.WriteString("\n")
	b.WriteString(borderStyle.Render("  " + strings.Repeat("━", 70)))
	b.WriteString("\n\n")

	b.WriteString(fmt.Sprintf("  Are you sure you want to permanently delete workspace %q?\n", ws.Name))
	b.WriteString(grayStyle.Render("  This will delete its database records and any checkpoint images on disk.\n\n"))

	b.WriteString(yellowStyle.Render("  Press 'y' to confirm delete, or 'n' / Esc to cancel.\n\n"))
	return b.String()
}

func RunBrowser(s *store.SQLiteStore) error {
	model, err := NewBrowserModel(s)
	if err != nil {
		return err
	}

	p := tea.NewProgram(model, tea.WithAltScreen())
	_, err = p.Run()
	return err
}
