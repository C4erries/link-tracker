package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/di"
	appruntime "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/runtime"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/logger"
)

func main() {
	baseLogger := logger.New("bot")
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
	container, err := di.NewBotContainer(baseLogger)
	if err != nil {
		return fmt.Errorf("build bot container: %w", err)
	}

	if err = appruntime.Run(baseLogger, &appruntime.Spec{
		RunnerName:      "runner",
		CanceledMessage: "runner stopped: context canceled",
		HTTPServer:      container.HTTPServer,
		MetricsServer:   container.MetricsServer,
		GRPCServer:      container.GRPCServer,
		GRPCAddr:        container.GRPCAddr,
		PreRun: func(ctx context.Context) error {
			return container.WaitScrapperReady(
				ctx,
				baseLogger.With(slog.String("component", "dependency_waiter")),
			)
		},
		Run:   container.Run,
		Close: container.Close,
	}); err != nil {
		return fmt.Errorf("run bot: %w", err)
	}

	return nil
}
