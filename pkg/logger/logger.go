package logger

import (
	"log/slog"
	"os"
	"strings"
)

// New creates a slog.Logger whose level is read from APP_LOG_LEVEL ("debug"|"info"|"warn"|"error").
// Defaults to INFO when the variable is absent or unrecognised.
func New(service string) *slog.Logger {
	level := slog.LevelInfo
	if strings.EqualFold(strings.TrimSpace(os.Getenv("APP_LOG_LEVEL")), "debug") {
		level = slog.LevelDebug
	}

	h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})
	return slog.New(h).With(slog.String("service", service))
}
