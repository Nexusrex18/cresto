package store

import (
	"context"
	"encoding/json"
	"log/slog"
)

type SQLiteLogHandler struct {
	store *SQLiteStore
	level slog.Level
}

func NewSQLiteLogHandler(store *SQLiteStore, level slog.Level) *SQLiteLogHandler {
	return &SQLiteLogHandler{
		store: store,
		level: level,
	}
}

func (h *SQLiteLogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.level
}

func (h *SQLiteLogHandler) Handle(ctx context.Context, record slog.Record) error {
	attrs := make(map[string]any)
	record.Attrs(func(a slog.Attr) bool {
		attrs[a.Key] = a.Value.Any()
		return true
	})

	levelStr := "info"
	switch record.Level {
	case slog.LevelDebug:
		levelStr = "debug"
	case slog.LevelWarn:
		levelStr = "warn"
	case slog.LevelError:
		levelStr = "error"
	}

	component := "system"
	if comp, ok := attrs["component"].(string); ok {
		component = comp
		delete(attrs, "component") // Remove from context payload
	}

	var contextJSON []byte
	if len(attrs) > 0 {
		contextJSON, _ = json.Marshal(attrs)
	}

	_, err := h.store.db.ExecContext(ctx, `
		INSERT INTO logs (ts, level, component, message, context)
		VALUES (?, ?, ?, ?, ?)
	`, record.Time.Unix(), levelStr, component, record.Message, string(contextJSON))

	return err
}

func (h *SQLiteLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return h 
}

func (h *SQLiteLogHandler) WithGroup(name string) slog.Handler {
	return h
}