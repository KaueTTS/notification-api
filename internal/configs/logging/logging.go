package logging

import (
	"log/slog"
	"os"
)

func New(service string) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", service)
}

func Configure(logger *slog.Logger, app, environment string) {
	slog.SetDefault(logger.With("app", app, "env", environment))
}
