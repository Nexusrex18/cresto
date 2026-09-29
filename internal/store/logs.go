package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"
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

type LogEntry struct {
	ID        int64     `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Level     string    `json:"level"`
	Component string    `json:"component"`
	Message   string    `json:"message"`
	Context   string    `json:"context"`
}

type LogFilter struct {
	Level     string
	Component string
	Workspace string
	Limit     int
}

func (s *SQLiteStore) GetLogs(ctx context.Context, filter LogFilter) ([]LogEntry, error) {
	query := "SELECT id, ts, level, component, message, context FROM logs WHERE 1=1"
	var args []any

	if filter.Level != "" {
		query += " AND level = ?"
		args = append(args, strings.ToLower(filter.Level))
	}
	if filter.Component != "" {
		query += " AND component = ?"
		args = append(args, filter.Component)
	}
	if filter.Workspace != "" {
		query += " AND (message LIKE ? OR context LIKE ?)"
		pattern := "%" + filter.Workspace + "%"
		args = append(args, pattern, pattern)
	}

	query += " ORDER BY ts DESC"
	if filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", filter.Limit)
	} else {
		query += " LIMIT 100"
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query logs: %w", err)
	}
	defer rows.Close()

	var logs []LogEntry
	for rows.Next() {
		var l LogEntry
		var ts int64
		var ctxStr sql.NullString
		if err := rows.Scan(&l.ID, &ts, &l.Level, &l.Component, &l.Message, &ctxStr); err != nil {
			return nil, err
		}
		l.Timestamp = time.Unix(ts, 0).UTC()
		l.Context = ctxStr.String
		logs = append(logs, l)
	}
	return logs, rows.Err()
}