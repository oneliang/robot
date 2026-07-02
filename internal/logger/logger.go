// Package logger provides slog initialization for Robot.
package logger

import (
	"log/slog"
	"os"
	"path/filepath"
)

// Setup initializes slog to write to ~/.robot/logs/robot.log.
// Must be called early in main(), before any slog usage.
func Setup() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	dir := filepath.Join(home, ".robot", "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	f, err := os.OpenFile(filepath.Join(dir, "robot.log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	handler := slog.NewTextHandler(f, &slog.HandlerOptions{Level: slog.LevelInfo})
	slog.SetDefault(slog.New(handler))
	return nil
}
