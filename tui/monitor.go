package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Nexusrex18/cresto/internal/orchestrator"
	"github.com/Nexusrex18/cresto/internal/types"
)

type appRunStatus int

const (
	statusQueued appRunStatus = iota
	statusRunning
	statusDone
)

type monitorAppItem struct {
	id          string
	displayName string
	mode        types.RestoreMode
	fidelity    types.Fidelity
	status      appRunStatus
	outcome     *types.RestoreOutcome
	duration    time.Duration
}

type appStartedMsg struct {
	appID string
}

type appOutcomeMsg struct {
	appID   string
	outcome types.RestoreOutcome
}

type restoreCompleteMsg struct {
	report *types.RestoreReport
	err    error
}

type monitorTickMsg time.Time

type MonitorModel struct {
	ws          *types.Workspace
	apps        []monitorAppItem
	spinner     spinner.Model
	progress    progress.Model
	events      chan tea.Msg
	orch        *orchestrator.Orchestrator
	cancelFunc  context.CancelFunc
	startTime   time.Time
	elapsed     time.Duration
	completed   int
	done        bool
	err         error
	report      *types.RestoreReport
	width       int
	height      int
	returnOnEnd bool
	quitting    bool
}

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("39"))

	borderStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240"))

	greenStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("42"))

	yellowStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("220"))

	redStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196"))

	grayStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("244"))

	cyanStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("51"))
)

func NewMonitorModel(ws *types.Workspace, orch *orchestrator.Orchestrator, returnOnEnd bool) *MonitorModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))

	p := progress.New(
		progress.WithDefaultGradient(),
		progress.WithWidth(40),
	)

	items := make([]monitorAppItem, len(ws.Apps))
	for i, app := range ws.Apps {
		items[i] = monitorAppItem{
			id:          app.ID,
			displayName: app.DisplayName,
			mode:        app.RestoreMode,
			fidelity:    app.Fidelity,
			status:      statusQueued,
		}
	}

	return &MonitorModel{
		ws:          ws,
		apps:        items,
		spinner:     s,
		progress:    p,
		events:      make(chan tea.Msg, 64),
		orch:        orch,
		startTime:   time.Now(),
		returnOnEnd: returnOnEnd,
		width:       80,
	}
}

func (m *MonitorModel) Init() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	m.cancelFunc = cancel

	// Launch restore asynchronously
	go func() {
		opts := orchestrator.RestoreOptions{
			DryRun:      false,
			TimeoutSecs: 30,
			OnStart: func(app types.AppEntry) {
				m.events <- appStartedMsg{appID: app.ID}
			},
			OnOutcome: func(app types.AppEntry, outcome types.RestoreOutcome) {
				m.events <- appOutcomeMsg{appID: app.ID, outcome: outcome}
			},
		}

		rep, err := m.orch.Restore(ctx, m.ws, opts)
		m.events <- restoreCompleteMsg{report: rep, err: err}
	}()

	return tea.Batch(
		m.spinner.Tick,
		m.listenEvents(),
		m.tick(),
	)
}

func (m *MonitorModel) listenEvents() tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-m.events
		if !ok {
			return nil
		}
		return msg
	}
}

func (m *MonitorModel) tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return monitorTickMsg(t)
	})
}

func (m *MonitorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.progress.Width = msg.Width - 30
		if m.progress.Width < 20 {
			m.progress.Width = 20
		}
		if m.progress.Width > 60 {
			m.progress.Width = 60
		}
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			if m.cancelFunc != nil {
				m.cancelFunc()
			}
			m.quitting = true
			return m, tea.Quit
		case "q", "esc", "enter":
			if m.done {
				m.quitting = true
				if m.returnOnEnd {
					return m, nil // parent browser handles return
				}
				return m, tea.Quit
			}
		}

	case monitorTickMsg:
		if !m.done {
			m.elapsed = time.Since(m.startTime)
			return m, tea.Batch(m.tick(), m.spinner.Tick)
		}
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case appStartedMsg:
		for i := range m.apps {
			if m.apps[i].id == msg.appID {
				m.apps[i].status = statusRunning
				break
			}
		}
		return m, m.listenEvents()

	case appOutcomeMsg:
		m.completed++
		for i := range m.apps {
			if m.apps[i].id == msg.appID {
				m.apps[i].status = statusDone
				m.apps[i].outcome = &msg.outcome
				m.apps[i].duration = msg.outcome.Duration
				break
			}
		}
		return m, m.listenEvents()

	case restoreCompleteMsg:
		m.done = true
		m.report = msg.report
		m.err = msg.err
		m.elapsed = time.Since(m.startTime)
		return m, nil
	}

	return m, nil
}

