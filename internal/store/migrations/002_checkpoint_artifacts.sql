-- migrations/002_checkpoint_artifacts.sql

ALTER TABLE checkpoint_artifacts ADD COLUMN kernel_version TEXT NOT NULL DEFAULT '';
ALTER TABLE checkpoint_artifacts ADD COLUMN glibc_version TEXT NOT NULL DEFAULT '';

ALTER TABLE restore_history ADD COLUMN total INTEGER NOT NULL DEFAULT 0;
ALTER TABLE restore_history ADD COLUMN exact INTEGER NOT NULL DEFAULT 0;
ALTER TABLE restore_history ADD COLUMN relaunched INTEGER NOT NULL DEFAULT 0;
ALTER TABLE restore_history ADD COLUMN tmux INTEGER NOT NULL DEFAULT 0;
ALTER TABLE restore_history ADD COLUMN failed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE restore_history ADD COLUMN manual INTEGER NOT NULL DEFAULT 0;

INSERT INTO schema_version VALUES (2, unixepoch());
