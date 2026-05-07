package di

import (
	"errors"
	"fmt"
	"log/slog"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
)

type BotContainer struct {
	Runner *telegram.Runner
}

func NewBotContainer(baseLogger *slog.Logger) (*BotContainer, error) {
	if baseLogger == nil {
		return nil, errors.New("base logger is nil")
	}

	cfg, err := config.LoadFromEnv()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	registry := telegram.NewCommandRegistry()

	startHandler := handlers.NewStartHandler()

	helpHandler, err := handlers.NewHelpHandler(registry)
	if err != nil {
		return nil, fmt.Errorf("create help handler: %w", err)
	}

	unknownHandler := handlers.NewUnknownHandler()

	if err = registry.Register(telegram.CommandTypeStart, telegram.CommandSpec{Description: "начинает общение с ботом"}, startHandler); err != nil {
		return nil, fmt.Errorf("register start command: %w", err)
	}

	if err = registry.Register(telegram.CommandTypeHelp, telegram.CommandSpec{Description: "выводит список команд"}, helpHandler); err != nil {
		return nil, fmt.Errorf("register help command: %w", err)
	}

	if err = registry.SetUnknownHandler(unknownHandler); err != nil {
		return nil, fmt.Errorf("set unknown handler: %w", err)
	}

	dispatcher, err := telegram.NewDispatcher(baseLogger.With(slog.String("component", "dispatcher")), registry)
	if err != nil {
		return nil, fmt.Errorf("create dispatcher: %w", err)
	}

	client, err := telegram.NewClient(cfg, baseLogger.With(slog.String("component", "telegram_client")))
	if err != nil {
		return nil, fmt.Errorf("create client: %w", err)
	}

	if err = client.SetMyCommands(registry); err != nil {
		return nil, fmt.Errorf("set my commands: %w", err)
	}

	runner, err := telegram.NewRunner(baseLogger.With(slog.String("component", "telegram_runner")), client, dispatcher)
	if err != nil {
		return nil, fmt.Errorf("create runner: %w", err)
	}

	return &BotContainer{
		Runner: runner,
	}, nil
}
