package types

import "time"

// RestoreMode is the strategy used to restore an application.
// It is always explicit — never inferred at restore time.
type RestoreMode string

const (
	RestoreModeCRIU           RestoreMode = "criu"
	RestoreModeRelaunch       RestoreMode = "relaunch"
	RestoreModeRelaunchNative RestoreMode = "relaunch_native"
	RestoreModeTmux           RestoreMode = "tmux"
	RestoreModeManual         RestoreMode = "manual"
)

// Fidelity describes how closely the restored state matches the saved state.
// Displayed to the user on every restore report line.
type Fidelity string

const (
	FidelityExact      Fidelity = "exact"       // CRIU — identical memory state
	FidelityNearExact  Fidelity = "near_exact"  // tmux reattach/reconstruct
	FidelityBestEffort Fidelity = "best_effort" // relaunch with native recovery
	FidelityManual     Fidelity = "manual"      // user must intervene
)

// RestoreOutcomeKind is the actual result of a restore attempt.
type RestoreOutcomeKind string

const (
	OutcomeRestoredExact     RestoreOutcomeKind = "restored_exact"
	OutcomeRelaunched        RestoreOutcomeKind = "relaunched"
	OutcomeTmuxReattached    RestoreOutcomeKind = "tmux_reattached"
	OutcomeTmuxReconstructed RestoreOutcomeKind = "tmux_reconstructed"
	OutcomeSkipped           RestoreOutcomeKind = "skipped"
	OutcomeFailed            RestoreOutcomeKind = "failed"
	OutcomeManualRequired    RestoreOutcomeKind = "manual_required"
)

// PlacementResult describes the outcome of window placement on restore.
type PlacementResult string

const (
	PlacementPlaced      PlacementResult = "placed"       // confirmed via IPC
	PlacementAttempted   PlacementResult = "attempted"    // sent, unconfirmable
	PlacementUnsupported PlacementResult = "unsupported"  // compositor cannot do this
	PlacementSkipped     PlacementResult = "skipped"      // no window meta available
)

// Workspace is the top-level saved state record.
type Workspace struct {
	ID          string     `json:"id"` // UUID v4
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Tags        []string   `json:"tags"`
	Apps        []AppEntry `json:"apps"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	SchemaVer   int        `json:"schema_ver"`
}

// AppEntry is one logical application unit within a workspace.
type AppEntry struct {
	ID                   string            `json:"id"` // UUID v4
	WorkspaceID          string            `json:"workspace_id"`
	DisplayName          string            `json:"display_name"`
	ExePath              string            `json:"exe_path"`
	Argv                 []string          `json:"argv"`
	Cwd                  string            `json:"cwd"`
	EnvHints             map[string]string `json:"env_hints"` // selected env vars
	PID                  int               `json:"pid"`
	ProcessTree          []int             `json:"process_tree"` // all PIDs in tree
	DesktopFileID        string            `json:"desktop_file_id"`
	RestoreMode          RestoreMode       `json:"restore_mode"`
	Fidelity             Fidelity          `json:"fidelity"`
	Confidence           float64           `json:"confidence"` // 0.0–1.0
	StartupOrder         int               `json:"startup_order"`
	DependsOn            []string          `json:"depends_on"` // app entry IDs
	CheckpointPath       string            `json:"checkpoint_path"`
	CheckpointOK         *bool             `json:"checkpoint_ok"` // nil = not attempted
	CheckpointFailReason string            `json:"checkpoint_fail_reason"`
	RelaunchPlugin       string            `json:"relaunch_plugin"`
	RelaunchArgs         []string          `json:"relaunch_args"`
	Notes                string            `json:"notes"` // free-text user notes
	WindowMeta           *WindowMeta       `json:"window_meta"`
	HealthCheckCmd       string            `json:"health_check_cmd"`
	CreatedAt            time.Time         `json:"created_at"`
	UpdatedAt            time.Time         `json:"updated_at"`
}

// WindowMeta holds best-effort window placement hints.
type WindowMeta struct {
	WorkspaceIndex int    `json:"workspace_index"`
	WorkspaceName  string `json:"workspace_name,omitempty"`
	Monitor        string `json:"monitor"`
	TitleHint      string `json:"title_hint"`
	AppClass       string `json:"app_class"`
	Address        string `json:"address,omitempty"`
}

// RawProcess is the output of the process scanner before classification.
type RawProcess struct {
	PID     int
	PPID    int
	Exe     string
	Cmdline []string
	Cwd     string
	Environ map[string]string
	Comm    string
	Threads int
	FDCount int
	FDs     []FDEntry
}

// FDEntry is one open file descriptor for a process.
type FDEntry struct {
	FD       int
	Target   string            // resolved symlink target
	FDInfo   map[string]string // contents of /proc/{pid}/fdinfo/{fd}
	IsDevice bool
	DevPath  string
}

// RestoreOutcome is the result of restoring one AppEntry.
type RestoreOutcome struct {
	AppID           string             `json:"app_id"`
	Kind            RestoreOutcomeKind `json:"kind"`
	PID             int                `json:"pid,omitempty"`
	PluginUsed      string             `json:"plugin_used,omitempty"`
	Session         string             `json:"session,omitempty"`
	Error           string             `json:"error,omitempty"`
	Note            string             `json:"note,omitempty"`
	Duration        time.Duration      `json:"duration"`
	PlacementResult PlacementResult    `json:"placement_result,omitempty"`
}

// RestoreReport is the full output of a restore operation.
type RestoreReport struct {
	WorkspaceID string           `json:"workspace_id"`
	StartedAt   time.Time        `json:"started_at"`
	CompletedAt time.Time        `json:"completed_at"`
	DryRun      bool             `json:"dry_run"`
	Outcomes    []RestoreOutcome `json:"outcomes"`
	Summary     RestoreSummary   `json:"summary"`
}

// RestoreSummary is the aggregate counts from a restore.
type RestoreSummary struct {
	Total      int `json:"total"`
	Exact      int `json:"exact"`
	Relaunched int `json:"relaunched"`
	Tmux       int `json:"tmux"`
	Skipped    int `json:"skipped"`
	Failed     int `json:"failed"`
	Manual     int `json:"manual"`
}

type TmuxSessionData struct {
    ID          string       `json:"id"`
    AppEntryID  string       `json:"app_entry_id"`
    SessionName string       `json:"session_name"`
    Windows     []TmuxWindow `json:"windows"`
    CapturedAt  time.Time    `json:"captured_at"`
}

type TmuxWindow struct {
    Name   string      `json:"name"`
    Layout string      `json:"layout"` // tmux layout string
    Panes  []TmuxPane  `json:"panes"`
}

type TmuxPane struct {
    Index          int    `json:"index"`
    Cwd            string `json:"cwd"`
    CurrentCommand string `json:"current_command"`
    AutoRerun      bool   `json:"auto_rerun"` // user-tagged: safe to replay on restore
}

// CheckpointArtifact stores metadata about a CRIU checkpoint on disk.
type CheckpointArtifact struct {
	ID            string    `json:"id"`
	AppEntryID    string    `json:"app_entry_id"`
	ImagesDir     string    `json:"images_dir"`
	KernelVersion string    `json:"kernel_version"`
	GlibcVersion  string    `json:"glibc_version"`
	CreatedAt     time.Time `json:"created_at"`
	SizeBytes     int64     `json:"size_bytes"`
	Valid         bool      `json:"valid"`
}
