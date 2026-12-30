package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Nexusrex18/cresto/internal/checkpoint"
	"github.com/Nexusrex18/cresto/internal/desktop"
	"github.com/Nexusrex18/cresto/internal/relaunch"
	"github.com/Nexusrex18/cresto/internal/tmux"
	"github.com/Nexusrex18/cresto/internal/types"
)

type CheckpointManager interface {
	RestoreApp(ctx context.Context, app types.AppEntry, wsID string) error
}

type TmuxAdapter interface {
	RestoreSession(ctx context.Context, data *types.TmuxSessionData) (*tmux.TmuxRestoreOutcome, error)
}

type HistoryStore interface {
	GetTmuxSessionByAppID(ctx context.Context, appID string) (*types.TmuxSessionData, error)
	SaveRestoreHistory(ctx context.Context, report *types.RestoreReport) error
}

type Orchestrator struct {
	checkpoint CheckpointManager
	registry   *relaunch.Registry
	tmux       TmuxAdapter
	store      HistoryStore
	desktop    desktop.DesktopAdapter
}

func NewOrchestrator(
	cp CheckpointManager,
	registry *relaunch.Registry,
	tmuxAdapter TmuxAdapter,
	store HistoryStore,
) *Orchestrator {
	return &Orchestrator{
		checkpoint: cp,
		registry:   registry,
		tmux:       tmuxAdapter,
		store:      store,
		desktop:    desktop.DetectAdapter(),
	}
}

func (o *Orchestrator) WithDesktop(d desktop.DesktopAdapter) *Orchestrator {
	o.desktop = d
	return o
}

type RestoreOptions struct {
	DryRun      bool
	TimeoutSecs int
	TargetApp   string   // legacy single-app filter
	TargetApps  []string // multi-app include filter
	ExcludeApps []string // exclude filter
	OnStart     func(app types.AppEntry)
	OnOutcome   func(app types.AppEntry, outcome types.RestoreOutcome)
}

