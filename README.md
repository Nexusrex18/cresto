# cresto

A small CLI toolset for working with CRIU-based checkpoints and project workspaces.

Prerequisites
- Go 1.20+
- (Optional) CRIU if using checkpoint/restore features

Build

```bash
# build both CLIs
go build ./cmd/...
```

Run

```bash
# run the main CLI
./cresto [command]
# run the helper CLI
./cresto-helper
```

Notes
- Local configuration `com.cresto.CriuHelper1.conf` is intentionally ignored.
- See the `cmd/` and `cli/` folders for available commands and source.