func (m *MonitorModel) View() string {
	var b strings.Builder

	b.WriteString("\n")
	b.WriteString(titleStyle.Render(fmt.Sprintf("  Restoring workspace %q (%d apps)", m.ws.Name, len(m.apps))))
	b.WriteString("\n")
	b.WriteString(borderStyle.Render("  " + strings.Repeat("━", 64)))
	b.WriteString("\n")

	for _, item := range m.apps {
		line := m.renderAppLine(item)
		b.WriteString(line)
		b.WriteString("\n")
	}

	b.WriteString("\n")

	// Progress bar and stats
	pct := 0.0
	if len(m.apps) > 0 {
		pct = float64(m.completed) / float64(len(m.apps))
	}

	bar := m.progress.ViewAs(pct)
	stats := fmt.Sprintf("%d/%d apps   %.1fs elapsed", m.completed, len(m.apps), m.elapsed.Seconds())
	b.WriteString(fmt.Sprintf("  %s   %s\n", bar, grayStyle.Render(stats)))

	if m.done {
		b.WriteString("\n")
		if m.err != nil {
			b.WriteString(redStyle.Render(fmt.Sprintf("  ✗ Restore failed: %v\n", m.err)))
		} else if m.report != nil {
			sum := m.report.Summary
			summaryStr := fmt.Sprintf("  ✓ Restore finished in %.1fs (%d exact · %d tmux · %d relaunched · %d failed · %d manual)",
				m.elapsed.Seconds(), sum.Exact, sum.Tmux, sum.Relaunched, sum.Failed, sum.Manual)
			b.WriteString(greenStyle.Render(summaryStr))
			b.WriteString("\n")
		}
		b.WriteString(grayStyle.Render("  Press Enter, Esc, or 'q' to return\n"))
	} else {
		b.WriteString(grayStyle.Render("  Press Ctrl+C to abort\n"))
	}

	return b.String()
}

func (m *MonitorModel) renderAppLine(item monitorAppItem) string {
	modeStr := strings.ToUpper(string(item.mode))
	fidelityStr := string(item.fidelity)

	switch item.status {
	case statusQueued:
		return fmt.Sprintf("  %s %-20s %-12s %-12s %s",
			grayStyle.Render("○"),
			item.displayName,
			grayStyle.Render(modeStr),
			grayStyle.Render(fidelityStr),
			grayStyle.Render("queued"),
		)

	case statusRunning:
		action := "launching..."
		if item.mode == types.RestoreModeCRIU {
			action = "restoring..."
		}
		return fmt.Sprintf("  %s %-20s %-12s %-12s %s",
			m.spinner.View(),
			item.displayName,
			cyanStyle.Render(modeStr),
			yellowStyle.Render(fidelityStr),
			yellowStyle.Render(action),
		)

	case statusDone:
		icon := greenStyle.Render("✓")
		detail := ""
		if item.outcome != nil {
			switch item.outcome.Kind {
			case types.OutcomeRestoredExact:
				icon = greenStyle.Render("✓")
				detail = "exact"
			case types.OutcomeRelaunched:
				icon = yellowStyle.Render("↻")
				detail = "best-effort"
				if item.outcome.PID > 0 {
					detail += fmt.Sprintf("  pid=%d", item.outcome.PID)
				}
			case types.OutcomeTmuxReattached, types.OutcomeTmuxReconstructed:
				icon = greenStyle.Render("✓")
				detail = fmt.Sprintf("session=%s", item.outcome.Session)
			case types.OutcomeManualRequired:
				icon = grayStyle.Render("○")
				detail = "manual required"
			case types.OutcomeFailed:
				icon = redStyle.Render("✗")
				detail = fmt.Sprintf("failed: %s", item.outcome.Error)
			case types.OutcomeSkipped:
				icon = grayStyle.Render("○")
				detail = "skipped"
			}

			// Add placement indicator
			switch item.outcome.PlacementResult {
			case types.PlacementPlaced:
				detail += " " + greenStyle.Render("[ws ✓]")
			case types.PlacementAttempted:
				detail += " " + yellowStyle.Render("[ws (attempted)]")
			case types.PlacementUnsupported:
				detail += " " + grayStyle.Render("[ws unsupported]")
			}
		}

		durStr := ""
		if item.duration > 0 {
			durStr = fmt.Sprintf("%.1fs", item.duration.Seconds())
		}

		return fmt.Sprintf("  %s %-20s %-12s %-12s %-24s %s",
			icon,
			item.displayName,
			modeStr,
			fidelityStr,
			detail,
			grayStyle.Render(durStr),
		)
	}

	return ""
}
