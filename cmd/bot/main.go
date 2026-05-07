package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/di"
)

func main() {
	baseLogger := slog.Default().With(slog.String("service", "bot"))
	mainLogger := baseLogger.With(slog.String("component", "main"))

	if err := run(baseLogger); err != nil {
		mainLogger.Error(
			"bot exited with error",
			slog.String("error", err.Error()),
		)
		os.Exit(1)
	}
}

func run(baseLogger *slog.Logger) error {
	logger := baseLogger.With(slog.String("component", "bootstrap"))

	container, err := di.NewBotContainer(baseLogger)
	if err != nil {
		return fmt.Errorf("build bot container: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err = container.Runner.Run(ctx)
	if err == nil {
		return nil
	}

	if errors.Is(err, context.Canceled) {
		logger.Info(
			"runner stopped: context canceled",
		)

		return nil
	}

	return fmt.Errorf("runner run: %w", err)
}
