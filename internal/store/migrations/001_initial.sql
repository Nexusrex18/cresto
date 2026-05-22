-- migrations/001_initial.sql

PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS schema_version (
    version    INTEGER NOT NULL,
    applied_at INTEGER NOT NULL
);
INSERT INTO schema_version VALUES (1, unixepoch());

-- workspaces
CREATE TABLE workspaces (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    tags        TEXT NOT NULL DEFAULT '[]',   -- JSON []string
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    schema_ver  INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX idx_workspaces_name ON workspaces(name);

-- app_entries
CREATE TABLE app_entries (
    id                     TEXT PRIMARY KEY,
    workspace_id           TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    display_name           TEXT NOT NULL,
    exe_path               TEXT NOT NULL,
    argv                   TEXT NOT NULL DEFAULT '[]',   -- JSON []string
    cwd                    TEXT NOT NULL DEFAULT '',
    env_hints              TEXT NOT NULL DEFAULT '{}',   -- JSON map[string]string
    pid                    INTEGER,
    process_tree           TEXT NOT NULL DEFAULT '[]',   -- JSON []int
    desktop_file_id        TEXT NOT NULL DEFAULT '',
    restore_mode           TEXT NOT NULL
                               CHECK(restore_mode IN
                                   ('criu','relaunch','relaunch_native','tmux','manual')),
    fidelity               TEXT NOT NULL
                               CHECK(fidelity IN
                                   ('exact','near_exact','best_effort','manual')),
    confidence             REAL NOT NULL DEFAULT 0.0,
    startup_order          INTEGER NOT NULL DEFAULT 0,
    depends_on             TEXT NOT NULL DEFAULT '[]',   -- JSON []string (UUIDs)
    checkpoint_path        TEXT NOT NULL DEFAULT '',
    checkpoint_ok          INTEGER,                      -- NULL / 0 / 1
    checkpoint_fail_reason TEXT NOT NULL DEFAULT '',
    relaunch_plugin        TEXT NOT NULL DEFAULT '',
    relaunch_args          TEXT NOT NULL DEFAULT '[]',   -- JSON []string
    notes                  TEXT NOT NULL DEFAULT '',
    window_meta            TEXT,                         -- JSON WindowMeta or NULL
    health_check_cmd       TEXT NOT NULL DEFAULT '',
    created_at             INTEGER NOT NULL,
    updated_at             INTEGER NOT NULL
);
CREATE INDEX idx_app_entries_workspace ON app_entries(workspace_id);
CREATE INDEX idx_app_entries_mode      ON app_entries(restore_mode);

-- tmux_sessions
CREATE TABLE tmux_sessions (
    id           TEXT PRIMARY KEY,
    app_entry_id TEXT NOT NULL REFERENCES app_entries(id) ON DELETE CASCADE,
    session_name TEXT NOT NULL,
    windows      TEXT NOT NULL,   -- JSON TmuxSessionData
    captured_at  INTEGER NOT NULL
);

-- restore_history
CREATE TABLE restore_history (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    restored_at  INTEGER NOT NULL,
    dry_run      INTEGER NOT NULL DEFAULT 0,
    duration_ms  INTEGER,
    report       TEXT NOT NULL    -- JSON RestoreReport
);
CREATE INDEX idx_history_workspace ON restore_history(workspace_id);
CREATE INDEX idx_history_ts        ON restore_history(restored_at DESC);

-- checkpoint_artifacts
CREATE TABLE checkpoint_artifacts (
    id           TEXT PRIMARY KEY,
    app_entry_id TEXT NOT NULL REFERENCES app_entries(id) ON DELETE CASCADE,
    images_dir   TEXT NOT NULL,
    created_at   INTEGER NOT NULL,
    size_bytes   INTEGER,
    valid        INTEGER NOT NULL DEFAULT 1
);

-- logs
CREATE TABLE logs (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    ts        INTEGER NOT NULL,
    level     TEXT NOT NULL CHECK(level IN ('debug','info','warn','error')),
    component TEXT NOT NULL,
    message   TEXT NOT NULL,
    context   TEXT              -- JSON or NULL
);
CREATE INDEX idx_logs_ts        ON logs(ts DESC);
CREATE INDEX idx_logs_component ON logs(component);
CREATE INDEX idx_logs_level     ON logs(level);
