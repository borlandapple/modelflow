// Package logging provides structured, redacted, configuration-driven logging
// for all ModelFlow AI binaries (M11 Logging). It centralises slog setup so API,
// Worker and CLI share one format and one redaction policy, and exposes helpers
// to enrich log records with request/trace/tenant correlation attributes.
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/modelflow/modelflow/internal/config"
)

// ctxKey is a private context key type for correlation attributes.
type ctxKey string

const (
	ctxKeyAttrs ctxKey = "mf_log_attrs"
)

// Setup builds and installs a process-wide slog logger from configuration.
// It returns a closer that must be called on shutdown to flush/close file output.
func Setup(cfg config.LoggingConfig) (func() error, error) {
	level, err := ParseLevel(cfg.Level)
	if err != nil {
		return nil, err
	}

	out, closer, err := openOutput(cfg)
	if err != nil {
		return nil, err
	}

	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	switch strings.ToLower(strings.TrimSpace(cfg.Format)) {
	case "json", "":
		handler = NewRedactHandler(slog.NewJSONHandler(out, opts))
	case "console", "text":
		handler = NewRedactHandler(slog.NewTextHandler(out, opts))
	default:
		closer()
		return nil, fmt.Errorf("logging: unsupported format %q (want json/console)", cfg.Format)
	}

	logger := slog.New(handler)
	slog.SetDefault(logger)
	return closer, nil
}

// ParseLevel maps a configured level name to a slog.Level.
func ParseLevel(s string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info", "":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("logging: unsupported level %q", s)
	}
}

// openOutput resolves the configured log sink. Returns an idempotent closer.
func openOutput(cfg config.LoggingConfig) (io.Writer, func() error, error) {
	mode := strings.ToLower(strings.TrimSpace(cfg.Output))
	switch mode {
	case "stdout", "":
		return os.Stdout, func() error { return nil }, nil
	case "stderr":
		return os.Stderr, func() error { return nil }, nil
	case "file":
		path := strings.TrimSpace(cfg.FilePath)
		if path == "" {
			return nil, nil, fmt.Errorf("logging: output=file requires MOMELFLOW_LOG_FILE_PATH")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, nil, fmt.Errorf("logging: create log dir: %w", err)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, nil, fmt.Errorf("logging: open log file: %w", err)
		}
		var once sync.Once
		return f, func() error {
			var closeErr error
			once.Do(func() { closeErr = f.Close() })
			return closeErr
		}, nil
	default:
		return nil, nil, fmt.Errorf("logging: unsupported output %q (want stdout/stderr/file)", cfg.Output)
	}
}

// WithAttrs returns a context carrying structured attributes that will be
// appended to every log record made through the Context helpers below.
func WithAttrs(ctx context.Context, attrs ...slog.Attr) context.Context {
	if len(attrs) == 0 {
		return ctx
	}
	existing, _ := ctx.Value(ctxKeyAttrs).([]slog.Attr)
	merged := make([]slog.Attr, 0, len(existing)+len(attrs))
	merged = append(merged, existing...)
	merged = append(merged, attrs...)
	return context.WithValue(ctx, ctxKeyAttrs, merged)
}

// AttrsFromContext returns the correlation attributes stored in ctx.
func AttrsFromContext(ctx context.Context) []slog.Attr {
	attrs, _ := ctx.Value(ctxKeyAttrs).([]slog.Attr)
	return attrs
}

// Info logs at info level with context attributes attached.
func Info(ctx context.Context, msg string, args ...any) { logWith(ctx, slog.LevelInfo, msg, args...) }

// Warn logs at warn level with context attributes attached.
func Warn(ctx context.Context, msg string, args ...any) { logWith(ctx, slog.LevelWarn, msg, args...) }

// Error logs at error level with context attributes attached.
func Error(ctx context.Context, msg string, args ...any) { logWith(ctx, slog.LevelError, msg, args...) }

// Debug logs at debug level with context attributes attached.
func Debug(ctx context.Context, msg string, args ...any) { logWith(ctx, slog.LevelDebug, msg, args...) }

func logWith(ctx context.Context, level slog.Level, msg string, args ...any) {
	logger := slog.Default()
	if attrs := AttrsFromContext(ctx); len(attrs) > 0 {
		a := make([]any, 0, len(attrs))
		for _, attr := range attrs {
			a = append(a, attr)
		}
		logger = logger.With(a...)
	}
	logger.Log(ctx, level, msg, args...)
}
