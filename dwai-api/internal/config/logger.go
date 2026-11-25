package config

import (
	"log/slog"
	"os"
)

// newLogger builds the default logger, using LOG_LEVEL (debug, info, warn,
// error) if set.
func NewLogger() *slog.Logger {
	var level slog.Level
	if s := os.Getenv("LOG_LEVEL"); s != "" {
		if err := level.UnmarshalText([]byte(s)); err != nil {
			slog.Warn("invalid LOG_LEVEL, defaulting to info", "value", s)
		}
	}

	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}
