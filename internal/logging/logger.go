package logging

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// ParseLevel parses a LOG_LEVEL value into a slog.Level.
// An empty string defaults to slog.LevelInfo.
func ParseLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("invalid LOG_LEVEL %q (expected debug, info, warn, or error)", raw)
	}
}

// New creates a JSON slog.Logger writing to w at the level specified by rawLevel.
func New(w io.Writer, rawLevel string) (*slog.Logger, slog.Level, error) {
	level, err := ParseLevel(rawLevel)
	if err != nil {
		return nil, 0, err
	}

	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(handler), level, nil
}
