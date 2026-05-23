package main

import (
	"fmt"
	"log/slog"
	"os"

	appruntime "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/runtime"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/di"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/logger"
)

func main() {
	baseLogger := logger.New("scrapper")
	mainLogger := baseLogger.With(slog.String("component", "main"))

	if err := run(baseLogger); err != nil {
		mainLogger.Error(
			"scrapper exited with error",
			slog.String("error", err.Error()),
		)
		os.Exit(1)
	}
}

func run(baseLogger *slog.Logger) error {
	container, err := di.NewScrapperContainer(baseLogger)
	if err != nil {
		return fmt.Errorf("build scrapper container: %w", err)
	}

	if err = appruntime.Run(baseLogger, &appruntime.Spec{
		RunnerName:      "scheduler",
		CanceledMessage: "scheduler stopped: context canceled",
		HTTPServer:      container.HTTPServer,
		GRPCServer:      container.GRPCServer,
		GRPCAddr:        container.GRPCAddr,
		Run:             container.Runner.Run,
		Close:           container.Close,
	}); err != nil {
		return fmt.Errorf("run scrapper: %w", err)
	}

	return nil
}
