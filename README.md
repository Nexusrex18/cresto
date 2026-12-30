# Cresto

A Workspace Hibernation Manager (WHM) for Linux desktop environments using CRIU, native relaunch plugins, and tmux session persistence.

## Prerequisites
- Linux (x86_64 or aarch64)
- Go 1.20+
- (Optional) CRIU & system D-Bus daemon (`cresto-helper`) for memory-exact process hibernation

## Build

```bash
# Build both cresto (CLI) and cresto-helper (privileged CRIU daemon)
go build ./cmd/...
```

## Commands & Usage

### 1. Saving Workspaces (`cresto save`)
Saves running applications, window placement, tmux sessions, and CRIU checkpoints.

```bash
# Save entire workspace (default)
cresto save dev-work

# Save with tags
cresto save dev-work --tag project-alpha --tag backend

# Interactively select which applications to save (TUI checklist)
cresto save dev-work -i

# Selectively save specific applications only (repeatable)
cresto save dev-work --app brave --app nvim --app tmux

# Exclude specific applications from being saved (repeatable)
cresto save dev-work --exclude discord --exclude spotify

# Combine interactive selection with pre-filtering
cresto save dev-work -i --exclude discord
```

### 2. Restoring Workspaces (`cresto restore`)
Restores saved applications, reconstructing tmux sessions and placing windows on their original workspaces.

```bash
# Restore an entire saved workspace
cresto restore dev-work

# Dry-run restore (preview plan without executing)
cresto restore dev-work --dry-run

# Selectively restore specific applications only (repeatable)
cresto restore dev-work --app brave --app nvim

# Restore all applications except excluded ones (repeatable)
cresto restore dev-work --exclude slack
```

### 3. Comparing Workspace State (`cresto diff`)
Compares what is currently running on the machine against a saved workspace snapshot.

```bash
cresto diff dev-work
```

### 4. Interactive Workspace Browser (`cresto browse`)
Terminal UI (Bubbletea) to browse, inspect, dry-run, restore, or delete saved workspaces.

```bash
cresto browse
```

### 5. Workspace Management
- `cresto list` — List all saved workspaces and their tags.
- `cresto inspect <name>` — Detailed view of applications, process trees, and CRIU images in a workspace.
- `cresto status` — Display active system status, running daemons, and system health.
- `cresto clean` — Remove orphaned checkpoint images and prune old workspaces.
- `cresto logs` — View recent restore reports and execution logs.
- `cresto edit <name>` — Edit workspace metadata, tags, and descriptions.

---

## Architecture Highlights
- **SQLite Storage**: State is persisted at `~/.local/share/cresto/whm.db` (WAL mode).
- **Classification Engine**: Automatically routes apps to CRIU, native relaunch (VS Code, Brave, Electron), tmux, or manual modes based on kernel heuristics (e.g. GPU device descriptors).
- **Privileged Helper**: CRIU dumps and restores run via `cresto-helper` over system D-Bus (`com.cresto.CriuHelper1`).
