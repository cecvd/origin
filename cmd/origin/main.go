package main

import (
	"log/slog"
	"os"

	"github.com/Geethika0609/origin/internal/logging"
)

const serviceName = "origin"

func main() {
	logger, level, err := logging.New(os.Stdout, os.Getenv("LOG_LEVEL"))
	if err != nil {
		fallback := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
		fallback.Error("startup failed", "service", serviceName, "error", err.Error())
		os.Exit(1)
	}
	slog.SetDefault(logger)

	logger.Info("logger initialized", "service", serviceName, "log_level", level.String())
}
