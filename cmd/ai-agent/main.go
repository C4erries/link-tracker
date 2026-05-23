package main

import (
	"fmt"
	"log/slog"
	"os"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/aiagent/di"
	appruntime "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/runtime"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/logger"
)

func main() {
	baseLogger := logger.New("ai-agent")
	mainLogger := baseLogger.With(slog.String("component", "main"))

	if err := run(baseLogger); err != nil {
		mainLogger.Error(
			"ai-agent exited with error",
			slog.String("error", err.Error()),
		)
		os.Exit(1)
	}
}

func run(baseLogger *slog.Logger) error {
	container, err := di.NewAIAgentContainer(baseLogger)
	if err != nil {
		return fmt.Errorf("build ai-agent container: %w", err)
	}

	if err = appruntime.Run(baseLogger, &appruntime.Spec{
		RunnerName:      "ai-agent",
		CanceledMessage: "ai-agent stopped: context canceled",
		Run:             container.Run,
		Close:           container.Close,
	}); err != nil {
		return fmt.Errorf("run ai-agent: %w", err)
	}

	return nil
}
