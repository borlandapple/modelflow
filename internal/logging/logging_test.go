package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/config"
)

func TestParseLevel(t *testing.T) {
	cases := map[string]slog.Level{
		"debug": slog.LevelDebug, "INFO": slog.LevelInfo, "warn": slog.LevelWarn,
		"warning": slog.LevelWarn, "error": slog.LevelError, "": slog.LevelInfo,
	}
	for in, want := range cases {
		got, err := ParseLevel(in)
		if err != nil || got != want {
			t.Errorf("ParseLevel(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := ParseLevel("trace"); err == nil {
		t.Error("invalid level should error")
	}
}

func TestRedactHandler(t *testing.T) {
	var buf bytes.Buffer
	handler := NewRedactHandler(slog.NewJSONHandler(&buf, nil))
	logger := slog.New(handler)
	logger.Info("login",
		"username", "alice",
		"password", "hunter2",
		"api_key", "sk-abc123",
		"access_token", "eyJhbGci",
		"request_id", "req-1",
		slog.Group("nested", "secret", "hidden", "ok", "visible"),
	)

	var record map[string]any
	if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
		t.Fatalf("decode log: %v (%s)", err, buf.String())
	}
	checks := map[string]string{
		"username": "alice", "password": RedactedValue, "api_key": RedactedValue,
		"access_token": RedactedValue, "request_id": "req-1",
	}
	for k, want := range checks {
		if got := record[k]; got != want {
			t.Errorf("field %s = %v, want %v", k, got, want)
		}
	}
	nested, ok := record["nested"].(map[string]any)
	if !ok {
		t.Fatalf("nested group missing: %v", record)
	}
	if nested["secret"] != RedactedValue || nested["ok"] != "visible" {
		t.Errorf("nested redaction wrong: %v", nested)
	}
	if strings.Contains(buf.String(), "hunter2") || strings.Contains(buf.String(), "sk-abc123") {
		t.Errorf("sensitive value leaked: %s", buf.String())
	}
}

// TestRedactErrorAttrs verifies M-4: error values (carried as slog.KindAny)
// must not bypass content-level credential redaction. The project logs errors
// via slog.Error(..., "error", err) everywhere, so this is the common path.
func TestRedactErrorAttrs(t *testing.T) {
	var buf bytes.Buffer
	handler := NewRedactHandler(slog.NewJSONHandler(&buf, nil))
	logger := slog.New(handler)

	err := fmt.Errorf("upstream call failed: Bearer sk-abcdefghijkl api_key=secretvalue123")
	logger.Error("provider error", "error", err)

	out := buf.String()
	for _, leak := range []string{"sk-abcdefghijkl", "secretvalue123", "Bearer sk-abcdefghijkl"} {
		if strings.Contains(out, leak) {
			t.Errorf("error attr leaked %q: %s", leak, out)
		}
	}
	if !strings.Contains(out, RedactedValue) {
		t.Errorf("expected redaction marker in output: %s", out)
	}
}

func TestRedactErrorGroupAndPlainError(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewRedactHandler(slog.NewJSONHandler(&buf, nil)))
	logger.Error("grouped",
		slog.Group("detail", "cause", errors.New("password=supersecret123 from upstream")),
		"error", errors.New("password=hunter2 from upstream"),
	)
	out := buf.String()
	for _, leak := range []string{"supersecret123", "hunter2"} {
		if strings.Contains(out, leak) {
			t.Errorf("leaked %q: %s", leak, out)
		}
	}
}

func TestRedactWithAttrsAndGroup(t *testing.T) {
	var buf bytes.Buffer
	handler := NewRedactHandler(slog.NewJSONHandler(&buf, nil)).WithAttrs([]slog.Attr{slog.String("password", "leak")})
	logger := slog.New(handler).WithGroup("g")
	logger.Info("msg", "api_key", "leak2", "safe", "ok")
	out := buf.String()
	if strings.Contains(out, "leak") || strings.Contains(out, "leak2") {
		t.Errorf("value leaked through With/WithGroup: %s", out)
	}
}

func TestContextAttrs(t *testing.T) {
	ctx := context.Background()
	ctx = WithAttrs(ctx, slog.String("request_id", "r1"), slog.String("trace_id", "t1"))
	attrs := AttrsFromContext(ctx)
	if len(attrs) != 2 || attrs[0].Value.String() != "r1" || attrs[1].Value.String() != "t1" {
		t.Errorf("attrs wrong: %v", attrs)
	}
	if len(AttrsFromContext(context.Background())) != 0 {
		t.Error("empty context should have no attrs")
	}
}

func TestSetupFileOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "app.log")
	closer, err := Setup(config.LoggingConfig{Level: "debug", Format: "json", Output: "file", FilePath: path})
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	slog.Debug("hello-file", "password", "do-not-appear")
	if err := closer(); err != nil {
		t.Fatalf("close: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	out := string(data)
	if !strings.Contains(out, "hello-file") {
		t.Errorf("log line missing: %s", out)
	}
	if strings.Contains(out, "do-not-appear") {
		t.Errorf("sensitive value leaked to file: %s", out)
	}
	// Closing twice must be safe.
	if err := closer(); err != nil {
		t.Errorf("second close: %v", err)
	}
}

func TestSetupInvalidConfig(t *testing.T) {
	if _, err := Setup(config.LoggingConfig{Level: "trace", Output: "stdout"}); err == nil {
		t.Error("invalid level must error")
	}
	if _, err := Setup(config.LoggingConfig{Level: "info", Format: "xml", Output: "stdout"}); err == nil {
		t.Error("invalid format must error")
	}
	if _, err := Setup(config.LoggingConfig{Level: "info", Output: "file", FilePath: ""}); err == nil {
		t.Error("file output without path must error")
	}
}