func (o *Orchestrator) Restore(ctx context.Context, ws *types.Workspace, opts RestoreOptions) (*types.RestoreReport, error) {
	// Filter apps if targetApp / TargetApps / ExcludeApps is provided
	var targetApps []types.AppEntry
	for _, app := range ws.Apps {
		name := strings.ToLower(app.DisplayName)
		base := strings.ToLower(filepath.Base(app.ExePath))

		if opts.TargetApp != "" && !strings.Contains(name, strings.ToLower(opts.TargetApp)) && !strings.Contains(base, strings.ToLower(opts.TargetApp)) {
			continue
		}

		if len(opts.TargetApps) > 0 {
			matched := false
			for _, p := range opts.TargetApps {
				p = strings.ToLower(strings.TrimSpace(p))
				if p != "" && (strings.Contains(name, p) || strings.Contains(base, p)) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}

		if len(opts.ExcludeApps) > 0 {
			excluded := false
			for _, p := range opts.ExcludeApps {
				p = strings.ToLower(strings.TrimSpace(p))
				if p != "" && (strings.Contains(name, p) || strings.Contains(base, p)) {
					excluded = true
					break
				}
			}
			if excluded {
				continue
			}
		}

		targetApps = append(targetApps, app)
	}

	stages, err := TopologicalSort(targetApps)
	if err != nil {
		return nil, fmt.Errorf("dependency sort: %w", err)
	}

	report := &types.RestoreReport{
		WorkspaceID: ws.ID,
		StartedAt:   time.Now().UTC(),
		DryRun:      opts.DryRun,
	}

	timeout := 30 * time.Second
	if opts.TimeoutSecs > 0 {
		timeout = time.Duration(opts.TimeoutSecs) * time.Second
	}

	for _, stage := range stages {
		outcomes := make([]types.RestoreOutcome, len(stage))
		var wg sync.WaitGroup

		for i, app := range stage {
			i, app := i, app
			wg.Add(1)
			go func() {
				defer wg.Done()
				appCtx, cancel := context.WithTimeout(ctx, timeout)
				defer cancel()

				if opts.OnStart != nil {
					opts.OnStart(app)
				}
				start := time.Now()
				outcomes[i] = o.restoreOne(appCtx, &app, opts)
				outcomes[i].Duration = time.Since(start)
				if opts.OnOutcome != nil {
					opts.OnOutcome(app, outcomes[i])
				}
			}()
		}

		wg.Wait()
		report.Outcomes = append(report.Outcomes, outcomes...)
	}

	report.CompletedAt = time.Now().UTC()
	report.Summary = buildSummary(report.Outcomes)

	if !opts.DryRun && o.store != nil {
		if err := o.store.SaveRestoreHistory(ctx, report); err != nil {
			slog.Warn("failed to persist restore history", "err", err)
		}
	}

	return report, nil
}

func (o *Orchestrator) restoreOne(ctx context.Context, app *types.AppEntry, opts RestoreOptions) types.RestoreOutcome {
	switch app.RestoreMode {

	case types.RestoreModeCRIU:
		if o.checkpoint == nil {
			return types.RestoreOutcome{
				AppID: app.ID,
				Kind:  types.OutcomeFailed,
				Error: "checkpoint manager not available",
			}
		}

		err := o.checkpoint.RestoreApp(ctx, *app, app.WorkspaceID)
		if err == nil {
			outcome := types.RestoreOutcome{
				AppID: app.ID,
				Kind:  types.OutcomeRestoredExact,
			}
			if app.WindowMeta != nil {
				if o.desktop != nil && o.desktop.IsAvailable() {
					res, err := o.desktop.PlaceWindow(ctx, app.WindowMeta, app.PID)
					if err != nil {
						slog.Warn("window placement failed for CRIU restore", "app", app.DisplayName, "err", err)
					}
					outcome.PlacementResult = res
				} else {
					outcome.PlacementResult = types.PlacementUnsupported
				}
			}
			return outcome
		}

		// ErrKernelChanged fallthrough — do not fail, downgrade to relaunch
		if errors.Is(err, checkpoint.ErrKernelChanged) {
			slog.Warn("kernel changed — downgrading CRIU app to relaunch",
				"app", app.DisplayName)
			plugin := o.registry.Find(app.ExePath, app.Argv)
			cmd, buildErr := plugin.BuildCommand(app)
			if buildErr != nil {
				return types.RestoreOutcome{
					AppID: app.ID,
					Kind:  types.OutcomeFailed,
					Error: fmt.Sprintf("kernel changed + relaunch build failed: %v", buildErr),
				}
			}
			if startErr := cmd.Start(); startErr != nil {
				return types.RestoreOutcome{
					AppID: app.ID,
					Kind:  types.OutcomeFailed,
					Error: fmt.Sprintf("kernel changed + relaunch start failed: %v", startErr),
				}
			}
			outcome := types.RestoreOutcome{
				AppID:      app.ID,
				Kind:       types.OutcomeRelaunched,
				PID:        cmd.Process.Pid,
				PluginUsed: plugin.PluginID(),
				Note:       "kernel changed since checkpoint — downgraded from CRIU to relaunch",
			}
			if app.WindowMeta != nil {
				if o.desktop != nil && o.desktop.IsAvailable() {
					res, err := o.desktop.PlaceWindow(ctx, app.WindowMeta, cmd.Process.Pid)
					if err != nil {
						slog.Warn("window placement failed", "app", app.DisplayName, "err", err)
					}
					outcome.PlacementResult = res
				} else {
					outcome.PlacementResult = types.PlacementUnsupported
				}
			}
			return outcome
		}

		// Any other CRIU error — record as failed, continue restore
		return types.RestoreOutcome{
			AppID: app.ID,
			Kind:  types.OutcomeFailed,
			Error: err.Error(),
		}

	case types.RestoreModeRelaunch, types.RestoreModeRelaunchNative:
		plugin := o.registry.Find(app.ExePath, app.Argv)
		cmd, err := plugin.BuildCommand(app)
		if err != nil {
			return types.RestoreOutcome{
				AppID: app.ID,
				Kind:  types.OutcomeFailed,
				Error: err.Error(),
			}
		}
		if err := cmd.Start(); err != nil {
			return types.RestoreOutcome{
				AppID: app.ID,
				Kind:  types.OutcomeFailed,
				Error: err.Error(),
			}
		}
		outcome := types.RestoreOutcome{
			AppID:      app.ID,
			Kind:       types.OutcomeRelaunched,
			PID:        cmd.Process.Pid,
			PluginUsed: plugin.PluginID(),
			Note:       plugin.RecoveryExpectation(),
		}
		if app.WindowMeta != nil {
			if o.desktop != nil && o.desktop.IsAvailable() {
				res, err := o.desktop.PlaceWindow(ctx, app.WindowMeta, cmd.Process.Pid)
				if err != nil {
					slog.Warn("window placement failed", "app", app.DisplayName, "err", err)
				}
				outcome.PlacementResult = res
			} else {
				outcome.PlacementResult = types.PlacementUnsupported
			}
		}
		return outcome

	case types.RestoreModeTmux:
		if o.store == nil || o.tmux == nil {
			return types.RestoreOutcome{
				AppID: app.ID,
				Kind:  types.OutcomeFailed,
				Error: "tmux adapter or store not available",
			}
		}
		sessionData, err := o.store.GetTmuxSessionByAppID(ctx, app.ID)
		if err != nil {
			return types.RestoreOutcome{
				AppID: app.ID,
				Kind:  types.OutcomeFailed,
				Error: fmt.Sprintf("load tmux geometry: %v", err),
			}
		}
		outcome, err := o.tmux.RestoreSession(ctx, sessionData)
		if err != nil {
			return types.RestoreOutcome{
				AppID: app.ID,
				Kind:  types.OutcomeFailed,
				Error: err.Error(),
			}
		}
		kind := types.OutcomeTmuxReconstructed
		note := ""
		if outcome.Kind == "reattached" {
			kind = types.OutcomeTmuxReattached
			note = "session already alive — reattached"
		}
		return types.RestoreOutcome{
			AppID:   app.ID,
			Kind:    kind,
			Session: sessionData.SessionName,
			Note:    note,
		}

	case types.RestoreModeManual:
		reason := app.CheckpointFailReason
		if reason == "" {
			reason = "manual intervention required"
		}
		return types.RestoreOutcome{
			AppID: app.ID,
			Kind:  types.OutcomeManualRequired,
			Note:  reason,
		}
	}

	return types.RestoreOutcome{
		AppID: app.ID,
		Kind:  types.OutcomeFailed,
		Error: fmt.Sprintf("unknown restore mode: %s", app.RestoreMode),
	}
}

func buildSummary(outcomes []types.RestoreOutcome) types.RestoreSummary {
	var s types.RestoreSummary
	s.Total = len(outcomes)
	for _, o := range outcomes {
		switch o.Kind {
		case types.OutcomeRestoredExact:
			s.Exact++
		case types.OutcomeRelaunched:
			s.Relaunched++
		case types.OutcomeTmuxReattached, types.OutcomeTmuxReconstructed:
			s.Tmux++
		case types.OutcomeManualRequired:
			s.Manual++
		case types.OutcomeSkipped:
			s.Skipped++
		case types.OutcomeFailed:
			s.Failed++
		}
	}
	return s
}
