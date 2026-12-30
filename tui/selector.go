package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/Nexusrex18/cresto/internal/types"
)

// SelectItem wraps an AppEntry with a selection toggle state.
type SelectItem struct {
	Entry    types.AppEntry
	Selected bool
}

// SelectorModel is the Bubbletea model for interactive application selection.
type SelectorModel struct {
	items    []SelectItem
	cursor   int
	quitting bool
	canceled bool
	width    int
}

// NewAppSelector creates a selector model with all given entries pre-selected.
func NewAppSelector(entries []types.AppEntry) *SelectorModel {
	items := make([]SelectItem, len(entries))
	for i, e := range entries {
		items[i] = SelectItem{Entry: e, Selected: true}
	}
	return &SelectorModel{items: items, width: 80}
}

func (m *SelectorModel) Init() tea.Cmd {
	return nil
}

func (m *SelectorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			m.canceled = true
			m.quitting = true
			return m, tea.Quit
		case "enter":
			m.quitting = true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.items)-1 {
				m.cursor++
			}
		case " ":
			if len(m.items) > 0 {
				m.items[m.cursor].Selected = !m.items[m.cursor].Selected
			}
		case "a":
			for i := range m.items {
				m.items[i].Selected = true
			}
		case "n":
			for i := range m.items {
				m.items[i].Selected = false
			}
		}
	}
	return m, nil
}

func (m *SelectorModel) View() string {
	if m.quitting {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(titleStyle.Render("  📦 Select Applications to Save"))
	b.WriteString("\n")
	b.WriteString(borderStyle.Render("  " + strings.Repeat("━", 70)))
	b.WriteString("\n\n")

	if len(m.items) == 0 {
		b.WriteString(grayStyle.Render("  No eligible applications found.\n\n"))
		b.WriteString(grayStyle.Render("  Esc / q: Cancel\n"))
		return b.String()
	}

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("250"))
	b.WriteString(fmt.Sprintf("       %-24s %-14s %-14s %s\n",
		headerStyle.Render("APP"),
		headerStyle.Render("MODE"),
		headerStyle.Render("FIDELITY"),
		headerStyle.Render("PROCS"),
	))
	b.WriteString("  " + borderStyle.Render(strings.Repeat("─", 70)) + "\n")

	for i, item := range m.items {
		cursor := "  "
		if i == m.cursor {
			cursor = cyanStyle.Render("▸ ")
		}

		check := grayStyle.Render("[ ]")
		if item.Selected {
			check = greenStyle.Render("[✓]")
		}

		modeStr := strings.ToUpper(string(item.Entry.RestoreMode))
		modeStyled := grayStyle.Render(modeStr)
		switch item.Entry.RestoreMode {
		case types.RestoreModeCRIU:
			modeStyled = greenStyle.Render(modeStr)
		case types.RestoreModeRelaunch, types.RestoreModeRelaunchNative:
			modeStyled = yellowStyle.Render(modeStr)
		case types.RestoreModeTmux:
			modeStyled = cyanStyle.Render(modeStr)
		}

		procs := fmt.Sprintf("%d", len(item.Entry.ProcessTree))
		name := item.Entry.DisplayName
		if len(name) > 24 {
			name = name[:21] + "..."
		}

		b.WriteString(fmt.Sprintf("  %s%s %-24s %-14s %-14s %s\n",
			cursor, check, name,
			modeStyled,
			item.Entry.Fidelity,
			grayStyle.Render(procs),
		))
	}

	selected := 0
	for _, item := range m.items {
		if item.Selected {
			selected++
		}
	}

	b.WriteString("\n")
	b.WriteString(borderStyle.Render("  " + strings.Repeat("─", 70)) + "\n")
	b.WriteString(fmt.Sprintf("  %s selected of %d\n",
		cyanStyle.Render(fmt.Sprintf("%d", selected)),
		len(m.items),
	))
	b.WriteString(grayStyle.Render("  Space: toggle · a: all · n: none · Enter: confirm · Esc/q: cancel\n"))

	return b.String()
}

// Selected returns the entries the user selected. Only valid after Run completes.
func (m *SelectorModel) Selected() []types.AppEntry {
	var result []types.AppEntry
	for _, item := range m.items {
		if item.Selected {
			result = append(result, item.Entry)
		}
	}
	return result
}

// Canceled returns true if the user aborted the selection.
func (m *SelectorModel) Canceled() bool {
	return m.canceled
}

// RunAppSelector launches the interactive selector and returns the chosen entries.
// Returns (nil, nil) if the user cancelled.
func RunAppSelector(entries []types.AppEntry) ([]types.AppEntry, error) {
	m := NewAppSelector(entries)
	p := tea.NewProgram(m)
	finalModel, err := p.Run()
	if err != nil {
		return nil, fmt.Errorf("selector UI error: %w", err)
	}
	result := finalModel.(*SelectorModel)
	if result.Canceled() {
		return nil, nil
	}
	return result.Selected(), nil
}
